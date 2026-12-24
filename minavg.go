// 最近 1 分钟平均。渲染、转码这类活是「GPU 满载十几秒 → CPU 备料十秒、GPU 归零」来回交替，
// 只取几秒平均的话页面上的数字会在 99 和 0 之间跳，看不出到底忙不忙；取 1 分钟才是有意义的占用。
package main

import (
	"math"
	"time"
)

const avgSpan = 60 // 秒

type MinAvg struct {
	CPU   float64   `json:"cpu"`
	GPU   float64   `json:"gpu"`
	GPUW  float64   `json:"gpuW"`
	SysW  float64   `json:"sysW"`
	Cores []float64 `json:"cores"`
	Swing bool      `json:"swing,omitempty"` // GPU 在满载和空闲之间来回切
}

type liveSpan struct {
	end int64 // 毫秒
	sec float64
	l   Live
}

type liveAvg struct{ q []liveSpan }

// add 记下刚过去的 sec 秒，返回最近 1 分钟按时长加权的平均。-1（没读到）不参与。
func (a *liveAvg) add(sec float64, l Live) *MinAvg {
	l.Avg = nil
	a.q = append(a.q, liveSpan{l.T, min2f(math.Max(sec, .1), avgSpan), l})
	for len(a.q) > 1 && a.q[0].end <= l.T-avgSpan*1000 {
		a.q = a.q[1:]
	}
	mean := func(f func(Live) float64) float64 {
		sum, n := 0.0, 0.0
		for _, s := range a.q {
			if v := f(s.l); v >= 0 {
				sum, n = sum+v*s.sec, n+s.sec
			}
		}
		if n == 0 {
			return -1
		}
		return r1(sum / n)
	}
	m := &MinAvg{CPU: mean(func(l Live) float64 { return l.CPU }), GPU: mean(func(l Live) float64 { return l.GPU }),
		GPUW: mean(func(l Live) float64 { return l.GPUW }), SysW: mean(func(l Live) float64 { return l.SysW }), Cores: make([]float64, len(l.Cores))}
	for i := range m.Cores {
		m.Cores[i] = mean(func(l Live) float64 {
			if i < len(l.Cores) {
				return l.Cores[i]
			}
			return -1
		})
	}
	var hi, lo, all float64
	for _, s := range a.q {
		all += s.sec
		if s.l.GPU >= 60 {
			hi += s.sec
		} else if s.l.GPU >= 0 && s.l.GPU <= 10 {
			lo += s.sec
		}
	}
	m.Swing = all >= 30 && hi >= all*.15 && lo >= all*.15
	return m
}

type usageSpan struct {
	at  time.Time
	sec float64
	m   map[string][2]float64
}

type usageAvg struct{ q []usageSpan }

func usageKey(u Usage) string { return u.ID + "\x00" + u.Name }

// add 把这次的瞬时占用换成最近 1 分钟平均（内存和进程数照旧）。某段时间里不在的按 0 算，这样各项之和和整机的平均对得上。
func (a *usageAvg) add(now time.Time, sec float64, all []Usage) []Usage {
	m := make(map[string][2]float64, len(all))
	for _, u := range all {
		if u.CPU > 0 || u.GPU > 0 {
			m[usageKey(u)] = [2]float64{u.CPU, u.GPU}
		}
	}
	a.q = append(a.q, usageSpan{now, min2f(math.Max(sec, .1), avgSpan), m})
	for len(a.q) > 1 && now.Sub(a.q[0].at) >= avgSpan*time.Second {
		a.q = a.q[1:]
	}
	total := 0.0
	for _, s := range a.q {
		total += s.sec
	}
	out := append([]Usage{}, all...)
	for i := range out {
		k, c, g := usageKey(out[i]), 0.0, 0.0
		for _, s := range a.q {
			v := s.m[k]
			c, g = c+v[0]*s.sec, g+v[1]*s.sec
		}
		out[i].CPU, out[i].GPU = r1(c/total), r1(g/total)
	}
	return out
}
