package main

import (
	"path/filepath"
	"testing"
)

func TestWho(t *testing.T) {
	h := &whoHist{}
	h.add(1000*whoStep, 3, []Usage{{Name: "a", CPU: 10, MB: 100}, {Name: "b", CPU: 2, MB: 50}})
	h.add(1000*whoStep+15, 15, []Usage{{Name: "a", CPU: 40, MB: 100}}) // b 这段没有，按 0 算
	h.add(1001*whoStep, 3, []Usage{{Name: "c", CPU: 1}})
	v := h.view(0)
	if len(v) != 2 || v[0].Top[0].CPU != 35 || v[0].Top[1].CPU != 0.3 || v[1].Top[0].Name != "c" {
		t.Fatalf("%+v", v)
	}
	f := filepath.Join(t.TempDir(), "w.json")
	h.save(f)
	n := &whoHist{}
	n.load(f)
	if len(n.view(0)) != 2 || len(n.view(1001*whoStep)) != 1 {
		t.Error("存取不对")
	}
	var many []Usage
	for i := 0; i < 30; i++ {
		many = append(many, Usage{Name: string(rune('A' + i)), CPU: float64(i), MB: 100 - i})
	}
	if n := len(tops(many)); n != 12 {
		t.Error("该留 CPU 前 6 和内存前 6", n)
	}
}

func TestDayDowns(t *testing.T) {
	d, m := dayDowns([]Event{
		{T: 50, ID: "old", Type: "up", Dur: 20},                // 窗口之前就结束了
		{T: 60, ID: "x", Name: "X", Type: "down", Msg: "连不上"},  // 跨进窗口
		{T: 110, ID: "x", Name: "X", Type: "up", Dur: 50},      //
		{T: 120, ID: "y", Type: "restart"},                     //
		{T: 150, ID: "lost", Name: "L", Type: "up", Dur: 10},   // 开头那条被挤掉了
		{T: 160, ID: "z", Name: "Z", Type: "down", Msg: "还没好"}, //
	}, 100)
	if len(d) != 3 || d[0].ID != "x" || d[0].Start != 60 || d[0].End != 110 || d[0].Msg != "连不上" || d[1].Start != 140 || d[2].End != 0 || len(m) != 1 {
		t.Fatalf("%+v %+v", d, m)
	}
}
