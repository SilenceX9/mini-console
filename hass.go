// Home Assistant：经 MQTT 自动发现，把整机读数和每个服务的状态变成一个「设备」。默认关。
// 重启按钮要逐个服务勾选才会出现；命令只认勾选过的服务，不认保留消息（免得重连时重放旧命令）。
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type hassCfg struct {
	On      bool              `json:"on"`
	Addr    string            `json:"addr"` // 主机:端口
	TLS     bool              `json:"tls"`
	User    string            `json:"user"`
	Pass    string            `json:"pass"`
	Prefix  string            `json:"prefix"`
	Node    string            `json:"node"`    // 固定不变的设备 ID，第一次保存时生成
	Restart []string          `json:"restart"` // 允许从 HA 重启的服务
	Known   map[string]string `json:"known"`   // 发布过的实体 → 平台，少了的要通知 HA 删掉
}

type hassLink struct {
	mu     sync.Mutex
	cfg    hassCfg
	state  string // 给页面看：off connecting ok error
	msg    string
	cancel context.CancelFunc
	done   chan struct{}
	kick   chan struct{}
}

var hass = &hassLink{state: "off", kick: make(chan struct{}, 1)}

func hassFile() string { return filepath.Join(dataDir, "hass.json") }

func (h *hassLink) load() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if b, err := os.ReadFile(hassFile()); err == nil {
		_ = json.Unmarshal(b, &h.cfg)
	}
}

func (h *hassLink) nudge() {
	select {
	case h.kick <- struct{}{}:
	default:
	}
}

func (h *hassLink) set(state, msg string) {
	h.mu.Lock()
	h.state, h.msg = state, msg
	h.mu.Unlock()
}

func (c hassCfg) topic(s string) string { return "mini-console/" + c.Node + "/" + s }

func normHass(c, old hassCfg) (hassCfg, error) {
	c.Addr, c.User, c.Prefix = strings.TrimSpace(c.Addr), strings.TrimSpace(c.User), strings.Trim(strings.TrimSpace(c.Prefix), "/")
	if c.Prefix == "" {
		c.Prefix = "homeassistant"
	}
	if strings.ContainsAny(c.Prefix, "+# ") {
		return c, errors.New(tr("发现前缀不对"))
	}
	if c.Addr != "" {
		if _, _, err := net.SplitHostPort(c.Addr); err != nil {
			c.Addr = net.JoinHostPort(strings.Trim(c.Addr, "[]"), map[bool]string{true: "8883", false: "1883"}[c.TLS])
		}
	} else if c.On {
		return c, errors.New(tr("要填 MQTT 服务器地址"))
	}
	if c.Pass == "" && c.User == old.User && c.Addr == old.Addr { // 换了地址不能把旧密码带过去
		c.Pass = old.Pass
	}
	if c.Node, c.Known = old.Node, old.Known; c.Node == "" {
		c.Node = "mc" + randHex(4)
	}
	ok := []string{}
	for _, id := range c.Restart {
		if it := itemByID(id); it != nil && it.Label != "" && !it.NoRestart && !slices.Contains(ok, id) {
			ok = append(ok, id)
		}
	}
	c.Restart = ok
	return c, nil
}

// 自动发现的内容
func hassDiscovery(c hassCfg, list []Item) (map[string]any, map[string]string) {
	st, cmps, known := c.topic("state"), map[string]any{}, map[string]string{}
	add := func(id, p string, m map[string]any) {
		m["p"], m["unique_id"] = p, c.Node+"_"+id
		cmps[id], known[id] = m, p
	}
	num := func(id, name, unit, class, icon string) {
		m := map[string]any{"name": name, "state_topic": st, "unit_of_measurement": unit, "state_class": "measurement", "value_template": "{{ value_json.host." + id + " | default('None') }}"}
		if class != "" {
			m["device_class"] = class
		}
		if icon != "" {
			m["icon"] = icon
		}
		add(id, "sensor", m)
	}
	num("cpu_percent", "CPU", "%", "", "mdi:chip")
	num("gpu_percent", "GPU", "%", "", "mdi:expansion-card")
	num("memory_percent", tr("内存"), "%", "", "mdi:memory")
	num("temperature_celsius", tr("芯片温度"), "°C", "temperature", "")
	num("power_watts", tr("整机功耗"), "W", "power", "")
	num("energy_kwh_total", tr("累计用电"), "kWh", "energy", "")
	cmps["energy_kwh_total"].(map[string]any)["state_class"] = "total_increasing" // 能源面板只认这种
	num("disk_free_gb", tr("磁盘剩余"), "GB", "data_size", "")
	add("services_down", "sensor", map[string]any{"name": tr("异常服务数"), "state_topic": st, "state_class": "measurement", "icon": "mdi:alert-circle-outline", "value_template": "{{ value_json.services_down }}"})
	add("problem", "binary_sensor", map[string]any{"name": tr("整机问题"), "state_topic": st, "device_class": "problem", "value_template": "{{ 'ON' if value_json.problems else 'OFF' }}"})
	for _, it := range list {
		add("svc_"+it.ID, "binary_sensor", map[string]any{"name": it.Name, "state_topic": st, "device_class": "connectivity", "value_template": "{{ value_json.up.get('" + it.ID + "', 'None') }}"})
		if slices.Contains(c.Restart, it.ID) {
			add("restart_"+it.ID, "button", map[string]any{"name": tr("重启 {0}", it.Name), "command_topic": c.topic("restart/" + it.ID), "device_class": "restart"})
		}
	}
	dev := map[string]any{"ids": []string{c.Node}, "name": cfg.Name, "mf": "mini-console"}
	if h := sysSnapshot().HW; h.Chip != "" {
		dev["mdl"] = h.Chip
	}
	return map[string]any{"dev": dev, "o": map[string]any{"name": "mini-console"}, "cmps": cmps, "availability_topic": c.topic("status"), "qos": 0}, known
}

