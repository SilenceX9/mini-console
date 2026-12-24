// 流量统计 /traffic：每 5 秒读一次 mihomo / Clash 的连接，按 订阅 × 域名 × 来源设备 累加，每天一个文件。
// 直连不计入主要数字，只在页面底部折叠展示。连接在两次读取之间开了又关的会漏掉，小连接偏低。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Row2 struct {
	Up    int64 `json:"up"`
	Down  int64 `json:"down"`
	Conns int64 `json:"conns"`
}

// 键：订阅 \t 域名 \t 来源 IP
type Day struct {
	Date string           `json:"date"`
	Rows map[string]*Row2 `json:"rows"`
}

func trafDir() string {
	if trafConf != nil && trafConf.Dir != "" {
		return trafConf.Dir
	}
	return filepath.Join(dataDir, "traffic")
}

func dayPath(date string) string { return filepath.Join(trafDir(), date+".json") }

func readDay(date string) *Day {
	d := &Day{Date: date}
	if b, err := os.ReadFile(dayPath(date)); err == nil {
		_ = json.Unmarshal(b, d)
	}
	if d.Rows == nil {
		d.Rows = map[string]*Row2{}
	}
	return d
}

// 过去的日子不会再变，留在内存里；返回的内容只读
var dayCache struct {
	sync.Mutex
	m map[string]cachedDay
}

type cachedDay struct {
	mod time.Time
	d   *Day
}

func loadDay(date string) *Day {
	fi, err := os.Stat(dayPath(date))
	if err != nil {
		return &Day{Date: date, Rows: map[string]*Row2{}}
	}
	dayCache.Lock()
	defer dayCache.Unlock()
	if c, ok := dayCache.m[dayPath(date)]; ok && c.mod.Equal(fi.ModTime()) {
		return c.d
	}
	if dayCache.m == nil || len(dayCache.m) > 40 {
		dayCache.m = map[string]cachedDay{}
	}
	d := readDay(date)
	dayCache.m[dayPath(date)] = cachedDay{fi.ModTime(), d}
	return d
}

// ---------- 采集 ----------

const trafKeep = 90 // 天

type conn struct {
	ID       string   `json:"id"`
	Upload   int64    `json:"upload"`
	Download int64    `json:"download"`
	Chains   []string `json:"chains"` // 第一个是真正出去的节点
	Metadata struct {
		Host      string `json:"host"`
		SniffHost string `json:"sniffHost"`
		DstIP     string `json:"destinationIP"`
		SrcIP     string `json:"sourceIP"`
	} `json:"metadata"`
}

type trafMeter struct {
	mu    sync.Mutex
	day   *Day
	last  map[string][2]int64
	ready bool // 重启后第一轮只记基线，避免重复统计
	nodes map[string]string
	ok    time.Time
	err   error
}

var meterTraffic = &trafMeter{}

func (c conn) sub(nodes map[string]string) string {
	for _, n := range c.Chains {
		if s := nodes[n]; s != "" {
			return s
		}
	}
	if len(c.Chains) == 0 {
		return "DIRECT"
	}
	return c.Chains[0] // 不在订阅里的节点用它自己的名字，直连就是 DIRECT
}

func (m *trafMeter) feed(list []conn, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if date := now.Format("2006-01-02"); m.day == nil || m.day.Date != date {
		if m.day != nil {
			m.write()
		}
		m.day = readDay(date)
	}
	cur := make(map[string][2]int64, len(list))
	for _, c := range list {
		cur[c.ID] = [2]int64{c.Upload, c.Download}
		if !m.ready {
			continue
		}
		p, seen := m.last[c.ID]
		up, down := c.Upload-p[0], c.Download-p[1]
		if up < 0 || down < 0 {
			up, down = 0, 0
		}
		sub := c.sub(m.nodes)
		if strings.HasPrefix(sub, "REJECT") || seen && up == 0 && down == 0 {
			continue
		}
		host := c.Metadata.Host
		if host == "" {
			host = c.Metadata.SniffHost
		}
		if host == "" {
			host = c.Metadata.DstIP
		}
		k := strings.ReplaceAll(sub, "\t", " ") + "\t" + strings.ToLower(strings.ReplaceAll(host, "\t", " ")) + "\t" + c.Metadata.SrcIP
		r := m.day.Rows[k]
		if r == nil {
			r = &Row2{}
			m.day.Rows[k] = r
		}
		r.Up, r.Down = r.Up+up, r.Down+down
		if !seen {
			r.Conns++
		}
	}
	m.last, m.ready = cur, true
}

func (m *trafMeter) write() {
	if m.day != nil && len(m.day.Rows) > 0 {
		writeAtomic(dayPath(m.day.Date), m.day)
	}
}

