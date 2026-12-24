// 只够用的 MQTT 3.1.1 客户端：连接、遗嘱、QoS 0 发布和订阅、保活。
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

type mqttOpt struct {
	Addr, ID, User, Pass string
	TLS                  bool
	WillTopic, WillMsg   string
}

type mqttConn struct {
	c     net.Conn
	mu    sync.Mutex
	OnMsg func(topic string, payload []byte, retained bool)
}

const (
	mqttKeep = 60 // 秒
	mqttMax  = 1 << 20
)

func mqttStr(s string) []byte {
	return append(binary.BigEndian.AppendUint16(nil, uint16(len(s))), s...)
}

func mqttPacket(head byte, body []byte) []byte {
	out := []byte{head}
	n := len(body)
	for {
		b := byte(n % 128)
		if n /= 128; n > 0 {
			out = append(out, b|0x80)
			continue
		}
		return append(append(out, b), body...)
	}
}

func mqttRead(r *bufio.Reader) (head byte, body []byte, err error) {
	if head, err = r.ReadByte(); err != nil {
		return
	}
	n, shift := 0, 0
	for {
		b, e := r.ReadByte()
		if e != nil {
			return 0, nil, e
		}
		n |= int(b&0x7f) << shift
		if b&0x80 == 0 {
			break
		}
		if shift += 7; shift > 21 {
			return 0, nil, errors.New(tr("MQTT 数据不对"))
		}
	}
	if n > mqttMax {
		return 0, nil, errors.New(tr("MQTT 消息太大"))
	}
	body = make([]byte, n)
	_, err = io.ReadFull(r, body)
	return
}

var mqttWhy = map[byte]string{1: "服务器不支持这个协议版本", 2: "客户端 ID 被拒绝", 3: "服务器暂时不可用", 4: "用户名或密码不对", 5: "没有权限"} // i18n:ok

func mqttDial(ctx context.Context, o mqttOpt) (*mqttConn, *bufio.Reader, error) {
	d := &net.Dialer{Timeout: 8 * time.Second}
	var c net.Conn
	var err error
	if o.TLS {
		c, err = (&tls.Dialer{NetDialer: d}).DialContext(ctx, "tcp", o.Addr)
	} else {
		c, err = d.DialContext(ctx, "tcp", o.Addr)
	}
	if err != nil {
		return nil, nil, errors.New(tr("连不上 {0}：{1}", o.Addr, shortErr(err)))
	}
	flags := byte(0x02) // 每次都是新会话
	body := append(mqttStr("MQTT"), 4, 0)
	pay := mqttStr(o.ID)
	if o.WillTopic != "" {
		flags |= 0x04 | 0x20 // 遗嘱，保留
		pay = append(append(pay, mqttStr(o.WillTopic)...), mqttStr(o.WillMsg)...)
	}
	if o.User != "" {
		flags |= 0x80
		pay = append(pay, mqttStr(o.User)...)
		if o.Pass != "" {
			flags |= 0x40
			pay = append(pay, mqttStr(o.Pass)...)
		}
	}
	body[7] = flags
	body = append(binary.BigEndian.AppendUint16(body, mqttKeep), pay...)
	c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	if _, err = c.Write(mqttPacket(0x10, body)); err == nil {
		var h byte
		var b []byte
		if h, b, err = mqttRead(r); err == nil {
			if h>>4 != 2 || len(b) != 2 {
				err = errors.New(tr("对方不是 MQTT 服务器"))
			} else if b[1] != 0 {
				if err = errors.New(tr(mqttWhy[b[1]])); mqttWhy[b[1]] == "" {
					err = errors.New(tr("服务器拒绝连接，代码 {0}", b[1]))
				}
			}
		}
	}
	if err != nil {
		c.Close()
		return nil, nil, err
	}
	c.SetDeadline(time.Time{})
	return &mqttConn{c: c}, r, nil
}

func (m *mqttConn) write(b []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := m.c.Write(b)
	return err
}

func (m *mqttConn) Publish(topic string, payload []byte, retain bool) error {
	h := byte(0x30)
	if retain {
		h |= 1
	}
	return m.write(mqttPacket(h, append(mqttStr(topic), payload...)))
}

func (m *mqttConn) Subscribe(topics ...string) error {
	b := []byte{0, 1}
	for _, t := range topics {
		b = append(append(b, mqttStr(t)...), 0)
	}
	return m.write(mqttPacket(0x82, b))
}

func (m *mqttConn) Close() {
	m.write([]byte{0xe0, 0})
	m.c.Close()
}

// 收消息，直到断开。保活也在这里
func (m *mqttConn) Loop(r *bufio.Reader) error {
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		t := time.NewTicker(mqttKeep * time.Second / 2)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if m.write([]byte{0xc0, 0}) != nil {
					m.c.Close()
					return
				}
			}
		}
	}()
	for {
		m.c.SetReadDeadline(time.Now().Add(mqttKeep * 3 / 2 * time.Second))
		h, b, err := mqttRead(r)
		if err != nil {
			return err
		}
		switch h >> 4 {
		case 3:
			if len(b) < 2 {
				return errors.New(tr("MQTT 数据不对"))
			}
			n := int(binary.BigEndian.Uint16(b)) + 2
			if h>>1&3 > 0 { // 我们只订阅 QoS 0，不该收到
				return errors.New(tr("MQTT 数据不对"))
			}
			if n > len(b) {
				return errors.New(tr("MQTT 数据不对"))
			}
			if m.OnMsg != nil {
				m.OnMsg(string(b[2:n]), b[n:], h&1 == 1)
			}
		case 9:
			for _, c := range b[2:] {
				if c == 0x80 {
					return errors.New(tr("服务器不允许订阅需要的主题"))
				}
			}
		}
	}
}
