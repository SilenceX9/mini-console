// 通知：先写进待发队列（data/outbox.json）再发，断网或重启都不会丢，恢复后补发。
// 渠道在 data/notify.json：webhook、ntfy、telegram、feishu；老的 data/feishu.json 仍然有效。
package main

import (
	"bytes"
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
	"strings"
	"sync"
	"time"
)

type Channel struct {
	Type  string `json:"type"` // webhook ntfy telegram feishu
	URL   string `json:"url,omitempty"`
	Topic string `json:"topic,omitempty"`
	Token string `json:"token,omitempty"`
	Chat  string `json:"chat,omitempty"`
}

type notifyCfg struct {
	Channels  []Channel `json:"channels"`
	Heartbeat string    `json:"heartbeat,omitempty"` // 每分钟访问一次；这台机器自己挂了，由对方来告警
}

// 渠道的稳定标识：改了地址就算新渠道
func (c Channel) key() string {
	return strings.Join([]string{c.Type, c.URL, c.Topic, c.Chat}, "|")
}

func notifyFile() string { return filepath.Join(dataDir, "notify.json") }

var notifyMu sync.Mutex

func loadNotify() notifyCfg {
	notifyMu.Lock()
	defer notifyMu.Unlock()
	var c notifyCfg
	if b, err := os.ReadFile(notifyFile()); err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			log.Print(tr("notify.json 无效：{0}", err))
		}
	}
	if _, err := os.Stat(filepath.Join(dataDir, "feishu.json")); err == nil && !slices.ContainsFunc(c.Channels, func(x Channel) bool { return x.Type == "feishu" }) {
		c.Channels = append(c.Channels, Channel{Type: "feishu"})
	}
	return c
}

// ---------- 待发队列 ----------

type Outgoing struct {
	Kind  string   `json:"kind"` // down up note
	ID    string   `json:"id,omitempty"`
	Name  string   `json:"name,omitempty"`
	Text  string   `json:"text"`
	Title string   `json:"title,omitempty"` // note 用
	Color string   `json:"color,omitempty"`
	At    int64    `json:"at"`
	Since int64    `json:"since,omitempty"` // 故障从什么时候开始
	Left  []string `json:"left"`            // 还没送到的渠道
}

const (
	alertGather = 5 * time.Second // 这么久内的告警合并成一条
	outboxMax   = 200
	outboxKeep  = 72 * time.Hour
)

type outbox struct {
	mu    sync.Mutex
	file  string
	list  []*Outgoing
	wait  map[string]time.Duration // 渠道失败后的等待
	next  map[string]time.Time
	kick  chan struct{}
	chans func() []Channel
	send  func(Channel, Message) error
}

type Message struct {
	Title, Text, Color string
	At                 int64
}

var out = newOutbox("")

func newOutbox(file string) *outbox {
	o := &outbox{file: file, wait: map[string]time.Duration{}, next: map[string]time.Time{}, kick: make(chan struct{}, 1),
		chans: func() []Channel { return loadNotify().Channels }, send: sendTo}
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &o.list)
	}
	return o
}

func (o *outbox) saveLocked() {
	if o.file != "" {
		writeAtomic(o.file, o.list)
	}
}

func (o *outbox) add(m Outgoing) {
	if m.At == 0 {
		m.At = time.Now().Unix()
	}
	m.Left = []string{}
	for _, c := range o.chans() {
		m.Left = append(m.Left, c.key())
	}
	if len(m.Left) == 0 {
		log.Print(tr("没有配置通知渠道，未发送：{0}{1}", m.Name, m.Title))
		return
	}
	o.mu.Lock()
	o.list = append(o.list, &m)
	if len(o.list) > outboxMax {
		o.list = o.list[len(o.list)-outboxMax:]
	}
	o.saveLocked()
	o.mu.Unlock()
	select {
	case o.kick <- struct{}{}:
	default:
	}
}

func (o *outbox) loop() {
	for {
		o.flush(time.Now())
		select {
		case <-o.kick:
			time.Sleep(alertGather + 200*time.Millisecond)
		case <-time.After(15 * time.Second):
		}
	}
}

