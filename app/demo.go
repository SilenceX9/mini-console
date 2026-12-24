//go:build demo

// 在线演示：用造的数据把真实页面和接口的返回导出成静态文件，放到 GitHub Pages 上，不需要服务器。
// 用法：go run -tags demo ./app demo <输出目录> <网址前缀，如 /mini-console>
// 浏览器里的部分在 demo/demo.js：拦下请求、把时间挪到现在、模拟实时读数和重启。
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed demo/demo.js
var demoJS string

//go:embed demo/demo.css
var demoCSS string

func init() {
	if len(os.Args) < 3 || os.Args[1] != "demo" {
		return
	}
	base := ""
	if len(os.Args) > 3 {
		base = strings.TrimRight(os.Args[3], "/")
	}
	demoBuild(os.Args[2], base)
	os.Exit(0)
}

type demoSvc struct {
	id, name, group, kind, icon, target string
	port                                int
	cpu, gpu, mb                        float64
}

var demoSvcs = []demoSvc{
	{"caddy", "Caddy", "网络", "tcp", "globe", "127.0.0.1:443", 0, .3, 0, 48},
	{"adguard", "AdGuard Home", "网络", "http", "shield", "http://127.0.0.1:3000/", 3000, .6, 0, 210},
	{"tunnel", "WireGuard", "网络", "launchd", "nodes", "", 0, .2, 0, 36},
	{"mlx", "Ollama", "AI", "http", "cpu", "http://127.0.0.1:11434/api/version", 0, 0, 0, 0},
	{"whisper", "Whisper", "AI", "launchd", "bot", "", 0, .4, 0, 940},
	{"jellyfin", "Jellyfin", "影视", "http", "film", "http://127.0.0.1:8096/health", 8096, 1.6, 0, 720},
	{"searxng", "SearXNG", "网络", "http", "search", "http://127.0.0.1:8080/", 8080, .2, 0, 130},
	{"immich", "Immich", "影视", "http", "image", "http://127.0.0.1:2283/api/server/ping", 2283, 1.1, 0, 860},
	{"dk-postgres", "postgres", "容器", "docker", "box", "", 0, .8, 0, 240},
	{"dk-redis", "redis", "容器", "docker", "box", "", 0, .1, 0, 22},
	{"dk-paperless", "paperless", "容器", "docker", "box", "", 8000, .5, 0, 410},
	{"go2rtc", "Cameras", "影视", "cams", "video", "", 0, .9, 0, 64},
	{"plans", "Subscriptions", "网络", "subs", "rss", "", 0, .2, 0, 30},
	{"flows", "Traffic", "网络", "traffic", "chart", "", 0, .1, 0, 0},
	{"photos-sync", "Photo sync", "任务", "exit0", "clock", "", 0, 0, 0, 0},
}

// 一天里的忙闲：h 是离现在几小时。转码在早些时候，本地模型在刚过去不久
func bump(h, at, wide float64) float64 { return math.Max(0, 1-math.Abs(math.Mod(h, 24)-at)/wide) }

func demoLoad(h float64) (llm, media float64) {
	return math.Max(bump(h, 1.6, .9), bump(h, 9, .7)), bump(h, 14, 1.6)
}

func demoVals(h float64, r *rand.Rand) [histN]float64 {
	l, m := demoLoad(h)
	n := r.Float64()
	day := 4 * math.Sin(h/24*2*math.Pi)
	return [histN]float64{r1(9 + day + 26*l + 38*m + n*6), r1(3 + 78*l + 34*m + n*3), r1(54 + 16*l + 5*m + n), r1(41 + 21*l + 15*m + n*2),
		r1(6.5 + 24*l + 14*m + n), r1(.3 + 15*l + 4*m), math.Round(3e4 + n*3e5 + 4e6*m), math.Round(1e4 + n*9e4 + 1.4e6*m), math.Round(n*6e5 + 9e6*m), math.Round(n*4e5 + 5e6*m)}
}

