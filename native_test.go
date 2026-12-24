package main

import (
	"math"
	"testing"
	"time"
)

func TestDiffSample(t *testing.T) {
	t0 := time.Unix(1000, 0)
	a := rawSample{at: t0, busy: []uint32{10, math.MaxUint32 - 49}, idle: []uint32{0, 0}, total: 16 << 30, app: 4 << 30, wired: 2 << 30, comp: 2 << 30, netIn: 1000, diskR: 500}
	b := a
	b.at, b.busy, b.idle = t0.Add(2*time.Second), []uint32{110, 50}, []uint32{100, 0}
	b.netIn, b.diskR = 5000, 100 // 磁盘计数变小
	l := diffSample(a, b)
	if l.Cores[0] != 50 || l.Cores[1] != 100 || l.CPU != 66.7 {
		t.Fatalf("核心占用不对（含回绕）：%+v", l)
	}
	if l.Mem != 50 || l.NetIn != 2000 || l.DiskR != 0 {
		t.Fatalf("%+v", l)
	}
}

// 真读一次本机：抓编译和接口层面的错
func TestReadRaw(t *testing.T) {
	a := readRaw(true, true)
	time.Sleep(300 * time.Millisecond)
	t0 := time.Now()
	b := readRaw(true, true)
	cost := time.Since(t0)
	l := diffSample(a, b)
	if len(l.Cores) == 0 || l.CPU < 0 || l.CPU > 100 || l.Total < 1 || l.Mem <= 0 || l.Mem > 100 {
		t.Fatalf("%+v", l)
	}
	t.Logf("单次采样 %v；%v；%+v；GPU 进程 %d 个", cost, cpuTypes(len(l.Cores)), l, len(gpuTimes()))
}

func TestToUnits(t *testing.T) {
	u := make([]float64, 18)
	u[0], u[1], u[2], u[5], u[6], u[17] = 40, 1, 2, .5, .25, .1
	if g := toUnits(u); g == nil || g.BW != 40 || g.ANE != [2]float64{3, 0} || g.Media != .75 || g.PCIe != .1 {
		t.Fatalf("%+v", g)
	}
	u[0] = -1
	if toUnits(u) != nil || toUnits(nil) != nil {
		t.Fatal("读不到时应该是空")
	}
}