func hassState() []byte {
	e := exportNow()
	up := map[string]string{}
	for _, s := range e.Services {
		if s.Known {
			up[s.ID] = map[bool]string{true: "ON", false: "OFF"}[s.Up]
		}
	}
	return mustJSON(map[string]any{"host": e.Host, "problems": e.Problems, "services_down": e.Down, "up": up})
}

func (h *hassLink) announce(m *mqttConn, c hassCfg) error {
	top := c.Prefix + "/device/" + c.Node + "/config"
	d, known := hassDiscovery(c, allItems())
	h.mu.Lock()
	old := h.cfg.Known
	h.mu.Unlock()
	gone := false
	cm := d["cmps"].(map[string]any)
	for id, p := range old {
		if known[id] == "" { // 只写平台 = 让 HA 删掉这个实体
			cm[id], gone = map[string]any{"p": p}, true
		}
	}
	if gone {
		if err := m.Publish(top, mustJSON(d), true); err != nil {
			return err
		}
		for id := range old {
			if known[id] == "" {
				delete(cm, id)
			}
		}
	}
	if err := m.Publish(top, mustJSON(d), true); err != nil {
		return err
	}
	h.mu.Lock()
	h.cfg.Known = known
	writeAtomic(hassFile(), h.cfg)
	h.mu.Unlock()
	if err := m.Publish(c.topic("status"), []byte("online"), true); err != nil {
		return err
	}
	return m.Publish(c.topic("state"), hassState(), true)
}

func itemsSig(list []Item) string {
	var b strings.Builder
	b.WriteString(langCode()) // 换了语言也要重发实体名
	for _, it := range list {
		b.WriteString(it.ID + "\x00" + it.Name + "\x01")
	}
	return b.String()
}

func (h *hassLink) session(ctx context.Context, c hassCfg) error {
	m, r, err := mqttDial(ctx, mqttOpt{Addr: c.Addr, ID: "mini-console-" + c.Node, User: c.User, Pass: c.Pass, TLS: c.TLS, WillTopic: c.topic("status"), WillMsg: "offline"})
	if err != nil {
		return err
	}
	again := make(chan struct{}, 1)
	m.OnMsg = func(topic string, p []byte, retained bool) {
		if topic == c.Prefix+"/status" {
			if string(p) == "online" { // HA 刚重启，重新报一遍
				select {
				case again <- struct{}{}:
				default:
				}
			}
			return
		}
		id, ok := strings.CutPrefix(topic, c.topic("restart/"))
		it := itemByID(id)
		if !ok || retained || string(p) != "PRESS" || !slices.Contains(c.Restart, id) || it == nil || it.Label == "" || it.NoRestart {
			return
		}
		log.Print(tr("Home Assistant 请求重启 {0}", id))
		go restartService(*it)
	}
	errc := make(chan error, 1)
	go func(r *bufio.Reader) { errc <- m.Loop(r) }(r)
	subs := []string{c.Prefix + "/status"}
	if len(c.Restart) > 0 {
		subs = append(subs, c.topic("restart/+"))
	}
	if err = m.Subscribe(subs...); err == nil {
		err = h.announce(m, c)
	}
	if err != nil {
		m.c.Close()
		return err
	}
	h.set("ok", "")
	sig := itemsSig(allItems())
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			on := h.cfg.On
			h.mu.Unlock()
			if on {
				m.Publish(c.topic("status"), []byte("offline"), true)
			} else { // 关掉就把设备从 HA 里去掉
				for _, t := range []string{c.Prefix + "/device/" + c.Node + "/config", c.topic("status"), c.topic("state")} {
					m.Publish(t, nil, true)
				}
			}
			m.Close()
			return nil
		case err := <-errc:
			m.c.Close()
			return err
		case <-again:
			err = h.announce(m, c)
		case <-t.C:
		case <-h.kick:
		}
		if s := itemsSig(allItems()); s != sig { // 接入或移除了服务
			sig = s
			err = h.announce(m, c)
		} else if err == nil {
			err = m.Publish(c.topic("state"), hassState(), true)
		}
		if err != nil {
			m.c.Close()
			return err
		}
	}
}

func (h *hassLink) start() {
	h.mu.Lock()
	c := h.cfg
	if !c.On {
		h.state, h.msg = "off", ""
		h.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel, h.done = cancel, make(chan struct{})
	h.state, h.msg = "connecting", ""
	done := h.done
	h.mu.Unlock()
	go func() {
		defer close(done)
		wait := 5 * time.Second
		for ctx.Err() == nil {
			t0 := time.Now()
			err := h.session(ctx, c)
			if ctx.Err() != nil {
				return
			}
			why := tr("连接断开")
			if err != nil {
				why = shortErr(err)
			}
			h.set("error", why)
			log.Print(tr("Home Assistant（MQTT）：{0}，{1}后重连", why, wait))
			if time.Since(t0) > time.Minute {
				wait = 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min2d(wait*2, 5*time.Minute)
		}
	}()
}

func (h *hassLink) stop() {
	h.mu.Lock()
	cancel, done := h.cancel, h.done
	h.cancel = nil
	h.mu.Unlock()
	if cancel != nil {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
}

func (h *hassLink) save(c hassCfg) error {
	h.mu.Lock()
	n, err := normHass(c, h.cfg)
	if err == nil {
		h.cfg = n
		writeAtomic(hassFile(), n)
	}
	h.mu.Unlock()
	if err != nil {
		return err
	}
	h.stop()
	h.start()
	return nil
}