func demoUsage(h float64, r *rand.Rand) []Usage {
	l, m := demoLoad(h)
	out := []Usage{}
	for _, s := range demoSvcs {
		if s.mb == 0 && s.id != "mlx" {
			continue
		}
		u := Usage{ID: s.id, Name: s.name, CPU: r1(s.cpu * (.8 + r.Float64()*.5)), MB: int(s.mb), N: 1}
		switch s.id {
		case "mlx":
			u.CPU, u.GPU, u.MB = r1(.1+18*l), r1(76*l), int(120+5200*math.Min(l*5, 1))
		case "jellyfin":
			u.CPU, u.GPU, u.N = r1(1.6+30*m), r1(31*m), 2
		case "immich":
			u.N = 3
		case "dk-postgres", "dk-redis", "dk-paperless":
			continue
		}
		out = append(out, u)
	}
	return append(out, Usage{Name: "OrbStack", CPU: r1(1.4 + r.Float64()), MB: 1650, N: 4}, Usage{Name: "kernel_task", CPU: r1(1.8 + r.Float64()), MB: 310, N: 1},
		Usage{Name: "WindowServer", CPU: r1(.7 + r.Float64()*.4), GPU: 1.2, MB: 280, N: 1}, Usage{Name: "mds_stores", CPU: r1(.3 + r.Float64()*.4), MB: 190, N: 1}, Usage{Name: "mini-console", CPU: .1, MB: 41, N: 1})
}

