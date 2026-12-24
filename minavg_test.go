package main

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
	"unicode/utf8"
)

// 渲染那种「满载 15 秒、归零 10 秒」：平均应该稳在 60 左右，不跟着跳
func TestMinAvg(t *testing.T) {
	var a liveAvg
	var m *MinAvg
	lo, hi := 100.0, 0.0
	for i := int64(1); i <= 300; i++ {
		l := Live{T: i * 1000, CPU: 20, GPU: 100, GPUW: 30, SysW: -1, Cores: []float64{10, 30}}
		if i%25 >= 15 {
			l.GPU, l.GPUW = 0, 0
		}
		m = a.add(1, l)
		if i > 60 {
			lo, hi = min2f(lo, m.GPU), max(hi, m.GPU)
		}
	}
	if lo < 45 || hi > 75 || !m.Swing || m.CPU != 20 || m.SysW != -1 || m.Cores[1] != 30 {
		t.Fatalf("%v~%v %+v", lo, hi, m)
	}
	if len(a.q) > 61 {
		t.Fatal("旧数据没清", len(a.q))
	}
	for i := int64(301); i <= 361; i++ {
		m = a.add(1, Live{T: i * 1000, GPU: 98})
	}
	if m.Swing || m.GPU != 98 {
		t.Fatalf("一直满载不算交替 %+v", m)
	}
	// 隔 5 秒采一次时按时长加权
	var b liveAvg
	b.add(5, Live{T: 5000, GPU: 0})
	if m = b.add(1, Live{T: 6000, GPU: 60}); m.GPU != 10 {
		t.Fatal(m.GPU)
	}
}

func TestUsageAvg(t *testing.T) {
	var a usageAvg
	t0 := time.Unix(1000, 0)
	a.add(t0, 3, []Usage{{Name: "Blender", GPU: 100}, {Name: "走了", GPU: 50}})
	a.add(t0.Add(3*time.Second), 3, []Usage{{Name: "Blender", GPU: 0, MB: 900}})
	out := a.add(t0.Add(6*time.Second), 6, []Usage{{Name: "Blender", GPU: 20, MB: 950}, {ID: "x", Name: "新来的", CPU: 8}})
	if len(out) != 2 || out[0].GPU != 35 || out[0].MB != 950 || out[1].CPU != 4 {
		t.Fatalf("%+v", out)
	}
	out = a.add(t0.Add(90*time.Second), 3, []Usage{{Name: "Blender", GPU: 7}})
	if out[0].GPU != 7 || len(a.q) != 1 {
		t.Fatalf("超过 1 分钟的要丢掉 %+v", out)
	}
}

// 直接问内核的内存要和 top 对得上，别人的进程问不到
func TestFootprint(t *testing.T) {
	out, err := exec.Command("/usr/bin/top", "-l", "1", "-pid", strconv.Itoa(os.Getpid()), "-stats", "pid,mem,cpu").Output()
	want, got := parseTop(string(out))[os.Getpid()].MB, footprint(os.Getpid())
	if err != nil || want == 0 || got < want*.7 || got > want*1.5+3 {
		t.Fatalf("top %.1f，内核 %.1f，%v", want, got, err)
	}
	if footprint(1) != 0 {
		t.Fatal("root 进程不该读得到")
	}
}

// 两个时间窗互不影响
func TestGPUSlots(t *testing.T) {
	gpuDelta(0)
	gpuDelta(1)
	time.Sleep(200 * time.Millisecond)
	a, _ := gpuDelta(0)
	b, _ := gpuDelta(1)
	if a < 0 || b < 0 {
		t.Skip("这台机器读不到 GPU")
	}
	if d := a - b; d > 5 || d < -5 {
		t.Fatalf("同一段时间读数差太多：%v %v", a, b)
	}
}

func TestCleanUTF8(t *testing.T) {
	s := ""
	for i := 0; i < 100; i++ {
		s += "汉"
	}
	if c := clean("a" + s); !utf8.ValidString(c) || len(c) > 200 {
		t.Fatal(len(c))
	}
}

// 断线的设备、不再上报的服务，不能拿最后一次的负载当现在的
func TestLoadFresh(t *testing.T) {
	now := time.Unix(100000, 0)
	at := func(sec int64) int64 { return now.Unix() - sec }
	for i, c := range []struct {
		x    Ext
		want bool
	}{
		{Ext{Device: &HW{}, Last: at(5)}, true}, {Ext{Device: &HW{}, Last: at(60)}, false},
		{Ext{Every: 60, Last: at(120)}, true}, {Ext{Every: 60, Last: at(400)}, false},
		{Ext{Every: 3600, Last: at(4000)}, true}, {Ext{Every: 86400, Took: 12, Last: at(300000)}, true},
	} {
		if loadFresh(c.x, now) != c.want {
			t.Error(i, c.x)
		}
	}
}