func (m *trafMeter) save() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.write()
}

func (m *trafMeter) probe() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	if !m.ok.IsZero() && time.Since(m.ok) > time.Minute {
		return errors.New(tr("超过 1 分钟没读到连接"))
	}
	return nil
}

// 节点属于哪个订阅；写在配置文件里的节点不属于任何订阅
func providerNodes(c *TrafConf) map[string]string {
	var p struct {
		Providers map[string]struct {
			Vehicle string                  `json:"vehicleType"`
			Proxies []struct{ Name string } `json:"proxies"`
		} `json:"providers"`
	}
	if clashGet(c.Clash, c.Secret, "/providers/proxies", &p) != nil {
		return nil
	}
	m := map[string]string{}
	for name, x := range p.Providers {
		if x.Vehicle == "Compatible" || name == "default" {
			continue
		}
		for _, n := range x.Proxies {
			m[n.Name] = name
		}
	}
	return m
}

func (m *trafMeter) loop() {
	os.MkdirAll(trafDir(), 0o700)
	var nodesAt, savedAt time.Time
	day := ""
	for ; ; time.Sleep(5 * time.Second) {
		now := time.Now()
		if now.Sub(nodesAt) > 10*time.Minute {
			if n := providerNodes(trafConf); n != nil {
				m.mu.Lock()
				m.nodes = n
				m.mu.Unlock()
				nodesAt = now
			}
		}
		var r struct {
			Connections []conn `json:"connections"`
		}
		err := clashGet(trafConf.Clash, trafConf.Secret, "/connections", &r)
		m.mu.Lock()
		if m.err = err; err != nil {
			m.ready = false // 它重启过的话计数会清零，重新记基线
		} else {
			m.ok = now
		}
		m.mu.Unlock()
		if err != nil {
			continue
		}
		m.feed(r.Connections, now)
		if now.Sub(savedAt) > 30*time.Second {
			m.save()
			savedAt = now
		}
		if d := now.Format("2006-01-02"); d != day {
			day = d
			pruneDays(now)
		}
	}
}

func dayFiles() []string {
	files, _ := filepath.Glob(filepath.Join(trafDir(), "????-??-??.json"))
	out := []string{}
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	sort.Strings(out)
	return out
}

func pruneDays(now time.Time) {
	old := now.AddDate(0, 0, -trafKeep).Format("2006-01-02")
	for _, d := range dayFiles() {
		if d < old {
			os.Remove(dayPath(d))
		}
	}
}

// ---------- 汇总 ----------

func humanBytes(b int64) string {
	switch {
	case b >= 1<<40:
		return fmt.Sprintf("%.2f TB", float64(b)/(1<<40))
	case b >= 100<<30:
		return fmt.Sprintf("%.0f GB", float64(b)/(1<<30))
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

// 合并成主域名：a.b.example.com → example.com
func group2(h string) string {
	if strings.Trim(h, "0123456789.:") == "" || strings.Contains(h, ":") || strings.Count(h, ".") < 1 {
		return h
	}
	p := strings.Split(h, ".")
	if len(p) >= 3 {
		sl := p[len(p)-2]
		if (sl == "com" || sl == "co" || sl == "net" || sl == "org" || sl == "gov") && len(p[len(p)-1]) == 2 {
			return strings.Join(p[len(p)-3:], ".")
		}
	}
	return strings.Join(p[len(p)-2:], ".")
}

const srcSelf = "-" // 代理自己发出的，比如查域名

// 来源 IP → 设备。同一台设备常有好几个地址，在 devices 里写同一个名字就归成一台
func srcKey(ip string) string {
	if trafConf != nil {
		if n := trafConf.Devices[ip]; n != "" {
			return n
		}
		for k, n := range trafConf.Devices {
			if p, ok := strings.CutSuffix(k, "*"); ok && p != "" && strings.HasPrefix(ip, p) {
				return n
			}
		}
	}
	switch {
	case ip == "":
		return srcSelf
	case ip == "127.0.0.1" || ip == "::1" || strings.HasPrefix(ip, "198.18."):
		return cfg.Name
	}
	return ip
}

type Agg struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Known bool   `json:"known"` // 有名字的设备
	Total string `json:"total"`
	Pct   int    `json:"pct"`   // 占最大那个的百分比，画长条用
	Share int    `json:"share"` // 占合计
	b     int64
}

func ranked(m map[string]int64, n int) []Agg {
	l, sum := []Agg{}, int64(0)
	for k, b := range m {
		if b > 0 {
			l = append(l, Agg{Key: k, Label: k, b: b, Total: humanBytes(b)})
			sum += b
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].b > l[j].b || l[i].b == l[j].b && l[i].Key < l[j].Key })
	if n > 0 && len(l) > n {
		l = l[:n]
	}
	for i := range l {
		l[i].Pct, l[i].Share = int(l[i].b*100/l[0].b), int(l[i].b*100/sum)
	}
	return l
}

