// 高峰记录：某项负载持续偏高时，当场记下是谁在用，事后打开页面也能查到原因。
// CPU/GPU/内存偏紧只记录；内存危急、明显降频、磁盘快满会发飞书（可静音，id 是 sys）。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Peak struct {
	ID    int64   `json:"id"`
	Kind  string  `json:"kind"`
	Name  string  `json:"name"`
	Start int64   `json:"start"`
	Last  int64   `json:"last"` // 最近一次仍偏高的时间
	End   int64   `json:"end"`  // 0 = 还在持续
	Max   float64 `json:"max"`
	Unit  string  `json:"unit"`
	Top   []Usage `json:"top"`
}

type peakRule struct {
	kind, name, unit string
	hold             int64 // 持续多少秒才算
	alert            bool
	val              func(Live, SysInfo) float64
	on               func(v float64) bool
	by               func(Usage) float64
}

func byCPU(u Usage) float64 { return u.CPU }
func byGPU(u Usage) float64 { return u.GPU }
func byMem(u Usage) float64 { return float64(u.MB) }

const diskLowGB = 20

var peakRules = []peakRule{
	{"cpu", "CPU 高负载", "%", 60, false, func(l Live, _ SysInfo) float64 { return l.CPU }, func(v float64) bool { return v >= 85 }, byCPU},  // i18n:ok
	{"gpu", "GPU 高负载", "%", 120, false, func(l Live, _ SysInfo) float64 { return l.GPU }, func(v float64) bool { return v >= 90 }, byGPU}, // i18n:ok
	{"mem", "内存偏紧", "%", 60, false, func(l Live, _ SysInfo) float64 { // i18n:ok
		if l.Press < 2 {
			return -1
		}
		return l.Mem
	}, func(v float64) bool { return v >= 0 }, byMem},
	{"memcrit", "内存严重不足", "%", 60, true, func(l Live, _ SysInfo) float64 { // i18n:ok
		if l.Press < 4 {
			return -1
		}
		return l.Mem
	}, func(v float64) bool { return v >= 0 }, byMem},
	{"heat", "过热降频", "°C", 120, true, func(l Live, _ SysInfo) float64 { // i18n:ok
		if l.Thermal < 2 {
			return -1
		}
		return l.Hot
	}, func(v float64) bool { return v >= 0 }, byCPU},
	{"disk", "磁盘空间不足", " GB", 60, true, func(_ Live, s SysInfo) float64 { // i18n:ok
		if s.Disk < 0 || s.DiskFree >= diskLowGB {
			return -1
		}
		return r1(s.DiskFree)
	}, func(v float64) bool { return v >= 0 }, nil},
}

const (
	peakKeep = 100
	peakCool = 60 // 回落这么久才算结束，避免在阈值附近来回跳
)

type peakLog struct {
	mu    sync.Mutex
	file  string
	items []Peak
	since map[string]int64 // 这一轮偏高从什么时候开始（还没到 hold）
	usage func() []Usage
	alert func(Peak)
}

var peaks = &peakLog{since: map[string]int64{}, usage: allUsage, alert: alertPeak}

func peaksFile() string { return filepath.Join(dataDir, "peaks.json") }

func (p *peakLog) load(file string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.file = file
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &p.items) != nil {
		return
	}
	for i := range p.items { // 上次退出时没结束的：刚重启就接着算（磁盘满了不会自己好，隔多久都算同一次），否则按最后一次看到的时间收尾
		if p.items[i].End == 0 && p.items[i].Kind != "disk" && time.Now().Unix()-p.items[i].Last > 600 {
			p.items[i].End = p.items[i].Last
		}
	}
}

func (p *peakLog) save() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.file != "" {
		writeAtomic(p.file, p.items)
	}
}

func topBy(all []Usage, by func(Usage) float64) []Usage {
	out := []Usage{}
	if by == nil {
		return out
	}
	sort.SliceStable(all, func(i, j int) bool { return by(all[i]) > by(all[j]) })
	for _, u := range all {
		if len(out) < 5 && by(u) > 0 {
			out = append(out, u)
		}
	}
	return out
}

