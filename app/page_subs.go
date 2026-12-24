// 订阅用量 /subs：读上游的 subscription-userinfo 响应头，还剩多少、什么时候到期。填了 mihomo 地址就再列出节点和延迟。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Source struct {
	Name string `json:"name"`
	UA   string `json:"ua,omitempty"`
	URL  string `json:"url"` // 里面有密钥，不下发到页面
}

type Quota struct {
	Up, Down, Total int64
	Expire          int64  // unix 秒，0 = 不限
	At              int64  // 最近一次成功获取
	Err             string // 最近一次失败原因（成功后清空）
}

// 扩展点：订阅由别的程序管时，私人部分换掉这些
var (
	subRead  = readSubs
	subWrite = writeSubs
	subFixed bool                                             // 页面上不能增删，只能换链接
	subAfter = func(names []string) { go clashUpdate(names) } // 刷新、换链接之后
	subBusy  = func() bool { return false }                   // 还在后台刷新
	subLast  = func() map[string]string { return nil }        // 每个订阅最近一次刷新的结果，含「拒绝」算失败
	subShare = func() []Addr { return []Addr{} }              // 合并后的分发地址
	subUpper = func(name string) string { return name }       // 在 mihomo 里叫什么
)

func subsFile() string { return filepath.Join(dataDir, "subs.json") }

func readSubs() []Source {
	var l []Source
	if b, err := os.ReadFile(subsFile()); err == nil {
		json.Unmarshal(b, &l)
	}
	return l
}

func writeSubs(l []Source) error {
	b, _ := json.MarshalIndent(l, "", " ")
	return writeFile600(subsFile(), b)
}

var (
	qMu    sync.Mutex
	quotas = map[string]*Quota{}
	subMu  sync.Mutex // 增删改一次只做一个
)

func quotaFile() string { return filepath.Join(dataDir, "subinfo.json") }

func loadQuotas() {
	b, err := os.ReadFile(quotaFile())
	if err != nil {
		return
	}
	qMu.Lock()
	defer qMu.Unlock()
	_ = json.Unmarshal(b, &quotas)
	if quotas == nil {
		quotas = map[string]*Quota{}
	}
}

func saveQuotas() {
	qMu.Lock()
	defer qMu.Unlock()
	writeAtomic(quotaFile(), quotas)
}

func getQuota(name string) Quota {
	qMu.Lock()
	defer qMu.Unlock()
	if q := quotas[name]; q != nil {
		return *q
	}
	return Quota{}
}

func parseUserinfo(h string) Quota {
	q := Quota{}
	for _, kv := range strings.Split(h, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
		if !ok {
			continue
		}
		f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64) // 有的上游给小数或科学计数
		if f < 0 || f > 1<<60 {
			f = 0
		}
		n := int64(f)
		switch strings.TrimSpace(k) {
		case "upload":
			q.Up = n
		case "download":
			q.Down = n
		case "total":
			q.Total = n
		case "expire":
			q.Expire = n
		}
	}
	return q
}

var subHC = &http.Client{Timeout: 20 * time.Second}

// 向上游要一次响应头。上游按 UA 发内容，先用配置里的，再换几个
func fetchQuota(s Source) error {
	uas, last := []string{"clash.meta", "ClashforWindows/0.19.23", "mihomo/1.19.32"}, ""
	if s.UA != "" {
		uas = append([]string{s.UA}, uas...)
	}
	for _, ua := range uas {
		req, err := http.NewRequest("GET", s.URL, nil)
		if err != nil {
			last = tr("链接格式不对")
			break
		}
		req.Header.Set("User-Agent", ua)
		r, err := subHC.Do(req)
		if err != nil {
			last = shortErr(err)
			continue
		}
		io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
		r.Body.Close()
		if r.StatusCode != 200 {
			last = fmt.Sprintf("HTTP %d", r.StatusCode)
			continue
		}
		h := r.Header.Get("Subscription-Userinfo")
		if h == "" {
			last = tr("上游没有返回用量信息")
			continue
		}
		q := parseUserinfo(h)
		q.At = time.Now().Unix()
		qMu.Lock()
		quotas[s.Name] = &q
		qMu.Unlock()
		saveQuotas()
		return nil
	}
	qMu.Lock()
	q := Quota{}
	if old := quotas[s.Name]; old != nil {
		q = *old
	}
	q.Err = last
	quotas[s.Name] = &q
	qMu.Unlock()
	saveQuotas()
	return errors.New(last)
}

