// mini-console：Mac mini 的服务控制台（手机和电脑都能用）。
// 服务状态、历史条、告警、整机负载、各服务的操作入口、本地模型试用。
// 监听 0.0.0.0:8780，密码登录（session.go），密码在 data/password；探针推送用 data/push-token。
package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "dev" // 发版时由 -ldflags 填

var (
	home      = os.Getenv("HOME")
	listen    = envOr("CONSOLE_LISTEN", "")
	dataDir   = envOr("CONSOLE_DATA", filepath.Join(home, ".mini-console", "data")) // 密码、令牌、配置、历史
	password  string
	pushToken string
	hc        = &http.Client{Timeout: 6 * time.Second}
	eng       *Engine
)

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

const min = time.Minute

var items []Item // 内置的服务：来自 data/config.json（config.go）

func itemByLabel(l string) *Item {
	all := allItems()
	for i := range all {
		if all[i].Label == l {
			return &all[i]
		}
	}
	return nil
}

func sh(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

type launchd struct {
	PID  int
	Exit string
}

func launchdState() map[string]launchd {
	m := map[string]launchd{}
	out, _ := sh("launchctl", "list")
	for _, l := range strings.Split(out, "\n")[1:] {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		pid, _ := strconv.Atoi(f[0])
		m[f[2]] = launchd{PID: pid, Exit: f[1]}
	}
	return m
}

// ---------- 首页视图 ----------

type Bar struct{ Cls, Tip string }
type Card struct {
	I            Item
	Icon         string
	Status, Pill string
	Detail, Mem  string
	Up, Lat      string
	Bars         []Bar
	Link         string
	CanRestart   bool
	HasLog       bool
}
type Group struct {
	Name, Icon string
	OK         int
	Cards      []Card
}

// 图标：内置服务查表；接入的设备按名字猜是笔记本、NAS 还是台式机
func iconOf(it Item) string {
	if it.Icon != "" {
		return it.Icon
	}
	if ic := svcIcon[it.ID]; ic != "" {
		return ic
	}
	if x, ok := extOf(it.ID); ok && x.Device != nil {
		n := strings.ToLower(it.ID + " " + it.Name)
		switch {
		case strings.Contains(n, "nas"):
			return "hdd"
		case strings.Contains(n, "book") || strings.Contains(n, "laptop") || strings.Contains(n, "笔记本"): // i18n:ok 按名字猜图标
			return "laptop"
		}
		return "monitor"
	}
	return ""
}

var svcIcon = map[string]string{"mlx": "cpu"}
var groupIcon = map[string]string{"网络": "globe", "AI": "spark", "影视": "film", "设备": "hdd"} // i18n:ok

const barN = 40

// 控制台去查的是延迟，服务自己报的是执行用时
func msText(it Item, ms int) string {
	if !it.Ext || it.Kind != "push" || ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	if s := float64(ms) / 1000; s < 60 {
		return tr("{0} 秒", fmt.Sprintf("%.1f", s))
	} else if s < 3600 {
		return tr("{0} 分钟", fmt.Sprintf("%.1f", s/60))
	} else {
		return tr("{0} 小时", fmt.Sprintf("%.1f", s/3600))
	}
}

func cards(host string) ([]Group, int) {
	var out []Group
	idx := map[string]int{}
	bad := 0
	for _, it := range allItems() {
		c := Card{I: it, Icon: iconOf(it), Status: "unk", Pill: tr("检测中")}
		if c.Icon == "" {
			c.Icon = "layout"
		}
		ring := eng.snapshot(it.ID)
		if n := len(ring); n > 0 {
			last := ring[n-1]
			if last.OK {
				c.Status, c.Pill = "ok", tr("正常")
				if last.MS > 0 {
					c.Lat = msText(it, last.MS)
				}
			} else {
				c.Status, c.Pill, c.Detail = "bad", tr("异常"), last.Err
				bad++
			}
		}
		if c.Detail == "" {
			c.Detail = it.Note
			if x, ok := extOf(it.ID); ok && x.Message != "" && x.Check == "" {
				c.Detail = x.Message
			}
		}
		if u, ok := usageOf(it.ID); ok {
			c.Mem = fmtMB(u.MB)
		}
		if it.Label != "" {
			c.HasLog = true
			c.CanRestart = !it.NoRestart
		}
		if u := eng.uptime(it.ID); u >= 0 {
			c.Up = trimPct(u)
		}
		start := len(ring) - barN
		for i := 0; i < barN; i++ {
			j := start + i
			if j < 0 {
				c.Bars = append(c.Bars, Bar{"e", ""})
				continue
			}
			r := ring[j]
			cls, tip := "g", time.Unix(r.T, 0).Format("01-02 15:04:05")+" "+tr("正常")
			if !r.OK {
				cls, tip = "r", tr("{0} 失败：{1}", time.Unix(r.T, 0).Format("01-02 15:04:05"), r.Err)
			} else if r.MS > 0 {
				tip += " · " + msText(it, r.MS)
			}
			c.Bars = append(c.Bars, Bar{cls, tip})
		}
		if it.LinkPort > 0 {
			c.Link = linkOf(&it, host)
		} else if it.Page != "" {
			c.Link = it.Page
		}
		i, ok := idx[it.Group]
		if !ok {
			i = len(out)
			idx[it.Group] = i
			out = append(out, Group{Name: it.Group, Icon: groupIcon[it.Group]})
		}
		out[i].Cards = append(out[i].Cards, c)
		if c.Status == "ok" {
			out[i].OK++
		}
	}
	return out, bad
}

type view struct {
	Tab, Sum, SumCls, Host, Msg, Token, Title, Text string
	Groups                                          []Group
	Boot                                            template.JS
	Model                                           string
	Models                                          []string
	Svc                                             *Item
	Dev                                             string // 这一页是哪台设备
}

// 「打开」的地址；服务在别的机器上就用它的地址
func linkOf(it *Item, host string) string {
	if it.LinkHost != "" {
		host = it.LinkHost
	}
	return fmt.Sprintf("http://%s:%d/", host, it.LinkPort)
}

func hostOf(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		return r.Host
	}
	return h
}

