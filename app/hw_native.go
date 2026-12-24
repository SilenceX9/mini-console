package main

// 采集层的 Go 一侧：把 hw_native.c 读到的累计计数换算成「这段时间里的真实平均值」。要在 Mac 上开着 cgo 编译。

/*
#cgo CFLAGS: -O2 -Wall
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation -lIOReport
#include "hw_native.h"
*/
import "C"

import (
	"math"
	"sync"
	"time"
)

type rawSample struct {
	at                                 time.Time
	busy, idle                         []uint32
	total, app, wired, comp, cached    uint64
	swapT, swapU                       uint64
	netIn, netOut, diskR, diskW        uint64
	pressure, thermal                  int
	load, sysW, fan, fanMax, hot, avgT float64
	ssd, gpu, gpuW                     float64
	units                              []float64 // GB/s，顺序见 hw_native.c 的 UNITS
}

// sensors=false 时不读温度/功耗/风扇和各单元流量（最慢的两步，占采样开销的大半），由调用方沿用上次的值。units 单独控制：没人看时不读，它不进历史
func readRaw(sensors, units bool) rawSample {
	var c C.mc_sample
	flag := C.int(0)
	if sensors {
		flag = 1
	}
	C.mc_read(&c, flag)
	r := rawSample{at: time.Now(), total: uint64(c.mem_total), app: uint64(c.mem_app), wired: uint64(c.mem_wired), comp: uint64(c.mem_comp),
		cached: uint64(c.mem_cached), swapT: uint64(c.swap_total), swapU: uint64(c.swap_used), netIn: uint64(c.net_in), netOut: uint64(c.net_out),
		diskR: uint64(c.disk_r), diskW: uint64(c.disk_w), pressure: int(c.pressure), thermal: int(c.thermal), load: float64(c.load1),
		sysW: float64(c.sys_w), fan: float64(c.fan), fanMax: float64(c.fan_max), hot: float64(c.t_hot), avgT: float64(c.t_avg), ssd: float64(c.t_ssd)}
	for i := 0; i < int(c.ncpu); i++ {
		r.busy, r.idle = append(r.busy, uint32(c.busy[i])), append(r.idle, uint32(c.idle[i]))
	}
	if r.gpu, r.gpuW = gpuDelta(0); r.gpu < 0 {
		r.gpu = float64(c.gpu_inst)
	}
	if units {
		var u [C.MC_UNITS]C.double
		C.mc_units(&u[0])
		for _, v := range u {
			r.units = append(r.units, float64(v))
		}
	}
	return r
}

var gpuMu sync.Mutex

// 距离同一个 slot 上次调用以来整块 GPU 的平均占用和功耗。整机采样用 0，进程采样用 1
func gpuDelta(slot int) (busy, watts float64) {
	var b, w C.double
	gpuMu.Lock()
	C.mc_gpu_delta(C.int(slot), &b, &w)
	gpuMu.Unlock()
	return float64(b), float64(w)
}

// 进程占的内存（MB）；别的用户的进程读不到，返回 0
func footprint(pid int) float64 { return float64(C.mc_footprint(C.int(pid))) / (1 << 20) }

func cpuTypes(n int) []string {
	buf := make([]C.char, max(n, 1))
	C.mc_cpu_types(&buf[0], C.int(n))
	out := make([]string, n)
	for i := range out {
		out[i] = string(rune(buf[i]))
	}
	return out
}

// pid -> 累计 GPU 时间（纳秒）
func gpuTimes() map[int]uint64 {
	var buf [512]C.mc_gpuproc
	n := int(C.mc_gpu_procs(&buf[0], C.int(len(buf))))
	m := make(map[int]uint64, n)
	for _, p := range buf[:n] {
		m[int(p.pid)] = uint64(p.ns)
	}
	return m
}

// ---------- 纯计算，单元测试覆盖 ----------

