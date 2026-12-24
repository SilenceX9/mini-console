package main

import (
	"testing"
	"time"
)

func TestIdleWatch(t *testing.T) {
	t0, lim := time.Unix(1e9, 0), 10*time.Minute
	at := func(m float64) time.Time { return t0.Add(time.Duration(m * float64(time.Minute))) }
	w := &idleWatch{}
	idle, work := Usage{CPU: .05}, Usage{GPU: 40}
	step := func(m float64, u Usage, model string, want bool) {
		t.Helper()
		w.usage(u, at(m))
		if got := w.due(model, lim, at(m)); got != want {
			t.Fatalf("第 %v 分钟：%v", m, got)
		}
	}
	step(0, idle, "m", false)
	step(8, work, "m", false) // 用过，重新计时
	step(17, idle, "m", false)
	if w.due("m", lim, at(19)) {
		t.Fatal("读不到占用时不能动它")
	}
	step(19, idle, "m", true)
	step(20, idle, "m", false) // 正在释放，不重复
	w.done(false)
	step(21, idle, "", false)
	step(40, idle, "m", false) // 重新加载，从头计时
	if w.due("m", 0, at(60)) {
		t.Fatal("默认关")
	}
	step(51, idle, "m", true)
	w.done(true)
	step(80, idle, "m", false) // 一启动就加载的，停用
	step(99, idle, "m", false)
}

func TestIdleConfig(t *testing.T) {
	for s, ok := range map[string]bool{
		`{"local_model":{"type":"mlx","url":"http://127.0.0.1:8000","label":"com.a.b","idle_minutes":30}}`: true,
		`{"local_model":{"type":"mlx","url":"http://127.0.0.1:8000"}}`:                                     true,
		`{"local_model":{"type":"mlx","url":"http://127.0.0.1:8000","idle_minutes":30}}`:                   false,
		`{"local_model":{"type":"mlx","url":"http://127.0.0.1:8000","label":"com.a.b","idle_minutes":-1}}`: false,
		`{"local_model":{"type":"ollama","url":"http://127.0.0.1:11434","label":"a.b","idle_minutes":5}}`:  false,
	} {
		if _, _, err := parseConfig([]byte(s), Config{}); (err == nil) != ok {
			t.Error(s, err)
		}
	}
}
