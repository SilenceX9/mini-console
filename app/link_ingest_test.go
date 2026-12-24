package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ingestServer(t *testing.T) http.Handler {
	t.Helper()
	saveBkg.Wait()
	home = t.TempDir()
	dataDir = t.TempDir()
	t.Cleanup(saveBkg.Wait)
	os.MkdirAll(filepath.Join(home, "Library/LaunchAgents"), 0o755)
	os.WriteFile(filepath.Join(home, "Library/LaunchAgents/ai.demo.plist"), nil, 0o644)
	extMu.Lock()
	exts = map[string]*Ext{}
	extMu.Unlock()
	mutes = &muteStore{until: map[string]int64{}}
	password, pushToken = "pw", "push"
	loadExts()
	out = newOutbox("")
	out.chans = func() []Channel { return []Channel{{Type: "webhook", URL: "http://127.0.0.1:1"}} }
	sess = &sessStore{fails: map[string]*failRec{}}
	devTokens = &tokenStore{}
	peaks = &peakLog{since: map[string]int64{}, usage: allUsage, alert: alertPeak}
	eng = newEngine()
	mux := http.NewServeMux()
	registerNotify(mux)
	registerPages(mux)
	registerIngest(mux)
	registerWeb(mux)
	registerDetail(mux)
	t.Cleanup(func() {
		extMu.Lock()
		exts = map[string]*Ext{}
		publishExts()
		extMu.Unlock()
	})
	return auth(mux)
}