// 并行刷新（name 为空刷全部），返回成功数
func refreshQuotas(name string) (ok, total int) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, s := range subRead() {
		if name != "" && s.Name != name {
			continue
		}
		total++
		wg.Add(1)
		go func(s Source) {
			defer wg.Done()
			if fetchQuota(s) == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}(s)
	}
	wg.Wait()
	return
}

func quotaLoop() {
	for {
		refreshQuotas("")
		navReset()
		time.Sleep(30 * time.Minute)
	}
}

func subsProbe() error {
	l, bad := subRead(), 0
	for _, s := range l {
		if getQuota(s.Name).Err != "" {
			bad++
		}
	}
	if len(l) > 0 && bad == len(l) {
		return errors.New(tr("所有订阅都拿不到用量"))
	}
	return nil
}

// ---------- 节点 ----------

type Node struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Rate  string `json:"rate"` // 流量倍率
	Alive bool   `json:"alive"`
	Delay int    `json:"delay"`
	Cls   string `json:"cls"`
}

func clashGet(base, secret, path string, v any) error {
	req, err := http.NewRequest("GET", strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	r, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(v)
}

// 让 mihomo 马上重新拉这几个订阅。名字和它配置里的 proxy-provider 一致才有用
func clashUpdate(names []string) {
	if subConf == nil || subConf.Clash == "" {
		return
	}
	for _, n := range names {
		req, err := http.NewRequest("PUT", strings.TrimRight(subConf.Clash, "/")+"/providers/proxies/"+url.PathEscape(subUpper(n)), nil)
		if err != nil {
			continue
		}
		if subConf.Secret != "" {
			req.Header.Set("Authorization", "Bearer "+subConf.Secret)
		}
		r, err := subHC.Do(req)
		if err != nil {
			log.Printf("provider update %s: %v", n, err)
			continue
		}
		r.Body.Close()
		log.Printf("provider update %s: %d", n, r.StatusCode)
	}
}

var rateRe = regexp.MustCompile(`[-\s]*流量倍率[:：]\s*([0-9.]+)`) // i18n:ok

func cleanNode(upper, name string) (string, string) {
	name = strings.TrimSuffix(strings.TrimSpace(name), " ["+upper+"]")
	rate := ""
	if m := rateRe.FindStringSubmatch(name); m != nil {
		rate = m[1]
		name = strings.TrimSpace(rateRe.ReplaceAllString(name, ""))
	}
	return name, rate
}

func subNodes(upper string) []Node {
	out := []Node{}
	if subConf == nil || subConf.Clash == "" {
		return out
	}
	var p struct {
		Proxies []struct {
			Name    string `json:"name"`
			Type    string `json:"type"`
			Alive   bool   `json:"alive"`
			History []struct {
				Delay int `json:"delay"`
			} `json:"history"`
		} `json:"proxies"`
	}
	if clashGet(subConf.Clash, subConf.Secret, "/providers/proxies/"+url.PathEscape(upper), &p) != nil {
		return out
	}
	for _, x := range p.Proxies {
		n := Node{Type: x.Type, Alive: x.Alive}
		n.Name, n.Rate = cleanNode(upper, x.Name)
		if k := len(x.History); k > 0 {
			n.Delay = x.History[k-1].Delay
		}
		switch {
		case !n.Alive || n.Delay == 0 || n.Delay >= 1000:
			n.Cls = "bad"
		case n.Delay < 400:
			n.Cls = "ok"
		default:
			n.Cls = "warn"
		}
		out = append(out, n)
	}
	// 快的在前，连不上的在最后
	key := func(n Node) int {
		if !n.Alive || n.Delay == 0 {
			return 1 << 30
		}
		return n.Delay
	}
	sort.SliceStable(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}

// ---------- 给页面的 ----------

type SubView struct {
	Name   string `json:"name"` // 表单里用
	Label  string `json:"label"`
	Mask   string `json:"mask"`
	At     int64  `json:"at"` // 用量是什么时候的；0 = 没拿到过
	Err    string `json:"err"`
	Left   string `json:"left"` // 空 = 不限量
	Total  string `json:"total"`
	Up     string `json:"up"`
	Down   string `json:"down"`
	Pct    int    `json:"pct"`
	Expire int64  `json:"expire"`
	Days   int    `json:"days"` // -1 = 不限期
	Level  string `json:"level"`
	Nodes  int    `json:"nodes"`
	Alive  int    `json:"alive"`
	Today  string `json:"today"` // 经代理用了多少；没开流量统计就是空
	Yday   string `json:"yday"`
	Last   string `json:"last"`
	Fail   bool   `json:"fail"` // 最近一次刷新节点没成功
}

func subLevel(usedPct, days int) string {
	switch {
	case usedPct >= 90 || days >= 0 && days <= 7:
		return "bad"
	case usedPct >= 75 || days >= 0 && days <= 30:
		return "warn"
	}
	return "ok"
}

func (v *SubView) quota(q Quota, now time.Time) {
	v.At, v.Err, v.Days, v.Level = q.At, q.Err, -1, "unk"
	if q.At == 0 {
		return
	}
	v.Up, v.Down = humanBytes(q.Up), humanBytes(q.Down)
	if q.Total > 0 {
		v.Total, v.Left = humanBytes(q.Total), humanBytes(max(q.Total-q.Up-q.Down, 0))
		if v.Pct = int(float64(q.Up+q.Down) * 100 / float64(q.Total)); v.Pct > 100 {
			v.Pct = 100
		}
	}
	if q.Expire > 0 {
		v.Expire, v.Days = q.Expire, max(int(time.Unix(q.Expire, 0).Sub(now).Hours()/24), 0)
	}
	v.Level = subLevel(v.Pct, v.Days)
}

func maskURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return "—"
	}
	return p.Hostname()
}

