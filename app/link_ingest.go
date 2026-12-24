// 通用接入接口 /api/v1/*（Bearer data/ingest-token）：别的服务报一次到就自动出现在控制台，不用改这里的源码、不用重编译。
//
//	POST   /api/v1/report        上报 / 更新状态 / 带指标（JSON 或表单）
//	POST   /api/v1/event         往「最近发生」写一条，可选发通知
//	GET    /api/v1/services      已接入的服务
//	DELETE /api/v1/services?id=  取消接入
//	GET    /api/v1/help          纯文本说明，给人和 AI 看
//
// 安全边界：接口不能下发命令；检查地址和操作按钮只能指向本机回环地址；跳转链接只收 http(s)；重启只认 LaunchAgents 里真有的标签。
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type Metric struct {
	Name string    `json:"name"`
	Num  *float64  `json:"num,omitempty"`
	Text string    `json:"text,omitempty"`
	Unit string    `json:"unit,omitempty"`
	Hist []float64 `json:"hist,omitempty"`
}

type Action struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Confirm bool   `json:"confirm"`
}

type Ext struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Group    string   `json:"group"`
	Note     string   `json:"note"`
	Link     string   `json:"link"`
	Port     int      `json:"port"`
	Label    string   `json:"label"`
	Every    int      `json:"every"` // 多少秒上报一次；0 = 不限时
	Check    string   `json:"check"` // 空 = 自己上报；http tcp = 由控制台来查
	Target   string   `json:"target"`
	Expect   int      `json:"expect"`
	Status   string   `json:"status"` // ok warn bad
	Message  string   `json:"message"`
	Metrics  []Metric `json:"metrics"`
	Actions  []Action `json:"actions"`
	Created  int64    `json:"created"`
	Last     int64    `json:"last"`
	Recorded int64    `json:"recorded"`

	// 通用参数。Version、Started、Took 保留上次的值；其余只对这一次上报有效，下次不带就清空
	CPU      *float64 `json:"cpu,omitempty"`      // 占整机 %
	GPU      *float64 `json:"gpu,omitempty"`      // %
	Mem      *float64 `json:"mem,omitempty"`      // MB
	Progress *float64 `json:"progress,omitempty"` // 0–100
	PID      int      `json:"pid,omitempty"`      // 这台机器上的主进程：由控制台来统计负载
	Version  string   `json:"version,omitempty"`
	Started  int64    `json:"started,omitempty"` // 什么时候启动的
	Took     float64  `json:"took,omitempty"`    // 上次执行用了几秒
	Running  int64    `json:"running,omitempty"` // 任务正在跑：这次从什么时候开始
	Device   *HW      `json:"device,omitempty"`  // 是一台机器：它的规格，见 device.go
}

// 任务是不是真的还在跑：被强杀的来不及报结束，要看进程在不在
func (x *Ext) active() bool {
	return x.Running > 0 && (x.PID == 0 || syscall.Kill(x.PID, 0) != syscall.ESRCH)
}

// 服务自己给了 pid 的：进程 → 服务。有 label 的以 launchd 为准；很久没上报的不算，pid 可能已经被别的程序用了
func extPIDs() map[int]string {
	extMu.Lock()
	defer extMu.Unlock()
	m := map[int]string{}
	for _, x := range exts {
		if x.PID > 0 && x.Label == "" && (x.Every == 0 || x.Running > 0 || time.Since(time.Unix(x.Last, 0)) <= graceOf(x.Every)) {
			m[x.PID] = x.ID
		}
	}
	return m
}

const (
	extMax       = 200
	metricMax    = 12
	actionMax    = 4
	metricKeep   = 120
	reportMinGap = 10 // 秒。状态没变时报得再勤也只隔这么久记一次历史
)

var (
	ingestToken string
	extMu       sync.Mutex
	exts        = map[string]*Ext{}
	extItems    atomic.Pointer[[]Item]
	reExtID     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	reLabel     = regexp.MustCompile(`^[A-Za-z0-9][\w.-]{0,99}$`)
)