type Live struct {
	T       int64     `json:"t"` // 毫秒
	CPU     float64   `json:"cpu"`
	Cores   []float64 `json:"cores"`
	GPU     float64   `json:"gpu"`
	GPUW    float64   `json:"gpuW"`
	SysW    float64   `json:"sysW"`
	Hot     float64   `json:"hot"`
	AvgT    float64   `json:"avgT"`
	SSD     float64   `json:"ssd"`
	Fan     float64   `json:"fan"`
	FanMax  float64   `json:"fanMax"`
	Mem     float64   `json:"mem"` // 已用百分比 = (App + 联动 + 压缩) / 总量，和活动监视器一致
	App     float64   `json:"app"` // GiB
	Wired   float64   `json:"wired"`
	Comp    float64   `json:"comp"`
	Cached  float64   `json:"cached"`
	Total   float64   `json:"total"`
	SwapU   float64   `json:"swapU"`
	SwapT   float64   `json:"swapT"`
	Press   int       `json:"press"`
	Thermal int       `json:"thermal"`
	Load    float64   `json:"load"`
	NetIn   float64   `json:"nin"` // 字节/秒
	NetOut  float64   `json:"nout"`
	DiskR   float64   `json:"dr"`
	DiskW   float64   `json:"dw"`
	Units   *Units    `json:"units,omitempty"` // 读不到就没有
	Avg     *MinAvg   `json:"avg,omitempty"`   // 最近 1 分钟平均，页面上的大数字用它
}

// 芯片上 CPU/GPU 以外的单元各自搬了多少数据（GB/s）。只给首页的芯片图用，不进历史。
type Units struct {
	BW    float64    `json:"bw"`    // 全部内存流量
	ANE   [2]float64 `json:"ane"`   // 两组神经引擎
	Media float64    `json:"media"` // 视频编解码、缩放、JPEG
	Disp  [2]float64 `json:"disp"`  // 显示引擎
	TB    [4]float64 `json:"tb"`    // 雷雳口
	PCIe  float64    `json:"pcie"`
}

func toUnits(u []float64) *Units {
	if len(u) < 18 || u[0] < 0 {
		return nil
	}
	return &Units{BW: r1(u[0]), ANE: [2]float64{r2(u[1] + u[2]), r2(u[3] + u[4])}, Media: r2(u[5] + u[6] + u[7] + u[8] + u[9]),
		Disp: [2]float64{r2(u[10]), r2(u[11] + u[12])}, TB: [4]float64{r2(u[13]), r2(u[14]), r2(u[15]), r2(u[16])}, PCIe: r2(u[17])}
}

func r1(v float64) float64 { return math.Round(v*10) / 10 }
func r2(v float64) float64 { return math.Round(v*100) / 100 }

func gib(v uint64) float64 { return r2(float64(v) / (1 << 30)) }

// 计数器变小说明设备被拔掉或重置，这一段按 0 算，不能出现负数或天文数字
func rate(a, b uint64, sec float64) float64 {
	if b < a || sec <= 0 {
		return 0
	}
	return math.Round(float64(b-a) / sec)
}

func diffSample(a, b rawSample) Live {
	sec := b.at.Sub(a.at).Seconds()
	l := Live{T: b.at.UnixMilli(), CPU: -1, Cores: []float64{}, GPU: r1(math.Min(b.gpu, 100)), GPUW: r1(b.gpuW), SysW: r1(b.sysW), Hot: r1(b.hot), AvgT: r1(b.avgT), SSD: r1(b.ssd),
		Fan: math.Round(b.fan), FanMax: math.Round(b.fanMax), App: gib(b.app), Wired: gib(b.wired), Comp: gib(b.comp), Cached: gib(b.cached), Total: gib(b.total),
		SwapU: gib(b.swapU), SwapT: gib(b.swapT), Press: b.pressure, Thermal: b.thermal, Load: r2(b.load),
		NetIn: rate(a.netIn, b.netIn, sec), NetOut: rate(a.netOut, b.netOut, sec), DiskR: rate(a.diskR, b.diskR, sec), DiskW: rate(a.diskW, b.diskW, sec), Units: toUnits(b.units)}
	if b.total > 0 {
		l.Mem = r1(math.Min(float64(b.app+b.wired+b.comp)*100/float64(b.total), 100))
	}
	if len(a.busy) == len(b.busy) && len(b.busy) > 0 {
		var on, all float64
		for i := range b.busy {
			bu, id := float64(b.busy[i]-a.busy[i]), float64(b.idle[i]-a.idle[i]) // uint32 相减，回绕也对
			p := 0.0
			if bu+id > 0 {
				p = bu * 100 / (bu + id)
			}
			l.Cores = append(l.Cores, r1(p))
			on, all = on+bu, all+bu+id
		}
		if all > 0 {
			l.CPU = r1(on * 100 / all)
		}
	}
	return l
}
