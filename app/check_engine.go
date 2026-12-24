package main

// 健康检查引擎：定时探测、历史记录（按小时汇总 + 最近 N 次）、连续失败告警（交给 link_notify.go 发）。

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Item struct {
	ID, Name, Group, Note string
	Kind                  string // http tcp launchd exit0 push，另见 privProbe
	Target                string
	Expect                int // http 期望状态码，0 表示 <500
	Every                 time.Duration
	Label                 string // launchd 标签（有就能看内存、日志、重启）
	LinkHost              string // 「打开」指向另一台机器时填它的地址
	LinkPort              int
	Page                  string
	Query                 *Query // 专用页面，见 page_config.go
	Cams                  *CamConf
	Subs                  *SubConf
	Traffic               *TrafConf
	Icon                  string
	NoRestart             bool
	Ext                   bool          // 通过 /api/v1 接入的
	Stale                 time.Duration // push：多久没上报算失联；0 = 3 分钟，-1 = 不限
	AlertAfter            int           // 连续失败几次才告警；0 = 2 次
	skipRecord            bool
}

type Result struct {
	T   int64  `json:"t"`
	OK  bool   `json:"ok"`
	MS  int    `json:"ms"`
	Err string `json:"err,omitempty"`
}

type Hist struct {
	Ring     []Result          `json:"ring"`
	Hours    map[string][2]int `json:"hours"` // "2006010215" -> [ok,total]
	LastPush int64             `json:"-"`
}

type Engine struct {
	mu       sync.Mutex
	H        map[string]*Hist
	fails    map[string]int
	since    map[string]int64 // 本轮连续失败从什么时候开始
	events   *EventLog
	alerted  map[string]bool
	started  time.Time
	hc       *http.Client
	histFile string
	watching map[string]bool
}

// 告警状态要落盘：故障期间控制台重启，才不会重复告警，恢复时也能发出通知
type alertState struct {
	Since int64 `json:"since"`
}

func alertsFile() string { return filepath.Join(dataDir, "alerts.json") }

const ringMax = 200

func newEngine() *Engine {
	e := &Engine{H: map[string]*Hist{}, fails: map[string]int{}, since: map[string]int64{}, alerted: map[string]bool{}, started: time.Now(),
		histFile: filepath.Join(dataDir, "history.json"), watching: map[string]bool{}}
	e.hc = &http.Client{Timeout: 6 * time.Second}
	if b, err := os.ReadFile(e.histFile); err == nil {
		_ = json.Unmarshal(b, &e.H)
	}
	for _, it := range allItems() {
		if e.H[it.ID] == nil {
			e.H[it.ID] = &Hist{Hours: map[string][2]int{}}
		}
		if e.H[it.ID].Hours == nil {
			e.H[it.ID].Hours = map[string][2]int{}
		}
	}
	st := map[string]alertState{}
	if b, err := os.ReadFile(alertsFile()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	for id, a := range st {
		e.alerted[id], e.since[id], e.fails[id] = true, a.Since, 2
	}
	e.events = newEventLog(filepath.Join(dataDir, "events.json"), e.H)
	return e
}

func (e *Engine) probe(it Item) (bool, int, string) {
	t0 := time.Now()
	ms := func() int { return max(1, int(time.Since(t0).Milliseconds())) }
	switch it.Kind {
	case "tcp":
		c, err := net.DialTimeout("tcp", it.Target, 4*time.Second)
		if err != nil {
			return false, ms(), tr("连不上 {0}", it.Target)
		}
		c.Close()
		return true, ms(), ""
	case "http":
		ok, msg := httpProbe(e.hc, it)
		return ok, ms(), msg
	case "launchd":
		if st, ok := launchdState()[it.Label]; ok && st.PID > 0 {
			return true, 0, ""
		}
		return false, 0, tr("进程没在运行")
	case "exit0":
		if st, ok := launchdState()[it.Label]; ok && st.Exit == "0" {
			return true, 0, ""
		} else if ok {
			return false, 0, tr("上次退出码 {0}", st.Exit)
		}
		return false, 0, tr("launchd 里没有这个任务")
	}
	if it.Kind == "cams" || it.Kind == "subs" || it.Kind == "traffic" {
		if err := pageProbe(it.Kind); err != nil {
			return false, ms(), shortErr(err)
		}
		return true, ms(), ""
	}
	if it.Kind == "docker" {
		return dock.probe(it)
	}
	if known, ok, msg := privProbe(it); known {
		return ok, ms(), msg
	}
	return false, 0, tr("未知检查类型")
}

func httpProbe(cl *http.Client, it Item) (bool, string) {
	r, err := cl.Get(it.Target)
	if err != nil { // 单次握手被重置/超时很常见，隔 2 秒重试 1 次，连续两次都失败才算失败
		time.Sleep(2 * time.Second)
		r, err = cl.Get(it.Target)
	}
	if err != nil {
		return false, shortErr(err)
	}
	io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	r.Body.Close()
	if it.Expect != 0 && r.StatusCode != it.Expect || it.Expect == 0 && r.StatusCode >= 500 {
		return false, fmt.Sprintf("HTTP %d", r.StatusCode)
	}
	return true, ""
}

func shortErr(err error) string {
	s := err.Error()
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return tr("超时")
	}
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	switch s {
	case "connection refused":
		return tr("对方拒绝连接，可能没在运行")
	case "no route to host":
		return tr("到不了这个地址")
	case "no such host":
		return tr("找不到这个域名")
	case "EOF", "connection reset by peer":
		return tr("对方中断了连接")
	}
	return s
}

