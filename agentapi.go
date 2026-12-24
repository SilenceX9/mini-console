// 给 AI 助手用的纯文本接口（Bearer data/agent-token，没有这个文件就关闭）。
// 设计成「渐进式披露」：先问 /api/agent/status（健康时只有一行），出问题再问 services / log。
// 输出是 `|` 分隔的纯文本，shell 和弱模型都好解析；不返回任何密钥。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var agentToken string

func loadAgentToken() {
	b, err := os.ReadFile(filepath.Join(dataDir, "agent-token"))
	if err == nil {
		agentToken = strings.TrimSpace(string(b))
	}
}

func itemByID(id string) *Item {
	all := allItems()
	for i := range all {
		if all[i].ID == id {
			return &all[i]
		}
	}
	return nil
}

// 24 小时内失败的检查次数、总次数
func (e *Engine) hours24(id string) (fail, tot int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	h := e.H[id]
	if h == nil {
		return 0, 0
	}
	for i := 0; i < 24; i++ {
		k := time.Now().Add(-time.Duration(i) * time.Hour).Format("2006010215")
		b := h.Hours[k]
		fail += b[1] - b[0]
		tot += b[1]
	}
	return
}

func clean(s string) string {
	s = strings.NewReplacer("|", "/", "\n", " ", "\r", " ").Replace(s)
	if len(s) > 200 { // 按字节截可能切在汉字中间
		s = strings.ToValidUTF8(s[:200], "")
	}
	return s
}

type svcRow struct {
	It      Item
	Status  string // ok bad unk
	Err     string
	Up      float64
	Fail    int
	Tot     int
	Restart bool
}

func agentRows() ([]svcRow, float64) {
	var rows []svcRow
	var usum float64
	var un int
	for _, it := range allItems() {
		r := svcRow{It: it, Status: "unk", Up: -1, Restart: it.Label != "" && !it.NoRestart}
		if ring := eng.snapshot(it.ID); len(ring) > 0 {
			last := ring[len(ring)-1]
			if last.OK {
				r.Status = "ok"
			} else {
				r.Status, r.Err = "bad", last.Err
			}
		}
		r.Up = eng.uptime(it.ID)
		r.Fail, r.Tot = eng.hours24(it.ID)
		if r.Up >= 0 {
			usum += r.Up
			un++
		}
		rows = append(rows, r)
	}
	avg := -1.0
	if un > 0 {
		avg = usum / float64(un)
	}
	return rows, avg
}

func fmtUp(u float64) string {
	if u < 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f", u)
}

func registerAgent(mux *http.ServeMux) {
	// 汇总：第一行 SUMMARY；有异常才列出异常的服务
	mux.HandleFunc("/api/agent/status", func(w http.ResponseWriter, r *http.Request) {
		rows, avg := agentRows()
		ok, bad := 0, 0
		for _, x := range rows {
			switch x.Status {
			case "ok":
				ok++
			case "bad":
				bad++
			}
		}
		fmt.Fprintf(w, "SUMMARY ok=%d bad=%d total=%d uptime24h=%s\n", ok, bad, len(rows), fmtUp(avg))
		for _, x := range rows {
			if x.Status == "bad" {
				fmt.Fprintf(w, "%s|%s|bad|%s|restart=%v\n", x.It.ID, x.It.Name, clean(x.Err), x.Restart)
			}
		}
	})
	// 全量：id|名称|状态|24h可用率|24h失败次数|可重启|launchd标签|最近错误
	mux.HandleFunc("/api/agent/services", func(w http.ResponseWriter, r *http.Request) {
		rows, avg := agentRows()
		fmt.Fprintf(w, "SUMMARY uptime24h=%s total=%d\n", fmtUp(avg), len(rows))
		for _, x := range rows {
			fmt.Fprintf(w, "%s|%s|%s|%s|%d/%d|%v|%s|%s\n", x.It.ID, x.It.Name, x.Status, fmtUp(x.Up), x.Fail, x.Tot, x.Restart, x.It.Label, clean(x.Err))
		}
	})
	// 立刻实测一次（不写入历史）：修复后用它确认，不用等下一轮检查
	mux.HandleFunc("/api/agent/probe", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(r.URL.Query().Get("id"))
		if it == nil {
			http.Error(w, tr("没有这个服务"), 404)
			return
		}
		if it.Kind == "push" {
			ring := eng.snapshot(it.ID)
			if n := len(ring); n > 0 && ring[n-1].OK {
				fmt.Fprintln(w, "ok|0|")
			} else {
				fmt.Fprintln(w, tr("bad|0|探针上报型，等探针下一次上报"))
			}
			return
		}
		ok, ms, msg := eng.probe(*it)
		if ok {
			fmt.Fprintf(w, "ok|%d|\n", ms)
		} else {
			fmt.Fprintf(w, "bad|%d|%s\n", ms, clean(msg))
		}
	})
	mux.HandleFunc("/api/agent/log", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(r.URL.Query().Get("id"))
		if it == nil || it.Label == "" {
			http.Error(w, tr("没有这个服务或它没有日志"), 404)
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		if n <= 0 || n > 200 {
			n = 40
		}
		p, _ := sh("plutil", "-extract", "StandardOutPath", "raw", "-o", "-", filepath.Join(home, "Library/LaunchAgents", it.Label+".plist"))
		if p == "" || strings.Contains(p, "error") {
			fmt.Fprintln(w, tr("这个服务没有配置日志文件"))
			return
		}
		fmt.Fprintln(w, tailFile(p, n))
	})
	mux.HandleFunc("/api/agent/restart", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(r.URL.Query().Get("id"))
		if r.Method != "POST" || it == nil || it.Label == "" || it.NoRestart {
			http.Error(w, tr("不允许重启：不是 POST、没有这个服务、没有 launchd 标签，或定时任务"), 400)
			return
		}
		out, err := kickstart(it.Label)
		fmt.Printf("agent restart %s: %v %s\n", it.Label, err, out)
		seq := eng.events.restart(*it, time.Now().Unix())
		if err != nil {
			eng.events.setMsg(seq, tr("没有重启成：{0}", restartWhy(clean(out))))
			http.Error(w, tr("重启失败: {0}", clean(out)), 500)
			return
		}
		eng.events.setMsg(seq, tr("由 agent 发起"))
		fmt.Fprintln(w, "restarted "+it.ID)
	})
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
