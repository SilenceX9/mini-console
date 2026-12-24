// 首页时间轴：过去 24 小时的负载、谁在用、服务中断，一次取回，拖动时不再问服务器。
// 「谁在用」5 分钟一格，每格留各项占用最高的几个，落盘 data/who.json。
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	daySpan  = 86400
	whoStep  = 300
	whoTop   = 6 // CPU、GPU、内存各留几个
	whoKeep  = daySpan/whoStep + 1
	markKeep = 60
)

type whoRow struct {
	T    int64   `json:"t"`
	Part bool    `json:"part,omitempty"` // 当时还没记全部程序，只有服务
	Top  []Usage `json:"top"`
}

type whoSum struct {
	Usage
	cpu, gpu, mb float64
}

type whoHist struct {
	mu   sync.Mutex
	rows []whoRow
	slot int64
	secs float64
	sum  map[string]*whoSum
}

var whos = &whoHist{}

func whoFile() string { return filepath.Join(dataDir, "who.json") }

// secs 是这份读数代表多长时间：有人看时 3 秒一次、没人看时 15 秒一次，要按时长加权
func (h *whoHist) add(at int64, secs float64, l []Usage) {
	if secs <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if slot := at / whoStep * whoStep; slot != h.slot {
		if r, ok := h.cur(); ok {
			h.rows = append(h.rows, r)
		}
		if n := len(h.rows) - whoKeep; n > 0 {
			h.rows = append([]whoRow(nil), h.rows[n:]...)
		}
		h.slot, h.secs, h.sum = slot, 0, map[string]*whoSum{}
	}
	h.secs += secs
	for _, u := range l {
		k := u.ID + "\x00" + u.Name
		s := h.sum[k]
		if s == nil {
			s = &whoSum{Usage: Usage{ID: u.ID, Name: u.Name}}
			h.sum[k] = s
		}
		s.cpu += u.CPU * secs
		s.gpu += u.GPU * secs
		s.mb += float64(u.MB) * secs
		s.N = max(s.N, u.N)
	}
}

func (h *whoHist) cur() (whoRow, bool) {
	if h.secs <= 0 || len(h.sum) == 0 {
		return whoRow{}, false
	}
	all := make([]Usage, 0, len(h.sum))
	for _, s := range h.sum {
		u := s.Usage
		u.CPU, u.GPU, u.MB = r1(s.cpu/h.secs), r1(s.gpu/h.secs), int(s.mb/h.secs)
		all = append(all, u)
	}
	return whoRow{T: h.slot, Top: tops(all)}, true
}

// 三项各取前几名，合在一起
func tops(all []Usage) []Usage {
	keep := map[int]bool{}
	for _, f := range []func(Usage) float64{func(u Usage) float64 { return u.CPU }, func(u Usage) float64 { return u.GPU }, func(u Usage) float64 { return float64(u.MB) }} {
		idx := make([]int, len(all))
		for i := range idx {
			idx[i] = i
		}
		slices.SortFunc(idx, func(a, b int) int {
			if x, y := f(all[a]), f(all[b]); x != y {
				if x > y {
					return -1
				}
				return 1
			}
			return compareName(all[a], all[b])
		})
		for i, k := range idx {
			if i < whoTop && f(all[k]) > 0 {
				keep[k] = true
			}
		}
	}
	out := []Usage{}
	for i, u := range all {
		if keep[i] {
			out = append(out, u)
		}
	}
	slices.SortFunc(out, compareName)
	return out
}

func compareName(a, b Usage) int {
	if a.Name < b.Name {
		return -1
	} else if a.Name > b.Name {
		return 1
	}
	return 0
}

func (h *whoHist) view(from int64) []whoRow {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []whoRow{}
	for _, r := range h.rows {
		if r.T+whoStep > from {
			out = append(out, r)
		}
	}
	if r, ok := h.cur(); ok && r.T+whoStep > from {
		out = append(out, r)
	}
	return out
}

func (h *whoHist) save(file string) { writeAtomic(file, h.view(0)) }

func (h *whoHist) load(file string) {
	b, err := os.ReadFile(file)
	var rows []whoRow
	if err != nil || json.Unmarshal(b, &rows) != nil {
		return
	}
	h.mu.Lock()
	h.rows = rows
	h.mu.Unlock()
}

type DayDown struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Start int64  `json:"start"`
	End   int64  `json:"end"` // 0 = 还没恢复
	Msg   string `json:"msg,omitempty"`
}

