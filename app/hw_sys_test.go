package main

import (
	"path/filepath"
	"testing"
)

func TestHistory(t *testing.T) {
	h := newHistory()
	for i := int64(0); i < 4000; i++ {
		l := Live{T: (100000 + i) * 1000, CPU: 10, GPU: -1}
		if i == 3990 {
			l.CPU = 90
		}
		h.add(l)
	}
	v := h.view("1h", 0)
	last := v.Rows[len(v.Rows)-1]
	if v.Step != 10 || len(v.Rows) != 361 || last.Max[0] != 90 || last.Avg[0] != 18 || last.Avg[1] != -1 {
		t.Fatalf("%d %d %+v", v.Step, len(v.Rows), last)
	}
	f := filepath.Join(t.TempDir(), "m.json")
	h.save(f)
	n := newHistory()
	n.load(f)
	if got := n.view("1h", 0); len(got.Rows) != 360 && len(got.Rows) != 361 {
		t.Fatal(len(got.Rows))
	}
	if len(n.view("live", 0).Rows) != 0 {
		t.Fatal("秒级数据不落盘")
	}
}

func TestPeaks(t *testing.T) {
	fired := 0
	p := &peakLog{since: map[string]int64{}, usage: func() []Usage { return []Usage{{Name: "a", CPU: 5}, {Name: "b", CPU: 90, GPU: 1}} }, alert: func(Peak) { fired++ }}
	s := SysInfo{Disk: 50, DiskFree: 100}
	at := int64(1000)
	run := func(n int, l Live) {
		for i := 0; i < n; i++ {
			at++
			l.T = at * 1000
			p.feed(l, s)
		}
	}
	run(50, Live{CPU: 95, Press: 1})
	run(5, Live{CPU: 10, Press: 1})
	run(50, Live{CPU: 95, Press: 1})
	if len(p.list()) != 0 {
		t.Fatal("中断过就要重新计时")
	}
	run(30, Live{CPU: 95, Press: 1})
	run(30, Live{CPU: 10, Press: 1})
	run(30, Live{CPU: 99, Press: 1})
	if l := p.list(); len(l) != 1 || l[0].Top[0].Name != "b" || l[0].Max != 99 || l[0].End != 0 {
		t.Fatalf("短暂回落应算同一次：%+v", l)
	}
	run(70, Live{CPU: 10, Press: 1})
	if l := p.list(); l[0].End == 0 || fired != 0 {
		t.Fatalf("应已结束且不告警 %+v %d", l, fired)
	}
	run(70, Live{CPU: 10, Press: 4, Mem: 97})
	if fired != 1 {
		t.Fatal("内存危急应告警一次", fired)
	}
	s.DiskFree = 10
	run(70, Live{CPU: 10, Press: 1})
	if fired != 2 {
		t.Fatal("磁盘快满应告警", fired)
	}
}