func summary() (string, string) {
	bad, unk := 0, 0
	for _, it := range allItems() {
		ring := eng.snapshot(it.ID)
		if len(ring) == 0 {
			unk++
		} else if !ring[len(ring)-1].OK {
			bad++
		}
	}
	switch {
	case bad > 0:
		return tr("{0} 个异常", bad), "bad"
	case unk == len(allItems()):
		return tr("检测中"), ""
	case len(peaks.active()) > 0:
		return peaks.active()[0], "warn"
	}
	return tr("全部正常"), "ok"
}

func render(w http.ResponseWriter, name string, v view) {
	v.Sum, v.SumCls = summary()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.ExecuteTemplate(w, name, v); err != nil {
		log.Print(err)
	}
}

func missing(w http.ResponseWriter, title string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	render(w, "missing", view{Title: title})
}

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safeHeaders(w)
		if strings.HasPrefix(r.URL.Path, "/api/agent/") { // AI 助手 用独立的 Bearer token
			if !hasToken(r, "agent-token") {
				http.Error(w, "unauthorized", 401)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if readPath(r.URL.Path) && readAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/") && !readPath(r.URL.Path) { // 别的服务接入用
			if !ingestAuth(r) && !(devTokenPath(r.URL.Path) && devTokens.owner(r) != "") {
				apiErr(w, 401, tr("令牌不对，见 data/ingest-token"))
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/push" { // 探针用 Bearer token
			if !hasToken(r, "push-token") {
				http.Error(w, "unauthorized", 401)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		switch {
		case r.URL.Path == "/login":
			handleLogin(w, r)
			return
		case r.URL.Path == "/static/app.css": // 登录页要用
			next.ServeHTTP(w, r)
			return
		}
		if !pageAuth(w, r) {
			return
		}
		if r.Method == "POST" && !sameOrigin(r) { // 防跨站伪造：Origin/Referer 必须和 Host 一致
			http.Error(w, tr("来源不对"), 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// 按内容认图片类型，认不出来的当 JPEG
func imageType(b []byte) string {
	if t := http.DetectContentType(b); strings.HasPrefix(t, "image/") {
		return t
	}
	return "image/jpeg"
}

func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func main() {
	if len(os.Args) == 1 {
		applyRestore() // 要在读任何数据之前
	}
	loadLang()                                      // 子命令和上报端的提示也要翻
	if len(os.Args) > 1 && os.Args[1] == "device" { // 当作 Mac 上报端用
		deviceMain(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && setupMain(os.Args[1]) { // install / uninstall / password
		return
	}
	firstRun()
	loadConfig()
	addPages()
	loadExts()
	out = newOutbox(filepath.Join(dataDir, "outbox.json"))
	eng = newEngine()
	if os.Getenv("CONSOLE_PREVIEW") == "" { // 本地预览：不探测、不告警，只看页面
		eng.run()
		startPages()
		go dock.loop()
		hass.load()
		hass.start()
	}
	go func() { // 重启前把内存里的记录存好
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGTERM, os.Interrupt)
		<-c
		hass.stop()
		saveAll()
		os.Exit(0)
	}()
	loadAgentToken()
	mux := routes()
	go sysLoop()
	go logLoop()
	log.Printf("mini-console on %s", listen)
	srv := &http.Server{Addr: listen, Handler: auth(mux), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Fatal(srv.ListenAndServe())
}

func routes() *http.ServeMux {
	mux := http.NewServeMux()
	registerAgent(mux)
	registerNotify(mux)
	registerBackup(mux)
	registerLLM(mux)
	registerPages(mux)
	registerExport(mux)
	privRegister(mux)
	registerWeb(mux)
	registerDetail(mux)
	registerSys(mux)
	registerDay(mux)
	registerPower(mux)
	registerIngest(mux)
	registerDevice(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			missing(w, tr("没有这个页面"))
			return
		}
		boot, _ := json.Marshal(buildState(hostOf(r)))
		render(w, "home", view{Tab: "home", Host: hostOf(r), Boot: template.JS(boot)})
	})
	for _, p := range []string{"hw", "connect"} {
		mux.HandleFunc("/"+p, func(w http.ResponseWriter, r *http.Request) { render(w, p, view{Tab: p}) })
	}
	mux.HandleFunc("/s/", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(strings.TrimPrefix(r.URL.Path, "/s/"))
		if it == nil {
			missing(w, tr("没有这个服务，可能已经移除")) // 多半是旧链接
			return
		}
		if parentOf(it.ID) != "" {
			http.Redirect(w, r, homePage(*it), http.StatusFound)
			return
		}
		v := view{Tab: "svc", Svc: it}
		if x, ok := extOf(it.ID); ok && x.Device != nil {
			v.Dev = it.ID
		}
		render(w, "svc", v)
	})
	mux.HandleFunc("/logout", handleLogout)
	mux.HandleFunc("/api/nav", func(w http.ResponseWriter, r *http.Request) {
		render(w, "nav", view{Tab: r.URL.Query().Get("tab"), Svc: itemByID(r.URL.Query().Get("id"))})
	})
	mux.HandleFunc("/api/push", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "POST" || !eng.push(q.Get("id"), q.Get("ok") == "1", q.Get("err")) {
			http.Error(w, "bad request", 400)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	return mux
}
