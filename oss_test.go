package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	c, list, err := parseConfig([]byte(`{"name":"家","services":[{"id":"web","check":"http","target":"http://127.0.0.1:80/","label":"com.a.b"},{"id":"bk","check":"job","label":"com.a.c"}],"local_model":{"type":"ollama","url":"http://127.0.0.1:11434"}}`), Config{})
	if err != nil || c.Name != "家" || len(list) != 2 || list[0].Every != time.Minute || !list[1].NoRestart || c.LLM.health() != "http://127.0.0.1:11434/api/version" {
		t.Fatalf("%v %+v", err, list)
	}
	for _, bad := range []string{`{"nmae":"x"}`, `{"services":[{"id":"A B","check":"tcp","target":"a:1"}]}`, `{"services":[{"id":"a","check":"http","target":"file:///etc"}]}`,
		`{"services":[{"id":"a","check":"launchd"}]}`, `{"services":[{"id":"a","check":"tcp","target":"a:1"},{"id":"a","check":"tcp","target":"a:1"}]}`, `{"services":[{"id":"a","check":"launchd","label":"../x"}]}`} {
		if _, _, err := parseConfig([]byte(bad), Config{}); err == nil {
			t.Error("该报错", bad)
		}
	}
}

func TestFirstRun(t *testing.T) {
	dataDir = filepath.Join(t.TempDir(), "a", "data")
	firstRun()
	pw := password
	fi, err := os.Stat(filepath.Join(dataDir, "password"))
	if err != nil || fi.Mode().Perm() != 0o600 || len(pw) < 16 || pushToken == readToken {
		t.Fatal(err, pw)
	}
	if firstRun(); password != pw {
		t.Fatal("第二次启动不能换密码")
	}
}

func TestExport(t *testing.T) {
	h := ingestServer(t)
	mux := http.NewServeMux()
	registerExport(mux)
	readToken = "rd"
	h2 := auth(mux)
	if w := call(h2, "GET", "/metrics", "", "bad"); w.Code != 401 {
		t.Fatal(w.Code)
	}
	call(h, "POST", "/api/v1/report", `{"id":"q","name":"a\"b","status":"bad","message":"x"}`, ingestToken)
	w := call(h2, "GET", "/metrics", "", "rd")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `mini_console_service_up{id="q",name="a\"b",group="其他"} 0`) {
		t.Fatal(w.Code, w.Body)
	}
	var st exportState
	if w := call(h2, "GET", "/api/v1/state", "", "rd"); json.Unmarshal(w.Body.Bytes(), &st) != nil || st.Down != 1 {
		t.Fatal(w.Body)
	}
	if w := call(h, "POST", "/api/v1/report", "id=q", "rd"); w.Code != 401 {
		t.Fatal("只读令牌不能上报", w.Code)
	}
}

func TestChannels(t *testing.T) {
	var body map[string]any
	var path, authz string
	code := 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, authz, body = r.URL.Path, r.Header.Get("Authorization"), nil
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(code)
	}))
	defer s.Close()
	m := Message{Title: "🔴 坏了", Text: "• **甲**：[打开](http://x)", Color: "red", At: 5}
	if err := sendTo(Channel{Type: "ntfy", URL: s.URL, Topic: "t", Token: "k"}, m); err != nil || path != "/" || body["topic"] != "t" || body["priority"] != 4.0 || authz != "Bearer k" || body["message"] != "• 甲：打开 http://x" {
		t.Fatal(err, path, body, authz)
	}
	if err := sendTo(Channel{Type: "webhook", URL: s.URL + "/h"}, m); err != nil || path != "/h" || body["level"] != "down" {
		t.Fatal(err, body)
	}
	code = 500
	if sendTo(Channel{Type: "webhook", URL: s.URL}, m) == nil {
		t.Fatal("500 要算失败")
	}
	dataDir = t.TempDir()
	if err := saveNotify(notifyCfg{Channels: []Channel{{Type: "webhook", URL: "http://a/SECRET"}}}); err != nil || len(loadNotify().Channels) != 1 {
		t.Fatal(err)
	}
	if b := string(mustJSON(settingsView(httptest.NewRequest("GET", "/", nil)))); strings.Contains(b, "SECRET") {
		t.Fatal("页面上不该看到密钥", b)
	}
}

