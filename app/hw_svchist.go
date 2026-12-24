// 每个服务的负载历史：1 分钟 × 2 小时（只在内存里）、5 分钟 × 24 小时、30 分钟 × 7 天（落盘 data/svcload.json）。
// 数据来自进程统计；统计不到的（不在这台机器上、没给 pid 或 label）用服务自己上报的 cpu / gpu / mem。
package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const loadN = 3 // cpu 占整机 %，gpu %，内存 MB；-1 = 没有

type loadRow struct {
	T int64
	V [loadN]float32
}

// 存成 [时间,cpu,gpu,内存]，比带字段名省一大半
func (r loadRow) MarshalJSON() ([]byte, error) {
	r1f := func(v float32) float64 { return math.Round(float64(v)*10) / 10 }
	return json.Marshal([]float64{float64(r.T), r1f(r.V[0]), r1f(r.V[1]), r1f(r.V[2])})
}

func (r *loadRow) UnmarshalJSON(b []byte) error {
	var a [loadN + 1]float64
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	r.T = int64(a[0])
	for i := range r.V {
		r.V[i] = float32(a[i+1])
	}
	return nil
}

var loadTiers = []struct {
	Name string
	Step int64
	Keep int
	Disk bool
}{{"1h", 60, 120, false}, {"24h", 300, 288, true}, {"7d", 1800, 336, true}}

type loadTier struct {
	rows []loadRow
	sum  [loadN]float64
	n    [loadN]int
	slot int64
}

func (t *loadTier) cur() (loadRow, bool) {
	r, any := loadRow{T: t.slot}, false
	for i := range r.V {
		r.V[i] = -1
		if t.n[i] > 0 {
			r.V[i], any = float32(t.sum[i]/float64(t.n[i])), true
		}
	}
	return r, any
}

type loadHist struct {
	mu sync.Mutex
	m  map[string]*[3]loadTier
}

var loads = &loadHist{m: map[string]*[3]loadTier{}}

func usageFile() string { return filepath.Join(dataDir, "svcload.json") }

func (h *loadHist) add(id string, at int64, v [loadN]float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ts := h.m[id]
	if ts == nil {
		ts = &[3]loadTier{}
		h.m[id] = ts
	}
	for i := range ts {
		t, d := &ts[i], loadTiers[i]
		if slot := at / d.Step * d.Step; slot != t.slot {
			if r, ok := t.cur(); ok {
				t.rows = append(t.rows, r)
			}
			if len(t.rows) > d.Keep {
				t.rows = append([]loadRow(nil), t.rows[len(t.rows)-d.Keep:]...)
			}
			t.slot, t.sum, t.n = slot, [loadN]float64{}, [loadN]int{}
		}
		for k, x := range v {
			if x >= 0 {
				t.sum[k] += x
				t.n[k]++
			}
		}
	}
}

type LoadView struct {
	Step int64     `json:"step"`
	Span int64     `json:"span"`
	Rows []loadRow `json:"rows"`
}

func (h *loadHist) view(id, name string, now int64) LoadView {
	i := 0
	for k, d := range loadTiers {
		if d.Name == name {
			i = k
		}
	}
	d := loadTiers[i]
	v := LoadView{d.Step, d.Step * int64(d.Keep), []loadRow{}}
	if i == 0 {
		v.Span = 3600
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	ts := h.m[id]
	if ts == nil {
		return v
	}
	for _, r := range ts[i].rows {
		if r.T >= now-v.Span {
			v.Rows = append(v.Rows, r)
		}
	}
	if r, ok := ts[i].cur(); ok && r.T >= now-v.Span {
		v.Rows = append(v.Rows, r)
	}
	return v
}

func (h *loadHist) forget(id string) {
	h.mu.Lock()
	delete(h.m, id)
	h.mu.Unlock()
}

func (h *loadHist) save(file string) {
	out := map[string]map[string][]loadRow{}
	h.mu.Lock()
	for id, ts := range h.m {
		o := map[string][]loadRow{}
		for i, d := range loadTiers {
			if d.Disk {
				rows := append([]loadRow{}, ts[i].rows...)
				if r, ok := ts[i].cur(); ok {
					rows = append(rows, r)
				}
				o[d.Name] = rows
			}
		}
		out[id] = o
	}
	h.mu.Unlock()
	writeAtomic(file, out)
}

func (h *loadHist) load(file string) {
	var in map[string]map[string][]loadRow
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &in) != nil {
		return
	}
	old := time.Now().Unix() - 8*86400
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, o := range in {
		if h.m[id] != nil {
			continue
		}
		ts := &[3]loadTier{}
		keep := false
		for i, d := range loadTiers {
			if rows := o[d.Name]; len(rows) > 0 {
				ts[i].rows = rows
				keep = keep || rows[len(rows)-1].T > old
			}
		}
		if keep { // 早就不在的服务不再留着
			h.m[id] = ts
		}
	}
}
