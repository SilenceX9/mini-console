// 其他设备：上报时带 device 字段的就算一台机器，首页可以切过去看，它自己的页面 /s/<id> 上方也有同一套芯片图。
// 规格随接入信息落盘；每次的负载只放内存，留最近 2 分钟给小曲线用。
// 上报端：Linux/NAS 用 agents/device.sh，Windows 用 agents/device.ps1，Mac 用 `mini-console device`（和本机同一套采样）。
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// 芯片图按这份规格排布，见 web/chip.js 的 build()
type HW struct {
	Chip     string   `json:"chip"`
	Cores    int      `json:"cores"`
	Types    []string `json:"types"` // 每个核心：E 能效 / M 性能 / P 超级（没有 M 时 P 就是性能核）；空 = 不分
	MemGB    int      `json:"memGB"`
	GPUCores int      `json:"gpuCores"` // 0 = 没有 GPU
	GPUName  string   `json:"gpuName,omitempty"`
	Discrete bool     `json:"discrete,omitempty"`
	GPUMemGB int      `json:"gpuMemGB,omitempty"` // 独立显存
	TempOf   string   `json:"tempOf,omitempty"`   // 温度是哪里的；空 = 芯片。Windows 只读得到显卡的
	ANE      int      `json:"ane"`                // 神经引擎组数；读不到它的活动量就填 0，不画一块永远不动的
	Media    bool     `json:"media"`              // 同上
}

// 上报的写法
type deviceIn struct {
	Chip     string    `json:"chip"`
	Cores    int       `json:"cores"`
	Types    string    `json:"types"`
	MemGB    float64   `json:"mem_gb"`
	GPUCores int       `json:"gpu_cores"`
	GPUName  string    `json:"gpu_name"`
	Discrete bool      `json:"discrete"`
	GPUMemGB float64   `json:"gpu_mem_gb"`
	GPUMem   *float64  `json:"gpu_mem"`
	GPUWatts *float64  `json:"gpu_watts"`
	TempOf   string    `json:"temp_of"`
	ANE      int       `json:"ane"`
	Media    bool      `json:"media"`
	Load     []float64 `json:"load"`
	Temp     *float64  `json:"temp"`
	Watts    *float64  `json:"watts"`
	NetIn    *float64  `json:"net_in"`
	NetOut   *float64  `json:"net_out"`
	DiskR    *float64  `json:"disk_read"`
	DiskW    *float64  `json:"disk_write"`
	Units    *Units    `json:"units"`
}

// 字段名和 Live 一致，前端用同一套画法；-1 = 没有
type DevLive struct {
	T      int64     `json:"t"`
	CPU    float64   `json:"cpu"`
	Cores  []float64 `json:"cores"`
	GPU    float64   `json:"gpu"`
	Mem    float64   `json:"mem"`
	Used   float64   `json:"used"` // GB
	Hot    float64   `json:"hot"`
	SysW   float64   `json:"sysW"`
	GPUW   float64   `json:"gpuW"`
	GPUMem float64   `json:"gpuMem"` // 已用显存 GB
	NetIn  float64   `json:"nin"`
	NetOut float64   `json:"nout"`
	DiskR  float64   `json:"dr"`
	DiskW  float64   `json:"dw"`
	Units  *Units    `json:"units,omitempty"`
	Avg    *MinAvg   `json:"avg,omitempty"`
}

type devState struct {
	live DevLive
	win  liveAvg
	hist [][5]float64 // 秒、CPU、GPU、内存、温度
}

type DevView struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	Every int          `json:"every"`
	HW    *HW          `json:"hw"`
	Last  int64        `json:"last"`
	Live  *DevLive     `json:"live,omitempty"`
	Hist  [][5]float64 `json:"hist,omitempty"`
}

const (
	devKeep   = 130 // 秒
	devOff    = 30 * time.Second
	devRecord = 60                  // 设备几秒报一次，历史一分钟记一条就够
	devSleep  = "设备已关机或断网，恢复后会自动显示" // i18n:ok
)

var devs = map[string]*devState{} // 跟 exts 用同一把锁

