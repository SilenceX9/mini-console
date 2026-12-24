// 单个服务的详情（7 天按小时可用率、延迟、最近失败、相关事件）、“立即检查”和资源排行接口。
package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type HourCell struct {
	T  int64 `json:"t"`
	OK int   `json:"ok"`
	N  int   `json:"n"`
}

type LatPoint struct {
	T  int64 `json:"t"`
	MS int   `json:"ms"`
	OK bool  `json:"ok"`
}

type Detail struct {
	ID     string     `json:"id"`
	How    string     `json:"how"` // 怎么检查的
	Note   string     `json:"note"`
	Hours  []HourCell `json:"hours"` // 最近 7 天，从早到晚
	Lat    []LatPoint `json:"lat"`
	Fails  []Result   `json:"fails"` // 最近的失败，从新到旧
	Events []Event    `json:"events"`
	Up24   string     `json:"up24"`
	Up7    string     `json:"up7"`
	Mem    string     `json:"mem"`
	CPU    float64    `json:"cpu"`
	GPU    float64    `json:"gpu"`
	Every  int        `json:"every"` // 自己上报的服务：多少秒一次
	Last   int64      `json:"last"`
	Procs  int        `json:"procs"`

	// 下面这些只有通用页面（带 r 参数）才算
	Load     *LoadView `json:"load,omitempty"`
	Now      *Usage    `json:"now,omitempty"`  // 当前负载；没有 = 统计不到
	Said     bool      `json:"said,omitempty"` // 负载是服务自己报的
	Started  int64     `json:"started,omitempty"`
	Version  string    `json:"version,omitempty"`
	Took     float64   `json:"took,omitempty"`
	Label    string    `json:"label,omitempty"`
	Ext      bool      `json:"ext,omitempty"`
	Page     string    `json:"page,omitempty"` // 有专属页面的
	Running  int64     `json:"running,omitempty"`
	Progress *float64  `json:"progress,omitempty"`
}

// 自己上报的负载还算不算「现在」。定时任务报的是上次执行的占用，页面上会注明，一直有效
func loadFresh(x Ext, now time.Time) bool {
	if x.Took > 0 {
		return true
	}
	age := now.Sub(time.Unix(x.Last, 0))
	if x.Device != nil && x.Every == 0 {
		return age <= devOff
	}
	return age <= max(time.Duration(x.Every)*time.Second*5/2, 3*time.Minute)
}

// 设备最近 1 分钟的平均占用；不是设备返回 nil
func devAvg(x Ext) *MinAvg {
	extMu.Lock()
	defer extMu.Unlock()
	if s := devs[x.ID]; s != nil && x.Device != nil {
		return s.live.Avg
	}
	return nil
}

// 通用页面要的那部分
func (d *Detail) fill(it Item, rng string, now time.Time) {
	v := loads.view(it.ID, rng, now.Unix())
	d.Load, d.Label, d.Ext, d.Page = &v, it.Label, it.Ext, ownPage(it)
	x, isExt := extOf(it.ID)
	if u, ok := usageOf(it.ID); ok {
		d.Now = &u
	} else if isExt && !loadFresh(x, now) {
		// 断线的设备、不再上报的服务：最后一次的数早就过期，不能当成现在的
	} else if a := devAvg(x); a != nil {
		d.Now = &Usage{ID: it.ID, CPU: a.CPU, GPU: a.GPU, MB: int(orNone(x.Mem))}
	} else if isExt && (x.CPU != nil || x.GPU != nil || x.Mem != nil) {
		d.Now, d.Said = &Usage{ID: it.ID, CPU: orNone(x.CPU), GPU: orNone(x.GPU), MB: int(orNone(x.Mem))}, true
	}
	if isExt {
		d.Started, d.Version, d.Took, d.Progress = x.Started, x.Version, x.Took, x.Progress
		if x.active() {
			d.Running = x.Running
		}
	}
	if c, ok := dock.get(it.ID); ok && c.Running {
		d.Started = c.Started
	}
	sysMu.Lock()
	pid := svcMain[it.ID]
	sysMu.Unlock()
	if pid > 0 && d.Running == 0 {
		if out, err := sh("/bin/ps", "-o", "etime=", "-p", strconv.Itoa(pid)); err == nil {
			d.Started = now.Unix() - int64(cpuSecs(strings.TrimSpace(out))) // etime 和 time 的写法一样
		}
	}
}

// 有专属页面的服务返回那个地址，其余为空
func ownPage(it Item) string {
	if !it.Ext && strings.HasPrefix(it.Page, "/") {
		return it.Page
	}
	return ""
}

// 点服务进哪一页：没有专属页面的都进通用页面
func homePage(it Item) string {
	if p := parentOf(it.ID); p != "" {
		return "/s/" + p + "?p=" + it.ID
	}
	if p := ownPage(it); p != "" {
		return p
	}
	return "/s/" + it.ID
}

