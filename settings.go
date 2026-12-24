// 设置页 /settings：通知渠道、心跳、Home Assistant、读数接口、退出登录。密钥只写不读，页面上看不到原文。
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type chanView struct {
	Key  string `json:"key"`
	Type string `json:"type"`
	Name string `json:"name"`
	Lock bool   `json:"lock"` // 来自 feishu.json，页面上不能删
}

func hostOnly(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Host
	}
	return "—"
}

func (c Channel) label() string {
	switch c.Type {
	case "webhook":
		return hostOnly(c.URL)
	case "ntfy":
		if c.URL == "" {
			return "ntfy.sh"
		}
		return hostOnly(c.URL)
	case "telegram":
		return tr("会话 {0}", c.Chat)
	case "feishu":
		return "data/feishu.json"
	}
	return ""
}

// 地址里可能有密钥，给页面的只是哈希
func (c Channel) pub() string { return tokHash(c.key())[:16] }

func saveNotify(c notifyCfg) error {
	c2 := notifyCfg{Heartbeat: c.Heartbeat, Channels: []Channel{}}
	for _, x := range c.Channels {
		if x.Type != "feishu" {
			c2.Channels = append(c2.Channels, x)
		}
	}
	notifyMu.Lock()
	defer notifyMu.Unlock()
	b, _ := json.MarshalIndent(c2, "", "  ")
	if err := os.WriteFile(notifyFile()+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(notifyFile()+".tmp", notifyFile())
}

func settingsView(r *http.Request) map[string]any {
	n := loadNotify()
	chans := []chanView{}
	for _, c := range n.Channels {
		chans = append(chans, chanView{c.pub(), c.Type, c.label(), c.Type == "feishu"})
	}
	hass.mu.Lock()
	h := hass.cfg
	ha := map[string]any{"on": h.On, "addr": h.Addr, "tls": h.TLS, "user": h.User, "hasPass": h.Pass != "", "prefix": h.Prefix, "restart": h.Restart, "state": hass.state, "msg": hass.msg}
	hass.mu.Unlock()
	can := []map[string]string{}
	for _, it := range allItems() {
		if it.Label != "" && !it.NoRestart {
			can = append(can, map[string]string{"id": it.ID, "name": it.Name})
		}
	}
	p := meter.view(time.Now())
	out.mu.Lock()
	wait := len(out.list)
	out.mu.Unlock()
	return map[string]any{"sessions": sess.view(r, time.Now()), "version": version, "tokens": tokenList(), "channels": chans, "heartbeat": n.Heartbeat != "", "heartHost": hostOnly(n.Heartbeat), "pending": wait, "hass": ha, "restartable": can, "lang": langCode(), "langs": pickLangs(), "power": map[string]any{"price": p.Price, "unit": p.Unit, "units": powerUnits}}
}

func registerNotify(mux *http.ServeMux) {
	postW := func(path string, f func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "POST only", 405)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			if err := f(w, r); err != nil {
				jsonOut(w, map[string]any{"ok": false, "msg": err.Error()})
				return
			}
			jsonOut(w, map[string]any{"ok": true})
		})
	}
	post := func(path string, f func(r *http.Request) error) {
		postW(path, func(_ http.ResponseWriter, r *http.Request) error { return f(r) })
	}
	postW("/settings/password", changePassword)
	post("/settings/session/drop", func(r *http.Request) error {
		id := r.FormValue("id")
		if id == "" && r.FormValue("others") != "1" {
			return errors.New(tr("没有这个登录"))
		}
		sess.kick(r, id)
		return nil
	})
	mux.HandleFunc("/settings", func(w http.ResponseWriter, r *http.Request) { render(w, "settings", view{Tab: "settings"}) })
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) { noStoreJSON(w, r, settingsView(r)) })
	form := func(r *http.Request) (Channel, error) {
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		c := Channel{Type: f("type"), URL: f("url"), Topic: f("topic"), Token: f("token"), Chat: f("chat")}
		if c.Type == "feishu" {
			return c, errors.New(tr("飞书在 data/feishu.json 里配置"))
		}
		return c, validChannel(c)
	}
	test := func(c Channel) error {
		err := sendTo(c, Message{Title: tr("{0}：测试通知", cfg.Name), Text: tr("收到这条就说明能正常发送。"), Color: "blue", At: time.Now().Unix()})
		if err != nil {
			return errors.New(tr("没发出去：{0}", shortErr(err)))
		}
		return nil
	}
	// 先发一条测试，发得出去才保存
	post("/settings/channel", func(r *http.Request) error {
		c, err := form(r)
		if err != nil {
			return err
		}
		n := loadNotify()
		for _, x := range n.Channels {
			if x.key() == c.key() {
				return errors.New(tr("已经有这个渠道了"))
			}
		}
		if len(n.Channels) >= 10 {
			return errors.New(tr("最多 10 个渠道"))
		}
		if err := test(c); err != nil {
			return err
		}
		n.Channels = append(n.Channels, c)
		return saveNotify(n)
	})
	find := func(r *http.Request) (notifyCfg, int) {
		n := loadNotify()
		for i, c := range n.Channels {
			if c.pub() == r.FormValue("key") {
				return n, i
			}
		}
		return n, -1
	}
	post("/settings/channel/test", func(r *http.Request) error {
		n, i := find(r)
		if i < 0 {
			return errors.New(tr("没有这个渠道"))
		}
		return test(n.Channels[i])
	})
	post("/settings/channel/delete", func(r *http.Request) error {
		n, i := find(r)
		if i < 0 || n.Channels[i].Type == "feishu" {
			return errors.New(tr("没有这个渠道"))
		}
		n.Channels = append(n.Channels[:i:i], n.Channels[i+1:]...)
		return saveNotify(n)
	})
	post("/settings/heartbeat", func(r *http.Request) error {
		u := strings.TrimSpace(r.FormValue("url"))
		if u != "" {
			if err := validChannel(Channel{Type: "webhook", URL: u}); err != nil {
				return err
			}
		}
		n := loadNotify()
		n.Heartbeat = u
		return saveNotify(n)
	})
	post("/settings/hass", func(r *http.Request) error {
		r.ParseForm()
		return hass.save(hassCfg{On: r.FormValue("on") == "1", Addr: r.FormValue("addr"), TLS: r.FormValue("tls") == "1", User: r.FormValue("user"), Pass: r.FormValue("pass"), Prefix: r.FormValue("prefix"), Restart: r.Form["restart"]})
	})
	post("/settings/lang", func(r *http.Request) error {
		err := setLang(r.FormValue("lang"))
		hass.nudge()
		return err
	})
	post("/settings/power", func(r *http.Request) error { return meter.setPrice(r.FormValue("price"), r.FormValue("unit")) })
	mux.HandleFunc("/settings/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		jsonOut(w, map[string]any{"token": token("read-token")})
	})
}