func (d *deviceIn) parse(cpu, gpu, mem *float64, now time.Time) (*HW, DevLive, error) {
	h := &HW{Chip: cut(d.Chip, 60), Cores: d.Cores, Types: []string{}, MemGB: int(math.Round(d.MemGB)), GPUCores: d.GPUCores, GPUName: cut(d.GPUName, 40), Discrete: d.Discrete, GPUMemGB: int(math.Round(d.GPUMemGB)), TempOf: cut(d.TempOf, 8), ANE: d.ANE, Media: d.Media}
	l := DevLive{T: now.UnixMilli(), CPU: orNone(cpu), GPU: orNone(gpu), Mem: -1, Used: -1, Hot: orNone(d.Temp), SysW: orNone(d.Watts), GPUW: orNone(d.GPUWatts), GPUMem: -1, NetIn: orNone(d.NetIn), NetOut: orNone(d.NetOut), DiskR: orNone(d.DiskR), DiskW: orNone(d.DiskW), Units: d.Units}
	if h.Cores == 0 {
		h.Cores = len(d.Load)
	}
	in := func(v, lo, hi float64) bool { return v >= lo && v <= hi } // NaN 不通过
	switch {
	case h.Cores < 1 || h.Cores > 512:
		return nil, l, badReq(tr("device.cores 须在 1 到 512 之间"))
	case len(d.Load) != 0 && len(d.Load) != h.Cores:
		return nil, l, badReq(tr("device.load 的个数要和 cores 一样"))
	case d.Types != "" && (len(d.Types) != h.Cores || strings.Trim(d.Types, "PEM") != ""):
		return nil, l, badReq(tr("device.types 每个核心一个字母，只能用 P、M、E"))
	case h.GPUCores < 0 || h.GPUCores > 1024 || h.ANE < 0 || h.ANE > 8 || !in(d.MemGB, 0, 1<<16) || !in(d.GPUMemGB, 0, 1<<12):
		return nil, l, badReq(tr("device 的规格数值不对"))
	case !in(l.Hot, -60, 200) || !in(l.SysW, -1, 1e5) || !in(l.GPUW, -1, 1e5) || !in(orNone(d.GPUMem), -1, 1<<22) || !in(l.NetIn, -1, 1e12) || !in(l.NetOut, -1, 1e12) || !in(l.DiskR, -1, 1e12) || !in(l.DiskW, -1, 1e12):
		return nil, l, badReq(tr("device 的负载数值不对"))
	}
	if d.Types != "" {
		h.Types = strings.Split(d.Types, "")
	}
	if h.GPUCores == 0 && gpu != nil {
		h.GPUCores = 16 // 只知道有显卡，不知道规格
	}
	if d.GPUMem != nil && *d.GPUMem >= 0 {
		l.GPUMem = r1(*d.GPUMem / 1024)
	}
	for _, v := range d.Load {
		if !in(v, 0, 100) {
			return nil, l, badReq(tr("device.load 是每个核心的百分比，0 到 100"))
		}
	}
	l.Cores = d.Load
	if len(l.Cores) == 0 { // 只有总占用的，每个核心都按它画
		l.Cores = make([]float64, h.Cores)
		for i := range l.Cores {
			l.Cores[i] = max(l.CPU, 0)
		}
	}
	if mem != nil && d.MemGB > 0 {
		l.Used, l.Mem = r2(*mem/1024), r1(math.Min(*mem/1024/d.MemGB*100, 100))
	}
	return h, l, nil
}

// 调用方持 extMu
func (s *devState) push(l DevLive) {
	sec := 1.0
	if s.live.T > 0 {
		sec = float64(l.T-s.live.T) / 1000
	}
	l.Avg = s.win.add(min2f(sec, 15), Live{T: l.T, CPU: l.CPU, GPU: l.GPU, GPUW: l.GPUW, SysW: l.SysW, Cores: l.Cores}) // 断过线的那段不能全算在恢复后的第一条上
	s.live = l
	t := float64(l.T) / 1000
	s.hist = append(s.hist, [5]float64{t, l.CPU, l.GPU, l.Mem, l.Hot})
	for len(s.hist) > 0 && t-s.hist[0][0] > devKeep {
		s.hist = s.hist[1:]
	}
}

