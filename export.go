// 给别的系统读的数据：GET /metrics（Prometheus）、GET /api/v1/state（JSON，Home Assistant 的 rest 传感器等）。
// 令牌 data/read-token，只能读这两个地址。
package main

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"time"
)

var readToken string

func readAuth(r *http.Request) bool {
	return readToken != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+readToken)) == 1
}

func readPath(p string) bool { return p == "/metrics" || p == "/api/v1/state" }

type exportSvc struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Group  string  `json:"group"`
	Up     bool    `json:"up"`
	Known  bool    `json:"known"` // 还没检查过时为 false
	Error  string  `json:"error,omitempty"`
	MS     int     `json:"ms"`
	Uptime float64 `json:"uptime_24h"` // -1 = 还没有数据
}

type exportState struct {
	Name     string             `json:"name"`
	Host     map[string]float64 `json:"host"` // 读不到的项目不出现
	Problems []string           `json:"problems"`
	Down     int                `json:"services_down"`
	Services []exportSvc        `json:"services"`
}

func exportNow() exportState {
	l, s := liveSnapshot(), sysSnapshot()
	st := exportState{Name: cfg.Name, Host: map[string]float64{}, Problems: peaks.active(), Services: []exportSvc{}}
	set := func(k string, v float64, ok bool) {
		if ok {
			st.Host[k] = r1(v)
		}
	}
	cpu, gpu, watts := l.CPU, l.GPU, l.SysW
	if l.Avg != nil { // 自动化用 1 分钟平均，免得一跳一跳地误触发
		cpu, gpu, watts = l.Avg.CPU, l.Avg.GPU, l.Avg.SysW
	}
	fresh := l.T > 0 && time.Since(time.UnixMilli(l.T)) < time.Minute
	set("cpu_percent", cpu, fresh && cpu >= 0)
	set("gpu_percent", gpu, fresh && gpu >= 0)
	set("memory_percent", l.Mem, fresh && l.Mem >= 0)
	set("temperature_celsius", l.Hot, fresh && l.Hot > 0)
	set("power_watts", watts, fresh && watts > 0)
	set("disk_free_gb", s.DiskFree, s.Disk >= 0)
	if k := meter.kwh(); k > 0 {
		st.Host["energy_kwh_total"] = k
	}
	for _, it := range allItems() {
		x := exportSvc{ID: it.ID, Name: it.Name, Group: areaOf(it), Uptime: r1(eng.uptime(it.ID))}
		if ring := eng.snapshot(it.ID); len(ring) > 0 {
			last := ring[len(ring)-1]
			x.Known, x.Up, x.Error, x.MS = true, last.OK, last.Err, last.MS
			if !last.OK {
				st.Down++
			}
		}
		st.Services = append(st.Services, x)
	}
	return st
}

var promEsc = strings.NewReplacer("\\", `\\`, "\"", `\"`, "\n", `\n`)

func promText(st exportState) string {
	var b strings.Builder
	head := func(n, help string) { fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n", n, help, n) }
	for _, k := range [][2]string{{"cpu_percent", "CPU usage of the whole machine, 1 minute average"}, {"gpu_percent", "GPU usage, 1 minute average"}, {"memory_percent", "Memory in use"},
		{"temperature_celsius", "Hottest chip sensor"}, {"power_watts", "Whole machine power, 1 minute average"}, {"disk_free_gb", "Free disk space"}} {
		if v, ok := st.Host[k[0]]; ok {
			head("mini_console_"+k[0], k[1])
			fmt.Fprintf(&b, "mini_console_%s %g\n", k[0], v)
		}
	}
	if v, ok := st.Host["energy_kwh_total"]; ok {
		fmt.Fprintf(&b, "# HELP mini_console_energy_kwh_total Energy used by the whole machine\n# TYPE mini_console_energy_kwh_total counter\nmini_console_energy_kwh_total %g\n", v)
	}
	lab := func(s exportSvc) string {
		return `{id="` + promEsc.Replace(s.ID) + `",name="` + promEsc.Replace(s.Name) + `",group="` + promEsc.Replace(s.Group) + `"}`
	}
	head("mini_console_service_up", "1 if the last check succeeded")
	for _, s := range st.Services {
		if s.Known {
			up := 0
			if s.Up {
				up = 1
			}
			fmt.Fprintf(&b, "mini_console_service_up%s %d\n", lab(s), up)
		}
	}
	head("mini_console_service_uptime_24h_percent", "Share of successful checks in the last 24 hours")
	for _, s := range st.Services {
		if s.Uptime >= 0 {
			fmt.Fprintf(&b, "mini_console_service_uptime_24h_percent%s %g\n", lab(s), s.Uptime)
		}
	}
	return b.String()
}

func registerExport(mux *http.ServeMux) {
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprint(w, promText(exportNow()))
	})
	mux.HandleFunc("/api/v1/state", func(w http.ResponseWriter, r *http.Request) { noStoreJSON(w, r, exportNow()) })
}