func subsView() []SubView {
	now, out := time.Now(), []SubView{}
	last := subLast()
	var today, yday map[string]int64
	if trafConf != nil {
		today, yday = subTotals(now.Format("2006-01-02")), subTotals(now.AddDate(0, 0, -1).Format("2006-01-02"))
	}
	src := subRead()
	out = make([]SubView, len(src))
	var wg sync.WaitGroup
	for i, s := range src {
		up := subUpper(s.Name)
		v := &out[i]
		*v = SubView{Name: s.Name, Label: up, Mask: maskURL(s.URL), Last: last[s.Name], Fail: strings.Contains(last[s.Name], "拒绝")} // i18n:ok
		v.quota(getQuota(s.Name), now)
		if trafConf != nil {
			v.Today, v.Yday = humanBytes(today[up]), humanBytes(yday[up])
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, n := range subNodes(up) {
				v.Nodes++
				if n.Alive {
					v.Alive++
				}
			}
		}()
	}
	wg.Wait()
	return out
}

// 侧栏上只说最要紧的那个
func subsNav() [2]string {
	best := SubView{}
	for _, s := range subRead() {
		v := SubView{Label: subUpper(s.Name)}
		v.quota(getQuota(s.Name), time.Now())
		if v.Level == "bad" && best.Level != "bad" || v.Level == "warn" && best.Level == "" {
			best = v
		}
	}
	switch {
	case best.Level == "":
		return [2]string{}
	case best.Pct >= 75:
		return [2]string{tr("{0} 剩 {1}", best.Label, best.Left), best.Level}
	}
	return [2]string{tr("{0} {1} 天到期", best.Label, best.Days), best.Level}
}

func checkSubURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || len(s) > 2000 || strings.ContainsAny(s, "\t\n\r ") {
		return "", errors.New(tr("链接要以 http:// 或 https:// 开头"))
	}
	return s, nil
}

func subIndex(l []Source, name string) int {
	return slices.IndexFunc(l, func(s Source) bool { return s.Name == name })
}