func (p *peakLog) feed(l Live, s SysInfo) {
	now := l.T / 1000
	var fire []Peak
	p.mu.Lock()
	for _, r := range peakRules {
		var open *Peak
		for i := len(p.items) - 1; i >= 0; i-- {
			if p.items[i].Kind == r.kind && p.items[i].End == 0 {
				open = &p.items[i]
				break
			}
		}
		v := r.val(l, s)
		if r.on(v) {
			if open != nil {
				open.Last = now
				worse := v >= open.Max+5
				if r.kind == "disk" {
					worse = v < open.Max
				}
				if worse {
					open.Max, open.Top = v, topBy(p.usage(), r.by)
				} else if r.kind != "disk" && v > open.Max {
					open.Max = v
				}
				continue
			}
			if p.since[r.kind] == 0 {
				p.since[r.kind] = now
			}
			if now-p.since[r.kind] >= r.hold {
				pk := Peak{ID: time.Now().UnixNano() / 1000, Kind: r.kind, Name: r.name, Start: p.since[r.kind], Last: now, Max: v, Unit: r.unit, Top: topBy(p.usage(), r.by)}
				p.items = append(p.items, pk)
				if len(p.items) > peakKeep {
					p.items = append([]Peak(nil), p.items[len(p.items)-peakKeep:]...)
				}
				if r.alert {
					fire = append(fire, pk)
				}
			}
			continue
		}
		p.since[r.kind] = 0
		if open != nil && now-open.Last >= peakCool {
			open.End = open.Last
		}
	}
	p.mu.Unlock()
	if len(fire) > 0 { // 先存再告警，马上重启也不会重报
		p.save()
	}
	for _, x := range fire {
		p.alert(x)
	}
}

func (p *peakLog) list() []Peak {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []Peak{}
	for i := len(p.items) - 1; i >= 0; i-- {
		x := p.items[i]
		x.Name = tr(x.Name) // 存的是中文原名
		out = append(out, x)
	}
	return out
}

// 正在持续、严重到会告警的整机问题，首页大标题用
func (p *peakLog) active() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []string{}
	for _, r := range peakRules {
		for _, x := range p.items {
			if r.alert && x.Kind == r.kind && x.End == 0 {
				out = append(out, tr(r.name))
				break
			}
		}
	}
	return out
}

func alertPeak(p Peak) {
	if mutes.on("sys") {
		return
	}
	text := tr("当前 {0}{1}，已持续 {2} 分钟以上", fmt.Sprintf("%.0f", p.Max), p.Unit, max((p.Last-p.Start)/60, 1))
	if p.Kind == "disk" {
		text = tr("只剩 {0} GB", fmt.Sprintf("%.0f", p.Max))
	}
	for i, u := range p.Top {
		if i < 3 {
			text += "\n" + tr("• {0}：内存 {1}，CPU {2}%", u.Name, fmtMB(u.MB), fmt.Sprintf("%.0f", u.CPU))
		}
	}
	out.add(Outgoing{Kind: "note", Title: "🟠 Mac mini " + tr(p.Name), Color: "orange", Text: text})
}

// ---------- 告警静音 ----------

type muteStore struct {
	mu    sync.Mutex
	until map[string]int64
	ready bool
}

var mutes = &muteStore{until: map[string]int64{}}

func muteFile() string { return filepath.Join(dataDir, "mute.json") }

func (m *muteStore) loadLocked() {
	if !m.ready {
		m.ready = true
		if b, err := os.ReadFile(muteFile()); err == nil {
			_ = json.Unmarshal(b, &m.until)
		}
		if m.until == nil {
			m.until = map[string]int64{}
		}
	}
}

func (m *muteStore) get(id string) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked()
	if t := m.until[id]; t > time.Now().Unix() {
		return t
	}
	return 0
}

func (m *muteStore) on(id string) bool { return m.get(id) > 0 }

// hours <= 0 取消静音
func (m *muteStore) set(id string, hours int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked()
	delete(m.until, id)
	if hours > 0 {
		m.until[id] = time.Now().Add(time.Duration(hours) * time.Hour).Unix()
	}
	writeAtomic(muteFile(), m.until)
}
