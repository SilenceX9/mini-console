package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hookChans() []Channel { return []Channel{{Type: "webhook", URL: "http://127.0.0.1:1"}} }

// 控制台在故障期间重启：不重复告警，恢复通知照发，带中断时长
func TestAlertSurvivesRestart(t *testing.T) {
	ingestServer(t)
	it := items[0]
	eng.record(it, false, 0, "x")
	eng.record(it, false, 0, "x")
	if len(out.list) != 1 || out.list[0].Kind != "down" {
		t.Fatalf("%+v", out.list)
	}
	eng = newEngine()
	for i := 0; i < 3; i++ {
		eng.record(it, false, 0, "x")
	}
	if len(out.list) != 1 {
		t.Fatal("重启后重复告警")
	}
	eng.record(it, true, 1, "")
	if len(out.list) != 2 || out.list[1].Kind != "up" || out.list[1].Since == 0 {
		t.Fatalf("恢复通知没发 %+v", out.list)
	}
	eng = newEngine()
	eng.record(it, true, 1, "")
	if len(out.list) != 2 {
		t.Fatal("恢复通知重复")
	}
}

// 断网：排队落盘，重启后还在，联网后补发
func TestOutboxRetry(t *testing.T) {
	f := filepath.Join(t.TempDir(), "outbox.json")
	o := newOutbox(f)
	o.chans = hookChans
	now := time.Now()
	o.add(Outgoing{Kind: "down", ID: "a", Name: "甲", Text: "连不上", At: now.Unix() - 600, Since: now.Unix() - 660})
	o.send = func(Channel, Message) error { return errors.New("断网") }
	o.flush(now)
	if len(o.list) != 1 {
		t.Fatal("失败后不能丢")
	}
	n := 0
	o.send = func(Channel, Message) error { n++; return nil }
	o.flush(now.Add(time.Second))
	if n != 0 {
		t.Fatal("还在等待期")
	}
	o = newOutbox(f)
	o.chans = hookChans
	var got Message
	o.send = func(_ Channel, m Message) error { got = m; return nil }
	o.add(Outgoing{Kind: "up", ID: "a", Name: "甲", At: now.Unix() - 60, Since: now.Unix() - 660})
	o.flush(now)
	if len(o.list) != 0 || !strings.Contains(got.Text, "中断 10 分钟") || !strings.Contains(got.Text, "补发") || strings.Contains(got.Text, "连不上") {
		t.Fatalf("%+v %d", got, len(o.list))
	}
	if x := newOutbox(f); len(x.list) != 0 {
		t.Fatal("发完要从文件里去掉")
	}
}

func TestDiskPeakSurvivesRestart(t *testing.T) {
	f := filepath.Join(t.TempDir(), "peaks.json")
	fired := 0
	mk := func() *peakLog {
		p := &peakLog{since: map[string]int64{}, usage: func() []Usage { return nil }, alert: func(Peak) { fired++ }}
		p.load(f)
		return p
	}
	low := SysInfo{}
	low.Disk, low.DiskFree = 95, 10
	at := time.Now().Unix()
	p := mk()
	for i := int64(0); i < 100; i += 5 {
		p.feed(Live{T: (at + i) * 1000}, low)
	}
	p.save()
	p = mk()
	for i := int64(2000); i < 2100; i += 5 {
		p.feed(Live{T: (at + i) * 1000}, low)
	}
	if fired != 1 {
		t.Fatal("磁盘告警次数", fired)
	}
}

func TestLoginLimit(t *testing.T) {
	h := ingestServer(t)
	login := func(pw, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/login", strings.NewReader(url.Values{"password": {pw}, "next": {"//evil.com"}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const same = "http://example.com"
	if w := login("pw", "http://evil.com"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	w := login("pw", same)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatal(w.Code, w.Header())
	}
	ck := w.Result().Cookies()[0]
	get := func() int {
		r := httptest.NewRequest("GET", "/api/ext", nil)
		r.AddCookie(ck)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if get() != 200 || !ck.HttpOnly {
		t.Fatal("凭证无效")
	}
	sess = &sessStore{fails: map[string]*failRec{}} // 重启后仍然有效
	if get() != 200 {
		t.Fatal("重启后要重新登录")
	}
	for i := 0; i < freeTries; i++ {
		if w := login("bad", same); w.Code != 401 {
			t.Fatal(i, w.Code)
		}
	}
	if w := login("pw", same); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("该等待", w.Code)
	}
	if get() != 200 {
		t.Fatal("已登录的不受影响")
	}
	password = "new"
	if get() != 401 {
		t.Fatal("改密码后旧凭证要失效")
	}
	if lockStep(5) != 4*time.Second || lockStep(100) < maxLock {
		t.Fatal(lockStep(5), lockStep(100))
	}
}

func TestDeviceToken(t *testing.T) {
	h := ingestServer(t)
	tok := devTokens.issue("nas")
	if w := call(h, "POST", "/api/v1/report", "id=nas", tok); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w := call(h, "POST", "/api/v1/report", "id=other", tok); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call(h, "GET", "/api/v1/services", "", tok); w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
	devTokens.revoke("nas")
	if w := call(h, "POST", "/api/v1/report", "id=nas", tok); w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestHistoryLong(t *testing.T) {
	f := filepath.Join(t.TempDir(), "m.json")
	h := newHistory()
	base := time.Now().Unix() / 10800 * 10800
	for i := int64(0); i < 48; i++ { // 12 小时
		h.add(Live{T: (base + i*900) * 1000, CPU: float64(i)})
	}
	delete(h.tiers, "90d") // 旧版本存的文件里没有这一档
	h.tiers["90d"] = &tier{Step: 10800, Keep: 720}
	h.save(f)
	n := newHistory()
	n.load(f)
	v := n.view("90d", 0)
	if len(v.Rows) != 4 || v.Rows[0].Avg[0] != 5.5 || v.Rows[3].Max[0] != 47 {
		t.Fatalf("%+v", v.Rows)
	}
}

// 刚装好、一个服务都没有时，列表要是 []，前端才不会停在「检测中」
func TestStateNoNull(t *testing.T) {
	ingestServer(t)
	b, _ := json.Marshal(buildState("x"))
	for _, k := range []string{`"svcs":null`, `"floors":null`, `"events":null`} {
		if strings.Contains(string(b), k) {
			t.Error(k)
		}
	}
}