// 返回好坏是不是和上一次不同（第一次也算）：没变就不用叫页面重取数据
func (e *Engine) record(it Item, ok bool, ms int, msg string) (changed bool) {
	now, need := time.Now(), 2
	if it.AlertAfter > 0 {
		need = it.AlertAfter
	}
	e.mu.Lock()
	h := e.hist(it.ID)
	changed = len(h.Ring) == 0 || h.Ring[len(h.Ring)-1].OK != ok
	h.Ring = append(h.Ring, Result{T: now.Unix(), OK: ok, MS: ms, Err: msg})
	if len(h.Ring) > ringMax {
		h.Ring = h.Ring[len(h.Ring)-ringMax:]
	}
	k := now.Format("2006010215")
	b := h.Hours[k]
	b[1]++
	if ok {
		b[0]++
	}
	h.Hours[k] = b
	var ev *Outgoing
	flip := false
	if !ok {
		if e.fails[it.ID] == 0 {
			e.since[it.ID] = now.Unix()
		}
		e.fails[it.ID]++
		if e.fails[it.ID] >= need && !e.alerted[it.ID] && !mutes.on(it.ID) {
			e.alerted[it.ID], flip = true, true
			ev = &Outgoing{Kind: "down", ID: it.ID, Name: it.Name, Text: msg + alertHint(it, msg), Since: e.since[it.ID]}
		}
	} else {
		if e.alerted[it.ID] {
			flip = true
			if !mutes.on(it.ID) {
				ev = &Outgoing{Kind: "up", ID: it.ID, Name: it.Name, Since: e.since[it.ID]}
			}
		}
		e.fails[it.ID], e.alerted[it.ID] = 0, false
	}
	fails, since := e.fails[it.ID], e.since[it.ID]
	if ev != nil { // 先进待发队列再改状态，中途断电宁可重发也不漏
		out.add(*ev)
	}
	if flip {
		e.saveAlertsLocked()
	}
	e.mu.Unlock()
	if ok {
		e.events.up(it, now.Unix())
	} else if fails >= need {
		e.events.down(it, since, msg)
	}
	return
}

func (e *Engine) saveAlertsLocked() {
	st := map[string]alertState{}
	for id, on := range e.alerted {
		if on {
			st[id] = alertState{e.since[id]}
		}
	}
	writeAtomic(alertsFile(), st)
}

