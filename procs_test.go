package main

import (
	"runtime"
	"testing"
	"time"
)

func TestProcs(t *testing.T) {
	top := "Processes: 1\nCPU usage: 1% user, 1% sys, 98% idle\n\nPID    MEM    %CPU\n86455  100M   9.9\n\nProcesses: 1\nCPU usage: 2% user, 2% sys, 96% idle\n\nPID    MEM    %CPU\n86455  3980M  1.5\n100    1.5G+  0.0\n101    512K   0.0\n200    300M-  12.0\n201    200M   1.0\n300    900M   0.0\n"
	m := parseTop(top)
	if len(m) != 6 || m[86455].MB != 3980 || m[100].MB != 1536 || m[101].MB != 0.5 {
		t.Fatalf("%+v", m)
	}
	ps, cpu := parsePS("86455 1 6:35.75 venv/bin/python\n  100     1   0:01.00 /usr/libexec/x\n  101   100   1:02:03.50 /usr/libexec/y\n  200     1   2-03:04:05 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome\n  201   200 0:00.10 /Applications/Google Chrome.app/Contents/Frameworks/F.framework/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper\n  300   100 0:00.00 /Users/a/My Project/bin/node\n")
	if len(ps) != 6 || ps[101].PPID != 100 || ps[300].Comm != "/Users/a/My Project/bin/node" || cpu[86455] != 395.75 || cpu[101] != 3723.5 || cpu[200] != 183845 {
		t.Fatalf("%+v %v", ps, cpu)
	}
	for pid, p := range ps {
		p.MB = m[pid].MB
		m[pid] = p
	}
	p := m[200]
	p.CPU = 13
	m[200] = p
	got := groupProcs(m, map[int]string{86455: "asr", 100: "hgw"})
	if got[0].ID != "asr" || got[0].MB != 3980 {
		t.Fatalf("%+v", got)
	}
	// 子进程算进父服务；同名应用合并
	if got[1].ID != "hgw" || got[1].N != 3 || got[1].MB != 2436 {
		t.Fatalf("%+v", got[1])
	}
	if got[2].Name != "Google Chrome" || got[2].N != 2 || got[2].MB != 500 || got[2].CPU != r1(13/float64(runtime.NumCPU())) { // 按整机算
		t.Fatalf("%+v", got[2])
	}
}

func TestDetail(t *testing.T) {
	dataDir = t.TempDir()
	eng = newEngine()
	it := *itemByID("sub")
	eng.record(it, true, 3, "")
	eng.record(it, false, 0, "x")
	d := detailOf(it, time.Now())
	if len(d.Hours) != detailHours || d.Hours[detailHours-1].N != 2 || d.Up24 != "50%" || len(d.Fails) != 1 || len(d.Lat) != 2 {
		t.Fatalf("%+v", d)
	}
	if pct(9999, 10000) != "99.9%" || pct(3, 3) != "100%" {
		t.Fatal(pct(9999, 10000))
	}
	// 立即检查失败：已经是异常就不再记；原来正常只记一次，连点不会触发告警
	it.Target = "127.0.0.1:1"
	if r := checkNow(it); r.State != "bad" || len(eng.snapshot("sub")) != 2 {
		t.Fatalf("%+v", r)
	}
	eng.record(it, true, 3, "")
	checkNow(it)
	checkNow(it)
	if n := len(eng.snapshot("sub")); n != 4 || eng.alerted["sub"] {
		t.Fatal(n)
	}
}

func TestFitGPU(t *testing.T) {
	m := map[int]Proc{1: {GPU: 60}, 2: {GPU: 60}}
	fitGPU(m, 90)
	if m[1].GPU != 45 || m[2].GPU != 45 {
		t.Error("超过总占用要按比例缩", m)
	}
	fitGPU(m, 95)
	if m[1].GPU != 45 {
		t.Error("没超过不该动", m)
	}
	fitGPU(m, -1)
	if m[1].GPU != 45 {
		t.Error("读不到总占用不该动", m)
	}
}
