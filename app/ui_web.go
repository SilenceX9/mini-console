// 静态素材（内嵌）、压缩输出、首页数据接口、日志接口、重启。
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

// 素材内容的指纹，拼在地址后面，内容变了浏览器才重新下载
var assetVer = func() string {
	h := sha256.New()
	fs.WalkDir(webFS, "web", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := webFS.ReadFile(p)
			h.Write(b)
		}
		return nil
	})
	for _, n := range privScripts {
		b, _ := privAsset(n)
		h.Write(b)
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:6])
}()

func asset(name string) string { return "/static/" + name + "?v=" + assetVer }

func writeZ(w http.ResponseWriter, r *http.Request, ctype string, b []byte) {
	w.Header().Set("Content-Type", ctype)
	if len(b) > 1024 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		z := zPool.Get().(*gzip.Writer) // 新建一个要分配几百 KB，反复用
		z.Reset(w)
		z.Write(b)
		z.Close()
		zPool.Put(z)
		return
	}
	w.Write(b)
}

var zPool = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// 内容不变的文件只压一次，用最高压缩率
var zipped sync.Map // 名字 → []byte

func writeFixed(w http.ResponseWriter, r *http.Request, ctype, key string, b []byte) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Add("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		v, ok := zipped.Load(key)
		if !ok {
			var buf bytes.Buffer
			z, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			z.Write(b)
			z.Close()
			v, _ = zipped.LoadOrStore(key, buf.Bytes())
		}
		w.Header().Set("Content-Encoding", "gzip")
		b = v.([]byte)
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Write(b)
}