func demoSeed(now time.Time) {
	rnd, t := rand.New(rand.NewSource(7)), now.Unix()
	cfg = Config{Name: "Mac mini", Short: "mini", Report: "~/.mini-console/bin/report", Token: "~/.mini-console/data/ingest-token",
		Links: []Link{{"http://192.168.1.20:8780", "LAN", ""}, {"http://100.64.0.20:8780", "Tailscale", ""}}, LLM: LLM{Type: "ollama", URL: demoLLM()}}
	items = nil
	for _, s := range demoSvcs {
		it := Item{ID: s.id, Name: s.name, Group: s.group, Kind: s.kind, Icon: s.icon, Target: s.target, LinkPort: s.port, Every: time.Minute, Label: "com.example." + s.id, NoRestart: s.kind == "exit0"}
		if s.id == "searxng" {
			it.Query = &Query{URL: s.target + "search?format=json&q={q}", Title: "title"}
		}
		switch s.kind {
		case "cams":
			it.Cams = &CamConf{URL: demoLLM(), RTSP: "rtsp://viewer:demo@192.168.1.20:8554", Viewers: map[string]string{"192.168.1.30": "Living room TV"}}
		case "subs":
			it.Subs = &SubConf{Clash: demoLLM()}
		case "traffic":
			it.Traffic = &TrafConf{Clash: demoLLM(), Devices: map[string]string{"192.168.1.20": "Mac mini", "192.168.1.30": "TV", "192.168.1.31": "iPhone", "192.168.1.32": "MacBook"}}
		}
		if s.id == "mlx" {
			it.Page = "/mlx"
		}
		items = append(items, it)
	}
	addPages()
	demoPages(now, rnd)
	sysNow = SysInfo{HW: HW{Chip: "Apple M4", Cores: 10, Types: strings.Split("EEEEEEPPPP", ""), MemGB: 24, GPUCores: 10, ANE: 2, Media: true}, Disk: 58, DiskFree: 207, DiskTotal: 494, UpDays: 37}

	// 设备：读数只放内存，最近 2 分钟
	exts, devs = map[string]*Ext{}, map[string]*devState{}
	for i, d := range []struct {
		id, name     string
		hw           HW
		cpu, gpu, mb float64
		hot, w       float64
	}{
		{"macbook", "MacBook Pro", HW{Chip: "Apple M4 Pro", Cores: 14, Types: strings.Split("EEEEPPPPPPPPPP", ""), MemGB: 48, GPUCores: 20, ANE: 2, Media: true}, 17, 8, 21000, 49, 14},
		{"nas", "NAS", HW{Chip: "Intel N100", Cores: 4, Types: []string{}, MemGB: 16}, 11, -1, 5200, 46, -1},
		{"gaming-pc", "Gaming PC", HW{Chip: "AMD Ryzen 7 7800X3D", Cores: 16, Types: []string{}, MemGB: 32, GPUCores: 60, GPUName: "RTX 4070", Discrete: true, GPUMemGB: 12, TempOf: "gpu"}, 24, 63, 14800, 61, -1},
	} {
		hw := d.hw
		exts[d.id] = &Ext{ID: d.id, Name: d.name, Group: "设备", Status: "ok", Created: t - 40*86400 + int64(i), Last: t, Recorded: t, Device: &hw, CPU: &d.cpu, Mem: &d.mb}
		s := &devState{}
		for k := 60; k >= 0; k-- {
			l := DevLive{T: (t - int64(k)*2) * 1000, CPU: r1(d.cpu + rnd.Float64()*6), GPU: d.gpu, Mem: r1(d.mb / 1024 / float64(hw.MemGB) * 100), Used: r2(d.mb / 1024), Hot: d.hot, SysW: d.w, GPUW: -1, GPUMem: -1, NetIn: 4e4, NetOut: 2e4, DiskR: 0, DiskW: 9e4}
			if d.gpu > 0 {
				l.GPU = r1(d.gpu + rnd.Float64()*8)
			}
			if hw.Discrete {
				l.GPUW, l.GPUMem = 142, 7.4
			}
			for c := 0; c < hw.Cores; c++ {
				l.Cores = append(l.Cores, r1(math.Min(l.CPU*(.4+rnd.Float64()*1.3), 100)))
			}
			s.push(l)
		}
		devs[d.id] = s
		for k := int64(7 * 288); k >= 0; k-- {
			at := t - k*300
			w := .5 + .5*math.Sin(float64(at)/7000+float64(i))
			loads.add(d.id, at, [loadN]float64{d.cpu * (.3 + w), math.Max(d.gpu*w, math.Min(d.gpu, 0)), d.mb * (.85 + .15*w)})
		}
	}
	prog, zero := 64.0, 0.0
	exts["backup"] = &Ext{ID: "backup", Name: "Nightly backup", Group: "任务", Every: 86400, Status: "ok", Created: t - 30*86400, Last: t - 7*3600, Recorded: t - 7*3600, Took: 412}
	exts["library-scan"] = &Ext{ID: "library-scan", Name: "Library scan", Group: "任务", Every: 3600, Status: "ok", Created: t - 29*86400, Last: t - 20, Recorded: t - 20, Running: t - 260, Took: 385, Progress: &prog, GPU: &zero}
	publishExts()

	// 历史：各档分别填，不逐秒跑
	for _, x := range hist.tiers {
		for k := x.Keep; k >= 0; k-- {
			at := t - int64(k)*x.Step
			x.add(at, demoVals(float64(t-at)/3600, rnd))
		}
	}
	for k := int64(7 * 288); k >= 0; k-- {
		at := t - k*300
		us := demoUsage(float64(t-at)/3600, rnd)
		if k <= 288 {
			whos.add(at, 60, us)
		}
		for _, u := range us {
			if u.ID != "" {
				loads.add(u.ID, at, [loadN]float64{u.CPU, u.GPU, float64(u.MB)})
			}
		}
	}
	for k := 29; k >= 0; k-- {
		secs := 86400.0
		if k == 0 {
			y, m, d := now.Date()
			secs = now.Sub(time.Date(y, m, d, 0, 0, 0, 0, now.Location())).Seconds()
		}
		meter.add(now.AddDate(0, 0, -k), secs, 8.2+rnd.Float64()*4.5)
	}
	meter.f.Price, meter.f.Unit, meter.ready = .17, "$", true
	sysUsage = demoUsage(0, rnd)

	v := demoVals(0, rnd)
	liveNow = Live{T: t * 1000, CPU: v[0], GPU: v[1], Mem: v[2], Hot: v[3], SysW: v[4], GPUW: v[5], NetIn: v[6], NetOut: v[7], DiskR: v[8], DiskW: v[9], AvgT: v[3] - 3, SSD: 36, Fan: 1000, FanMax: 4900,
		App: 9.1, Wired: 2.6, Comp: 1.3, Cached: 6.8, Total: 24, SwapT: 1, SwapU: .2, Press: 1, Load: 2.31, Units: &Units{BW: 6, Media: .1, Disp: [2]float64{.6, 0}}}
	for i := 0; i < 10; i++ {
		liveNow.Cores = append(liveNow.Cores, r1(v[0]*(.4+rnd.Float64()*1.2)))
	}
	liveNow.Avg = (&liveAvg{}).add(1, liveNow)

	eng = newEngine()
	ago := func(min int64) int64 { return t - min*60 }
	eng.events.list, eng.events.seq = nil, 0
	outage := func(id, name, msg string, from, mins int64) {
		eng.events.add(Event{T: ago(from), ID: id, Name: name, Type: "down", Msg: msg})
		eng.events.add(Event{T: ago(from - mins + 1), ID: id, Name: name, Type: "restart"})
		eng.events.add(Event{T: ago(from - mins), ID: id, Name: name, Type: "up", Dur: mins * 60})
	}
	outage("jellyfin", "Jellyfin", tr("超时"), 13*60+20, 9)
	outage("immich", "Immich", "HTTP 502", 25, 6)
	downs := map[string][][2]int64{"jellyfin": {{13*60 + 20, 9}}, "immich": {{25, 6}, {52 * 60, 14}}, "adguard": {{99 * 60, 4}}}
	for _, it := range allItems() {
		h := &Hist{Hours: map[string][2]int{}}
		for m := int64(7 * 1440); m >= 0; m-- {
			if it.Kind == "exit0" && m%60 != 0 || it.ID == "backup" && m%1440 != 420 {
				continue
			}
			r := Result{T: ago(m), OK: true, MS: 2 + rnd.Intn(14)}
			if it.Kind != "http" && it.Kind != "tcp" {
				r.MS = 0
			}
			for _, d := range downs[it.ID] {
				if m <= d[0] && m > d[0]-d[1] {
					r.OK, r.MS, r.Err = false, 0, "HTTP 502"
				}
			}
			k := time.Unix(r.T, 0).Format("2006010215")
			b := h.Hours[k]
			b[1]++
			if r.OK {
				b[0]++
			}
			h.Hours[k] = b
			if m < 60 || it.Kind == "exit0" || it.ID == "backup" {
				h.Ring = append(h.Ring, r)
			}
		}
		if len(h.Ring) > ringMax {
			h.Ring = h.Ring[len(h.Ring)-ringMax:]
		}
		eng.H[it.ID] = h
	}
	peaks.items = []Peak{{ID: 1, Kind: "gpu", Start: ago(125), Last: ago(80), End: ago(79), Max: 97, Unit: "%", Name: tr("GPU 高负载"), Top: []Usage{{ID: "mlx", Name: "Ollama", CPU: 17, GPU: 74, MB: 5300, N: 1}}},
		{ID: 2, Kind: "cpu", Start: ago(14*60 + 6), Last: ago(13*60 + 31), End: ago(13*60 + 30), Max: 91, Unit: "%", Name: tr("CPU 高负载"), Top: []Usage{{ID: "jellyfin", Name: "Jellyfin", CPU: 34, GPU: 30, MB: 790, N: 2}}}}
	out = newOutbox(filepath.Join(dataDir, "outbox.json"))
}