func (o *outbox) flush(now time.Time) {
	for _, c := range o.chans() {
		k := c.key()
		o.mu.Lock()
		var due []*Outgoing
		for _, m := range o.list {
			if slices.Contains(m.Left, k) && now.Sub(time.Unix(m.At, 0)) >= alertGather {
				due = append(due, m)
			}
		}
		hold := now.Before(o.next[k])
		o.mu.Unlock()
		if len(due) == 0 || hold {
			continue
		}
		for _, b := range bundle(due, now) {
			err := o.send(c, b.msg)
			o.mu.Lock()
			if err != nil {
				o.wait[k] = min2d(max(o.wait[k]*2, 30*time.Second), 10*time.Minute)
				o.next[k] = now.Add(o.wait[k])
				log.Print(tr("告警发送失败（{0}），{1}后重试：{2}（{3}）", c.Type, o.wait[k], err, b.msg.Title))
				o.mu.Unlock()
				break
			}
			delete(o.wait, k)
			delete(o.next, k)
			for _, m := range b.from {
				m.Left = slices.DeleteFunc(m.Left, func(s string) bool { return s == k })
			}
			o.saveLocked()
			o.mu.Unlock()
			log.Print(tr("告警已发送（{0}）: {1}", c.Type, b.msg.Title))
		}
	}
	// 送完的、渠道已经删掉的、放太久的清掉
	live := map[string]bool{}
	for _, c := range o.chans() {
		live[c.key()] = true
	}
	o.mu.Lock()
	n := len(o.list)
	o.list = slices.DeleteFunc(o.list, func(m *Outgoing) bool {
		m.Left = slices.DeleteFunc(m.Left, func(s string) bool { return !live[s] })
		return len(m.Left) == 0 || now.Sub(time.Unix(m.At, 0)) > outboxKeep
	})
	if len(o.list) != n {
		o.saveLocked()
	}
	o.mu.Unlock()
}

func min2d(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

type bundled struct {
	msg  Message
	from []*Outgoing
}

func spanText(sec int64) string {
	switch {
	case sec < 60:
		return tr("{0} 秒", max(sec, 1))
	case sec < 3600:
		return tr("{0} 分钟", (sec+30)/60)
	case sec < 86400:
		return tr("{0} 小时", strings.TrimSuffix(fmt.Sprintf("%.1f", float64(sec)/3600), ".0"))
	}
	return tr("{0} 天", strings.TrimSuffix(fmt.Sprintf("%.1f", float64(sec)/86400), ".0"))
}

// 服务的故障和恢复合成一条；同一个服务只说最后的结果。普通提醒各发各的
func bundle(due []*Outgoing, now time.Time) []bundled {
	var outs []bundled
	var al []*Outgoing
	last := map[string]*Outgoing{}
	var order []string
	for _, m := range due {
		if m.Kind == "note" {
			text := m.Text
			if now.Sub(time.Unix(m.At, 0)) > 2*time.Minute {
				text += "\n\n" + tr("补发，发生在 {0}", time.Unix(m.At, 0).Format("01-02 15:04"))
			}
			outs = append(outs, bundled{Message{m.Title, text, m.Color, m.At}, []*Outgoing{m}})
			continue
		}
		al = append(al, m)
		if last[m.ID] == nil {
			order = append(order, m.ID)
		}
		last[m.ID] = m
	}
	if len(al) == 0 {
		return outs
	}
	var down, up []string
	late := now.Sub(time.Unix(al[0].At, 0)) > 2*time.Minute
	for _, id := range order {
		m := last[id]
		l := "• **" + m.Name + "**"
		if m.Kind == "down" {
			if m.Text != "" {
				l = tr("{0}：{1}", l, m.Text)
			}
			if late && m.Since > 0 {
				l += tr("（{0} 起）", time.Unix(m.Since, 0).Format("01-02 15:04"))
			}
			down = append(down, l)
			continue
		}
		if m.Since > 0 {
			l += tr("：中断 {0}", spanText(m.At-m.Since))
			if late {
				l += tr("，{0} 恢复", time.Unix(m.At, 0).Format("01-02 15:04"))
			}
		}
		up = append(up, l)
	}
	msg := Message{Color: "green", At: now.Unix()}
	var parts []string
	if len(down) > 0 {
		msg.Title, msg.Color = tr("🔴 {0} 个服务异常", len(down)), "red"
		parts = append(parts, tr("**故障**")+"\n"+strings.Join(down, "\n"))
	}
	if len(up) > 0 {
		if msg.Title == "" {
			msg.Title = tr("✅ {0} 个服务已恢复", len(up))
		}
		parts = append(parts, tr("**已恢复**")+"\n"+strings.Join(up, "\n"))
	}
	if late {
		parts = append(parts, tr("之前没发出去，这是补发"))
	}
	msg.Text = strings.Join(append(parts, tr("时间 {0}", now.Format("2006-01-02 15:04:05"))), "\n\n")
	return append(outs, bundled{msg, al})
}

// ---------- 各渠道 ----------

var reMDLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)

