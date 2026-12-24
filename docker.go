// Docker 容器：读本机的 Docker 接口（Docker Desktop、OrbStack、Colima、Podman），每个容器当成一个服务。
// 只用到：列表、详情、占用、日志、重启。容器按名字认，重建后历史接得上。
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type DockerConf struct {
	Off    bool     `json:"off"`
	Socket string   `json:"socket"` // 空 = 自动找
	Hide   []string `json:"hide"`   // 不想看到的容器名
}

const (
	dockID     = "docker"  // Docker 本身
	dockPrefix = "docker:" // 当 label 用；launchd 标签里不会有冒号，不会撞
	dockMax    = 100
	dockEvery  = 15 * time.Second
	dockSettle = 5 * time.Minute  // 临时起的容器不收：跑满 5 分钟，或者是 compose 的
	dockGone   = 10 * time.Minute // 重建时会短暂消失，过这么久还没回来才移除
	loopSpan   = 10 * time.Minute
	loopMin    = 3 // 这段时间里自动重启几次算反复重启
)

type dockC struct {
	Name, CID, Image, Project string
	Bad, Rest                 string // 异常原因；没在跑但不算异常的说明
	Port                      int
	Running                   bool
	Started                   int64
	restarts                  int
	bumps                     []time.Time
	seen                      time.Time
	cpuNS                     uint64
	cpuAt                     time.Time
	use                       *Usage
}

type dockState struct {
	mu    sync.Mutex // 只管下面的数据
	ref   sync.Mutex // 同一时间只取一次
	m     map[string]*dockC
	at    time.Time
	down  bool // 有容器，但 Docker 连不上
	items atomic.Pointer[[]Item]
}

var (
	dock      = &dockState{m: map[string]*dockC{}}
	reNotID   = regexp.MustCompile(`[^a-z0-9_-]+`)
	reANSI    = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	errNoDock = errors.New("没找到 Docker") // i18n:ok
	// 这些端口不是网页，不给「打开网页」
	notWeb = []int{22, 25, 53, 1433, 1521, 1883, 2181, 3306, 5432, 5672, 6379, 8883, 9092, 11211, 27017}
)

func dockFile() string { return filepath.Join(dataDir, "containers.json") }

func dockSocket() string {
	if cfg.Docker.Off {
		return ""
	}
	if s := cfg.Docker.Socket; s != "" {
		return strings.TrimPrefix(s, "unix://")
	}
	l := []string{}
	if s, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		l = append(l, s)
	}
	for _, p := range []string{".orbstack/run/docker.sock", ".docker/run/docker.sock", ".colima/default/docker.sock", ".local/share/containers/podman/machine/podman.sock"} {
		l = append(l, filepath.Join(home, p))
	}
	for _, p := range append(l, "/var/run/docker.sock") {
		if fi, err := os.Stat(p); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return p
		}
	}
	return ""
}

var dockHC = &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute,
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		p := dockSocket()
		if p == "" {
			return nil, errNoDock
		}
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", p)
	}}}

func dockCall(method, path string, wait time.Duration, limit int64) ([]byte, error) {
	ctx, stop := context.WithTimeout(context.Background(), wait)
	defer stop()
	req, _ := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	r, err := dockHC.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, limit))
	if err == nil && r.StatusCode >= 300 {
		var m struct {
			Message string `json:"message"`
		}
		json.Unmarshal(b, &m)
		err = errors.New(tr("Docker 返回 {0} {1}", r.StatusCode, cut(m.Message, 120)))
	}
	return b, err
}