var demoLLMURL string

// 订阅用量和最近 14 天的流量
func demoPages(now time.Time, r *rand.Rand) {
	const g = 1 << 30
	quotas = map[string]*Quota{"Main": {Up: 9 * g, Down: 143 * g, Total: 400 * g, Expire: now.Unix() + 83*86400, At: now.Unix() - 400}, "Backup": {Up: 4 * g, Down: 79 * g, Total: 100 * g, Expire: now.Unix() + 19*86400, At: now.Unix() - 400}}
	writeSubs([]Source{{Name: "Main", URL: "https://sub.example.com/a"}, {Name: "Backup", URL: "https://sub.example.net/b"}})
	os.MkdirAll(trafDir(), 0o700)
	hosts := []string{"rr2.googlevideo.com", "www.youtube.com", "video.netflix.com", "i.instagram.com", "github.com", "objects.githubusercontent.com", "registry.npmjs.org", "huggingface.co", "cdn-lfs.huggingface.co", "api.anthropic.com", "claude.ai", "discord.com", "cdn.discordapp.com", "image.tmdb.org", "www.reddit.com", "i.redd.it", "en.wikipedia.org", "pypi.org"}
	for k := 0; k < 14; k++ {
		d := &Day{Date: now.AddDate(0, 0, -k).Format("2006-01-02"), Rows: map[string]*Row2{}}
		for i, h := range hosts {
			for j, ip := range []string{"192.168.1.20", "192.168.1.30", "192.168.1.31", "192.168.1.32"} {
				if r.Float64() < .45 || j == 1 && i > 2 {
					continue
				}
				b := int64(r.ExpFloat64() * 9e8 / float64(i+1))
				d.Rows[[]string{"Main", "Main", "Backup"}[r.Intn(3)]+"\t"+h+"\t"+ip] = &Row2{Up: b / 14, Down: b, Conns: int64(3 + r.Intn(90))}
			}
		}
		for _, h := range []string{"apple.com", "swcdn.apple.com", "icloud.com"} {
			d.Rows["DIRECT\t"+h+"\t192.168.1.20"] = &Row2{Up: 2e7, Down: int64(r.Float64() * 9e8), Conns: 12}
		}
		writeAtomic(dayPath(d.Date), d)
	}
	navNum.v, navNum.at = navCount(), now
}

