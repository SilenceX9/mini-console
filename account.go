// 账号：在网页上改密码、看哪些浏览器登录着、让它们退出。
package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// 一次登录。旧文件里只有到期时间，是一个数字
type session struct {
	Exp  int64  `json:"exp"`
	At   int64  `json:"at"`
	Seen int64  `json:"seen"`
	Name string `json:"name"`
	IP   string `json:"ip"`
}

func (s *session) UnmarshalJSON(b []byte) error {
	if n, err := strconv.ParseInt(string(b), 10, 64); err == nil {
		*s = session{Exp: n}
		return nil
	}
	type plain session
	return json.Unmarshal(b, (*plain)(s))
}

// 从 User-Agent 认个大概，只给人看
func browserName(ua string) string {
	pick := func(l [][2]string) string {
		for _, x := range l {
			if strings.Contains(ua, x[0]) {
				return x[1]
			}
		}
		return ""
	}
	sys := pick([][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Macintosh", "Mac"}, {"Windows", "Windows"}, {"Linux", "Linux"}})
	app := pick([][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS", "Chrome"}, {"Safari/", "Safari"}})
	return strings.Trim(sys+" · "+app, " ·")
}

type sessView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
	Seen int64  `json:"seen"`
	Me   bool   `json:"me"`
}

func (s *sessStore) mine(r *http.Request) string {
	if c, err := r.Cookie(sessCookie); err == nil && c.Value != "" {
		return sessHash(c.Value)
	}
	return ""
}

// 编号是哈希的前几位，不能拿来登录
func (s *sessStore) view(r *http.Request, now time.Time) []sessView {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	me, l := s.mine(r), []sessView{}
	for k, x := range s.list {
		if x.Exp > now.Unix() {
			l = append(l, sessView{k[:16], x.Name, x.IP, max(x.Seen, x.At), k == me})
		}
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].Me != l[j].Me {
			return l[i].Me
		}
		return l[i].Seen > l[j].Seen || l[i].Seen == l[j].Seen && l[i].ID < l[j].ID
	})
	return l
}

// id 为空 = 除了自己全部退出
func (s *sessStore) kick(r *http.Request, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	me := s.mine(r)
	for k := range s.list {
		if id == "" && k != me || id != "" && k[:16] == id {
			delete(s.list, k)
		}
	}
	writeAtomic(sessFile(), s.list)
}

func goodPassword(p string) error {
	switch {
	case len([]rune(p)) < 8:
		return errors.New(tr("新密码至少 8 位"))
	case len(p) > 200:
		return errors.New(tr("新密码太长"))
	case p != strings.TrimSpace(p) || strings.ContainsFunc(p, unicode.IsControl):
		return errors.New(tr("新密码前后不能有空格"))
	}
	return nil
}

// 先写好文件再换，写不成就还是旧密码。所有登录一起失效
func (s *sessStore) setPassword(p string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := filepath.Join(dataDir, "password")
	if err := os.WriteFile(f+".tmp", []byte(p+"\n"), 0o600); err != nil {
		return errors.New(tr("没保存成：{0}", err))
	}
	if err := os.Rename(f+".tmp", f); err != nil {
		return errors.New(tr("没保存成：{0}", err))
	}
	password = p
	s.ready, s.list = true, map[string]session{}
	writeAtomic(sessFile(), s.list)
	return nil
}

func setSession(w http.ResponseWriter, r *http.Request, now time.Time) {
	http.SetCookie(w, &http.Cookie{Name: sessCookie, Value: sess.create(r, now), Path: "/", MaxAge: int(sessKeep.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
}

func changePassword(w http.ResponseWriter, r *http.Request) error {
	now, old, p := time.Now(), r.FormValue("old"), r.FormValue("new")
	if err := goodPassword(p); err != nil {
		return err
	}
	if p != r.FormValue("again") {
		return errors.New(tr("两次输入的新密码不一样"))
	}
	ok, wait := sess.try(clientIP(r), old, now) // 和登录共用输错限制
	if wait > 0 {
		return errors.New(tr("输错太多次，{0}后再试", waitText(wait)))
	}
	if !ok {
		return errors.New(tr("当前密码不对"))
	}
	if p == old {
		return errors.New(tr("新密码和当前密码一样"))
	}
	if err := sess.setPassword(p); err != nil {
		return err
	}
	log.Print(tr("登录密码已在网页上修改，来自 {0}", clientIP(r)))
	setSession(w, r, now) // 这个浏览器保持登录
	return nil
}