// 写死的清单 + 容器 + 动态接入的
func allItems() []Item {
	l := items[:len(items):len(items)]
	if p := dock.items.Load(); p != nil {
		l = append(l, *p...)
	}
	if p := extItems.Load(); p != nil {
		l = append(l, *p...)
	}
	if langCode() != "zh" { // 内置的本地模型条目按当前语言显示
		if i := slices.IndexFunc(l, func(it Item) bool { return it.ID == "mlx" && it.Name == "本地模型" }); i >= 0 { // i18n:ok
			l = slices.Clone(l)
			l[i].Name = tr("本地模型")
		}
	}
	return l
}

func servicesFile() string { return filepath.Join(dataDir, "services.json") }

// 超过多久没上报算失联：周期的 1.5 倍，且至少多给 2 分钟
func graceOf(every int) time.Duration {
	return time.Duration(every+max(every/2, 120)) * time.Second
}

func (x *Ext) item() Item {
	it := Item{ID: x.ID, Name: x.Name, Group: groupAlias(x.Group), Note: x.Note, Kind: "push", Label: x.Label, LinkPort: x.Port, Page: x.Link, Ext: true, Stale: graceOf(x.Every)}
	if x.Every == 0 {
		it.Stale = -1
	}
	if x.Every > 120 { // 报得少的服务，说一次坏了就该告警，等不到第二次
		it.AlertAfter = 1
	}
	if x.Check != "" {
		it.Kind, it.Target, it.Expect, it.Every = x.Check, x.Target, x.Expect, time.Duration(max(x.Every, 15))*time.Second
		it.AlertAfter = 0
	}
	return it
}

// 调用方持 extMu
func publishExts() {
	list := make([]*Ext, 0, len(exts))
	for _, x := range exts {
		list = append(list, x)
	}
	slices.SortFunc(list, func(a, b *Ext) int {
		if a.Created != b.Created {
			return int(a.Created - b.Created)
		}
		return strings.Compare(a.ID, b.ID)
	})
	out := make([]Item, 0, len(list))
	for _, x := range list {
		out = append(out, x.item())
	}
	extItems.Store(&out)
}

// 从取内容到写完一次只许一个：否则几台设备同时上报会抢同一个临时文件，或让旧内容盖掉新的
var (
	saveMu  sync.Mutex
	saveBkg sync.WaitGroup // 后台落盘，测试收尾时等它
)

func saveExts() {
	saveMu.Lock()
	defer saveMu.Unlock()
	extMu.Lock()
	b, err := json.Marshal(exts)
	extMu.Unlock()
	if err == nil {
		writeAtomic(servicesFile(), json.RawMessage(b))
	}
}

func loadExts() {
	p := filepath.Join(dataDir, "ingest-token")
	b, _ := os.ReadFile(p)
	if ingestToken = strings.TrimSpace(string(b)); ingestToken == "" {
		r := make([]byte, 24)
		rand.Read(r)
		ingestToken = hex.EncodeToString(r)
		if err := os.WriteFile(p, []byte(ingestToken+"\n"), 0o600); err != nil {
			log.Print(tr("写不了 ingest-token，接入接口停用：{0}", err))
			ingestToken = ""
		}
	}
	extMu.Lock()
	defer extMu.Unlock()
	if b, err := os.ReadFile(servicesFile()); err == nil {
		_ = json.Unmarshal(b, &exts)
	}
	if exts == nil {
		exts = map[string]*Ext{}
	}
	publishExts()
}

// 指向本机回环地址的 http 地址 / host:port
func loopHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
func loopURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "http" && u.User == nil && loopHost(u.Hostname())
}
func loopAddr(s string) bool {
	h, p, err := net.SplitHostPort(s)
	n, e2 := strconv.Atoi(p)
	return err == nil && e2 == nil && n > 0 && n < 65536 && loopHost(h)
}