func staticHandler(w http.ResponseWriter, r *http.Request) {
	name := path.Clean(strings.TrimPrefix(r.URL.Path, "/static/"))
	if name == "lang.js" {
		serveLangJS(w, r)
		return
	}
	b, err := webFS.ReadFile("web/" + name)
	if err != nil {
		b, err = privAsset(name)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := mime.TypeByExtension(path.Ext(name))
	switch path.Ext(name) {
	case ".webp":
		ct = "image/webp"
	case ".js":
		ct = "text/javascript; charset=utf-8"
	case ".css":
		ct = "text/css; charset=utf-8"
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if path.Ext(name) == ".webp" {
		w.Header().Set("Content-Type", ct)
		w.Write(b)
		return
	}
	writeFixed(w, r, ct, name, b)
}

// ---------- 首页数据 ----------

type StateBar struct {
	C string `json:"c"` // g r e
	T string `json:"t"`
}

type StateSvc struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Short   string     `json:"short"`
	Group   string     `json:"group"`
	Icon    string     `json:"icon"`
	Status  string     `json:"status"`
	Detail  string     `json:"detail"`
	Up      string     `json:"up"`
	Lat     string     `json:"lat"`
	Mem     string     `json:"mem"`
	Bars    []StateBar `json:"bars"`
	Link    string     `json:"link"`
	Page    bool       `json:"page"`
	Label   string     `json:"label"`
	Restart bool       `json:"restart"`
	Why     string     `json:"why"` // 不能重启的原因
	Since   int64      `json:"since"`
	Img     string     `json:"img"`
	Probe   bool       `json:"probe"`             // 能不能立即检查（探针上报型不能）
	Sleep   string     `json:"sleep"`             // 按需运行的服务在休眠时的说明
	Off     bool       `json:"off,omitempty"`     // 休眠的是一台没连上的设备
	Word    string     `json:"word,omitempty"`    // 停着的容器：状态写什么
	Said    bool       `json:"said"`              // 「不稳定」是服务自己报的，不是控制台算的
	Ext     bool       `json:"ext"`               // 通过接口接入的，可以取消接入
	Muted   int64      `json:"muted"`             // 告警静音到什么时候；0 = 没静音
	Area    string     `json:"area"`              // 侧栏和服务列表里归哪一组
	Fam     string     `json:"fam,omitempty"`     // 并进了哪个服务的页面
	FamName string     `json:"famName,omitempty"` // 这一页的名字（主服务才有）
	Home    string     `json:"home"`              // 点进去是哪一页
	Running int64      `json:"running,omitempty"`
	Metrics []Metric   `json:"metrics,omitempty"`
	Actions []Action   `json:"actions,omitempty"`
}

type State struct {
	Now    int64                `json:"now"`
	Floors []Floor              `json:"floors"`
	Svcs   []StateSvc           `json:"svcs"`
	Sys    SysInfo              `json:"sys"`
	Events []Event              `json:"events"`
	Avg    string               `json:"avg"`
	HW     []string             `json:"hw"`    // 正在持续的整机问题：过热降频、内存严重不足、磁盘空间不足
	Muted  int64                `json:"muted"` // 整机告警静音到什么时候
	Nav    map[string][2]string `json:"nav"`   // 侧栏里的数字
	PrivState
}

func buildState(host string) State {
	st := State{Svcs: []StateSvc{}, Now: time.Now().Unix(), Sys: sysSnapshot(), HW: peaks.active(), Events: eng.events.recent(60), Avg: "—", Muted: mutes.get("sys"), Nav: navNums(), PrivState: privState()}
	groups, _ := cards(host)
	var usum float64
	var un int
	for _, g := range groups {
		for _, c := range g.Cards {
			s := StateSvc{ID: c.I.ID, Name: c.I.Name, Short: shortName(c.I), Group: g.Name, Icon: c.Icon, Status: c.Status, Detail: c.Detail,
				Up: c.Up, Lat: c.Lat, Mem: c.Mem, Link: c.Link, Page: strings.HasPrefix(c.Link, "/"), Label: c.I.Label, Restart: c.CanRestart, Probe: c.I.Kind != "push", Ext: c.I.Ext, Muted: mutes.get(c.I.ID), Area: areaOf(c.I), Home: homePage(c.I), Fam: parentOf(c.I.ID), FamName: families[c.I.ID].Name}
			if x, ok := extOf(c.I.ID); ok {
				s.Metrics, s.Actions = x.Metrics, x.Actions
				if x.active() {
					s.Running = x.Running
				}
			}
			if c.Status != "bad" {
				s.Sleep = sleeping(c.I.ID)
				if x, ok := extOf(c.I.ID); ok && devAsleep(x) {
					s.Sleep, s.Off = tr(devSleep), true
				}
				if k, ok := dock.get(c.I.ID); ok && k.Rest != "" {
					s.Sleep, s.Word = k.Rest, tr("未运行")
				}
			}
			if !c.CanRestart {
				if c.I.Label != "" {
					s.Why = tr("定时任务，不能手动重启")
				} else {
					s.Why = tr("控制台只能看状态，不能重启或看日志")
				}
			}
			if c.Status == "bad" {
				s.Since = eng.events.downSince(c.I.ID)
			}
			for _, b := range c.Bars {
				s.Bars = append(s.Bars, StateBar{b.Cls, b.Tip})
			}
			if s.Status == "ok" && s.Word == "" { // 现在正常，但最近 40 次检查里有失败
				for _, b := range c.Bars {
					if b.Cls == "r" {
						s.Status = "warn"
					}
				}
				if x, ok := extOf(c.I.ID); ok && x.Status == "warn" && x.Check == "" {
					s.Status, s.Said = "warn", true
				}
			}
			if s.Off || s.Word != "" { // 设备关机、容器停着是正常的，不算进可用率
				s.Up = ""
			} else if u := eng.uptime(c.I.ID); u >= 0 {
				usum += u
				un++
			}
			st.Svcs = append(st.Svcs, s)
		}
	}
	status, names := map[string]string{}, []string{}
	for _, s := range st.Svcs {
		status[s.ID] = s.Status
	}
	for _, g := range groups {
		names = append(names, g.Name)
	}
	at := placeGroups(names)
	for i := range st.Svcs {
		if it := itemByID(st.Svcs[i].ID); it != nil {
			st.Svcs[i].Img = avatarOf(*it, at[it.Group][1])
		}
	}
	st.Floors = officeLayout(allItems(), status)
	if un > 0 {
		st.Avg = fmt.Sprintf("%.1f%%", usum/float64(un))
	}
	return st
}

// ---------- 日志 ----------

const tailBytes = 128 << 10

// 只读文件尾部，日志再大也不会整个读进内存
func tailFile(p string, n int) string {
	f, err := os.Open(p)
	if err != nil {
		return tr("读不到日志：{0}", err.Error())
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return tr("读不到日志：{0}", err.Error())
	}
	cut := fi.Size() > tailBytes
	if cut {
		f.Seek(-tailBytes, io.SeekEnd)
	}
	b, err := io.ReadAll(io.LimitReader(f, tailBytes))
	if err != nil {
		return tr("读不到日志：{0}", err.Error())
	}
	if cut {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	l := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

func plistPath(label, key string) string {
	p, err := sh("plutil", "-extract", key, "raw", "-o", "-", filepath.Join(home, "Library/LaunchAgents", label+".plist"))
	if err != nil {
		return ""
	}
	return p
}

// 标准输出和错误输出的日志文件。errp 只在和前者分开时给（有的程序报错全在另一个文件里）。
func logPaths(label string) (out, errp string) {
	out, errp = plistPath(label, "StandardOutPath"), plistPath(label, "StandardErrorPath")
	if errp == out {
		errp = ""
	}
	return
}

// ---------- 重启 ----------

var restarting sync.Map

var kickstart = func(label string) (string, error) {
	if cid, ok := dock.cid(label); ok {
		return dock.restart(cid)
	}
	return sh("launchctl", "kickstart", "-k", fmt.Sprintf("gui/%d/%s", os.Getuid(), label))
}

var (
	verifyFirst = 3 * time.Second
	verifyEvery = 2 * time.Second
	verifyFor   = 20 * time.Second
)

type RestartResult struct {
	State string `json:"state"` // recovered failed pending error
	Sec   int    `json:"sec"`
	Msg   string `json:"msg"`
}

// launchctl 的英文报错换成一句中文，认不出的原样带上
func restartWhy(s string) string {
	if strings.Contains(s, "Could not find service") {
		return tr("系统里没有加载这个后台服务")
	}
	return cut(s, 160)
}

// 重启后当场实测。探针上报型和看数据文件的服务测不准，只能等下一次检查。
func restartService(it Item) RestartResult {
	if _, busy := restarting.LoadOrStore(it.ID, true); busy {
		return RestartResult{State: "error", Msg: tr("正在重启中")}
	}
	defer restarting.Delete(it.ID)
	t0 := time.Now()
	out, err := kickstart(it.Label)
	log.Printf("restart %s: %v %s", it.Label, err, out)
	seq := eng.events.restart(it, t0.Unix())
	if err != nil {
		why := restartWhy(clean(out + " " + err.Error()))
		eng.events.setMsg(seq, tr("没有重启成：{0}", why))
		return RestartResult{State: "error", Msg: why}
	}
	if it.Kind == "push" || it.Kind == "fresh" {
		eng.events.setMsg(seq, tr("等下次检查确认"))
		return RestartResult{State: "pending"}
	}
	time.Sleep(verifyFirst)
	for {
		ok, ms, msg := eng.probe(it)
		sec := int(time.Since(t0).Seconds())
		if ok {
			eng.record(it, true, ms, "")
			eng.events.setMsg(seq, tr("{0} 秒后正常", sec))
			return RestartResult{State: "recovered", Sec: sec}
		}
		if time.Since(t0) >= verifyFor {
			eng.events.setMsg(seq, tr("{0} 秒后仍异常", sec))
			return RestartResult{State: "failed", Sec: sec, Msg: msg}
		}
		time.Sleep(verifyEvery)
	}
}

// 日志接口和纯文本页共用：按清单里的服务取最近 n 行。stream=err 取单独的错误输出文件。
func readLog(r *http.Request, n int) (it *Item, text, stream string, hasErr bool) {
	l := r.URL.Query().Get("label")
	if it = itemByLabel(l); l == "" || it == nil {
		return nil, "", "", false
	}
	if cid, ok := dock.cid(it.Label); ok {
		return it, dock.logs(cid, n), "out", false
	}
	p, errp := logPaths(it.Label)
	stream = "out"
	if errp != "" && r.URL.Query().Get("stream") == "err" {
		p, stream = errp, "err"
	}
	text = tr("这个服务没有配置日志文件")
	if p != "" {
		text = tailFile(p, n)
	}
	return it, text, stream, errp != ""
}

func registerWeb(mux *http.ServeMux) {
	mux.HandleFunc("/log", func(w http.ResponseWriter, r *http.Request) {
		it, text, _, _ := readLog(r, 1000)
		if it == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		writeZ(w, r, "text/plain; charset=utf-8", []byte(text))
	})
	mux.HandleFunc("/static/", staticHandler)
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(buildState(hostOf(r)))
		w.Header().Set("Cache-Control", "no-store")
		writeZ(w, r, "application/json", b)
	})
	mux.HandleFunc("/api/log", func(w http.ResponseWriter, r *http.Request) {
		it, text, stream, hasErr := readLog(r, 300)
		if it == nil {
			http.NotFound(w, r)
			return
		}
		noStoreJSON(w, r, map[string]any{"name": it.Name, "text": text, "stream": stream, "hasErr": hasErr})
	})
	mux.HandleFunc("/restart", func(w http.ResponseWriter, r *http.Request) {
		l := r.FormValue("label")
		it := itemByLabel(l)
		if r.Method != "POST" || l == "" || it == nil || it.NoRestart {
			http.Error(w, tr("不允许"), 400)
			return
		}
		jsonOut(w, restartService(*it))
	})
}