func call(h http.Handler, method, path, body, bearer string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if strings.HasPrefix(body, "{") {
		r.Header.Set("Content-Type", "application/json")
	} else {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	} else {
		r.SetBasicAuth("x", "pw")
		r.Header.Set("Origin", "http://"+r.Host)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestIngest(t *testing.T) {
	h := ingestServer(t)
	post := func(body string) *httptest.ResponseRecorder {
		return call(h, "POST", "/api/v1/report", body, ingestToken)
	}
	if w := call(h, "POST", "/api/v1/report", "id=a", "wrong"); w.Code != 401 {
		t.Fatal("令牌不对应当 401", w.Code)
	}
	if w := post("id=backup&name=每日备份&group=NAS&every=86400&metric=耗时:12:秒"); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	it := itemByID("backup")
	if it == nil || it.Name != "每日备份" || it.Stale != 36*time.Hour || it.AlertAfter != 1 {
		t.Fatalf("%+v", it)
	}
	// 第二次只报 id，名称不能丢；状态变坏要立刻记事件
	if w := post(`{"id":"backup","status":"bad","message":"磁盘满","metrics":[{"name":"耗时","value":30}]}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if it = itemByID("backup"); it.Name != "每日备份" || eng.events.downSince("backup") == 0 {
		t.Fatal("名称丢了或没记异常", it.Name)
	}
	if x, _ := extOf("backup"); len(x.Metrics) != 1 || len(x.Metrics[0].Hist) != 2 {
		t.Fatalf("指标历史不对 %+v", x.Metrics)
	}
	if w := call(h, "GET", "/api/state", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "磁盘满") {
		t.Fatal("状态接口里没有", w.Code)
	}
	for _, bad := range []string{
		"id=../x", "id=sub", "id=x&status=great", "id=x&url=javascript:alert(1)", "id=x&label=ai.none", "id=x&label=../../etc", "id=x&every=abc",
		`{"id":"x","check":{"type":"http","target":"http://192.168.1.1/"}}`, `{"id":"x","check":{"type":"tcp","target":"10.0.0.1:22"}}`,
		`{"id":"x","check":{"type":"exec","target":"rm"}}`, `{"id":"x","actions":[{"id":"a","name":"a","url":"http://example.com/"}]}`,
		`{"id":"x","actions":[{"id":"a","name":"a","url":"http://127.0.0.1@evil.com/"}]}`, `{"id":"x","metrics":[{"name":"a","value":[1]}]}`, `{"id":`,
	} {
		if w := post(bad); w.Code != 400 {
			t.Errorf("应当拒绝：%s（%d）", bad, w.Code)
		}
	}
	if itemByID("x") != nil {
		t.Error("被拒的请求不能留下服务")
	}
	if w := post("id=demo&label=ai.demo"); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := post("id=demo2&label=ai.demo"); w.Code != 400 {
		t.Error("一个 label 不能给两个服务")
	}
	for i := 0; i < 50; i++ { // 新接入要自己落盘，不用等每分钟那次
		if b, _ := os.ReadFile(servicesFile()); strings.Contains(string(b), "demo") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	extMu.Lock()
	exts = map[string]*Ext{}
	extMu.Unlock()
	loadExts()
	if itemByID("backup") == nil {
		t.Error("重启后丢了")
	}
	eng.events.note("backup", "备份", "试一条", "")
	n := len(eng.events.recent(100))
	if w := call(h, "POST", "/ext/delete", "id=backup", ""); w.Code != 200 || itemByID("backup") != nil {
		t.Error("移除失败", w.Code)
	}
	for _, e := range eng.events.recent(100) {
		if e.ID == "backup" {
			t.Error("事件没跟着删")
		}
	}
	if n == 0 {
		t.Error("测试前应该有事件")
	}
}

func TestStale(t *testing.T) {
	ingestServer(t)
	now := time.Now()
	it, err := applyReport(reportIn{ID: "job"}, now)
	if err != nil {
		t.Fatal(err)
	}
	eng.touch(it)
	eng.record(it, true, 0, "")
	eng.started = now.Add(-time.Hour)
	eng.checkStale(now.Add(170 * time.Second))
	if r := eng.snapshot("job"); !r[len(r)-1].OK {
		t.Fatal("还没到点就判失联了")
	}
	eng.checkStale(now.Add(190 * time.Second))
	if r := eng.snapshot("job"); r[len(r)-1].OK {
		t.Fatal("超时没判失联")
	}
	zero := 0
	it, _ = applyReport(reportIn{ID: "once", Every: &zero}, now)
	eng.record(it, true, 0, "")
	eng.checkStale(now.Add(100 * time.Hour))
	if r := eng.snapshot("once"); len(r) != 1 {
		t.Fatal("every=0 不该过期")
	}
}

func TestAction(t *testing.T) {
	h := ingestServer(t)
	var got string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Method; w.Write([]byte("好了")) }))
	defer s.Close()
	call(h, "POST", "/api/v1/report", `{"id":"q","actions":[{"id":"run","name":"跑一次","url":"`+s.URL+`/run"}]}`, ingestToken)
	if w := call(h, "POST", "/ext/action", "id=q&action=run", ""); got != "POST" || !strings.Contains(w.Body.String(), "好了") {
		t.Fatal(got, w.Body)
	}
	if w := call(h, "POST", "/ext/action", "id=q&action=none", ""); !strings.Contains(w.Body.String(), `"ok":false`) {
		t.Fatal(w.Body)
	}
}

func TestMute(t *testing.T) {
	h := ingestServer(t)
	call(h, "POST", "/api/v1/report", "id=m", ingestToken)
	if w := call(h, "POST", "/mute", "id=m&hours=1", ""); w.Code != 200 || !mutes.on("m") {
		t.Fatal(w.Code)
	}
	it := *itemByID("m")
	for i := 0; i < 4; i++ {
		eng.record(it, false, 0, "x")
	}
	if len(out.list) != 0 {
		t.Fatal("静音时不该告警")
	}
	mutes.set("m", 0)
	eng.record(it, false, 0, "x")
	if len(out.list) != 1 {
		t.Fatal("取消静音后仍坏着，应当补一条告警")
	}
}

func TestCommonParams(t *testing.T) {
	now := time.Now()
	f := func(v float64) *float64 { return &v }
	pid := os.Getpid()
	defer removeExt("job1")
	it, err := applyReport(reportIn{ID: "job1", Running: true, PID: &pid}, now)
	if err != nil || !it.skipRecord || it.Group != "任务" {
		t.Fatal("开始执行不该记成败", err, it.Group)
	}
	if x, _ := extOf("job1"); !x.active() || extPIDs()[pid] != "job1" {
		t.Error("应该算执行中，并统计这个进程")
	}
	applyReport(reportIn{ID: "job1", Running: true, Progress: f(40)}, now.Add(5*time.Second))
	if x, _ := extOf("job1"); x.PID != pid || x.Running != now.Unix() || *x.Progress != 40 {
		t.Error("中途报进度不该丢 pid 和开始时间")
	}
	it, _ = applyReport(reportIn{ID: "job1", Status: "ok", Took: f(8), CPU: f(12), Mem: f(300)}, now.Add(8*time.Second))
	x, _ := extOf("job1")
	if it.skipRecord || x.active() || x.PID != 0 || x.Progress != nil || x.Took != 8 || *x.CPU != 12 {
		t.Error("执行完应清掉进度和 pid", x)
	}
	applyReport(reportIn{ID: "job1", Status: "ok"}, now.Add(20*time.Second))
	if x, _ := extOf("job1"); x.CPU != nil || x.Took != 8 {
		t.Error("负载不该沿用旧值，用时应该保留")
	}
	dead := 999999
	applyReport(reportIn{ID: "job1", Running: true, PID: &dead}, now)
	if x, _ := extOf("job1"); x.active() {
		t.Error("进程没了就不算执行中")
	}
	if _, err := applyReport(reportIn{ID: "job1", GPU: f(101)}, now); err == nil {
		t.Error("超范围应该拒绝")
	}
}

func TestLoadHist(t *testing.T) {
	h := &loadHist{m: map[string]*[3]loadTier{}}
	base := time.Now().Unix()/1800*1800 - 7200
	for i := int64(0); i < 7200; i += 15 {
		h.add("a", base+i, [loadN]float64{float64(i % 30), -1, 100})
	}
	v := h.view("a", "24h", base+7200)
	if len(v.Rows) != 24 || v.Rows[0].V[0] != 7.5 || v.Rows[0].V[1] != -1 || v.Rows[0].V[2] != 100 {
		t.Fatal("五分钟平均不对", len(v.Rows), v.Rows[0])
	}
	f := t.TempDir() + "/u.json"
	h.save(f)
	g := &loadHist{m: map[string]*[3]loadTier{}}
	g.load(f)
	if r := g.view("a", "24h", base+7200).Rows; len(r) != 24 || r[3] != v.Rows[3] {
		t.Error("存取后不一致", len(r))
	}
	if len(h.view("没有", "7d", base).Rows) != 0 {
		t.Error("没有的服务应该是空")
	}
}

func TestNavAreas(t *testing.T) {
	addPages()
	as := navAreas("subs", nil)
	n, on := 0, 0
	for _, a := range as {
		n += len(a.Links)
		for _, l := range a.Links {
			if l.On {
				on++
			}
			if l.ID == "offload" && a.Name != "任务" || l.ID == "nas-web" && (a.Name != "设备" || l.Href != "/s/nas-web") {
				t.Error("分组不对", l.ID, a.Name, l.Href)
			}
		}
	}
	kids := 0
	for _, f := range families {
		kids += len(f.Kids)
	}
	want := 0
	if pageItem("/subs") != nil {
		want = 1
	}
	if n != len(allItems())-kids || on != want || as[0].Name != "网络" {
		t.Error(n, on, as[0].Name)
	}
}
