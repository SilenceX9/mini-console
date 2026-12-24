// 整机实时指标。
// 采样：每秒读一次内核计数器（hw_native.c），前后相减得到这一秒的真实平均值，不是某一瞬间的快照。
// 推送：/api/live 用 SSE 每秒推给打开着的页面；没人看时照样每秒记，供历史曲线和高峰记录用。
// 进程排行：有人看时 3 秒一轮，没人看时 15 秒一轮。
// 显示：CPU、GPU 的大数字和进程占用都是最近 1 分钟平均（minavg.go），曲线和芯片图才是实时的。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// 变化慢的整机信息，每分钟更新
type SysInfo struct {
	HW
	Disk      int     `json:"disk"`     // 数据盘已用百分比；-1 = 没采到
	DiskFree  float64 `json:"diskFree"` // GiB
	DiskTotal float64 `json:"diskTotal"`
	UpDays    int     `json:"upDays"`
}

var (
	sysMu    sync.Mutex
	sysNow   = SysInfo{Disk: -1, UpDays: -1, HW: HW{Cores: runtime.NumCPU(), Types: []string{}}}
	liveNow  Live
	sysUsage []Usage
	svcMain  map[string]int // 服务 → 主进程
	hist     = newHistory()
	viewers  atomic.Int32
	wake     = make(chan struct{}, 1) // 有人打开页面时叫醒进程采样
)

func sampleSlow() {
	s := SysInfo{Disk: -1, UpDays: -1, HW: localHW()}
	var fs syscall.Statfs_t
	if syscall.Statfs("/System/Volumes/Data", &fs) == nil || syscall.Statfs("/", &fs) == nil {
		total, free := float64(fs.Blocks)*float64(fs.Bsize), float64(fs.Bavail)*float64(fs.Bsize)
		if total > 0 {
			s.Disk = int((total-free)*100/total + 0.5)
			s.DiskFree, s.DiskTotal = free/(1<<30), total/(1<<30)
		}
	}
	if out, err := sh("/usr/sbin/sysctl", "-n", "kern.boottime"); err == nil {
		if _, rest, ok := strings.Cut(out, "sec = "); ok {
			num, _, _ := strings.Cut(rest, ",")
			if t, err := strconv.ParseInt(num, 10, 64); err == nil {
				s.UpDays = int(time.Since(time.Unix(t, 0)).Hours() / 24)
			}
		}
	}
	sysMu.Lock()
	sysNow = s
	sysMu.Unlock()
}

func sysSnapshot() SysInfo {
	sysMu.Lock()
	defer sysMu.Unlock()
	return sysNow
}

func liveSnapshot() Live {
	sysMu.Lock()
	defer sysMu.Unlock()
	return liveNow
}

func allUsage() []Usage {
	sysMu.Lock()
	defer sysMu.Unlock()
	return append([]Usage{}, sysUsage...)
}

// 某个服务（含它起的子进程）占的内存、CPU、GPU
func usageOf(id string) (Usage, bool) {
	if u, ok := dock.usage(id); ok {
		return u, true
	}
	sysMu.Lock()
	defer sysMu.Unlock()
	for _, u := range sysUsage {
		if u.ID == id {
			return u, true
		}
	}
	return Usage{}, false
}

// 每次采样只跑 ps（约 10 毫秒 CPU）：累计 CPU 时间前后相减，就是这段时间的真实平均。
// 内存直接问内核（footprint）；别的用户的进程（root）问不到，才用 top（约 140 毫秒 CPU），隔久一点读一次。
type procSampler struct {
	cpu   map[int]float64 // 累计 CPU 秒
	gpu   map[int]uint64
	at    time.Time
	mem   map[int]Proc
	memAt time.Time
	win   usageAvg
}