// 取某个服务的历史，没有就建一个（动态接入的服务随时会来）。调用方持锁
func (e *Engine) hist(id string) *Hist {
	h := e.H[id]
	if h == nil {
		h = &Hist{}
		e.H[id] = h
	}
	if h.Hours == nil {
		h.Hours = map[string][2]int{}
	}
	return h
}

func (e *Engine) forget(id string) {
	e.events.forget(id)
	loads.forget(id)
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.H, id)
	delete(e.fails, id)
	delete(e.since, id)
	if e.alerted[id] {
		delete(e.alerted, id)
		e.saveAlertsLocked()
	}
}

func (e *Engine) touch(it Item) {
	e.mu.Lock()
	e.hist(it.ID).LastPush = time.Now().Unix()
	e.mu.Unlock()
}

// 定时检查一个服务。每轮都重新取配置，所以改了地址、改成自己上报、取消接入都会跟着变或停下
func (e *Engine) watch(id string) {
	e.mu.Lock()
	busy := e.watching[id]
	e.watching[id] = true
	e.mu.Unlock()
	if busy {
		return
	}
	go func() {
		for {
			it := itemByID(id)
			if it == nil || it.Kind == "push" {
				e.mu.Lock()
				delete(e.watching, id)
				e.mu.Unlock()
				return
			}
			ok, ms, msg := e.probe(*it)
			ring := e.snapshot(id)
			rest := ok && dock.idle(*it) && len(ring) > 0 && ring[len(ring)-1].OK
			if now := itemByID(id); !rest && now != nil && now.Kind == it.Kind { // 检查期间可能刚被删掉
				if e.record(*it, ok, ms, msg) { // 页面自己每 30 秒会取一次，延迟这类小变化等那时再更新
					hub.send("c", id)
				}
			}
			iv := it.Every
			if iv == 0 {
				iv = time.Minute
			}
			time.Sleep(iv)
		}
	}()
}

// 推送型：太久没收到就记一次失败
func (e *Engine) checkStale(now time.Time) {
	for _, it := range allItems() {
		limit := it.Stale
		if it.Kind != "push" || limit < 0 {
			continue
		}
		if limit == 0 {
			limit = 3 * time.Minute
		}
		e.mu.Lock()
		from := time.Unix(e.hist(it.ID).LastPush, 0)
		e.mu.Unlock()
		if x, ok := extOf(it.ID); ok {
			if x.Last > from.Unix() {
				from = time.Unix(x.Last, 0)
			}
			if x.active() { // 还在跑就多等一会儿，但卡死的最后还是要报
				limit = max(limit*2, 6*time.Hour)
			}
		}
		seen := from
		if from.Before(e.started) { // 控制台自己刚重启，从启动时算起
			from = e.started
		}
		if now.Sub(from) <= limit {
			continue
		}
		msg := tr("探针超过 3 分钟没有上报")
		if it.Ext {
			msg = tr("未按时上报，上次是 {0}", seen.Format("01-02 15:04"))
		}
		if e.record(it, false, 0, msg) {
			hub.send("c", it.ID)
		}
	}
}

func (e *Engine) run() {
	for _, it := range allItems() {
		if it.Kind != "push" {
			e.watch(it.ID)
		}
	}
	go func() {
		for now := range time.Tick(time.Minute) {
			e.checkStale(now)
			saveExts()
		}
	}()
	go func() {
		for range time.Tick(5 * time.Minute) { // 正常退出时会另存一次，这里只防断电
			e.save()
		}
	}()
	go out.loop()
	go heartbeatLoop()
}

func (e *Engine) push(id string, ok bool, msg string) bool {
	it := itemByID(id)
	if it == nil || it.Kind != "push" {
		return false
	}
	e.touch(*it)
	if e.record(*it, ok, 0, msg) {
		hub.send("c", id)
	}
	return true
}

func (e *Engine) save() {
	e.mu.Lock()
	cut := time.Now().AddDate(0, 0, -8).Format("2006010215")
	for _, h := range e.H {
		for k := range h.Hours {
			if k < cut {
				delete(h.Hours, k)
			}
		}
	}
	b, _ := json.Marshal(e.H)
	e.mu.Unlock()
	tmp := e.histFile + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, e.histFile)
	}
}

