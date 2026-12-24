// 用电：把整机功耗按时间累加成每天多少度，再按电价算钱。落盘 data/energy.json。
// 机器睡着或传感器读不到的时间不猜，只算真的读到的。
package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	powerKeep = 400 // 天
	powerShow = 30
)

type powerDay struct {
	Wh   float64 `json:"wh"`
	Secs float64 `json:"secs"` // 这一天有多久读到了功耗
}

type powerFile struct {
	Price float64              `json:"price"` // 每度多少钱；0 = 没填
	Unit  string               `json:"unit"`
	Total float64              `json:"total"` // 累计瓦时，只增不减，给 Home Assistant 的能源面板用
	Days  map[string]*powerDay `json:"days"`
}

type powerMeter struct {
	mu    sync.Mutex
	f     powerFile
	ready bool // 旧数据读进来之前不许存，免得盖掉
}

var meter = &powerMeter{f: powerFile{Unit: "¥", Days: map[string]*powerDay{}}}

var powerUnits = []string{"¥", "$", "€", "£", "HK$", "NT$", "₩"}

func powerPath() string { return filepath.Join(dataDir, "energy.json") }

func (m *powerMeter) add(at time.Time, secs, watts float64) {
	if watts <= 0 || secs <= 0 {
		return
	}
	k := at.Format("2006-01-02")
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.f.Days[k]
	if d == nil {
		d = &powerDay{}
		m.f.Days[k] = d
		old := at.AddDate(0, 0, -powerKeep).Format("2006-01-02")
		for x := range m.f.Days {
			if x < old {
				delete(m.f.Days, x)
			}
		}
	}
	wh := watts * secs / 3600
	d.Wh += wh
	d.Secs += secs
	m.f.Total += wh
}

func (m *powerMeter) load(file string, h *History) {
	defer func() {
		m.mu.Lock()
		m.ready = true
		m.mu.Unlock()
	}()
	b, err := os.ReadFile(file)
	if err == nil {
		var f powerFile
		if json.Unmarshal(b, &f) == nil && f.Days != nil {
			m.mu.Lock()
			m.f = f
			m.mu.Unlock()
			return
		}
		os.Rename(file, file+".bad") // 读不懂的留着，不能直接被新的盖掉
	}
	// 第一次用：从已有的功耗历史补。7 天内用 15 分钟一格的，更早的用 3 小时一格的
	i := slices.Index(histKeys, "sysW")
	week, long := h.view("7d", 0), h.view("90d", 0)
	from := int64(math.MaxInt64)
	if len(week.Rows) > 0 {
		from = week.Rows[0].T
	}
	now := time.Now().Unix()
	fill := func(v HistView, until int64) {
		sum, n := map[int64]float64{}, map[int64]float64{}
		for _, r := range v.Rows { // 重启会让同一格存两份，只能算一次
			if r.T+v.Step <= until && r.Avg[i] > 0 {
				sum[r.T] += r.Avg[i]
				n[r.T]++
			}
		}
		for t, s := range sum {
			m.add(time.Unix(t, 0), min2f(float64(v.Step), float64(now-t)), s/n[t]) // 最后一格可能还没过完
		}
	}
	fill(long, from)
	fill(week, math.MaxInt64)
}

func (m *powerMeter) save(file string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return
	}
	writeAtomic(file, m.f)
}

func (m *powerMeter) setPrice(price, unit string) error {
	v := 0.0
	if price = strings.TrimSpace(price); price != "" {
		var err error
		if v, err = strconv.ParseFloat(price, 64); err != nil || !(v >= 0 && v <= 100000) {
			return errors.New(tr("电价填数字，比如 0.56"))
		}
	}
	if !slices.Contains(powerUnits, unit) {
		return errors.New(tr("货币不对"))
	}
	m.mu.Lock()
	if !m.ready {
		m.mu.Unlock()
		return errors.New(tr("刚启动，稍等几秒再存"))
	}
	m.f.Price, m.f.Unit = v, unit
	m.mu.Unlock()
	m.save(powerPath())
	return nil
}

func (m *powerMeter) kwh() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return math.Round(m.f.Total) / 1000
}

type powerBar struct {
	D    string  `json:"d"`
	KWh  float64 `json:"kwh"`  // -1 = 没有记录
	Hour float64 `json:"hour"` // 记录了几小时
}

type powerView struct {
	Price float64    `json:"price"`
	Unit  string     `json:"unit"`
	Today float64    `json:"today"`
	Month float64    `json:"month"`
	Est   float64    `json:"est"` // 照最近 7 个完整的天算，30 天用多少；-1 = 还不够算
	Days  []powerBar `json:"days"`
}

func (m *powerMeter) view(now time.Time) powerView {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := powerView{Price: m.f.Price, Unit: m.f.Unit, Est: -1, Days: []powerBar{}}
	first := ""
	for k, d := range m.f.Days {
		if first == "" || k < first {
			first = k
		}
		if strings.HasPrefix(k, now.Format("2006-01")) {
			v.Month += d.Wh / 1000
		}
	}
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location()) // 用正午算日期，夏令时那天也不会跳错
	sum, n := 0.0, 0
	for i := powerShow - 1; i >= 0; i-- {
		k := noon.AddDate(0, 0, -i).Format("2006-01-02")
		b := powerBar{D: k, KWh: -1}
		if d := m.f.Days[k]; d != nil {
			b.KWh, b.Hour = d.Wh/1000, r1(d.Secs/3600)
			if i == 0 {
				v.Today = b.KWh
			}
		}
		if i >= 1 && i <= 7 && first != "" && k > first { // 今天和刚开始记的那天都不完整
			n++
			sum += max(b.KWh, 0)
		}
		v.Days = append(v.Days, b)
	}
	if n > 0 {
		v.Est = sum / float64(n) * 30
	}
	return v
}

func registerPower(mux *http.ServeMux) {
	mux.HandleFunc("/api/energy", func(w http.ResponseWriter, r *http.Request) { noStoreJSON(w, r, meter.view(time.Now())) })
}