func demoLLM() string {
	if demoLLMURL == "" {
		m := http.NewServeMux()
		m.HandleFunc("/api/ps", func(w http.ResponseWriter, r *http.Request) {
			jsonOut(w, map[string]any{"models": []any{map[string]string{"name": "qwen3:8b"}}})
		})
		m.HandleFunc("/api/tags", func(w http.ResponseWriter, r *http.Request) {
			jsonOut(w, map[string]any{"models": []any{map[string]string{"name": "qwen3:8b"}, map[string]string{"name": "gemma3:4b"}}})
		})
		m.HandleFunc("/api/streams", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"Front door":{"producers":[{"url":"rtsp://x","receivers":[{"codec":{"codec_name":"h264","codec_type":"video"},"bytes":52000000}]}],"consumers":[{"remote_addr":"192.168.1.30:5000","format_name":"rtsp"}]},"Garage":{"producers":[{"url":"rtsp://x"}]},"Garage_sub":{"producers":[{"url":"rtsp://x"}]},"Garden":{"producers":[{"url":"rtsp://x"}]},"Living room":{"producers":[{"url":"rtsp://x"}]}}`)
		})
		m.HandleFunc("/providers/proxies/", func(w http.ResponseWriter, r *http.Request) {
			l := []any{}
			for i, n := range []string{"Tokyo 1", "Tokyo 2", "Singapore 1", "Hong Kong 1", "Frankfurt 1", "Los Angeles 1", "London 1", "Sydney 1"} {
				l = append(l, map[string]any{"name": n, "type": "Hysteria2", "alive": i != 6, "history": []any{map[string]int{"delay": 38 + i*i*9}}})
			}
			jsonOut(w, map[string]any{"proxies": l})
		})
		demoLLMURL = httptest.NewServer(m).URL
	}
	return demoLLMURL
}

// 和 demo.js 里的 file() 一致
var demoSafe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func demoFile(u string) string {
	return "data/" + strings.Trim(demoSafe.ReplaceAllString(u, "."), ".") + ".json"
}

func demoBuild(dir, base string) {
	log.SetFlags(0)
	tmp, err := os.MkdirTemp("", "mini-console-demo")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	dataDir = tmp
	readToken, pushToken, ingestToken, password = "demo", "demo", "demo", "demo"
	now := time.Now()
	for _, l := range langs() {
		pack.Store(newPack(l[0]))
		sub, pre := dir, base
		if l[0] != "en" {
			sub, pre = filepath.Join(dir, l[0]), base+"/"+l[0]
		}
		hist, whos, meter = newHistory(), &whoHist{}, &powerMeter{f: powerFile{Unit: "$", Days: map[string]*powerDay{}}}
		loads = &loadHist{m: map[string]*[3]loadTier{}}
		demoSeed(now)
		demoLang(sub, pre, base, now)
	}
	log.Printf("演示已导出到 %s", dir) // i18n:ok
}

func demoLang(dir, pre, base string, now time.Time) {
	mux := routes()
	// 页面和脚本里的站内地址都加上前缀
	link := regexp.MustCompile("([\"'`(=])/(static|api|s|hw|settings|connect|mlx|ext|cams|subs|traffic|q|check|restart|mute|log|logout|login)([/?\"'`])")
	fix := func(b string) string {
		b = strings.ReplaceAll(b, demoLLMURL, "http://127.0.0.1:11434")
		b = link.ReplaceAllString(b, "${1}"+pre+"/${2}${3}")
		for _, q := range []string{`href="/"`, `href='/'`, `location.href='/'`, `"home":"/"`} {
			b = strings.ReplaceAll(b, q, strings.Replace(q, "/", pre+"/", 1))
		}
		return strings.ReplaceAll(b, `"/#s=`, `"`+pre+`/#s=`)
	}
	put := func(name, body string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	get := func(u string) string {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", u, nil))
		if w.Code != 200 {
			log.Fatalf("%s: HTTP %d", u, w.Code)
		}
		return w.Body.String()
	}
	ls := []map[string]string{}
	for _, l := range langs() {
		p := base + "/"
		if l[0] != "en" {
			p += l[0] + "/"
		}
		ls = append(ls, map[string]string{"code": l[0], "url": p})
	}
	head := fmt.Sprintf(`<link rel="stylesheet" href="%s/static/demo.css"><meta name="robots" content="noindex"><script>window.DEMO=%s</script><script defer src="%s/static/demo.js"></script>`,
		pre, mustJSON(map[string]any{"at": now.Unix(), "base": pre, "langs": ls, "repo": template.URL(os.Getenv("DEMO_REPO"))}), pre)
	page := func(name, u string) {
		b := fix(get(u))
		i := strings.Index(b, "<script defer src=\""+pre+"/static/lang.js")
		if i < 0 {
			log.Fatalf("%s: lang.js", u)
		}
		j := i + strings.Index(b[i:], "</script>") + len("</script>")
		put(name, b[:j]+head+b[j:]) // 排在其他脚本之前
	}
	page("index.html", "/")
	for _, p := range []string{"hw", "connect", "settings", "mlx", "cams", "subs", "traffic"} {
		page(p+"/index.html", "/"+p)
	}
	urls := []string{"/api/state", "/api/day", "/api/peaks", "/api/energy", "/api/ext", "/api/settings", "/api/subs", "/api/subs/nodes?name=Main", "/api/subs/nodes?name=Backup", "/cams/state"}
	for _, r := range []string{"live", "1h", "24h", "7d", "90d"} {
		urls = append(urls, "/api/metrics?r="+r)
	}
	for _, it := range allItems() {
		page("s/"+it.ID+"/index.html", "/s/"+it.ID)
		if it.Query != nil {
			page("q/"+it.ID+"/index.html", "/q/"+it.ID)
		}
		urls = append(urls, "/api/detail?id="+url.QueryEscape(it.ID))
		for _, r := range []string{"1h", "24h", "7d"} {
			urls = append(urls, "/api/detail?id="+it.ID+"&r="+r)
		}
		if x, ok := extOf(it.ID); ok && x.Device != nil {
			urls = append(urls, "/api/day?dev="+it.ID)
		}
	}
	for _, u := range urls {
		put(demoFile(u), fix(get(u)))
	}
	raw := []any{}
	for _, d := range dayFiles() {
		rows := [][]any{}
		for k, r := range loadDay(d).Rows {
			p := strings.SplitN(k, "\t", 3)
			rows = append(rows, []any{p[0], p[1], group2(p[1]), srcKey(p[2]), fmt.Sprint(r.Up), fmt.Sprint(r.Down), fmt.Sprint(r.Conns)}) // 写成文字，免得被当成时间挪走
		}
		raw = append(raw, map[string]any{"date": d, "rows": rows})
	}
	put("data/traffic.json", string(mustJSON(raw)))
	live, _ := json.Marshal(map[string]any{"sys": sysSnapshot(), "live": liveSnapshot(), "procs": topView(allUsage()), "hist": hist.view("live", 180), "devs": devViews()})
	put("data/live.json", string(live))
	fs.WalkDir(webFS, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(p, "web/i18n/") {
			return err
		}
		b, _ := webFS.ReadFile(p)
		s := string(b)
		if strings.HasSuffix(p, ".js") || strings.HasSuffix(p, ".css") {
			s = fix(s)
		}
		put("static/"+strings.TrimPrefix(p, "web/"), s)
		return nil
	})
	put("static/lang.js", string(langJS()))
	put("static/demo.js", demoJS)
	put("static/demo.css", demoCSS)
}