func devViews() []DevView {
	list := extList()
	extMu.Lock()
	defer extMu.Unlock()
	out := []DevView{}
	for _, x := range list {
		if x.Device == nil {
			continue
		}
		v := DevView{ID: x.ID, Name: x.Name, Every: x.Every, HW: x.Device, Last: x.Last}
		if s := devs[x.ID]; s != nil {
			l := s.live
			v.Live, v.Hist = &l, append([][5]float64(nil), s.hist...)
		}
		out = append(out, v)
	}
	return out
}

// 不限时的设备（笔记本、台式机）关机不算故障，只说没连上
func devAsleep(x Ext) bool {
	return x.Device != nil && x.Every == 0 && time.Since(time.Unix(x.Last, 0)) > devOff
}

/* ---------- 上报端 ---------- */

//go:embed agents/device.sh
var agentSh []byte

//go:embed agents/device.ps1
var agentPs1 []byte

//go:embed report.sh
var reportSh []byte

func registerDevice(mux *http.ServeMux) {
	text := func(b []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write(trScript(b))
		}
	}
	mux.HandleFunc("/api/v1/device.sh", text(agentSh))
	mux.HandleFunc("/api/v1/device.ps1", text(agentPs1))
	mux.HandleFunc("/api/v1/device-mac", func(w http.ResponseWriter, r *http.Request) { // 就是这个程序自己
		p, err := os.Executable()
		if err != nil {
			apiErr(w, 500, tr("找不到程序文件"))
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeFile(w, r, p)
	})
}

// 这台机器的规格。芯片里的单元一辈子不变，只查一次
var chipOnce struct {
	done     bool
	gpu, ane int
	memGB    int
	chip     string
	types    []string
}

func localHW() HW {
	h := HW{Cores: runtime.NumCPU()}
	if !chipOnce.done {
		chipOnce.done = true
		chipOnce.types = cpuTypes(h.Cores)
		chipOnce.chip, _ = syscall.Sysctl("machdep.cpu.brand_string")
		if out, err := sh("/usr/sbin/sysctl", "-n", "hw.memsize"); err == nil {
			var n int64
			fmt.Sscan(out, &n)
			chipOnce.memGB = int(n >> 30)
		}
		if out, err := sh("/usr/sbin/ioreg", "-rc", "AGXAccelerator", "-d1", "-w0"); err == nil {
			if _, rest, ok := strings.Cut(out, `"gpu-core-count" = `); ok {
				fmt.Sscan(rest, &chipOnce.gpu)
			}
		}
		if out, err := sh("/usr/sbin/ioreg", "-rc", "H11ANEIn", "-d1", "-w0"); err == nil {
			chipOnce.ane = strings.Count(out, "+-o ")
		}
	}
	h.Chip, h.Types, h.MemGB = chipOnce.chip, chipOnce.types, chipOnce.memGB
	h.GPUCores, h.ANE, h.Media = chipOnce.gpu, chipOnce.ane, true
	return h
}

const devLabel = "ai.console.device"