func cut(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

type reportIn struct {
	ID      string  `json:"id"`
	Name    *string `json:"name"`
	Group   *string `json:"group"`
	Note    *string `json:"note"`
	URL     *string `json:"url"`
	Port    *int    `json:"port"`
	Label   *string `json:"label"`
	Every   *int    `json:"every"`
	Status  string  `json:"status"`
	Message string  `json:"message"`
	Check   *struct {
		Type   string `json:"type"`
		Target string `json:"target"`
		Expect int    `json:"expect"`
	} `json:"check"`
	Metrics *[]struct {
		Name  string `json:"name"`
		Value any    `json:"value"`
		Unit  string `json:"unit"`
	} `json:"metrics"`
	Actions  *[]Action `json:"actions"`
	CPU      *float64  `json:"cpu"`
	GPU      *float64  `json:"gpu"`
	Mem      *float64  `json:"mem"`
	Progress *float64  `json:"progress"`
	Uptime   *float64  `json:"uptime"`
	Took     *float64  `json:"took"`
	Version  *string   `json:"version"`
	PID      *int      `json:"pid"`
	Running  bool      `json:"running"`
	Device   *deviceIn `json:"device"`
}

type badReq string

func (e badReq) Error() string { return tr(string(e)) }

// 校验并写入。返回服务条目和这次的状态。没给的字段保持原样，所以注册信息只需要报一次。
func applyReport(in reportIn, now time.Time) (Item, error) {
	if !reExtID.MatchString(in.ID) {
		return Item{}, badReq(tr("id 只能用小写字母、数字、- 和 _，最长 40 个字符"))
	}
	if in.Status == "" {
		in.Status = "ok"
	}
	if !slices.Contains([]string{"ok", "warn", "bad"}, in.Status) {
		return Item{}, badReq(tr("status 只能是 ok、warn、bad"))
	}
	for _, it := range items {
		if it.ID == in.ID {
			return Item{}, badReq(tr("这个 id 是内置服务，换一个"))
		}
	}
	extMu.Lock()
	defer extMu.Unlock()
	old, known := exts[in.ID]
	x := Ext{ID: in.ID, Name: in.ID, Group: "其他" /* i18n:ok */, Every: 60, Created: now.Unix()}
	if known {
		x = *old
	} else if len(exts) >= extMax {
		return Item{}, badReq(tr("接入的服务太多了，先删掉不用的"))
	}
	set := func(dst *string, v *string, n int) {
		if v != nil {
			*dst = cut(*v, n)
		}
	}
	set(&x.Name, in.Name, 24)
	set(&x.Group, in.Group, 10)
	set(&x.Note, in.Note, 80)
	if x.Name == "" {
		x.Name = x.ID
	}
	if x.Group == "" {
		x.Group = "其他" // i18n:ok
	}
	if in.URL != nil {
		if u, err := url.Parse(*in.URL); *in.URL != "" && (err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "") {
			return Item{}, badReq(tr("url 要以 http:// 或 https:// 开头"))
		}
		x.Link = *in.URL
	}
	if in.Port != nil {
		if *in.Port < 0 || *in.Port > 65535 {
			return Item{}, badReq(tr("port 不对"))
		}
		x.Port = *in.Port
	}
	if in.Every != nil {
		if *in.Every < 0 || *in.Every > 40*86400 {
			return Item{}, badReq(tr("every 是上报间隔的秒数，0 到 40 天"))
		}
		x.Every = *in.Every
	}
	if in.Label != nil && *in.Label != x.Label {
		if *in.Label != "" {
			if _, err := os.Stat(filepath.Join(home, "Library/LaunchAgents", *in.Label+".plist")); err != nil || !reLabel.MatchString(*in.Label) {
				return Item{}, badReq(tr("~/Library/LaunchAgents 里没有这个 label"))
			}
			for _, it := range allItems() {
				if it.Label == *in.Label && it.ID != x.ID {
					return Item{}, badReq(tr("这个 label 已经属于 {0}", it.Name))
				}
			}
		}
		x.Label = *in.Label
	}
	if in.Check != nil {
		c := *in.Check
		switch {
		case c.Type == "" && c.Target == "":
		case c.Type == "http" && loopURL(c.Target), c.Type == "tcp" && loopAddr(c.Target):
		default:
			return Item{}, badReq(tr("check 支持 http（http://127.0.0.1:端口/…）和 tcp（127.0.0.1:端口），只能查本机"))
		}
		x.Check, x.Target, x.Expect = c.Type, c.Target, c.Expect
	}
	if in.Actions != nil {
		if len(*in.Actions) > actionMax {
			return Item{}, badReq(tr("最多 {0} 个操作", actionMax))
		}
		x.Actions = nil
		for _, a := range *in.Actions {
			if !reExtID.MatchString(a.ID) || a.Name == "" || !loopURL(a.URL) {
				return Item{}, badReq(tr("操作要有 id、name，url 只能是 http://127.0.0.1:端口/…"))
			}
			a.Name = cut(a.Name, 10)
			x.Actions = append(x.Actions, a)
		}
	}
	for _, p := range []struct {
		name string
		v    *float64
		max  float64
	}{{"cpu", in.CPU, 100}, {"gpu", in.GPU, 100}, {"mem", in.Mem, 1e7}, {"progress", in.Progress, 100}, {"uptime", in.Uptime, 1e10}, {"took", in.Took, 1e8}} {
		if p.v != nil && !(*p.v >= 0 && *p.v <= p.max) { // NaN 也会落进来
			return Item{}, badReq(tr("{0} 须在 0 到 {1} 之间", p.name, fmt.Sprintf("%.0f", p.max)))
		}
	}
	if in.PID != nil && *in.PID < 2 {
		return Item{}, badReq(tr("pid 无效，要填大于 1 的进程号"))
	}
	x.CPU, x.GPU, x.Mem, x.Progress = in.CPU, in.GPU, in.Mem, in.Progress
	var dev *DevLive
	if in.Device != nil {
		h, l, err := in.Device.parse(in.CPU, in.GPU, in.Mem, now)
		if err != nil {
			return Item{}, err
		}
		if x.Device, dev = h, &l; !known && in.Group == nil {
			x.Group = "设备" // i18n:ok
		}
	}
	set(&x.Version, in.Version, 24)
	if in.Uptime != nil {
		x.Started = now.Unix() - int64(*in.Uptime)
	}
	if in.Took != nil {
		x.Took = *in.Took
	}
	if in.PID != nil {
		x.PID = *in.PID
	} else if !in.Running { // 任务中途报进度时不用每次都带 pid
		x.PID = 0
	}
	if in.Running {
		if !known && in.Group == nil {
			x.Group = "任务" // i18n:ok
		}
		if !x.active() || known && in.PID != nil && *in.PID != old.PID {
			x.Running = now.Unix()
		}
		in.Status = x.Status // 跑完才知道成败，先保持上次的结果
		if in.Status == "" {
			in.Status = "ok"
		}
		if in.Message == "" {
			in.Message = x.Message
		}
	} else {
		x.Running = 0
	}
	changed := !known || x.Status != in.Status
	gap := int64(reportMinGap)
	if dev != nil {
		gap = devRecord
	}
	record := !in.Running && (changed || in.Took != nil || now.Unix()-x.Recorded >= gap) // 带用时的是一次完整执行，每次都记
	if in.Metrics != nil {
		if len(*in.Metrics) > metricMax {
			return Item{}, badReq(tr("最多 {0} 个指标", metricMax))
		}
		prev := map[string][]float64{}
		for _, m := range x.Metrics {
			prev[m.Name] = m.Hist
		}
		x.Metrics = nil
		for _, m := range *in.Metrics {
			o := Metric{Name: cut(m.Name, 12), Unit: cut(m.Unit, 8)}
			if o.Name == "" {
				return Item{}, badReq(tr("指标要有 name"))
			}
			switch v := m.Value.(type) {
			case float64:
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return Item{}, badReq(tr("指标的数值不对"))
				}
				o.Num, o.Hist = &v, append([]float64(nil), prev[o.Name]...)
				if record {
					o.Hist = append(o.Hist, v)
				}
				if len(o.Hist) > metricKeep {
					o.Hist = o.Hist[len(o.Hist)-metricKeep:]
				}
			case string:
				o.Text = cut(v, 40)
			case bool:
				o.Text = map[bool]string{true: tr("是"), false: tr("否")}[v]
			default:
				return Item{}, badReq(tr("指标的 value 要是数字或文字"))
			}
			x.Metrics = append(x.Metrics, o)
		}
	}
	x.Status, x.Message, x.Last = in.Status, cut(in.Message, 200), now.Unix()
	if record {
		x.Recorded = now.Unix()
	}
	// 新接入的、间隔长的马上落盘：一天报一次的任务，重启丢一次就等于没接过。频繁上报的等每分钟那次
	if old := exts[x.ID]; old == nil || now.Unix()-old.Last > 60 {
		saveBkg.Add(1)
		go func() { defer saveBkg.Done(); saveExts() }()
	}
	exts[x.ID] = &x
	publishExts()
	if dev != nil {
		if devs[x.ID] == nil {
			devs[x.ID] = &devState{}
		}
		devs[x.ID].push(*dev)
	}
	it := x.item()
	it.skipRecord = !record
	return it, nil
}

