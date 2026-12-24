// 指标历史：1 秒 × 10 分钟（只在内存里），10 秒 × 1 小时、2 分钟 × 24 小时、15 分钟 × 7 天、3 小时 × 90 天（落盘 data/metrics.json）。
// 每格同时存平均和最高，拉长时间范围也不会把尖峰抹掉。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

var histKeys = []string{"cpu", "gpu", "mem", "hot", "sysW", "gpuW", "nin", "nout", "dr", "dw"}

const histN = 10

func histVals(l Live) [histN]float64 {
	return [histN]float64{l.CPU, l.GPU, l.Mem, l.Hot, l.SysW, l.GPUW, l.NetIn, l.NetOut, l.DiskR, l.DiskW}
}

type histRow struct {
	T   int64          `json:"t"` // 这一格的开始时间（秒）
	Avg [histN]float64 `json:"a"`
	Max [histN]float64 `json:"m"`
}

type tier struct {
	Step int64     `json:"step"`
	Keep int       `json:"-"`
	Rows []histRow `json:"rows"`

	cur histRow
	sum [histN]float64
	n   [histN]int
}

type History struct {
	mu    sync.Mutex
	tiers map[string]*tier
}

func newHistory() *History {
	return &History{tiers: map[string]*tier{"live": {Step: 1, Keep: 600}, "1h": {Step: 10, Keep: 360}, "24h": {Step: 120, Keep: 720}, "7d": {Step: 900, Keep: 672}, "90d": {Step: 10800, Keep: 720}}}
}

func (t *tier) add(at int64, v [histN]float64) {
	slot := at / t.Step * t.Step
	if slot != t.cur.T {
		t.flush()
		t.cur = histRow{T: slot}
		for i := range v {
			t.cur.Avg[i], t.cur.Max[i] = -1, -1
		}
		t.sum, t.n = [histN]float64{}, [histN]int{}
	}
	for i, x := range v {
		if x < 0 { // -1 是没读到，不能拉低平均
			continue
		}
		t.sum[i] += x
		t.n[i]++
		t.cur.Avg[i] = r1(t.sum[i] / float64(t.n[i]))
		t.cur.Max[i] = max(t.cur.Max[i], x)
	}
}

func (t *tier) flush() {
	if t.cur.T == 0 {
		return
	}
	t.Rows = append(t.Rows, t.cur)
	if len(t.Rows) > t.Keep {
		t.Rows = append([]histRow(nil), t.Rows[len(t.Rows)-t.Keep:]...)
	}
}

func (h *History) add(l Live) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, t := range h.tiers {
		t.add(l.T/1000, histVals(l))
	}
}

type HistView struct {
	Range string    `json:"range"`
	Step  int64     `json:"step"`
	Span  int64     `json:"span"` // 整个范围的秒数
	Keys  []string  `json:"keys"`
	Rows  []histRow `json:"rows"`
}

// 含还没凑满的当前格；last>0 时只要最近这么多格
func (h *History) view(name string, last int) HistView {
	h.mu.Lock()
	defer h.mu.Unlock()
	t := h.tiers[name]
	if t == nil {
		name, t = "live", h.tiers["live"]
	}
	rows := append([]histRow{}, t.Rows...)
	if t.cur.T > 0 {
		rows = append(rows, t.cur)
	}
	if last > 0 && len(rows) > last {
		rows = rows[len(rows)-last:]
	}
	return HistView{name, t.Step, t.Step * int64(t.Keep), histKeys, rows}
}

func metricsFile() string { return filepath.Join(dataDir, "metrics.json") }

type histFile struct {
	Keys  []string             `json:"keys"`
	Tiers map[string][]histRow `json:"tiers"`
}

func (h *History) save(file string) {
	f := histFile{histKeys, map[string][]histRow{}}
	for _, name := range []string{"1h", "24h", "7d", "90d"} {
		f.Tiers[name] = h.view(name, 0).Rows
	}
	writeAtomic(file, f)
}

func (h *History) load(file string) {
	var f histFile
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &f) != nil || len(f.Keys) != histN {
		return
	}
	for i := range histKeys { // 字段改过就不接着用旧数据，免得张冠李戴
		if f.Keys[i] != histKeys[i] {
			return
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, rows := range f.Tiers {
		if t := h.tiers[name]; t != nil && len(t.Rows) == 0 {
			if len(rows) > t.Keep {
				rows = rows[len(rows)-t.Keep:]
			}
			t.Rows = rows
		}
	}
	if long := h.tiers["90d"]; len(long.Rows) == 0 { // 刚升级上来：先用 7 天的数据垫上，不从空白开始
		for _, r := range h.tiers["7d"].Rows {
			long.add(r.T, r.Avg)
			for i, x := range r.Max {
				long.cur.Max[i] = max(long.cur.Max[i], x)
			}
		}
	}
}

func writeAtomic(file string, v any) {
	b, err := json.Marshal(v)
	if err == nil && os.WriteFile(file+".tmp", b, 0o600) == nil {
		os.Rename(file+".tmp", file)
	}
}
