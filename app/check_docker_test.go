package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDockJudge(t *testing.T) {
	mk := func(status, policy string, code int, oom bool, health string) dockInfo {
		var in dockInfo
		in.State.Status, in.State.ExitCode, in.State.OOMKilled, in.HostConfig.RestartPolicy.Name = status, code, oom, policy
		if health != "" {
			in.State.Health = &struct{ Status string }{health}
		}
		return in
	}
	for i, c := range []struct {
		in        dockInfo
		bad, rest bool
	}{
		{mk("running", "", 0, false, ""), false, false},
		{mk("running", "", 0, false, "starting"), false, false},
		{mk("running", "", 0, false, "unhealthy"), true, false},
		{mk("restarting", "always", 1, false, ""), true, false},
		{mk("exited", "no", 0, false, ""), false, true},
		{mk("exited", "no", 143, false, ""), false, true},
		{mk("exited", "no", 1, false, ""), true, false},
		{mk("exited", "no", 137, true, ""), true, false},
		{mk("exited", "unless-stopped", 1, false, ""), false, true}, // 人停的
		{mk("paused", "", 0, false, ""), false, true},
	} {
		if b, r := dockJudge(c.in); (b != "") != c.bad || (r != "") != c.rest {
			t.Errorf("%d: %q %q", i, b, r)
		}
	}
}

func TestDockUnpack(t *testing.T) {
	if s := dockUnpack([]byte("\x01\x00\x00\x00\x00\x00\x00\x03ab\n\x02\x00\x00\x00\x00\x00\x00\x09\x1b[31mc\x1b[0")); !strings.HasPrefix(s, "ab\n") {
		t.Fatalf("%q", s)
	}
	if s := dockUnpack([]byte("\x1b[1mplain\x1b[0m\nx\n")); s != "plain\nx" {
		t.Fatalf("%q", s)
	}
}

func TestDocker(t *testing.T) {
	ingestServer(t)
	dir, _ := os.MkdirTemp("/tmp", "dk") // unix 套接字路径不能太长
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", dir+"/d.sock")
	if err != nil {
		t.Fatal(err)
	}
	old, oldDock := cfg, dock
	defer func() { cfg, dock = old, oldDock; dockHC.CloseIdleConnections() }()
	cfg.Docker, dock = DockerConf{Socket: dir + "/d.sock", Hide: []string{"hidden"}}, &dockState{m: map[string]*dockC{}}
	t.Setenv("CONSOLE_PREVIEW", "1")
	hour := time.Now().Add(-time.Hour).Unix()
	row := func(id, name, state string, made int64, labels string) string {
		return fmt.Sprintf(`{"Id":%q,"Names":["/%s"],"Image":"img","State":%q,"Created":%d,"Labels":%s,"Ports":[{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8081,"Type":"tcp"},{"IP":"0.0.0.0","PrivatePort":5432,"PublicPort":99,"Type":"tcp"}]}`, id, name, state, made, labels)
	}
	list := "[" + strings.Join([]string{row("a1", "Web.App", "running", hour, "{}"), row("b1", "fresh", "running", time.Now().Unix(), "{}"), row("c1", "job", "exited", hour, `{"com.docker.compose.project":"p"}`),
		row("d1", "hidden", "running", hour, "{}"), row("e1", "old", "exited", hour, "{}")}, ",") + "]"
	count, cpu, hits := 0, uint64(1e9), []string{}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case p == "/containers/json":
			fmt.Fprint(w, list)
		case strings.HasSuffix(p, "/a1/json"):
			fmt.Fprintf(w, `{"RestartCount":%d,"State":{"Status":"running","StartedAt":"2026-12-24T00:00:00.123Z"},"HostConfig":{"RestartPolicy":{"Name":"always"}}}`, count)
		case strings.HasSuffix(p, "/c1/json"):
			fmt.Fprint(w, `{"State":{"Status":"exited","ExitCode":2,"StartedAt":"0001-01-01T00:00:00Z"},"HostConfig":{"RestartPolicy":{"Name":"no"}}}`)
		case strings.HasSuffix(p, "/stats"):
			cpu += 5e8
			fmt.Fprintf(w, `{"cpu_stats":{"cpu_usage":{"total_usage":%d}},"memory_stats":{"usage":209715200,"stats":{"inactive_file":104857600}}}`, cpu)
		case strings.HasSuffix(p, "/restart"):
			hits = append(hits, r.Method+p)
			w.WriteHeader(204)
		case strings.HasSuffix(p, "/logs"):
			w.Write([]byte("\x01\x00\x00\x00\x00\x00\x00\x03hi\n"))
		default:
			http.Error(w, `{"message":"no"}`, 404)
		}
	})}
	go srv.Serve(l)
	dock.refresh(0)
	var ids []string
	for _, it := range *dock.items.Load() {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, " ") != "docker dk-web-app dk-job" {
		t.Fatal(ids)
	}
	web, job := itemByID("dk-web-app"), itemByID("dk-job")
	if web.LinkPort != 8081 || itemByLabel("docker:Web.App") == nil {
		t.Fatalf("%+v", web)
	}
	if ok, _, _ := eng.probe(*web); !ok {
		t.Fatal("web 该正常")
	}
	if ok, _, msg := eng.probe(*job); ok || !strings.Contains(msg, "退出码 2") {
		t.Fatal(msg)
	}
	dock.sample()
	time.Sleep(20 * time.Millisecond)
	dock.sample()
	if u, ok := usageOf("dk-web-app"); !ok || u.MB != 100 || u.CPU <= 0 || u.CPU > 100 {
		t.Fatalf("%+v", u)
	}
	if cid, ok := dock.cid("docker:Web.App"); !ok || dock.logs(cid, 5) != "hi" {
		t.Fatal(cid)
	}
	if _, err := kickstart("docker:Web.App"); err != nil || len(hits) != 1 || hits[0] != "POST/containers/a1/restart" {
		t.Fatal(err, hits)
	}
	if _, ok := dock.cid("com.example.web"); ok {
		t.Fatal("launchd 标签不能走 Docker")
	}
	count = 3
	dock.refresh(0)
	if ok, _, msg := eng.probe(*web); ok || !strings.Contains(msg, "3 次") {
		t.Fatal(msg)
	}
	// Docker 停了：只有 Docker 一条异常，容器算没在跑
	srv.Close()
	dock.refresh(0)
	if ok, _, _ := eng.probe(*itemByID(dockID)); ok {
		t.Fatal("Docker 该异常")
	}
	if ok, _, _ := eng.probe(*web); !ok || !dock.idle(*web) {
		t.Fatal("容器不该跟着报")
	}
	// 控制台重启后还认得
	dock = &dockState{m: map[string]*dockC{}}
	dock.load()
	if itemByID("dk-web-app") == nil {
		t.Fatal("没记住")
	}
}