func extOf(id string) (Ext, bool) {
	extMu.Lock()
	defer extMu.Unlock()
	if x := exts[id]; x != nil {
		return *x, true
	}
	return Ext{}, false
}

func removeExt(id string) bool {
	extMu.Lock()
	_, ok := exts[id]
	delete(exts, id)
	delete(devs, id)
	publishExts()
	extMu.Unlock()
	if ok {
		devTokens.revoke(id)
		eng.forget(id)
		saveExts()
		hub.send("c", id)
	}
	return ok
}

// 表单写法：curl -d id=backup -d status=ok -d metric=耗时:12:秒
// 声明了 JSON，或者没声明但内容就是 { 开头（curl -d 忘了加 Content-Type 很常见）
func isJSON(r *http.Request) bool {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return true
	}
	b := bufio.NewReader(r.Body)
	c, _ := b.Peek(1)
	r.Body = io.NopCloser(b)
	return len(c) == 1 && c[0] == '{'
}

func parseReport(r *http.Request) (reportIn, error) {
	var in reportIn
	if isJSON(r) {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return in, badReq(tr("JSON 解析失败：{0}", err.Error()))
		}
		return in, nil
	}
	if err := r.ParseForm(); err != nil {
		return in, badReq(tr("表单解析失败"))
	}
	in.ID, in.Status, in.Message = r.PostFormValue("id"), r.PostFormValue("status"), r.PostFormValue("message")
	for k, dst := range map[string]**string{"name": &in.Name, "group": &in.Group, "note": &in.Note, "url": &in.URL, "label": &in.Label, "version": &in.Version} {
		if r.PostForm.Has(k) {
			v := r.PostFormValue(k)
			*dst = &v
		}
	}
	in.Running = r.PostFormValue("running") == "1" || r.PostFormValue("running") == "true"
	for k, dst := range map[string]**float64{"cpu": &in.CPU, "gpu": &in.GPU, "mem": &in.Mem, "progress": &in.Progress, "uptime": &in.Uptime, "took": &in.Took} {
		if r.PostForm.Has(k) {
			n, err := strconv.ParseFloat(r.PostFormValue(k), 64)
			if err != nil {
				return in, badReq(tr("{0} 须为数字", k))
			}
			*dst = &n
		}
	}
	for k, dst := range map[string]**int{"every": &in.Every, "port": &in.Port, "pid": &in.PID} {
		if r.PostForm.Has(k) {
			n, err := strconv.Atoi(r.PostFormValue(k))
			if err != nil {
				return in, badReq(tr("{0} 要是整数", k))
			}
			*dst = &n
		}
	}
	if ms := r.PostForm["metric"]; len(ms) > 0 {
		b := []map[string]any{}
		for _, m := range ms {
			p := strings.SplitN(m, ":", 3)
			if len(p) < 2 {
				return in, badReq(tr("metric 的写法是 名字:数值:单位"))
			}
			o := map[string]any{"name": p[0], "value": p[1]}
			if v, err := strconv.ParseFloat(p[1], 64); err == nil {
				o["value"] = v
			}
			if len(p) == 3 {
				o["unit"] = p[2]
			}
			b = append(b, o)
		}
		_ = json.Unmarshal(mustJSON(b), &in.Metrics)
	}
	return in, nil
}