// mini-console device <id> [--name 名称] [--every 秒] [--alert] [install|uninstall]
func deviceMain(args []string) {
	log.SetFlags(0)
	if len(args) == 1 && args[0] == "uninstall" {
		plist := filepath.Join(home, "Library/LaunchAgents", devLabel+".plist")
		exec.Command("/bin/launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), devLabel)).Run()
		if err := os.Remove(plist); err != nil {
			log.Fatal(err)
		}
		log.Print(tr("已停止并取消开机自启"))
		return
	}
	if len(args) == 0 || !reExtID.MatchString(args[0]) {
		log.Fatal(tr("用法：mini-device device <id> [--name 名称] [--every 3] [--alert] [install]\n      mini-device device uninstall\nid 只能用小写字母、数字、- 和 _。先设 CONSOLE_URL 和 CONSOLE_TOKEN"))
	}
	id := args[0]
	fs := flag.NewFlagSet("device", flag.ExitOnError)
	name, every, alert := fs.String("name", "", tr("显示名")), fs.Int("every", 3, tr("几秒报一次")), fs.Bool("alert", false, tr("断开时告警"))
	fs.Parse(args[1:])
	base, token := strings.TrimRight(os.Getenv("CONSOLE_URL"), "/"), os.Getenv("CONSOLE_TOKEN")
	if base == "" || token == "" {
		log.Fatal(tr("先设 CONSOLE_URL 和 CONSOLE_TOKEN"))
	}
	if fs.Arg(0) == "install" {
		installDevice(id, *name, *every, *alert, base, token)
		return
	}
	gap := time.Duration(max(*every, 1)) * time.Second
	hw, prev := localHW(), readRaw(true, true)
	failed := false
	for {
		time.Sleep(gap)
		cur := readRaw(true, true)
		l := diffSample(prev, cur)
		prev = cur
		if l.CPU < 0 {
			continue
		}
		d := map[string]any{"chip": hw.Chip, "cores": hw.Cores, "types": strings.Join(hw.Types, ""), "mem_gb": hw.MemGB, "gpu_cores": hw.GPUCores, "load": l.Cores,
			"net_in": l.NetIn, "net_out": l.NetOut, "disk_read": l.DiskR, "disk_write": l.DiskW}
		if l.Units != nil {
			d["ane"], d["media"], d["units"] = hw.ANE, hw.Media, l.Units
		}
		if l.Hot > 0 {
			d["temp"] = l.Hot
		}
		if l.SysW > 0 {
			d["watts"] = l.SysW
		}
		if l.GPUW >= 0 {
			d["gpu_watts"] = l.GPUW
		}
		m := map[string]any{"id": id, "every": 0, "cpu": l.CPU, "mem": (l.App + l.Wired + l.Comp) * 1024, "device": d}
		if *alert {
			m["every"] = int(gap / time.Second)
		}
		if *name != "" {
			m["name"] = *name
		}
		if l.GPU >= 0 {
			m["gpu"] = l.GPU
		}
		err := postReport(base, token, m)
		if err != nil && !failed {
			log.Print(tr("上报失败，会继续重试：{0}", err))
		} else if err == nil && failed {
			log.Print(tr("已恢复上报"))
		}
		failed = err != nil
	}
}

// 控制台在局域网或 Tailscale 里，不走系统代理
var devClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil}}

func postReport(base, token string, m any) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", base+"/api/v1/report", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	r, err := devClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(r.Body, 300))
		return fmt.Errorf("HTTP %d %s", r.StatusCode, bytes.TrimSpace(msg))
	}
	return nil
}

func installDevice(id, name string, every int, alert bool, base, token string) {
	self, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	args := []string{self, "device", id, "--every", fmt.Sprint(every)}
	if name != "" {
		args = append(args, "--name", name)
	}
	if alert {
		args = append(args, "--alert")
	}
	var a strings.Builder
	for _, s := range args {
		a.WriteString("<string>" + esc(s) + "</string>")
	}
	logf := filepath.Join(home, "Library/Logs/mini-device.log")
	plist := filepath.Join(home, "Library/LaunchAgents", devLabel+".plist")
	os.MkdirAll(filepath.Dir(plist), 0o755)
	body := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>` + devLabel + `</string><key>ProgramArguments</key><array>` + a.String() + `</array>
<key>EnvironmentVariables</key><dict><key>CONSOLE_URL</key><string>` + esc(base) + `</string><key>CONSOLE_TOKEN</key><string>` + esc(token) + `</string></dict>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/><key>ProcessType</key><string>Background</string>
<key>StandardOutPath</key><string>` + esc(logf) + `</string><key>StandardErrorPath</key><string>` + esc(logf) + `</string></dict></plist>
`
	if err := os.WriteFile(plist, []byte(body), 0o600); err != nil { // 里面有令牌
		log.Fatal(err)
	}
	dom := fmt.Sprintf("gui/%d", os.Getuid())
	exec.Command("/bin/launchctl", "bootout", dom+"/"+devLabel).Run()
	time.Sleep(time.Second)
	if out, err := exec.Command("/bin/launchctl", "bootstrap", dom, plist).CombinedOutput(); err != nil {
		log.Fatal(tr("启动失败：{0} {1}", err, out))
	}
	log.Print(tr("已在后台上报，开机自动启动。取消：mini-device device uninstall"))
}

func sendDevice(it Item) {
	for _, v := range devViews() {
		if v.ID == it.ID {
			v.Hist = nil
			hub.send("d", v)
		}
	}
}