type TrendBar struct {
	Date  string `json:"date"`
	Total string `json:"total"`
	Pct   int    `json:"pct"`
}

type TrafficView struct {
	Date        string     `json:"date"`
	Total       string     `json:"total"`
	Up          string     `json:"up"`
	Down        string     `json:"down"`
	Conns       int64      `json:"conns"`
	All         string     `json:"all"` // 不管筛选，这一天的合计
	Subs        []Agg      `json:"subs"`
	Devs        []Agg      `json:"devs"`
	Hosts       []Agg      `json:"hosts"`
	More        int        `json:"more"` // 没列出来的域名数
	DirectTotal string     `json:"directTotal"`
	Direct      []Agg      `json:"direct"`
	Trend       []TrendBar `json:"trend"`
}

// 一天里经代理的总字节数；src、sub 为空表示不限
func proxyTotal(d *Day, src, sub string) int64 {
	var t int64
	for k, r := range d.Rows {
		p := strings.SplitN(k, "\t", 3)
		if len(p) == 3 && p[0] != "DIRECT" && (sub == "" || p[0] == sub) && (src == "" || srcKey(p[2]) == src) {
			t += r.Up + r.Down
		}
	}
	return t
}

func trafficFor(date string, grp bool, src, sub string) TrafficView {
	subs, devs, hosts, direct := map[string]int64{}, map[string]int64{}, map[string]int64{}, map[string]int64{}
	var up, down, conns, all, dsum int64
	for k, r := range loadDay(date).Rows {
		p := strings.SplitN(k, "\t", 3)
		if len(p) < 3 {
			continue
		}
		host, dev, b := p[1], srcKey(p[2]), r.Up+r.Down
		if grp {
			host = group2(host)
		}
		if p[0] == "DIRECT" {
			if src == "" || dev == src {
				direct[host] += b
				dsum += b
			}
			continue
		}
		all += b
		subs[p[0]] += b
		devs[dev] += b
		if src != "" && dev != src || sub != "" && p[0] != sub {
			continue
		}
		up, down, conns = up+r.Up, down+r.Down, conns+r.Conns
		hosts[host] += b
	}
	v := TrafficView{Date: date, Total: humanBytes(up + down), Up: humanBytes(up), Down: humanBytes(down), Conns: conns, All: humanBytes(all),
		Subs: ranked(subs, 0), Devs: ranked(devs, 30), Hosts: ranked(hosts, 100), Trend: []TrendBar{}, Direct: ranked(direct, 15)}
	v.More = max(len(hosts)-100, 0)
	if dsum > 0 {
		v.DirectTotal = humanBytes(dsum)
	}
	for i := range v.Devs {
		d := &v.Devs[i]
		if d.Key == srcSelf {
			d.Label = tr("代理自己")
		}
		d.Known = d.Key != srcSelf && !strings.ContainsAny(d.Key, ":") && strings.Trim(d.Key, "0123456789.") != ""
	}
	dates := dayFiles()
	if len(dates) > 14 {
		dates = dates[len(dates)-14:]
	}
	var top int64 = 1
	n := make([]int64, len(dates))
	for i, d := range dates {
		n[i] = proxyTotal(loadDay(d), src, sub)
		top = max(top, n[i])
	}
	for i, d := range dates {
		v.Trend = append(v.Trend, TrendBar{d, humanBytes(n[i]), int(n[i] * 100 / top)})
	}
	return v
}

func subTotals(date string) map[string]int64 {
	m := map[string]int64{}
	for k, r := range loadDay(date).Rows {
		m[strings.SplitN(k, "\t", 2)[0]] += r.Up + r.Down
	}
	return m
}

func registerTraffic(mux *http.ServeMux) {
	mux.HandleFunc("/traffic", func(w http.ResponseWriter, r *http.Request) {
		it := pageItem("/traffic")
		if trafConf == nil || it == nil {
			missing(w, tr("没有配置流量统计"))
			return
		}
		render(w, "traffic", view{Tab: "traffic", Svc: it})
	})
	mux.HandleFunc("/api/traffic", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		date := q.Get("date")
		if date == "" {
			date = time.Now().Format("2006-01-02")
		}
		if _, err := time.Parse("2006-01-02", date); err != nil || trafConf == nil {
			http.Error(w, tr("参数不对"), 400)
			return
		}
		noStoreJSON(w, r, trafficFor(date, q.Get("group") == "1", q.Get("src"), q.Get("sub")))
	})
}
