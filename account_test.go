package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAccount(t *testing.T) {
	h := ingestServer(t)
	sess = &sessStore{fails: map[string]*failRec{}}
	post := func(path string, v url.Values, ck *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://example.com")
		r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone) CriOS/1 Safari/1")
		if ck != nil {
			r.AddCookie(ck)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	in := func(ck *http.Cookie) bool {
		r := httptest.NewRequest("GET", "/api/ext", nil)
		r.AddCookie(ck)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code == 200
	}
	login := func(pw string) *http.Cookie {
		return post("/login", url.Values{"password": {pw}}, nil).Result().Cookies()[0]
	}
	a, b, c := login("pw"), login("pw"), login("pw")
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(a)
	l := sess.view(r, time.Now())
	if len(l) != 3 || !l[0].Me || l[1].Me || l[0].Name != "iPhone · Chrome" {
		t.Fatalf("%+v", l)
	}
	if post("/settings/session/drop", url.Values{"id": {l[0].ID}}, nil).Code != 401 {
		t.Fatal("没登录不能用")
	}
	var bID string
	r.Header.Del("Cookie")
	r.AddCookie(b)
	bID = sess.view(r, time.Now())[0].ID
	post("/settings/session/drop", url.Values{"id": {bID}}, a)
	if in(b) || !in(a) || !in(c) {
		t.Fatal("只该退出 b", in(a), in(b), in(c), bID, l)
	}
	post("/settings/session/drop", url.Values{"others": {"1"}}, a)
	if in(c) || !in(a) {
		t.Fatal("该退出其他")
	}
	if !strings.Contains(post("/settings/session/drop", url.Values{}, a).Body.String(), `"ok":false`) || !in(a) {
		t.Fatal("空参数不能当成全部退出")
	}
	c = login("pw")
	try := func(old, p, again string) string {
		return post("/settings/password", url.Values{"old": {old}, "new": {p}, "again": {again}}, a).Body.String()
	}
	for _, x := range [][3]string{{"bad", "longenough", "longenough"}, {"pw", "short", "short"}, {"pw", "longenough", "different1"}, {"pw", " longenough", " longenough"}} {
		if s := try(x[0], x[1], x[2]); !strings.Contains(s, `"ok":false`) || password != "pw" {
			t.Fatal(x, s)
		}
	}
	w := post("/settings/password", url.Values{"old": {"pw"}, "new": {"longenough"}, "again": {"longenough"}}, a)
	if !strings.Contains(w.Body.String(), `"ok":true`) || len(w.Result().Cookies()) != 1 {
		t.Fatal(w.Body)
	}
	if in(a) || in(c) || !in(w.Result().Cookies()[0]) {
		t.Fatal("别的浏览器要退出，自己保持登录")
	}
	f := filepath.Join(dataDir, "password")
	fi, _ := os.Stat(f)
	if readSecret("password") != "longenough" || fi.Mode().Perm() != 0o600 {
		t.Fatal("文件没换")
	}
}

func TestOldSessions(t *testing.T) {
	ingestServer(t)
	exp := time.Now().Add(time.Hour).Unix()
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: sessCookie, Value: "tok"})
	os.WriteFile(sessFile(), []byte(`{"`+sessHash("tok")+`":`+strconv.FormatInt(exp, 10)+`}`), 0o600)
	sess = &sessStore{fails: map[string]*failRec{}}
	if !sess.valid(r, time.Now()) {
		t.Fatal("升级后不能把人踢下线")
	}
}
