// 登录：密码换一个登录凭证（Cookie），90 天有效；改了密码全部失效。连续输错会越等越久。
// Basic 认证仍然能用（脚本、curl），同样受输错限制。
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessCookie = "mc_session"
	sessKeep   = 90 * 24 * time.Hour
	freeTries  = 5
	maxLock    = 15 * time.Minute
)

type failRec struct {
	n     int
	until time.Time
	last  time.Time
}

type sessStore struct {
	mu    sync.Mutex
	list  map[string]session // 凭证的哈希 → 这次登录
	ready bool
	fails map[string]*failRec
}

var sess = &sessStore{fails: map[string]*failRec{}}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// 密码也算进去，改了密码旧凭证就对不上
func sessHash(tok string) string {
	h := sha256.Sum256([]byte(tok + "\x00" + password))
	return hex.EncodeToString(h[:])
}

func sessFile() string { return filepath.Join(dataDir, "sessions.json") }

func (s *sessStore) loadLocked() {
	if s.ready {
		return
	}
	s.ready, s.list = true, map[string]session{}
	if b, err := os.ReadFile(sessFile()); err == nil {
		_ = json.Unmarshal(b, &s.list)
	}
	if s.list == nil {
		s.list = map[string]session{}
	}
}

func (s *sessStore) create(r *http.Request, now time.Time) string {
	tok := randHex(32)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	for k, t := range s.list {
		if t.Exp < now.Unix() {
			delete(s.list, k)
		}
	}
	s.list[sessHash(tok)] = session{Exp: now.Add(sessKeep).Unix(), At: now.Unix(), Seen: now.Unix(), Name: browserName(r.UserAgent()), IP: clientIP(r)}
	writeAtomic(sessFile(), s.list)
	return tok
}

func (s *sessStore) valid(r *http.Request, now time.Time) bool {
	c, err := r.Cookie(sessCookie)
	if err != nil || c.Value == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	k := sessHash(c.Value)
	x := s.list[k]
	if x.Exp <= now.Unix() {
		return false
	}
	if now.Unix()-x.Seen >= 600 { // 最近使用时间，十分钟记一次就够
		x.Seen, x.IP = now.Unix(), clientIP(r)
		if n := browserName(r.UserAgent()); n != "" {
			x.Name = n
		}
		s.list[k] = x
		writeAtomic(sessFile(), s.list)
	}
	return true
}

func (s *sessStore) drop(r *http.Request) {
	if c, err := r.Cookie(sessCookie); err == nil {
		s.mu.Lock()
		s.loadLocked()
		delete(s.list, sessHash(c.Value))
		writeAtomic(sessFile(), s.list)
		s.mu.Unlock()
	}
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// 对一次密码。wait > 0 = 还在等待期，这次没有核对
func (s *sessStore) try(ip, pw string, now time.Time) (ok bool, wait time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.fails[ip]
	if f != nil && now.Before(f.until) {
		return false, f.until.Sub(now)
	}
	if password != "" && subtle.ConstantTimeCompare([]byte(pw), []byte(password)) == 1 {
		delete(s.fails, ip)
		return true, 0
	}
	if len(s.fails) > 1000 {
		for k, x := range s.fails {
			if now.Sub(x.last) > time.Hour {
				delete(s.fails, k)
			}
		}
	}
	if f == nil || now.Sub(f.last) > time.Hour {
		f = &failRec{}
		s.fails[ip] = f
	}
	f.n++
	f.last = now
	if f.n >= freeTries {
		f.until = now.Add(min2d(lockStep(f.n), maxLock))
	}
	return false, 0
}

// 第 5 次输错起等 4 秒，之后每次翻倍，最多 15 分钟
func lockStep(n int) time.Duration {
	if n -= freeTries - 2; n > 20 {
		n = 20
	}
	return time.Second << n
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		o = r.Header.Get("Referer")
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}

// 登录后回到原来的页面，只认站内地址
func safeNext(s string) string {
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\\\r\n") || strings.HasPrefix(s, "/login") {
		return "/"
	}
	return s
}

func loginPage(w http.ResponseWriter, code int, msg, next string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	page.ExecuteTemplate(w, "login", map[string]string{"Msg": msg, "Next": next})
}

func waitText(d time.Duration) string {
	if d < time.Minute {
		return tr("{0} 秒", int(d.Seconds())+1)
	}
	return tr("{0} 分钟", int(d.Minutes())+1)
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	if r.Method != "POST" {
		next := safeNext(r.URL.Query().Get("next"))
		if sess.valid(r, now) {
			http.Redirect(w, r, next, http.StatusFound)
			return
		}
		loginPage(w, 200, "", next)
		return
	}
	if !sameOrigin(r) {
		http.Error(w, tr("来源不对"), 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	next := safeNext(r.FormValue("next"))
	ok, wait := sess.try(clientIP(r), r.FormValue("password"), now)
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		loginPage(w, 429, tr("输错太多次，{0}后再试", waitText(wait)), next)
		return
	}
	if !ok {
		loginPage(w, 401, tr("密码不对"), next)
		return
	}
	setSession(w, r, now)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	sess.drop(r)
	http.SetCookie(w, &http.Cookie{Name: sessCookie, Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// 页面用的登录检查。没通过时已经写好回应
func pageAuth(w http.ResponseWriter, r *http.Request) bool {
	now := time.Now()
	if sess.valid(r, now) {
		return true
	}
	if _, p, has := r.BasicAuth(); has {
		ok, wait := sess.try(clientIP(r), p, now)
		if ok {
			return true
		}
		if wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			http.Error(w, tr("输错太多次，稍后再试"), 429)
			return false
		}
	}
	if r.Method == "GET" && strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		return false
	}
	http.Error(w, tr("需要登录"), 401)
	return false
}

// ---------- 设备自己的令牌：只能替这一台上报 ----------

type tokenStore struct {
	mu    sync.Mutex
	m     map[string]string // 设备 id → 令牌的哈希
	ready bool
}

var devTokens = &tokenStore{}

func devTokenFile() string { return filepath.Join(dataDir, "device-tokens.json") }
func tokHash(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *tokenStore) loadLocked() {
	if !s.ready {
		s.ready, s.m = true, map[string]string{}
		if b, err := os.ReadFile(devTokenFile()); err == nil {
			_ = json.Unmarshal(b, &s.m)
		}
		if s.m == nil {
			s.m = map[string]string{}
		}
	}
}

func (s *tokenStore) issue(id string) string {
	t := "d_" + randHex(24)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	s.m[id] = tokHash(t)
	writeAtomic(devTokenFile(), s.m)
	return t
}

func (s *tokenStore) revoke(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if _, ok := s.m[id]; ok {
		delete(s.m, id)
		writeAtomic(devTokenFile(), s.m)
	}
}

// 令牌属于哪台设备；不是设备令牌返回空
func (s *tokenStore) owner(r *http.Request) string {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer d_")
	if !ok {
		return ""
	}
	h := tokHash("d_" + t)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	for id, x := range s.m {
		if subtle.ConstantTimeCompare([]byte(x), []byte(h)) == 1 {
			return id
		}
	}
	return ""
}

// 设备令牌能用的接口
func devTokenPath(p string) bool {
	return p == "/api/v1/report" || p == "/api/v1/device.sh" || p == "/api/v1/device.ps1" || p == "/api/v1/device-mac"
}

func safeHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "frame-ancestors 'none'; base-uri 'self'; object-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
}
