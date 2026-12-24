// 事件时间线：服务异常（连续 2 次失败，和飞书告警一致）、恢复、手动重启。落盘 data/events.json，保留最近 200 条。
package main

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

type Event struct {
	Seq  int64  `json:"seq"`
	T    int64  `json:"t"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // down up restart note
	Msg  string `json:"msg,omitempty"`
	Text string `json:"text,omitempty"` // note：标题
	Dur  int64  `json:"dur,omitempty"`  // up：中断秒数
}

const eventMax = 200

type EventLog struct {
	mu   sync.Mutex
	list []Event
	seq  int64
	file string
}

// 读历史事件；文件还不存在时从现有的检查记录里补一遍
func newEventLog(file string, hist map[string]*Hist) *EventLog {
	l := &EventLog{file: file}
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &l.list)
		for _, ev := range l.list {
			l.seq = max(l.seq, ev.Seq)
		}
		return l
	}
	for _, it := range allItems() {
		h := hist[it.ID]
		if h == nil {
			continue
		}
		fails, since := 0, int64(0)
		for _, r := range h.Ring {
			if r.OK {
				l.up(it, r.T)
				fails = 0
				continue
			}
			if fails == 0 {
				since = r.T
			}
			if fails++; fails >= 2 {
				l.down(it, since, r.Err)
			}
		}
	}
	sort.SliceStable(l.list, func(i, j int) bool { return l.list[i].T < l.list[j].T })
	l.trim()
	return l
}

// 这个服务是否有一条还没恢复的异常（调用方持锁）
func (l *EventLog) open(id string) (Event, bool) {
	for i := len(l.list) - 1; i >= 0; i-- {
		if e := l.list[i]; e.ID == id && (e.Type == "down" || e.Type == "up") {
			return e, e.Type == "down"
		}
	}
	return Event{}, false
}

func (l *EventLog) trim() {
	if len(l.list) > eventMax {
		l.list = append([]Event(nil), l.list[len(l.list)-eventMax:]...)
	}
}

func (l *EventLog) add(e Event) int64 {
	l.seq++
	e.Seq = l.seq
	l.list = append(l.list, e)
	l.trim()
	l.save()
	return e.Seq
}

// 移除服务时把它的事件一起删掉
func (l *EventLog) forget(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	keep := []Event{}
	for _, e := range l.list {
		if e.ID != id {
			keep = append(keep, e)
		}
	}
	if len(keep) != len(l.list) {
		l.list = keep
		l.save()
	}
}

func (l *EventLog) save() {
	if l.file == "" {
		return
	}
	b, _ := json.Marshal(l.list)
	tmp := l.file + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, l.file)
	}
}

func (l *EventLog) down(it Item, since int64, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.open(it.ID); !ok {
		l.add(Event{T: since, ID: it.ID, Name: it.Name, Type: "down", Msg: msg})
	}
}

func (l *EventLog) up(it Item, t int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if d, ok := l.open(it.ID); ok {
		l.add(Event{T: t, ID: it.ID, Name: it.Name, Type: "up", Dur: max(t-d.T, 0)})
	}
}

func (l *EventLog) restart(it Item, t int64) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.add(Event{T: t, ID: it.ID, Name: it.Name, Type: "restart"})
}

// 服务自己写的事件、在控制台上点的操作
func (l *EventLog) note(id, name, title, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.add(Event{T: time.Now().Unix(), ID: id, Name: name, Type: "note", Text: title, Msg: msg})
}

func (l *EventLog) setMsg(seq int64, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.list {
		if l.list[i].Seq == seq {
			l.list[i].Msg = msg
			l.save()
			return
		}
	}
}

// 最新的在前
func (l *EventLog) recent(n int) []Event {
	l.mu.Lock()
	out := append([]Event{}, l.list...)
	l.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].T != out[j].T {
			return out[i].T > out[j].T
		}
		return out[i].Seq > out[j].Seq
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// 还没恢复的异常从什么时候开始；没有返回 0
func (l *EventLog) downSince(id string) int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if d, ok := l.open(id); ok {
		return d.T
	}
	return 0
}
