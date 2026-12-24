package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPageConf(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"id":"a","cameras":{"url":"http://127.0.0.1:1984"}}`:                                          true,
		`{"id":"a","cameras":{"url":"127.0.0.1:1984"}}`:                                                 false,
		`{"id":"a","cameras":{"url":"http://x","rtsp":"http://x"}}`:                                     false,
		`{"id":"a","subscriptions":{}}`:                                                                 true,
		`{"id":"a","traffic":{}}`:                                                                       false,
		`{"id":"a","traffic":{"clash":"http://127.0.0.1:9090"}}`:                                        true,
		`{"id":"a","subscriptions":{},"traffic":{"clash":"http://127.0.0.1:9090"}}`:                     false,
		`{"id":"a","subscriptions":{},"query":{"url":"javascript:1","list":"x","title":"y","link":""}}`: false,
	} {
		var s SvcConf
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatal(err)
		}
		if _, err := s.pageKind(); (err == nil) != want {
			t.Error(raw, err)
		}
	}
}

func withData(t *testing.T) string {
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	return dataDir
}

func TestBackup(t *testing.T) {
	d := withData(t)
	os.MkdirAll(filepath.Join(d, "traffic"), 0o700)
	put := func(n, s string) { os.WriteFile(filepath.Join(d, n), []byte(s), 0o600) }
	get := func(n string) string { b, _ := os.ReadFile(filepath.Join(d, n)); return string(b) }
	put("config.json", `{"a":1}`)
	put("password", "秘密")
	put("sessions.json", `{}`)
	put("traffic/2026-01-02.json", `{"date":"2026-01-02"}`)
	var b bytes.Buffer
	if err := writeBackup(&b); err != nil {
		t.Fatal(err)
	}
	m, err := readBackup(bytes.NewReader(b.Bytes()))
	if err != nil || len(m) != 2 || m["password"] != nil || m["sessions.json"] != nil {
		t.Fatal("密码和登录记录不该进备份", err, len(m))
	}
	put("config.json", `{"a":2}`)
	put("traffic/2026-01-02.json", `{}`)
	put("events.json", `[1]`)
	if err := stageRestore(m); err != nil || get("config.json") != `{"a":2}` {
		t.Fatal("重启前不该动", err)
	}
	applyRestore()
	if get("config.json") != `{"a":1}` || get("traffic/2026-01-02.json") != `{"date":"2026-01-02"}` || get("events.json") != `[1]` || get("password") != "秘密" || get("before-restore/config.json") != `{"a":2}` {
		t.Error("恢复结果不对")
	}
	if _, err := os.Stat(restoreDir()); err == nil {
		t.Error("用完没清掉")
	}
	for _, n := range []string{"../x.json", "/etc/x", "password", "traffic/../config.json", "traffic/x.json", "sessions.json"} {
		if backupName(n) {
			t.Error("不该认", n)
		}
	}
	if _, err := readBackup(strings.NewReader("junk")); err == nil {
		t.Error("乱文件不该过")
	}
	if _, err := readBackup(bytes.NewReader(b.Bytes()[:b.Len()/2])); err == nil {
		t.Error("残缺的不该过")
	}
}

func TestResetToken(t *testing.T) {
	d := withData(t)
	was := token("read-token")
	defer func() { readToken = was }()
	readToken = "old"
	if err := resetToken("read-token"); err != nil || token("read-token") == "old" {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(d, "read-token"))
	if strings.TrimSpace(string(b)) != token("read-token") {
		t.Error("文件和内存不一致")
	}
	if resetToken("password") == nil || resetToken("../x") == nil {
		t.Error("只认令牌")
	}
}

func TestTrimLog(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.log")
	var b strings.Builder
	for b.Len() < 5000 {
		b.WriteString("一行日志\n")
	}
	os.WriteFile(f, []byte(b.String()), 0o600)
	if err := trimLog(f, 10000, 1000); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(f); fi.Size() != int64(b.Len()) {
		t.Error("没超过不该动")
	}
	trimLog(f, 4000, 1000)
	got, _ := os.ReadFile(f)
	if len(got) > 1000 || len(got) < 900 || strings.Trim(strings.ReplaceAll(string(got), "一行日志\n", ""), "") != "" {
		t.Error("应留下完整的最后几行", len(got))
	}
}

func TestTrafficMeter(t *testing.T) {
	withData(t)
	old := trafConf
	trafConf = &TrafConf{Devices: map[string]string{"10.0.0.2": "手机", "10.0.1.*": "客厅"}}
	defer func() { trafConf = old }()
	os.MkdirAll(trafDir(), 0o700)
	m := &trafMeter{nodes: map[string]string{"HK": "A"}}
	mk := func(id string, up, down int64, node, host, ip string) conn {
		c := conn{ID: id, Upload: up, Download: down, Chains: []string{node, "Proxy"}}
		c.Metadata.Host, c.Metadata.SrcIP = host, ip
		return c
	}
	now := time.Date(2026, 5, 1, 23, 59, 0, 0, time.Local)
	m.feed([]conn{mk("1", 100, 1000, "HK", "a.com", "10.0.0.2")}, now) // 基线
	m.feed([]conn{mk("1", 150, 3000, "HK", "a.com", "10.0.0.2"), mk("2", 1, 10, "DIRECT", "b.com", "10.0.1.7"), mk("3", 0, 0, "REJECT", "c.com", "10.0.0.2")}, now)
	m.save()
	v := trafficFor("2026-05-01", false, "", "")
	if v.Total != "2 KB" || v.DirectTotal != "11 B" || len(v.Devs) != 1 || v.Devs[0].Key != "手机" || v.Subs[0].Key != "A" || len(v.Hosts) != 1 {
		t.Fatalf("%+v", v)
	}
	m.feed([]conn{mk("1", 150, 4000, "HK", "a.com", "10.0.0.2")}, now.Add(2*time.Minute))
	m.save()
	if a, b := proxyTotal(loadDay("2026-05-01"), "", ""), proxyTotal(loadDay("2026-05-02"), "", ""); a != 2050 || b != 1000 {
		t.Error("跨天要分开记", a, b)
	}
	// 重启后接着累加，不清零也不重复
	n := &trafMeter{nodes: m.nodes}
	n.feed([]conn{mk("1", 150, 9000, "HK", "a.com", "10.0.0.2")}, now.Add(3*time.Minute))
	n.save()
	if b := proxyTotal(loadDay("2026-05-02"), "手机", "A"); b != 1000 {
		t.Error("重启后不对", b)
	}
}

func TestSubs(t *testing.T) {
	d := withData(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1073741824; download=7.516e10; total=107374182400; expire=0")
	}))
	defer up.Close()
	r1, w1 := subRead, subWrite
	subRead, subWrite = readSubs, writeSubs
	defer func() { subRead, subWrite = r1, w1 }()
	if msg, err := subAdd("主力", up.URL+"/x?token=秘密"); err != nil {
		t.Fatal(msg, err)
	}
	v := subsView()
	if len(v) != 1 || v[0].Left != "29.0 GB" || v[0].Pct != 70 || v[0].Days != -1 || v[0].Level != "ok" {
		t.Errorf("%+v", v)
	}
	if b, _ := json.Marshal(v); strings.Contains(string(b), "token") {
		t.Error("链接里的密钥漏到页面了")
	}
	if fi, _ := os.Stat(filepath.Join(d, "subs.json")); fi.Mode().Perm() != 0o600 {
		t.Error("权限应是 600")
	}
	for _, c := range [][2]string{{"主力", up.URL}, {"", up.URL}, {"b", "ftp://x"}, {"b", "http://a b"}} {
		if _, err := subAdd(c[0], c[1]); err == nil {
			t.Error("不该加成", c)
		}
	}
}

func TestChatHistory(t *testing.T) {
	if l, err := chatHistory(`[{"role":"user","content":"a"},{"role":"assistant","content":"b"}]`); err != nil || len(l) != 2 {
		t.Error(err)
	}
	if _, err := chatHistory(`[{"role":"system","content":"a"}]`); err == nil {
		t.Error("只许 user 和 assistant")
	}
}

func TestStaticCache(t *testing.T) {
	get := func(u, enc string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", u, nil)
		r.Header.Set("Accept-Encoding", enc)
		w := httptest.NewRecorder()
		staticHandler(w, r)
		return w
	}
	want, _ := webFS.ReadFile("web/app.js")
	for i := 0; i < 2; i++ {
		w := get("/static/app.js", "gzip")
		z, err := gzip.NewReader(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(z); !bytes.Equal(b, want) {
			t.Error("压缩版内容不对")
		}
	}
	if w := get("/static/app.js", ""); !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Content-Encoding") != "" {
		t.Error("不支持压缩时要给原文")
	}
	old := pack.Load()
	defer pack.Store(old)
	pack.Store(newPack("en"))
	v := langVer()
	if w := get("/static/lang.js?l=en&v="+v, ""); !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || !strings.Contains(w.Body.String(), "Settings") {
		t.Error("英文包", w.Header())
	}
	pack.Store(newPack("zh"))
	if langVer() == v {
		t.Error("换语言后指纹要变")
	}
	if w := get("/static/lang.js?l=en&v="+v, ""); w.Header().Get("Cache-Control") != "no-cache" {
		t.Error("旧指纹不能长期缓存")
	}
}