func subAdd(name, link string) (string, error) {
	if name = strings.TrimSpace(name); name == "" || len([]rune(name)) > 30 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errors.New(tr("名称要 1 到 30 个字"))
	}
	link, err := checkSubURL(link)
	if err != nil {
		return "", err
	}
	l := subRead()
	if subIndex(l, name) >= 0 {
		return "", errors.New(tr("已经有同名的订阅了"))
	}
	if len(l) >= 30 {
		return "", errors.New(tr("最多 30 个订阅"))
	}
	if err := subWrite(append(l, Source{Name: name, URL: link})); err != nil {
		return "", err
	}
	if err := fetchQuota(Source{Name: name, URL: link}); err != nil {
		return tr("已添加，但拿不到用量：{0}", err), nil
	}
	return tr("已添加 {0}", name), nil
}

func registerSubs(mux *http.ServeMux) {
	loadQuotas()
	mux.HandleFunc("/subs", func(w http.ResponseWriter, r *http.Request) {
		it := pageItem("/subs")
		if subConf == nil || it == nil {
			missing(w, tr("没有配置订阅"))
			return
		}
		render(w, "subs", view{Tab: "subs", Svc: it})
	})
	mux.HandleFunc("/api/subs", func(w http.ResponseWriter, r *http.Request) {
		if subConf == nil {
			http.NotFound(w, r)
			return
		}
		noStoreJSON(w, r, map[string]any{"subs": subsView(), "busy": subBusy(), "fixed": subFixed, "share": subShare()})
	})
	mux.HandleFunc("/api/subs/nodes", func(w http.ResponseWriter, r *http.Request) {
		if subConf == nil || subIndex(subRead(), r.URL.Query().Get("name")) < 0 {
			http.NotFound(w, r)
			return
		}
		noStoreJSON(w, r, map[string]any{"nodes": subNodes(subUpper(r.URL.Query().Get("name")))})
	})
	post := func(path string, f func(name string, r *http.Request) (string, error)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "POST only", 405)
				return
			}
			if subConf == nil {
				http.NotFound(w, r)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			subMu.Lock()
			defer subMu.Unlock()
			msg, err := f(r.FormValue("name"), r)
			navReset()
			if err != nil {
				msg = err.Error()
			}
			jsonOut(w, map[string]any{"ok": err == nil, "msg": msg})
		})
	}
	none := errors.New("404")
	find := func(name string) ([]Source, int, error) {
		l := subRead()
		i := subIndex(l, name)
		if i < 0 {
			return nil, 0, errors.New(tr("没有这个订阅"))
		}
		return l, i, nil
	}
	// 名字为空 = 全部
	post("/subs/refresh", func(name string, r *http.Request) (string, error) {
		names := []string{}
		for _, s := range subRead() {
			if name == "" || s.Name == name {
				names = append(names, s.Name)
			}
		}
		if len(names) == 0 {
			return "", errors.New(tr("没有这个订阅"))
		}
		ok, total := refreshQuotas(name)
		subAfter(names)
		if ok == 0 {
			return "", errors.New(tr("拿不到用量：{0}", getQuota(names[0]).Err))
		}
		if ok < total {
			return tr("更新了 {0} 个，{1} 个没拿到用量", ok, total-ok), nil
		}
		return tr("用量已更新"), nil
	})
	post("/subs/set", func(name string, r *http.Request) (string, error) {
		link, err := checkSubURL(r.FormValue("url"))
		if err != nil {
			return "", err
		}
		l, i, err := find(name)
		if err != nil {
			return "", err
		}
		l[i].URL = link
		if err := subWrite(l); err != nil {
			return "", err
		}
		err = fetchQuota(l[i])
		subAfter([]string{name})
		if err != nil {
			return tr("链接已换，但拿不到用量：{0}", err), nil
		}
		return tr("链接已换"), nil
	})
	post("/subs/add", func(name string, r *http.Request) (string, error) {
		if subFixed {
			return "", none
		}
		return subAdd(name, r.FormValue("url"))
	})
	post("/subs/delete", func(name string, r *http.Request) (string, error) {
		if subFixed {
			return "", none
		}
		l, i, err := find(name)
		if err != nil {
			return "", err
		}
		if err := subWrite(slices.Delete(l, i, i+1)); err != nil {
			return "", err
		}
		qMu.Lock()
		delete(quotas, name)
		qMu.Unlock()
		saveQuotas()
		return tr("已删除 {0}", name), nil
	})
}