const detailHours = 7 * 24

func checkHow(it Item) string {
	switch it.Kind {
	case "tcp":
		return tr("连接 {0}", it.Target)
	case "http":
		return tr("请求 {0}", it.Target)
	case "launchd":
		return tr("看进程是否在运行")
	case "docker":
		return tr("看容器状态和它自带的健康检查")
	case "exit0":
		return tr("看定时任务上次退出码")
	case "push":
		if it.Ext {
			return tr("服务自行上报")
		}
		return tr("探针每分钟上报")
	}
	switch it.Kind {
	case "cams":
		return tr("读 go2rtc 的接口")
	case "subs":
		return tr("看能不能拿到用量")
	case "traffic":
		return tr("看采集有没有中断")
	}
	return privHow(it)
}

func pct(ok, n int) string {
	if n == 0 {
		return "—"
	}
	if ok == n {
		return "100%"
	}
	v := float64(ok) * 100 / float64(n)
	if v > 99.9 { // 有失败就别四舍五入成 100
		v = 99.9
	}
	return trimPct(v)
}

func trimPct(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + "%"
}

func detailOf(it Item, now time.Time) Detail {
	d := Detail{ID: it.ID, How: checkHow(it), Note: it.Note, Lat: []LatPoint{}, Fails: []Result{}, Events: []Event{}}
	eng.mu.Lock()
	h := eng.hist(it.ID)
	top := now.Truncate(time.Hour)
	var ok24, n24, ok7, n7 int
	for i := detailHours - 1; i >= 0; i-- {
		t := top.Add(-time.Duration(i) * time.Hour)
		b := h.Hours[t.Format("2006010215")]
		d.Hours = append(d.Hours, HourCell{t.Unix(), b[0], b[1]})
		ok7, n7 = ok7+b[0], n7+b[1]
		if i < 24 {
			ok24, n24 = ok24+b[0], n24+b[1]
		}
	}
	ring := append([]Result(nil), h.Ring...)
	eng.mu.Unlock()
	for _, r := range ring {
		d.Lat = append(d.Lat, LatPoint{r.T, r.MS, r.OK})
	}
	for i := len(ring) - 1; i >= 0 && len(d.Fails) < 30; i-- {
		if !ring[i].OK {
			d.Fails = append(d.Fails, ring[i])
		}
	}
	for _, e := range eng.events.recent(eventMax) {
		if e.ID == it.ID && len(d.Events) < 20 {
			d.Events = append(d.Events, e)
		}
	}
	d.Up24, d.Up7 = pct(ok24, n24), pct(ok7, n7)
	if u, ok := usageOf(it.ID); ok {
		d.Mem, d.CPU, d.GPU, d.Procs = fmtMB(u.MB), u.CPU, u.GPU, u.N
	}
	if x, ok := extOf(it.ID); ok && x.Check == "" {
		d.Every, d.Last = x.Every, x.Last
	}
	return d
}

type CheckResult struct {
	State string `json:"state"` // ok bad pending
	MS    int    `json:"ms"`
	Msg   string `json:"msg"`
}

// 立即检查一次。只把成功写进历史（恢复了马上变绿）；失败只回给页面，免得连点两下就发告警。
func checkNow(it Item) CheckResult {
	if it.Kind == "push" {
		return CheckResult{State: "pending"}
	}
	ok, ms, msg := eng.probe(it)
	if !ok {
		// 现在写着正常才记一次，让状态跟提示一致；已经是异常就不再记，免得连点几下凑够次数发告警
		if ring := eng.snapshot(it.ID); it.AlertAfter != 1 && len(ring) > 0 && ring[len(ring)-1].OK {
			eng.record(it, false, ms, msg)
		}
		return CheckResult{State: "bad", MS: ms, Msg: msg}
	}
	eng.record(it, true, ms, "")
	return CheckResult{State: "ok", MS: ms}
}

func noStoreJSON(w http.ResponseWriter, r *http.Request, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Cache-Control", "no-store")
	writeZ(w, r, "application/json", b)
}

func registerDetail(mux *http.ServeMux) {
	mux.HandleFunc("/api/detail", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(r.URL.Query().Get("id"))
		if it == nil {
			http.NotFound(w, r)
			return
		}
		d := detailOf(*it, time.Now())
		if rng := r.URL.Query().Get("r"); rng != "" {
			d.fill(*it, rng, time.Now())
		}
		noStoreJSON(w, r, d)
	})
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(r.FormValue("id"))
		if r.Method != "POST" || it == nil {
			http.Error(w, tr("不允许"), 400)
			return
		}
		jsonOut(w, checkNow(*it))
	})
}