const errNotYours = badReq("这个令牌只能给它自己那台设备上报") // i18n:ok

var noteGate struct { // 提醒限流：每小时最多 20 条，防止某个服务写了死循环
	sync.Mutex
	at []time.Time
}

func noteAllowed(now time.Time) bool {
	noteGate.Lock()
	defer noteGate.Unlock()
	noteGate.at = slices.DeleteFunc(noteGate.at, func(t time.Time) bool { return now.Sub(t) > time.Hour })
	if len(noteGate.at) >= 20 {
		return false
	}
	noteGate.at = append(noteGate.at, now)
	return true
}

func apiOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func apiErr(w http.ResponseWriter, code int, msg string) {
	apiOut(w, code, map[string]any{"ok": false, "error": msg})
}

func ingestAuth(r *http.Request) bool {
	return hasToken(r, "ingest-token")
}

// 操作按钮：替用户 POST 一次服务自己登记的本机地址
var actClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func runAction(id, act string) (string, bool) {
	x, ok := extOf(id)
	if !ok {
		return tr("没有这个服务"), false
	}
	for _, a := range x.Actions {
		if a.ID != act {
			continue
		}
		req, err := http.NewRequest("POST", a.URL, bytes.NewReader(mustJSON(map[string]string{"service": id, "action": act})))
		if err != nil {
			return tr("地址不对"), false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Mini-Console", "action")
		r, err := actClient.Do(req)
		if err != nil {
			return tr("服务没响应：{0}", shortErr(err)), false
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(r.Body, 2048))
		eng.events.note(id, x.Name, tr("执行「{0}」", a.Name), fmt.Sprintf("HTTP %d", r.StatusCode))
		return cut(string(b), 160), r.StatusCode < 300
	}
	return tr("没有这个操作"), false
}

func registerIngest(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/report", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			apiErr(w, 405, tr("用 POST"))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		in, err := parseReport(r)
		var it Item
		if d := devTokens.owner(r); err == nil && d != "" && d != in.ID {
			err = errNotYours
		}
		if err == nil {
			if in.CPU == nil && in.Device != nil && len(in.Device.Load) > 0 { // 只报了每核的，总占用取平均
				var sum float64
				for _, v := range in.Device.Load {
					sum += v
				}
				v := r1(sum / float64(len(in.Device.Load)))
				in.CPU = &v
			}
			it, err = applyReport(in, time.Now())
		}
		if err != nil {
			code := 400
			if err == errNotYours {
				code = 403
			}
			apiErr(w, code, err.Error())
			return
		}
		eng.touch(it)
		if it.Kind == "push" && !it.skipRecord {
			eng.record(it, in.Status != "bad", tookMS(in.Took), map[bool]string{true: cut(in.Message, 200)}[in.Status == "bad"])
		} else if it.Kind != "push" {
			eng.watch(it.ID)
		}
		if _, seen := usageOf(it.ID); !seen && (in.CPU != nil || in.GPU != nil || in.Mem != nil) {
			loads.add(it.ID, time.Now().Unix(), [loadN]float64{orNone(in.CPU), orNone(in.GPU), orNone(in.Mem)})
		}
		if in.Device != nil {
			sendDevice(it)
		}
		if in.Device == nil || !it.skipRecord { // 设备几秒报一次，状态没变就不用让所有页面重取
			hub.send("c", it.ID)
		}
		out := map[string]any{"ok": true, "id": it.ID, "page": "/s/" + it.ID}
		if it.Stale > 0 && it.Kind == "push" {
			out["next_within_seconds"] = int(it.Stale.Seconds())
		}
		apiOut(w, 200, out)
	})
	mux.HandleFunc("/api/v1/event", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			apiErr(w, 405, tr("用 POST"))
			return
		}
		var in struct {
			ID, Title, Message string
			Notify             bool
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if isJSON(r) {
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				apiErr(w, 400, tr("JSON 解析失败：{0}", err.Error()))
				return
			}
		} else {
			in.ID, in.Title, in.Message = r.PostFormValue("id"), r.PostFormValue("title"), r.PostFormValue("message")
			in.Notify = r.PostFormValue("notify") == "1" || r.PostFormValue("notify") == "true"
		}
		it := itemByID(in.ID)
		if it == nil {
			apiErr(w, 404, tr("没有这个服务，先用 /api/v1/report 上报一次"))
			return
		}
		title, msg := cut(in.Title, 60), cut(in.Message, 200)
		if title == "" {
			apiErr(w, 400, tr("缺 title"))
			return
		}
		eng.events.note(it.ID, it.Name, title, msg)
		hub.send("c", it.ID)
		sent := false
		if in.Notify && !mutes.on(it.ID) && noteAllowed(time.Now()) {
			sent = true
			out.add(Outgoing{Kind: "note", Title: tr("{0}：{1}", it.Name, title), Color: "blue", Text: map[bool]string{true: msg, false: title}[msg != ""]})
		}
		apiOut(w, 200, map[string]any{"ok": true, "notified": sent})
	})
	mux.HandleFunc("/api/v1/services", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			if !removeExt(r.URL.Query().Get("id")) {
				apiErr(w, 404, tr("没有这个服务"))
				return
			}
			apiOut(w, 200, map[string]any{"ok": true})
			return
		}
		apiOut(w, 200, map[string]any{"ok": true, "services": extList()})
	})
	mux.HandleFunc("/api/v1/help", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, ingestHelp())
	})

	// 以下给页面用（登录密码）
	mux.HandleFunc("/api/ext", func(w http.ResponseWriter, r *http.Request) {
		noStoreJSON(w, r, map[string]any{"services": extList(), "help": ingestHelp()})
	})
	mux.HandleFunc("/ext/token", func(w http.ResponseWriter, r *http.Request) { // 只在点「复制令牌」时才取
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if id := r.FormValue("device"); id != "" { // 每台设备一个，只能替它自己上报
			if !reExtID.MatchString(id) {
				http.Error(w, tr("id 不对"), 400)
				return
			}
			jsonOut(w, map[string]any{"token": devTokens.issue(id)})
			return
		}
		jsonOut(w, map[string]any{"token": token("ingest-token")})
	})
	mux.HandleFunc("/ext/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !removeExt(r.FormValue("id")) {
			http.Error(w, tr("没有这个服务"), 400)
			return
		}
		jsonOut(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/ext/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		msg, ok := runAction(r.FormValue("id"), r.FormValue("action"))
		jsonOut(w, map[string]any{"ok": ok, "msg": msg})
	})
	mux.HandleFunc("/mute", func(w http.ResponseWriter, r *http.Request) {
		id := r.FormValue("id")
		h, err := strconv.Atoi(r.FormValue("hours"))
		if r.Method != "POST" || err != nil || h < 0 || h > 24*7 || id != "sys" && itemByID(id) == nil {
			http.Error(w, tr("不允许"), 400)
			return
		}
		mutes.set(id, h)
		jsonOut(w, map[string]any{"ok": true, "until": mutes.get(id)})
	})
}

