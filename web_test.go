package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEvents(t *testing.T) {
	f := filepath.Join(t.TempDir(), "events.json")
	l := newEventLog(f, map[string]*Hist{"sub": {Ring: []Result{{T: 1, OK: false}, {T: 2, OK: true}, {T: 3, OK: false, Err: "x"}, {T: 4, OK: false, Err: "x"}, {T: 5, OK: false}, {T: 9, OK: true}}}})
	ev := l.recent(10) // 单次失败不记；连续失败记一次异常 + 一次恢复
	if len(ev) != 2 || ev[0].Type != "up" || ev[0].Dur != 6 || ev[1].T != 3 {
		t.Fatalf("%+v", ev)
	}
	l.down(items[0], 20, "y")
	l.restart(items[0], 21)
	l.down(items[0], 22, "y")
	again := newEventLog(f, nil)
	if n := len(again.recent(10)); n != 4 || again.downSince("sub") != 20 {
		t.Fatalf("%d %d", n, again.downSince("sub"))
	}
}

func TestTailFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.log")
	os.WriteFile(p, []byte(strings.Repeat("0123456789\n", 40000)+"last\n"), 0o600)
	got := strings.Split(tailFile(p, 3), "\n")
	if len(got) != 3 || got[2] != "last" || got[0] != "0123456789" {
		t.Fatal(got)
	}
	if first := strings.Split(tailFile(p, 1<<20), "\n")[0]; first != "0123456789" {
		t.Fatal("切到半行了", first)
	}
}

func TestRestart(t *testing.T) {
	dataDir = t.TempDir()
	eng = newEngine()
	kickstart = func(string) (string, error) { return "", nil }
	verifyFirst, verifyEvery, verifyFor = 0, 10*time.Millisecond, 30*time.Millisecond
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	it := *itemByID("sub")
	it.Target = ln.Addr().String()
	eng.record(it, false, 0, "x")
	eng.record(it, false, 0, "x")
	if r := restartService(it); r.State != "recovered" || eng.events.downSince("sub") != 0 {
		t.Fatalf("%+v", r)
	}
	ln.Close()
	if r := restartService(it); r.State != "failed" {
		t.Fatalf("%+v", r)
	}
	if r := restartService(*itemByID("asr")); r.State != "pending" {
		t.Fatalf("%+v", r)
	}
}

func TestOffice(t *testing.T) {
	// 固定样本（改版时的 17 个服务），不跟着 items 变：以后新增服务不该让测试失败
	var base []Item
	for g, ids := range map[string]string{"网络": "n1 n2 n3 n4 n5", "AI": "a1 a2 a3 a4 a5 a6 a7", "影视": "m1 m2", "设备": "d1 d2 d3"} {
		for _, id := range strings.Fields(ids) {
			base = append(base, Item{ID: id, Group: g})
		}
	}
	fl := officeLayout(base, nil)
	n := 0
	for _, r := range fl[0].Rooms {
		n += len(r.Seats)
		if r.More != 0 {
			t.Error("样本里不该有人没座位", r.Group, r.More)
		}
	}
	if len(fl) != 1 || n != len(base) {
		t.Fatal(len(fl), n, len(base))
	}
	// 真实清单：坐不下可以，但一个都不能丢
	n = 0
	for _, f := range officeLayout(items, nil) {
		for _, r := range f.Rooms {
			n += len(r.Seats) + r.More
		}
	}
	if n != len(items) {
		t.Error("有服务没进办公室", n, len(items))
	}
	for id, a := range cast {
		if _, err := webFS.ReadFile("web/img/" + a.Sprite + ".webp"); err != nil {
			t.Error(id, err)
		}
	}
	// 扩到 120 个、多出 5 个分组：楼层增加、异常的一定上座、一个座位只坐一人
	list := append([]Item(nil), base...)
	for i := 0; i < 103; i++ {
		list = append(list, Item{ID: fmt.Sprintf("x%d", i), Group: []string{"AI", "家居", "备份", "监控", "开发", "实验"}[i%6]})
	}
	bad := map[string]string{"x102": "bad", "x96": "bad"}
	fl = officeLayout(list, bad)
	if len(fl) != 3 {
		t.Fatal("楼层", len(fl))
	}
	total, seen := 0, map[string]bool{}
	for _, f := range fl {
		for _, r := range f.Rooms {
			total += len(r.Seats) + r.More
			pos := map[[2]float64]bool{}
			for _, s := range r.Seats {
				p := [2]float64{s.Left, s.Top}
				if pos[p] {
					t.Error("两人坐一个工位", r.Group)
				}
				pos[p], seen[s.ID] = true, true
			}
		}
	}
	if total != len(list) || !seen["x102"] || !seen["x96"] {
		t.Fatal(total, seen["x102"], seen["x96"])
	}
	for _, r := range rooms {
		for _, p := range append([]string{"down_human", "down_robot"}, r.Pool...) {
			if _, err := webFS.ReadFile("web/img/" + p + ".webp"); err != nil {
				t.Error(err)
			}
		}
	}
}