func dockGet(path string, v any) error {
	b, err := dockCall("GET", path, 8*time.Second, 16<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

type dockRow struct {
	ID      string `json:"Id"`
	Names   []string
	Image   string
	State   string
	Created int64
	Labels  map[string]string
	Ports   []struct {
		IP          string
		PrivatePort int
		PublicPort  int
		Type        string
	}
}

type dockInfo struct {
	RestartCount int
	State        struct {
		Status    string
		OOMKilled bool
		ExitCode  int
		StartedAt time.Time
		Health    *struct{ Status string }
	}
	HostConfig struct {
		RestartPolicy struct{ Name string }
	}
}

func (r dockRow) name() string {
	for _, n := range r.Names { // 旧的 link 写法会带上「别的容器/别名」
		if n = strings.TrimPrefix(n, "/"); n != "" && !strings.Contains(n, "/") {
			return n
		}
	}
	return ""
}

func (r dockRow) webPort() int {
	best := 0
	for _, p := range r.Ports {
		if p.Type == "tcp" && p.PublicPort > 0 && p.IP != "127.0.0.1" && p.IP != "::1" && !slices.Contains(notWeb, p.PrivatePort) && (best == 0 || p.PublicPort < best) {
			best = p.PublicPort
		}
	}
	return best
}

// 容器现在好不好。手动停掉的不算异常：设了自动重启却停着，只可能是人停的
func dockJudge(in dockInfo) (bad, rest string) {
	s := in.State
	switch s.Status {
	case "running":
		if s.Health != nil && s.Health.Status == "unhealthy" {
			return tr("容器的健康检查没通过"), ""
		}
		return "", ""
	case "restarting":
		return tr("反复重启，上次退出码 {0}", s.ExitCode), ""
	case "dead":
		return tr("容器已损坏，需要重建"), ""
	case "paused":
		return "", tr("已暂停")
	case "created":
		return "", tr("还没启动过")
	}
	p := in.HostConfig.RestartPolicy.Name
	switch {
	case p == "always" || p == "unless-stopped":
		return "", tr("已停止")
	case s.OOMKilled:
		return tr("内存超出上限，被系统结束"), ""
	case s.ExitCode == 0 || s.ExitCode == 130 || s.ExitCode == 137 || s.ExitCode == 143: // Ctrl-C、强制结束、正常结束
		return "", tr("已停止")
	}
	return tr("意外退出，退出码 {0}", s.ExitCode), ""
}

func (d *dockState) idFor(name string) string {
	s := strings.Trim(reNotID.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s = "dk-" + s; len(s) > 40 {
		s = strings.TrimRight(s[:33], "-_") + "-" + tokHash(name)[:6]
	}
	return s
}

// 重取一遍，除非刚取过
func (d *dockState) refresh(age time.Duration) {
	d.ref.Lock()
	defer d.ref.Unlock()
	d.mu.Lock()
	fresh := time.Since(d.at) < age
	d.mu.Unlock()
	if fresh {
		return
	}
	var rows []dockRow
	err := errNoDock
	if dockSocket() != "" {
		err = dockGet("/containers/json?all=1", &rows)
	}
	now := time.Now()
	if err != nil {
		d.mu.Lock()
		d.at, d.down = now, len(d.m) > 0
		for _, c := range d.m {
			c.Running, c.Bad, c.Rest, c.use, c.cpuNS = false, "", tr("Docker 没在运行"), nil, 0
			c.seen = now // 连不上不等于被删了
		}
		d.mu.Unlock()
		d.publish()
		return
	}
	type got struct {
		id string
		r  dockRow
		in dockInfo
		ok bool
	}
	list := []*got{}
	d.mu.Lock()
	taken := map[string]bool{}
	for _, r := range rows {
		n := r.name()
		id := d.idFor(n)
		if n == "" || taken[id] || slices.Contains(cfg.Docker.Hide, n) || r.Labels["com.docker.compose.oneoff"] == "True" {
			continue
		}
		if d.m[id] == nil { // 新的
			settled := r.State == "running" && now.Sub(time.Unix(r.Created, 0)) >= dockSettle
			if len(d.m)+len(list) >= dockMax || !settled && r.Labels["com.docker.compose.project"] == "" {
				continue
			}
			if x, ok := extOf(id); ok && x.ID != "" { // 有人用接口接入了同名的
				continue
			}
		}
		taken[id] = true
		list = append(list, &got{id: id, r: r})
	}
	d.mu.Unlock()
	each(len(list), func(i int) {
		g := list[i]
		g.ok = dockGet("/containers/"+g.r.ID+"/json", &g.in) == nil
	})
	gone := []string{}
	d.mu.Lock()
	for _, g := range list {
		if !g.ok { // 取列表和取详情之间刚被删掉
			continue
		}
		c := d.m[g.id]
		if c == nil {
			c = &dockC{restarts: g.in.RestartCount}
			d.m[g.id] = c
		}
		if c.CID != g.r.ID {
			c.cpuNS, c.use, c.restarts, c.bumps = 0, nil, g.in.RestartCount, nil
		}
		for ; c.restarts < g.in.RestartCount; c.restarts++ {
			c.bumps = append(c.bumps, now)
		}
		c.restarts = g.in.RestartCount // 手动重启会清零
		c.bumps = slices.DeleteFunc(c.bumps, func(t time.Time) bool { return now.Sub(t) > loopSpan })
		c.Name, c.CID, c.Image, c.Project, c.Port, c.seen = g.r.name(), g.r.ID, g.r.Image, g.r.Labels["com.docker.compose.project"], g.r.webPort(), now
		c.Running, c.Started = g.in.State.Status == "running", g.in.State.StartedAt.Unix()
		c.Bad, c.Rest = dockJudge(g.in)
		if c.Bad == "" && c.Rest == "" && len(c.bumps) >= loopMin {
			c.Bad = tr("10 分钟内自动重启了 {0} 次", len(c.bumps))
		}
		if !c.Running {
			c.use, c.cpuNS = nil, 0
		}
	}
	for id, c := range d.m {
		if !taken[id] {
			c.Running, c.Bad, c.Rest, c.use, c.cpuNS = false, "", tr("容器已删除"), nil, 0
			if now.Sub(c.seen) > dockGone || slices.Contains(cfg.Docker.Hide, c.Name) {
				delete(d.m, id)
				gone = append(gone, id)
			}
		}
	}
	d.at, d.down = now, false
	d.mu.Unlock()
	d.publish()
	for _, id := range gone {
		eng.forget(id)
	}
}

// 同时最多 8 个
func each(n int, f func(int)) {
	var wg sync.WaitGroup
	lim := make(chan struct{}, 8)
	for i := 0; i < n; i++ {
		wg.Add(1)
		lim <- struct{}{}
		go func() {
			defer func() { <-lim; wg.Done() }()
			f(i)
		}()
	}
	wg.Wait()
}

func itemsKey(l []Item) string {
	var b strings.Builder
	for _, it := range l {
		fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%d\x01", it.ID, it.Name, it.Note, it.LinkPort)
	}
	return b.String()
}

// 清单有变化才换新的，并让页面重取
func (d *dockState) publish() {
	d.mu.Lock()
	l, keep := []Item{}, map[string]string{}
	if len(d.m) > 0 {
		l = append(l, Item{ID: dockID, Name: "Docker", Group: "容器" /* i18n:ok */, Kind: "docker", Icon: "box", Note: tr("容器引擎"), Every: 30 * time.Second})
	}
	for id, c := range d.m {
		note := c.Image
		if c.Project != "" {
			note = c.Project + " · " + c.Image
		}
		l = append(l, Item{ID: id, Name: c.Name, Group: "容器" /* i18n:ok */, Kind: "docker", Icon: "box", Note: note, Label: dockPrefix + c.Name, LinkPort: c.Port, Every: 30 * time.Second})
		keep[id] = c.Name
	}
	d.mu.Unlock()
	if len(l) > 1 {
		slices.SortFunc(l[1:], func(a, b Item) int { return strings.Compare(a.Name, b.Name) })
	}
	old := d.items.Load()
	if old != nil && itemsKey(*old) == itemsKey(l) || old == nil && len(l) == 0 {
		return
	}
	d.items.Store(&l)
	writeAtomic(dockFile(), keep)
	if os.Getenv("CONSOLE_PREVIEW") == "" {
		for _, it := range l {
			eng.watch(it.ID)
		}
	}
	hub.send("c", dockID)
}

// 上次认识的容器：开机时 Docker 往往比控制台起得晚，不能当成没有
func (d *dockState) load() {
	b, err := os.ReadFile(dockFile())
	var m map[string]string
	if err != nil || json.Unmarshal(b, &m) != nil || cfg.Docker.Off {
		return
	}
	d.mu.Lock()
	for id, n := range m {
		if reExtID.MatchString(id) {
			d.m[id] = &dockC{Name: n, Rest: tr("Docker 没在运行"), seen: time.Now()}
		}
	}
	d.mu.Unlock()
	d.publish()
}

func (d *dockState) get(id string) (dockC, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.m[id]; c != nil {
		return *c, true
	}
	return dockC{}, false
}

func (d *dockState) probe(it Item) (bool, int, string) {
	age := dockEvery
	if _, busy := restarting.Load(it.ID); busy {
		age = time.Second
	}
	d.refresh(age)
	if it.ID == dockID {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.down {
			return false, 0, tr("Docker 没在运行，容器都停了")
		}
		return true, 0, ""
	}
	c, ok := d.get(it.ID)
	if !ok {
		return true, 0, ""
	}
	return c.Bad == "", 0, c.Bad
}

// 停着的容器不记成「正常」，免得可用率虚高
func (d *dockState) idle(it Item) bool {
	if it.Kind != "docker" || it.ID == dockID {
		return false
	}
	c, ok := d.get(it.ID)
	return !ok || c.Rest != ""
}

func (d *dockState) usage(id string) (Usage, bool) {
	c, ok := d.get(id)
	if !ok || c.use == nil {
		return Usage{}, false
	}
	return *c.use, true
}

type dockStats struct {
	CPU struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
	} `json:"cpu_stats"`
	Mem struct {
		Usage uint64            `json:"usage"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

func (s dockStats) mb() int {
	u := s.Mem.Usage
	for _, k := range []string{"inactive_file", "total_inactive_file"} { // 和 docker stats 同口径，不算可随时丢掉的缓存
		if v := s.Mem.Stats[k]; v > 0 && v < u {
			u -= v
			break
		}
	}
	return int(u >> 20)
}

func (d *dockState) each(f func(Usage)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.m {
		if c.use != nil {
			f(*c.use)
		}
	}
}

func (d *dockState) sample() {
	type one struct{ id, cid string }
	l := []one{}
	d.mu.Lock()
	for id, c := range d.m {
		if c.Running {
			l = append(l, one{id, c.CID})
		}
	}
	d.mu.Unlock()
	each(len(l), func(i int) {
		var s dockStats
		if dockGet("/containers/"+l[i].cid+"/stats?stream=false&one-shot=true", &s) != nil {
			return
		}
		now := time.Now()
		d.mu.Lock()
		defer d.mu.Unlock()
		c := d.m[l[i].id]
		if c == nil || c.CID != l[i].cid || !c.Running {
			return
		}
		was, at := c.cpuNS, c.cpuAt
		c.cpuNS, c.cpuAt = s.CPU.Usage.Total, now
		if was == 0 || c.cpuNS < was {
			return
		}
		cpu := float64(c.cpuNS-was) / float64(now.Sub(at).Nanoseconds()) * 100 / float64(runtime.NumCPU())
		c.use = &Usage{ID: l[i].id, Name: c.Name, CPU: r1(min2f(cpu, 100)), GPU: -1, MB: s.mb()}
		loads.add(c.use.ID, now.Unix(), [loadN]float64{c.use.CPU, -1, float64(c.use.MB)})
	})
}

func (d *dockState) loop() {
	d.load()
	for {
		d.refresh(dockEvery / 2)
		d.sample()
		time.Sleep(dockEvery)
	}
}

func (d *dockState) cid(label string) (string, bool) {
	n, ok := strings.CutPrefix(label, dockPrefix)
	if !ok {
		return "", false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.m {
		if c.Name == n {
			return c.CID, true
		}
	}
	return "", true
}

func (d *dockState) restart(cid string) (string, error) {
	if cid == "" {
		return "", errors.New(tr("Docker 没在运行"))
	}
	_, err := dockCall("POST", "/containers/"+url.PathEscape(cid)+"/restart?t=10", 40*time.Second, 1<<20)
	d.refresh(0)
	return "", err
}

// 日志流里每段前面有 8 字节头（哪个输出、多长）；开了终端的容器没有这个头
func dockUnpack(b []byte) string {
	var o strings.Builder
	for len(b) >= 8 && b[0] <= 2 && b[1] == 0 && b[2] == 0 && b[3] == 0 {
		n := int(binary.BigEndian.Uint32(b[4:8]))
		b = b[8:]
		if n > len(b) {
			n = len(b)
		}
		o.Write(b[:n])
		b = b[n:]
	}
	if o.Len() == 0 {
		o.Write(b)
	}
	return strings.TrimRight(reANSI.ReplaceAllString(strings.ToValidUTF8(o.String(), "�"), ""), "\n")
}

func (d *dockState) logs(cid string, n int) string {
	if cid == "" {
		return tr("读不到日志：Docker 没在运行")
	}
	b, err := dockCall("GET", fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&tail=%d", url.PathEscape(cid), n), 8*time.Second, 8<<20)
	if err != nil {
		return tr("读不到日志：{0}", shortErr(err))
	}
	return dockUnpack(b)
}