func TestPower(t *testing.T) {
	dataDir = t.TempDir()
	loc := time.Local
	now := time.Date(2026, 12, 10, 6, 0, 0, 0, loc)
	h := newHistory()
	var v [histN]float64
	for i := range v {
		v[i] = -1
	}
	v[4] = 10 // 10 W
	for at := now.Add(-72 * time.Hour); at.Before(now); at = at.Add(5 * time.Minute) {
		for _, x := range h.tiers {
			x.add(at.Unix(), v)
		}
	}
	for _, x := range h.tiers { // 重启留下的重复格
		x.Rows = append(x.Rows, x.Rows[max(len(x.Rows)-20, 0):]...)
	}
	m := &powerMeter{f: powerFile{Unit: "¥", Days: map[string]*powerDay{}}}
	if m.setPrice("1", "¥") == nil {
		t.Fatal("没读完旧数据不许存")
	}
	m.load(powerPath(), h)
	p := m.view(now)
	if len(p.Days) != 30 || p.Today < .055 || p.Today > .07 || p.Days[28].KWh < .235 || p.Days[28].KWh > .245 || p.Est < 7 || p.Est > 7.4 || p.Days[0].KWh != -1 {
		t.Fatalf("%+v", p)
	}
	for _, bad := range []string{"-1", "x", "NaN", "Inf"} {
		if m.setPrice(bad, "¥") == nil {
			t.Error(bad)
		}
	}
	if err := m.setPrice("0.56", "$"); err != nil {
		t.Fatal(err)
	}
	m.add(now, 3600, -1)
	m.add(now, 3600, 1000)
	m.save(powerPath())
	m2 := &powerMeter{f: powerFile{Days: map[string]*powerDay{}}}
	m2.load(powerPath(), h)
	if q := m2.view(now); q.Price != .56 || q.Unit != "$" || q.Today < 1 || m2.kwh() < 1.7 || m2.kwh() > 1.75 {
		t.Fatalf("%+v %v", q, m2.kwh())
	}
	if _, err := json.Marshal(m2.view(now)); err != nil {
		t.Fatal(err)
	}
}
