// 按功能做好的几种页面：监控中心 /cams、订阅用量 /subs、流量统计 /traffic、接口查询 /q/<id>。
// config.json 里给服务加上对应的一段就有页面；前三种各只能有一个。
package main

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type CamConf struct {
	URL     string            `json:"url"`     // go2rtc 的地址，如 http://127.0.0.1:1984
	RTSP    string            `json:"rtsp"`    // 给别的播放器用的地址开头，如 rtsp://用户:密码@192.168.1.10:8554；不填就不显示
	Viewers map[string]string `json:"viewers"` // 谁在看：IP → 名字
	Names   map[string]string `json:"-"`
}

type SubConf struct {
	Clash  string `json:"clash"` // mihomo / Clash 的接口地址，填了才有节点和延迟
	Secret string `json:"secret"`
}

type TrafConf struct {
	Clash   string            `json:"clash"`
	Secret  string            `json:"secret"`
	Devices map[string]string `json:"devices"` // IP → 名字；几个 IP 写同一个名字就算一台；末尾可以用 *
	Dir     string            `json:"-"`       // 已经有别的程序在采集时，直接读它的目录
}

var (
	camConf  *CamConf
	subConf  *SubConf
	trafConf *TrafConf
)

func checkHTTP(field, s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return errors.New(tr("{0} 要是 http:// 或 https:// 开头的网址", field))
	}
	return nil
}

// 检查写法，顺便决定不填 check 时怎么查
func (s SvcConf) pageKind() (string, error) {
	kind, n := "", 0
	if s.Query != nil {
		if n++; s.Query.check() != nil {
			return "", s.Query.check()
		}
	}
	if s.Cameras != nil {
		kind, n = "cams", n+1
		if err := checkHTTP("cameras.url", s.Cameras.URL); err != nil {
			return "", err
		}
		if u, err := url.Parse(s.Cameras.RTSP); s.Cameras.RTSP != "" && (err != nil || u.Scheme != "rtsp" && u.Scheme != "rtsps" || u.Host == "") {
			return "", errors.New(tr("cameras.rtsp 要是 rtsp:// 开头的地址"))
		}
	}
	if s.Subs != nil {
		kind, n = "subs", n+1
		if s.Subs.Clash != "" {
			if err := checkHTTP("subscriptions.clash", s.Subs.Clash); err != nil {
				return "", err
			}
		}
	}
	if s.Traffic != nil {
		kind, n = "traffic", n+1
		if err := checkHTTP("traffic.clash", s.Traffic.Clash); err != nil {
			return "", err
		}
	}
	if n > 1 {
		return "", errors.New(tr("一个服务只能有一种页面"))
	}
	return kind, nil
}

func (it Item) pageKey() string {
	switch {
	case it.Cams != nil:
		return "/cams"
	case it.Subs != nil:
		return "/subs"
	case it.Traffic != nil:
		return "/traffic"
	case it.Query != nil:
		return "/q/" + it.ID
	}
	return ""
}

// 有专用页面的服务，进去就是那个页面；完整的状态和记录仍在 /s/<id>
func addPages() {
	for i, it := range items {
		p := it.pageKey()
		if p == "" {
			continue
		}
		items[i].Page = p
		tab, icon := strings.TrimPrefix(p, "/"), ""
		switch {
		case it.Cams != nil:
			camConf, icon = it.Cams, "video"
		case it.Subs != nil:
			subConf, icon = it.Subs, "rss"
		case it.Traffic != nil:
			trafConf, icon = it.Traffic, "chart"
		default:
			tab, icon = "q-"+it.ID, "search"
		}
		if it.Icon != "" {
			icon = it.Icon
		}
		if _, ok := ownTabs[p]; !ok {
			ownTabs[p] = navLink{Tab: tab, Icon: icon, Name: it.Name}
		}
	}
}

func pageItem(page string) *Item {
	for _, it := range allItems() {
		if it.Page == page {
			return itemByID(it.ID)
		}
	}
	return nil
}

// 页面标题和侧栏里的叫法一致
func pageName(it *Item) string {
	if o, ok := ownTabs[it.Page]; ok {
		return tr(o.Name)
	}
	return it.Name
}

func startPages() {
	if subConf != nil {
		go quotaLoop()
	}
	if trafConf != nil && trafConf.Dir == "" {
		go meterTraffic.loop()
	}
}

func registerPages(mux *http.ServeMux) {
	registerQuery(mux)
	registerCams(mux)
	registerSubs(mux)
	registerTraffic(mux)
}

// 不填 check 的服务用它自己的办法查
func pageProbe(kind string) error {
	switch kind {
	case "cams":
		_, err := go2rtcStreams()
		return err
	case "subs":
		return subsProbe()
	case "traffic":
		return meterTraffic.probe()
	}
	return errors.New(tr("未知检查类型"))
}

// ---------- 侧栏里的数字 ----------

var navNum struct {
	sync.Mutex
	at   time.Time
	busy bool
	v    map[string][2]string // 标签 → 文字、颜色
}

func navCount() map[string][2]string {
	m := map[string][2]string{}
	if subConf != nil {
		if t := subsNav(); t[0] != "" {
			m["subs"] = t
		}
	}
	if trafConf != nil {
		m["traffic"] = [2]string{humanBytes(proxyTotal(loadDay(time.Now().Format("2006-01-02")), "", "")), ""}
	}
	if camConf != nil {
		if s, err := go2rtcStreams(); err != nil {
			m["cams"] = [2]string{tr("连不上"), "bad"}
		} else {
			m["cams"] = [2]string{tr("{0} 路", len(mainIDs(s))), ""}
		}
	}
	return m
}

// 在后台重算，不让页面等
func navNums() map[string][2]string {
	navNum.Lock()
	defer navNum.Unlock()
	if !navNum.busy && time.Since(navNum.at) > 30*time.Second {
		navNum.busy = true
		go func() {
			defer func() {
				if x := recover(); x != nil {
					log.Print("nav: ", x)
				}
			}()
			v := navCount()
			navNum.Lock()
			navNum.v, navNum.at, navNum.busy = v, time.Now(), false
			navNum.Unlock()
		}()
	}
	return navNum.v
}

func navReset() {
	navNum.Lock()
	navNum.at = time.Time{}
	navNum.Unlock()
}

// 复制用的地址：Show 里没有密码
type Addr struct {
	Name string `json:"name"`
	Show string `json:"show"`
	URL  string `json:"url"`
}