type DayMark struct {
	T    int64  `json:"t"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type DayView struct {
	Now      int64       `json:"now"`
	Span     int64       `json:"span"`
	Step     int64       `json:"step"`
	Rows     [][]float64 `json:"rows"` // 秒，再按 histKeys 的顺序；-1 = 没有
	WhoStep  int64       `json:"whoStep"`
	Who      []whoRow    `json:"who"`
	Downs    []DayDown   `json:"downs"`
	Restarts []DayMark   `json:"restarts"`
}

// 从事件里配出每次中断的起止。恢复那条自带中断时长，不怕开头那条已经被挤掉
func dayDowns(evs []Event, from int64) ([]DayDown, []DayMark) {
	downs, marks := []DayDown{}, []DayMark{}
	open := map[string]Event{}
	for _, e := range evs { // 按发生顺序
		switch e.Type {
		case "down":
			open[e.ID] = e
		case "up":
			d := DayDown{e.ID, e.Name, e.T - e.Dur, e.T, open[e.ID].Msg}
			delete(open, e.ID)
			if d.End > from {
				downs = append(downs, d)
			}
		case "restart":
			if e.T > from {
				marks = append(marks, DayMark{e.T, e.ID, e.Name})
			}
		}
	}
	for _, e := range open {
		downs = append(downs, DayDown{e.ID, e.Name, e.T, 0, e.Msg})
	}
	slices.SortFunc(downs, func(a, b DayDown) int {
		if a.Start != b.Start {
			return int(a.Start - b.Start)
		}
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	if n := len(marks) - markKeep; n > 0 {
		marks = marks[n:]
	}
	return downs, marks
}

// 还没开始记全部程序的那段，用服务自己的负载历史补上
func (h *loadHist) asWho(from, until int64) []whoRow {
	by := map[int64][]Usage{}
	for _, it := range allItems() {
		if x, ok := extOf(it.ID); ok && x.Device != nil || it.Kind == "docker" { // 其他机器的不算；容器已经算在 Docker 的虚拟机里
			continue
		}
		for _, r := range h.view(it.ID, "24h", from+daySpan).Rows {
			if r.T+whoStep > from && r.T < until {
				by[r.T] = append(by[r.T], Usage{ID: it.ID, Name: shortName(it), CPU: r1(max(float64(r.V[0]), 0)), GPU: r1(max(float64(r.V[1]), 0)), MB: int(max(r.V[2], 0))})
			}
		}
	}
	out := []whoRow{}
	for t, l := range by {
		out = append(out, whoRow{T: t, Part: true, Top: tops(l)})
	}
	slices.SortFunc(out, func(a, b whoRow) int { return int(a.T - b.T) })
	return out
}

func dayView(dev string, now int64) DayView {
	from := now - daySpan
	v := DayView{Now: now, Span: daySpan, Step: 120, WhoStep: whoStep, Rows: [][]float64{}}
	if x, ok := extOf(dev); ok && x.Device != nil {
		v.Step = whoStep
		for _, r := range loads.view(dev, "24h", now).Rows {
			mem := -1.0
			if r.V[2] >= 0 && x.Device.MemGB > 0 {
				mem = r1(min2f(float64(r.V[2])/1024/float64(x.Device.MemGB)*100, 100))
			}
			v.Rows = append(v.Rows, []float64{float64(r.T), r1(float64(r.V[0])), r1(float64(r.V[1])), mem, -1, -1, -1, -1, -1, -1, -1})
		}
	} else {
		for _, r := range hist.view("24h", 0).Rows {
			if r.T >= from {
				v.Rows = append(v.Rows, append([]float64{float64(r.T)}, r.Avg[:]...))
			}
		}
	}
	v.Who = whos.view(from)
	until := now + whoStep
	if len(v.Who) > 0 {
		until = v.Who[0].T
	}
	v.Who = append(loads.asWho(from, until), v.Who...)
	evs := eng.events.recent(eventMax)
	slices.Reverse(evs)
	v.Downs, v.Restarts = dayDowns(evs, from)
	return v
}

func registerDay(mux *http.ServeMux) {
	mux.HandleFunc("/api/day", func(w http.ResponseWriter, r *http.Request) {
		noStoreJSON(w, r, dayView(r.URL.Query().Get("dev"), time.Now().Unix()))
	})
}
