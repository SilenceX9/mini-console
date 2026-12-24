// 进程占用：按服务归类。内存用 top 的 MEM（含被压缩和换出的部分），不能用 ps 的 RSS：
// 这台机器交换区用得多，转写进程实际占 3.9GB 时 RSS 只有 128MB。
package main

import (
	"os"
	"path"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type Proc struct {
	PID, PPID int
	MB, CPU   float64
	GPU       float64
	Comm      string // 可执行文件路径
}

type Usage struct {
	ID   string  `json:"id"` // 清单内的服务；其他程序为空
	Name string  `json:"name"`
	MB   int     `json:"mb"`
	CPU  float64 `json:"cpu"` // 占整机的百分比（所有核心合计 100）
	GPU  float64 `json:"gpu"` // 占整块 GPU 的百分比
	N    int     `json:"n"`   // 进程数
}

var reProc = regexp.MustCompile(`^\s*(\d+)\s+(\d+(?:\.\d+)?)([BKMG])[+-]?\s+(\d+(?:\.\d+)?)`)

// 解析 `top -stats pid,mem,cpu` 的最后一帧（现在只取内存）
func parseTop(out string) map[int]Proc {
	lines := strings.Split(out, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "PID") {
			start = i
		}
	}
	m := map[int]Proc{}
	if start < 0 {
		return m
	}
	unit := map[string]float64{"B": 1.0 / (1 << 20), "K": 1.0 / 1024, "M": 1, "G": 1024}
	for _, l := range lines[start+1:] {
		f := reProc.FindStringSubmatch(l)
		if f == nil {
			continue
		}
		pid, _ := strconv.Atoi(f[1])
		mem, _ := strconv.ParseFloat(f[2], 64)
		cpu, _ := strconv.ParseFloat(f[4], 64)
		m[pid] = Proc{PID: pid, MB: mem * unit[f[3]], CPU: cpu}
	}
	return m
}

// 解析 `ps -axo pid=,ppid=,time=,comm=`，返回进程和各自的累计 CPU 秒数
func parsePS(out string) (map[int]Proc, map[int]float64) {
	m, cpu := map[int]Proc{}, map[int]float64{}
	for _, l := range strings.Split(out, "\n") {
		rest, f := l, [3]string{}
		for i := range f {
			rest = strings.TrimLeft(rest, " ")
			f[i], rest, _ = strings.Cut(rest, " ")
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		ppid, _ := strconv.Atoi(f[1])
		m[pid] = Proc{PID: pid, PPID: ppid, Comm: strings.TrimSpace(rest)} // 路径里可能有空格
		cpu[pid] = cpuSecs(f[2])
	}
	return m, cpu
}

// "6:35.75"、"1:02:03.40"、"2-03:04:05" → 秒
func cpuSecs(s string) float64 {
	day := 0.0
	if d, r, ok := strings.Cut(s, "-"); ok {
		day, _ = strconv.ParseFloat(d, 64)
		s = r
	}
	t := 0.0
	for _, p := range strings.Split(s, ":") {
		v, _ := strconv.ParseFloat(p, 64)
		t = t*60 + v
	}
	return day*86400 + t
}

func appName(comm string) string {
	if i := strings.Index(comm, ".app/"); i >= 0 {
		return path.Base(comm[:i])
	}
	if comm == "" {
		return tr("其他进程")
	}
	return path.Base(comm)
}

var rootProcs = map[string]string{} // root 进程在 launchd 列表里看不到：应用名 → 服务

// 归类：沿父进程往上找到某个服务的主进程就算它的（它起的浏览器、脚本都算它的），否则按应用名合并。
func groupProcs(m map[int]Proc, svcPID map[int]string) []Usage {
	by := map[string]*Usage{}
	for pid, p := range m {
		id, name := "", ""
		for q, hop := pid, 0; q > 1 && hop < 32; hop++ {
			if s, ok := svcPID[q]; ok {
				id = s
				break
			}
			q = m[q].PPID
		}
		if id == "" {
			name = appName(p.Comm)
			id = rootProcs[name]
		}
		if pid == os.Getpid() {
			id, name = "", tr("控制台")
		}
		if id != "" {
			if it := itemByID(id); it != nil {
				name = shortName(*it)
			}
		}
		k := id + "\x00" + name
		u := by[k]
		if u == nil {
			u = &Usage{ID: id, Name: name}
			by[k] = u
		}
		u.CPU += p.CPU
		u.GPU += p.GPU
		u.MB += int(p.MB * 1024) // 先按 KB 累加，最后换回 MB，免得小进程全被舍掉
		u.N++
	}
	out := make([]Usage, 0, len(by))
	for _, u := range by {
		u.MB /= 1024
		u.CPU, u.GPU = r1(u.CPU/float64(runtime.NumCPU())), r1(u.GPU)
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MB != out[j].MB {
			return out[i].MB > out[j].MB
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func servicePIDs(ld map[string]launchd) map[int]string {
	m := map[int]string{}
	for _, it := range allItems() {
		if it.Label == "" {
			continue
		}
		if st, ok := ld[it.Label]; ok && st.PID > 0 {
			m[st.PID] = it.ID
		}
	}
	return m
}

func fmtMB(mb int) string {
	if mb >= 1024 {
		return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
	}
	return strconv.Itoa(mb) + " MB"
}