func (s *procSampler) sample(memEvery time.Duration) {
	if s.mem == nil || time.Since(s.memAt) >= memEvery {
		if out, err := sh("/usr/bin/top", "-l", "1", "-stats", "pid,mem,cpu"); err == nil {
			if m := parseTop(out); len(m) > 0 {
				s.mem = m
			}
		}
		s.memAt = time.Now()
	}
	out, err := sh("/bin/ps", "-axo", "pid=,ppid=,time=,comm=")
	gpu, now := gpuTimes(), time.Now()
	whole, _ := gpuDelta(1) // 和 gpuTimes 同一段时间，不能拿整机采样的数：那边慢一拍，刚开始用 GPU 时会被缩小好几倍
	if err != nil {
		return
	}
	procs, cpu := parsePS(out)
	if len(procs) == 0 {
		return
	}
	dt := now.Sub(s.at).Seconds()
	for pid, p := range procs {
		if p.MB = footprint(pid); p.MB == 0 {
			p.MB = s.mem[pid].MB
		}
		if s.cpu != nil && dt > 0 {
			if was, ok := s.cpu[pid]; ok && cpu[pid] >= was {
				p.CPU = (cpu[pid] - was) / dt * 100
			}
			if was, ok := s.gpu[pid]; ok {
				p.GPU = min2f(rate(was, gpu[pid], dt)/1e7, 100) // 纳秒/秒 → 百分比
			}
		}
		procs[pid] = p
	}
	first := s.cpu == nil
	s.cpu, s.gpu, s.at = cpu, gpu, now
	if first { // 只有一次读数，算不出占用
		return
	}
	pids := servicePIDs(launchdState())
	for pid, id := range extPIDs() {
		if _, ok := procs[pid]; ok {
			pids[pid] = id
		}
	}
	fitGPU(procs, whole)
	privProcs(procs, pids, runtime.NumCPU(), now.Unix())
	inst := groupProcs(procs, pids)
	usage := s.win.add(now, dt, inst)
	main := map[string]int{}
	for pid, id := range pids {
		main[id] = pid
	}
	sysMu.Lock()
	sysUsage, svcMain = usage, main
	sysMu.Unlock()
	svcs := map[string]Usage{}
	for _, u := range usage {
		if u.ID != "" {
			svcs[u.ID] = u
		}
	}
	for _, u := range inst { // 历史曲线自己会按格求平均，要喂真实值
		if u.ID != "" {
			if isLLM(u.ID) {
				llmIdle.usage(u, now)
			}
			loads.add(u.ID, now.Unix(), [loadN]float64{u.CPU, u.GPU, float64(u.MB)})
		}
	}
	whos.add(now.Unix(), min2f(dt, 60), inst)
	hub.send("p", topView(usage))
	dock.each(func(u Usage) { svcs[u.ID] = u })
	hub.send("u", svcs)
}

// 几个程序同时用 GPU 的不同部分时，各自的时间加起来会比整块的占用还多；按比例缩回去，各项之和不超过总占用
func fitGPU(procs map[int]Proc, total float64) {
	sum := 0.0
	for _, p := range procs {
		sum += p.GPU
	}
	if total < 0 || sum <= total || sum == 0 {
		return
	}
	for pid, p := range procs {
		p.GPU *= total / sum
		procs[pid] = p
	}
}