// 24 小时可用率；没有数据返回 -1
func (e *Engine) uptime(id string) float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	ok, tot := 0, 0
	for i := 0; i < 24; i++ {
		k := time.Now().Add(-time.Duration(i) * time.Hour).Format("2006010215")
		b := e.hist(id).Hours[k]
		ok, tot = ok+b[0], tot+b[1]
	}
	if tot == 0 {
		return -1
	}
	return float64(ok) * 100 / float64(tot)
}

func (e *Engine) snapshot(id string) []Result {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Result(nil), e.hist(id).Ring...)
}

// ---------- 飞书 ----------

type feishuCfg struct {
	AppID      string   `json:"app_id"`
	AppSecret  string   `json:"app_secret"`
	ReceiveIDs []string `json:"receive_ids"`
	ChatIDs    []string `json:"receive_chat_ids"` // 配了就只发这些群/会话（chat_id），忽略 receive_ids
}

var (
	fsMu     sync.Mutex
	fsToken  string
	fsExpire time.Time
)

func feishuPost(u string, hdr map[string]string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", u, bytes.NewReader(b))
	req.Header.Set("content-type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	r, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	d, _ := io.ReadAll(r.Body)
	return json.Unmarshal(d, out)
}

func feishuCard(title, color, text string) []byte {
	card, _ := json.Marshal(map[string]any{
		"config":   map[string]any{"wide_screen_mode": true},
		"header":   map[string]any{"title": map[string]any{"tag": "plain_text", "content": title}, "template": color},
		"elements": []any{map[string]any{"tag": "div", "text": map[string]any{"tag": "lark_md", "content": text}}},
	})
	return card
}

// 发送一张已经拼好的卡片；出站网络偶发抖动（EOF）时间隔 30 秒重试，最多 3 次
func sendFeishuCard(card []byte) error {
	var err error
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(30 * time.Second)
		}
		if err = sendFeishuCardOnce(card); err == nil {
			return nil
		}
	}
	return err
}

// 发送一张已经拼好的卡片（interactive 的 content JSON）给 feishu.json 里的所有接收人
func sendFeishuCardOnce(card []byte) error {
	b, err := os.ReadFile(filepath.Join(dataDir, "feishu.json"))
	if err != nil {
		return err
	}
	var c feishuCfg
	if err := json.Unmarshal(b, &c); err != nil || c.AppID == "" || (len(c.ReceiveIDs) == 0 && len(c.ChatIDs) == 0) {
		return errors.New(tr("feishu.json 无效"))
	}
	fsMu.Lock()
	if fsToken == "" || time.Now().After(fsExpire) {
		var r struct {
			Code   int    `json:"code"`
			Msg    string `json:"msg"`
			Token  string `json:"tenant_access_token"`
			Expire int    `json:"expire"`
		}
		if err := feishuPost("https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal", nil,
			map[string]string{"app_id": c.AppID, "app_secret": c.AppSecret}, &r); err != nil || r.Code != 0 {
			fsMu.Unlock()
			return errors.New(tr("取飞书 token 失败: {0} {1}", err, r.Msg))
		}
		fsToken, fsExpire = r.Token, time.Now().Add(time.Duration(max(r.Expire-300, 60))*time.Second)
	}
	tk := fsToken
	fsMu.Unlock()
	idType, ids := "open_id", c.ReceiveIDs
	if len(c.ChatIDs) > 0 {
		idType, ids = "chat_id", c.ChatIDs
	}
	var first error
	for _, id := range ids {
		var r struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		err := feishuPost("https://open.feishu.cn/open-apis/im/v1/messages?receive_id_type="+idType,
			map[string]string{"authorization": "Bearer " + tk},
			map[string]any{"receive_id": id, "msg_type": "interactive", "content": string(card)}, &r)
		if err == nil && r.Code != 0 {
			err = errors.New(tr("发送失败 code={0} {1}", r.Code, r.Msg))
		}
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}