func orNone(v *float64) float64 {
	if v == nil {
		return -1
	}
	return *v
}

// 执行用时跟检查结果记在一起，页面上画成「每次用时」
func tookMS(v *float64) int {
	if v == nil {
		return 0
	}
	return max(int(*v*1000), 1)
}

func extList() []Ext {
	out := []Ext{}
	for _, it := range allItems() {
		if it.Ext {
			if x, ok := extOf(it.ID); ok {
				out = append(out, x)
			}
		}
	}
	return out
}

// 中文版。其他语言在 web/i18n/help.<语言>.txt，没有的用英文
const ingestHelpText = `mini-console 接入说明（v1）

一次 POST 就算接入：服务自动出现在首页和侧栏，并有自己的页面 /s/<id>（状态、负载、可用率、指标、记录）；断报会变红并发通知。

地址   http://127.0.0.1:8780/api/v1/report      （其他设备用：{{links}}）
认证   Authorization: Bearer <令牌>               令牌在 {{token}}
格式   JSON，或普通表单（curl -d）

字段（只有 id 必填；没给的保持上次的值，所以名称、分组等报一次就够。标 * 的每次都要带，不带就清空）
  id       小写字母、数字、- _，最长 40
  status   ok（默认）| warn | bad
  message  状态说明，出错时写原因
  every    多少秒上报一次，默认 60；超过 1.5 倍（至少多给 2 分钟）没报就算失联；0 = 不限时
  name / group / note      显示名、分组（网络 AI 影视 设备 任务，或自定）、一句说明
  url 或 port              「打开」按钮：完整网址，或只给端口
  label                    launchd 标签：有了它控制台能看日志、内存、能重启
  pid *                    控制台这台 Mac 上的主进程号：控制台自动统计它和子进程的 CPU、GPU、内存。有 label 就不用给
  cpu * / gpu * / mem *    自己上报负载：占整机 %、占整块 GPU %、MB。控制台统计不到时才用（例如服务在别的机器上）
  progress *               进度 0 到 100
  running *                true = 任务正在执行，这次不算成败；执行完再正常报一次
  took                     这次执行用了几秒，会画成「每次用时」
  uptime / version         已运行秒数、版本号
  device *                 这是一台电脑或 NAS：控制台按它的规格画芯片图，首页可切换查看，见例 5
  metrics  [{"name":"队列","value":3,"unit":"个"}]   最多 12 个；数字会画曲线，文字只显示
  check    {"type":"http","target":"http://127.0.0.1:9000/health","expect":200}
           改由控制台按 every 主动来查（也支持 tcp），服务自己不用再上报。只能查控制台这台 Mac
  actions  [{"id":"run","name":"立即备份","url":"http://127.0.0.1:9000/run","confirm":true}]
           控制台上的按钮，点了会 POST 这个地址。只能指向控制台这台 Mac，最多 4 个

例 1  最短的一条
  curl -H "Authorization: Bearer $TOKEN" -d id=backup -d status=ok http://127.0.0.1:8780/api/v1/report

例 2  定时任务：包一层命令，自动报执行中、成功/失败、用时、CPU 和内存
  {{report}} run backup --every 86400 --name 每日备份 -- ./backup.sh

例 3  常驻服务带指标
  curl -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' http://127.0.0.1:8780/api/v1/report -d '
  {"id":"queue","name":"转码队列","group":"影视","every":60,"port":9000,"pid":1234,"version":"1.2",
   "metrics":[{"name":"排队","value":3,"unit":"个"},{"name":"速度","value":41.5,"unit":"fps"}]}'

例 4  记一条事件，并发通知
  curl -H "Authorization: Bearer $TOKEN" -d id=backup -d title=备份完成 -d message=共12GB -d notify=1 http://127.0.0.1:8780/api/v1/event

例 5  接入一台设备。有现成的上报程序，下载后运行即可（<地址> 用设备连得到的那个）：
  Linux / NAS  curl -H "Authorization: Bearer $TOKEN" <地址>/api/v1/device.sh -o mini-device
               CONSOLE_URL=<地址> CONSOLE_TOKEN=$TOKEN sh mini-device nas --name NAS install
  Mac          换成 /api/v1/device-mac（Apple 芯片），chmod +x 后运行 ./mini-device device macbook --name MacBook install
  Windows      换成 /api/v1/device.ps1，powershell -ExecutionPolicy Bypass -File mini-device.ps1 -Id pc -Name 台式机 -Install
               （/connect 页「添加设备」能直接复制拼好的整条命令）
  加 --alert 才会在断开时告警。自己写上报程序的话，device 里可以有：
  规格  chip 名称、cores 核心数、types 每核一个字母（P 性能 E 能效，有三种核时 P 超级 M 性能）、mem_gb、gpu_cores、gpu_name、discrete 独立显卡、gpu_mem_gb 显存、temp_of 温度是哪里的（不填 = 芯片）
  负载  load 每核百分比、temp 摄氏度、watts 整机功耗、gpu_watts、gpu_mem 已用显存 MB、net_in / net_out / disk_read / disk_write（字节每秒）；GPU 和内存用量写在外层的 gpu、mem

其他   GET /api/v1/services 列出已接入；DELETE /api/v1/services?id=backup 取消接入
返回   成功 {"ok":true}；失败 HTTP 4xx + {"ok":false,"error":"原因"}
建议   上报失败不要影响主流程：curl 加 -m 5，忽略返回值
`

func helpText() string {
	code := langCode()
	if code == "zh" {
		return ingestHelpText
	}
	for _, c := range []string{code, "en"} {
		if b, err := webFS.ReadFile("web/i18n/help." + c + ".txt"); err == nil {
			return string(b)
		}
	}
	return ingestHelpText
}

func ingestHelp() string {
	links := []string{}
	for _, l := range cfg.Links {
		links = append(links, l.Name+" "+l.URL)
	}
	if len(links) == 0 {
		links = append(links, tr("这台 Mac 的 IP 加端口"))
	}
	port := portOf(listen)
	s := strings.NewReplacer("{{links}}", strings.Join(links, tr("，")), "{{token}}", cfg.Token, "{{report}}", cfg.Report).Replace(helpText())
	if port != "" && port != "8780" {
		s = strings.ReplaceAll(s, "127.0.0.1:8780", "127.0.0.1:"+port)
	}
	return s
}