func min2f(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// 页面要的进程：三种排法各取前面的，合起来不超过三四十行
func topView(all []Usage) []Usage {
	out := []Usage{}
	rank := func(f func(Usage) float64, u Usage) (n int) {
		for _, x := range all {
			if f(x) > f(u) {
				n++
			}
		}
		return
	}
	for i, u := range all { // all 已按内存排好
		if i < 14 || u.CPU >= 0.1 && rank(func(x Usage) float64 { return x.CPU }, u) < 14 || u.GPU >= 0.5 && rank(func(x Usage) float64 { return x.GPU }, u) < 14 {
			out = append(out, u)
		}
	}
	return out
}

func procLoop() {
	ps := &procSampler{}
	ps.sample(0)
	time.Sleep(time.Second)
	for n := 0; ; n++ {
		busy := viewers.Load() > 0
		if busy {
			ps.sample(time.Minute)
		} else {
			ps.sample(3 * time.Minute)
		}
		if n%5 == 0 || !busy {
			refreshSleep()
		}
		if busy {
			time.Sleep(3 * time.Second)
			continue
		}
		select {
		case <-wake: // 有人打开页面：隔一秒再读，避免用很短的间隔算出虚高的占用
			time.Sleep(time.Second)
		case <-time.After(15 * time.Second):
		}
	}
}

// 没人看时 5 秒读一次。计数器相减得到的是这 5 秒的真实平均，历史和高峰记录不会漏，只是少了细节。
const idleGap = 5 * time.Second

func sysLoop() {
	sampleSlow()
	hist.load(metricsFile())
	meter.load(powerPath(), hist)
	peaks.load(peaksFile())
	loads.load(usageFile())
	whos.load(whoFile())
	go procLoop()
	go func() {
		n := 0
		for range time.Tick(time.Minute) {
			sampleSlow()
			peaks.save()
			if n++; n%5 == 0 { // 正常退出时会另存一次，这里只防断电
				hist.save(metricsFile())
				meter.save(powerPath())
			}
			if n%10 == 0 {
				loads.save(usageFile())
				whos.save(whoFile())
			}
		}
	}()
	var win liveAvg
	prev, last := readRaw(true, true), time.Now()
	for range time.Tick(time.Second) {
		if viewers.Load() == 0 && time.Since(prev.at) < idleGap-200*time.Millisecond {
			continue
		}
		gap := 10 * time.Second
		if viewers.Load() > 0 {
			gap = 1500 * time.Millisecond // 等于隔一秒读一次传感器
		}
		sensors := time.Since(last) >= gap
		cur := readRaw(sensors, sensors && viewers.Load() > 0)
		if sensors {
			last = time.Now()
		} else {
			cur.sysW, cur.fan, cur.fanMax, cur.hot, cur.avgT, cur.ssd = prev.sysW, prev.fan, prev.fanMax, prev.hot, prev.avgT, prev.ssd
		}
		if cur.units == nil {
			cur.units = prev.units
		}
		took := cur.at.Sub(prev.at)
		if took > 10*time.Second { // 机器睡过或被挂起，这一段的平均没有意义
			prev = cur
			continue
		}
		l := diffSample(prev, cur)
		l.Avg = win.add(took.Seconds(), l)
		meter.add(cur.at, took.Seconds(), l.SysW)
		prev = cur
		sysMu.Lock()
		liveNow = l
		sysMu.Unlock()
		for n := int64(took.Seconds()+.5) - 1; n > 0; n-- { // 隔几秒才读时，把中间几秒补成同一个平均值，曲线不断
			x := l
			x.T -= n * 1000
			hist.add(x)
		}
		hist.add(l)
		hub.send("s", l)
		peaks.feed(l, sysSnapshot())
	}
}

// ---------- 推送 ----------

type liveHub struct {
	mu   sync.Mutex
	subs map[chan []byte]bool // true = 只要状态变化，不要每秒的数据
}

var hub = &liveHub{subs: map[chan []byte]bool{}}

func (h *liveHub) send(event string, v any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) == 0 || event != "c" && viewers.Load() == 0 {
		return
	}
	b, _ := json.Marshal(v)
	msg := []byte("event: " + event + "\ndata: " + string(b) + "\n\n")
	for c, lite := range h.subs {
		if lite && event != "c" {
			continue
		}
		select {
		case c <- msg:
		default: // 对方太慢就丢这一帧，不能拖住采样
		}
	}
}

func (h *liveHub) join(lite bool) chan []byte {
	c := make(chan []byte, 16)
	h.mu.Lock()
	h.subs[c] = lite
	h.mu.Unlock()
	if lite { // 其他页面只想知道状态变没变，不用为它们提高采样频率
		return c
	}
	viewers.Add(1)
	select {
	case wake <- struct{}{}:
	default:
	}
	return c
}

func (h *liveHub) leave(c chan []byte) {
	h.mu.Lock()
	lite := h.subs[c]
	delete(h.subs, c)
	h.mu.Unlock()
	if !lite {
		viewers.Add(-1)
	}
}

func serveLive(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	lite := r.URL.Query().Get("lite") == "1"
	c := hub.join(lite)
	defer hub.leave(c)
	put := func(b []byte) bool {
		rc.SetWriteDeadline(time.Now().Add(15 * time.Second)) // 断线的客户端不能一直占着
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	b, _ := json.Marshal(map[string]any{"sys": sysSnapshot(), "live": liveSnapshot(), "procs": topView(allUsage()), "hist": hist.view("live", 180), "devs": devViews()})
	if lite {
		b = []byte("{}")
	}
	if !put([]byte(fmt.Sprintf("retry: 2000\nevent: init\ndata: %s\n\n", b))) {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(25 * time.Second): // 没消息时也写一下，才能发现对方已经断开
			if !put([]byte(": ping\n\n")) {
				return
			}
		case m := <-c:
			if !put(m) {
				return
			}
		}
	}
}

func registerSys(mux *http.ServeMux) {
	mux.HandleFunc("/api/live", serveLive)
	mux.HandleFunc("/api/metrics", func(w http.ResponseWriter, r *http.Request) {
		noStoreJSON(w, r, hist.view(r.URL.Query().Get("r"), 0))
	})
	mux.HandleFunc("/api/peaks", func(w http.ResponseWriter, r *http.Request) {
		noStoreJSON(w, r, peaks.list())
	})
	mux.HandleFunc("/api/resources", func(w http.ResponseWriter, r *http.Request) {
		noStoreJSON(w, r, map[string]any{"sys": sysSnapshot(), "live": liveSnapshot(), "top": topView(allUsage())})
	})
	log.Print(tr("整机指标：有人看时每秒采样，平时 5 秒，{0} 核", runtime.NumCPU()))
}