func plain(s string) string {
	return strings.ReplaceAll(reMDLink.ReplaceAllString(s, "$1 $2"), "**", "")
}

func validChannel(c Channel) error {
	web := func(s string) bool {
		u, err := url.Parse(s)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
	}
	switch c.Type {
	case "webhook":
		if !web(c.URL) {
			return errors.New(tr("地址要以 http:// 或 https:// 开头"))
		}
	case "ntfy":
		if c.Topic == "" {
			return errors.New(tr("要填主题名"))
		}
		if c.URL != "" && !web(c.URL) {
			return errors.New(tr("服务器地址要以 http:// 或 https:// 开头"))
		}
	case "telegram":
		if c.Token == "" || c.Chat == "" {
			return errors.New(tr("要填机器人令牌和会话 ID"))
		}
	case "feishu":
	default:
		return errors.New(tr("不支持这种渠道"))
	}
	return nil
}

func sendTo(c Channel, m Message) error {
	switch c.Type {
	case "feishu":
		return sendFeishuCardOnce(feishuCard(m.Title, m.Color, m.Text))
	case "ntfy":
		base := strings.TrimRight(c.URL, "/")
		if base == "" {
			base = "https://ntfy.sh"
		}
		pr := 3
		if m.Color == "red" {
			pr = 4
		}
		return postNote(base, c.Token, map[string]any{"topic": c.Topic, "title": m.Title, "message": plain(m.Text), "priority": pr})
	case "telegram":
		err := postNote("https://api.telegram.org/bot"+c.Token+"/sendMessage", "", map[string]any{"chat_id": c.Chat, "text": m.Title + "\n\n" + plain(m.Text)})
		if err != nil { // 报错里会带上完整地址，别把令牌写进日志
			return errors.New(strings.ReplaceAll(err.Error(), c.Token, "…"))
		}
		return nil
	case "webhook":
		level := map[string]string{"red": "down", "green": "up", "orange": "warn"}[m.Color]
		if level == "" {
			level = "info"
		}
		return postNote(c.URL, c.Token, map[string]any{"title": m.Title, "text": plain(m.Text), "level": level, "time": m.At})
	}
	return errors.New(tr("不支持的渠道 {0}", c.Type))
}

func postNote(u, token string, body any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode >= 300 {
		d, _ := io.ReadAll(io.LimitReader(r.Body, 300))
		return fmt.Errorf("HTTP %d %s", r.StatusCode, cut(string(d), 200))
	}
	return nil
}

func heartbeatLoop() {
	bad := false
	for {
		if u := loadNotify().Heartbeat; u != "" {
			r, err := hc.Get(u)
			if err == nil {
				r.Body.Close()
				if r.StatusCode >= 300 {
					err = fmt.Errorf("HTTP %d", r.StatusCode)
				}
			}
			if (err != nil) != bad {
				if bad = err != nil; bad {
					log.Print(tr("心跳没报上去：{0}", shortErr(err)))
				} else {
					log.Print(tr("心跳已恢复"))
				}
			}
		}
		time.Sleep(time.Minute)
	}
}