func TestOllama(t *testing.T) {
	loaded := `{"models":[]}`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			io.WriteString(w, loaded)
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"a"},{"name":"b"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	l := LLM{Type: "ollama", URL: s.URL + "/"}
	if up, m := l.state(); !up || m != "" || l.pick("", m, l.models()) != "a" || l.pick("b", m, l.models()) != "b" || l.pick("zz", m, l.models()) != "a" {
		t.Fatal(up, m)
	}
	loaded = `{"models":[{"name":"b"}]}`
	if up, m := l.state(); !up || m != "b" {
		t.Fatal(up, m)
	}
	s.Close()
	if up, _ := l.state(); up {
		t.Fatal("连不上")
	}
}

// 假的 MQTT 服务器：记下收到的消息，也能往下发
type fakeBroker struct {
	net.Listener
	mu   sync.Mutex
	got  map[string]string
	n    map[string]int
	conn net.Conn
	subs int
}

func newBroker(t *testing.T, code byte) *fakeBroker {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBroker{Listener: l, got: map[string]string{}, n: map[string]int{}}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			mqttRead(r)
			c.Write([]byte{0x20, 2, 0, code})
			b.mu.Lock()
			b.conn = c
			b.mu.Unlock()
			for {
				h, p, err := mqttRead(r)
				if err != nil {
					break
				}
				b.mu.Lock()
				switch h >> 4 {
				case 3:
					n := int(binary.BigEndian.Uint16(p)) + 2
					b.got[string(p[2:n])] = string(p[n:])
					b.n[string(p[2:n])]++
				case 8:
					b.subs++
				}
				b.mu.Unlock()
			}
		}
	}()
	t.Cleanup(func() { l.Close() })
	return b
}

func (b *fakeBroker) wait(t *testing.T, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		b.mu.Lock()
		ok := f()
		b.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等不到")
}

func TestHass(t *testing.T) {
	ingestServer(t)
	restarted := make(chan string, 9)
	old := kickstart
	kickstart = func(l string) (string, error) { restarted <- l; return "", nil }
	defer func() { kickstart = old }()
	b := newBroker(t, 0)
	h := &hassLink{kick: make(chan struct{}, 1)}
	if err := h.save(hassCfg{On: true, Addr: b.Addr().String(), Restart: []string{"asr", "guard", "没有"}}); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	c := h.cfg
	h.mu.Unlock()
	top := "homeassistant/device/" + c.Node + "/config"
	b.wait(t, func() bool { return b.got[c.topic("state")] != "" && b.subs > 0 })
	var d struct {
		Dev  map[string]any            `json:"dev"`
		O    map[string]any            `json:"o"`
		Cmps map[string]map[string]any `json:"cmps"`
	}
	b.mu.Lock()
	json.Unmarshal([]byte(b.got[top]), &d)
	b.mu.Unlock()
	if d.Cmps["restart_asr"]["command_topic"] == nil || d.Cmps["restart_guard"] != nil || d.Cmps["svc_sub"] == nil || d.O["name"] == nil || d.Dev["ids"] == nil {
		t.Fatalf("%+v", d)
	}
	for id, m := range d.Cmps {
		if m["p"] == nil || m["unique_id"] == nil || m["state_topic"] == nil && m["command_topic"] == nil {
			t.Error(id, m)
		}
	}
	send := func(topic, p string, retain byte) {
		b.conn.Write(mqttPacket(0x30|retain, append(mqttStr(topic), p...)))
	}
	send(c.topic("restart/asr"), "PRESS", 1)  // 保留消息不认
	send(c.topic("restart/sub"), "PRESS", 0)  // 没勾选
	send(c.topic("restart/asr"), "rm -rf", 0) // 内容不对
	send(c.topic("restart/asr"), "PRESS", 0)
	want := itemByID("asr").Label
	if l := <-restarted; l != want {
		t.Fatal(l)
	}
	time.Sleep(50 * time.Millisecond)
	if len(restarted) != 0 {
		t.Fatal("多重启了")
	}
	b.mu.Lock()
	was := b.n[top]
	b.mu.Unlock()
	send("homeassistant/status", "online", 0)
	b.wait(t, func() bool { return b.n[top] > was })
	c.On, c.Pass = false, ""
	if err := h.save(c); err != nil {
		t.Fatal(err)
	}
	b.wait(t, func() bool { return b.got[top] == "" })
}

func TestMQTTRefused(t *testing.T) {
	b := newBroker(t, 5)
	if _, _, err := mqttDial(context.Background(), mqttOpt{Addr: b.Addr().String(), ID: "x"}); err == nil || err.Error() != "没有权限" {
		t.Fatal(err)
	}
	if string(mqttPacket(0x30, make([]byte, 200))[:3]) != "\x30\xc8\x01" {
		t.Fatal("长度编码")
	}
}
