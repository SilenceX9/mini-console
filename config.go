// 配置 data/config.json：名称、监听地址、服务清单、本地模型。文件不存在就用默认值。写错了启动时直接说明哪里错。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Link struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	Hint string `json:"hint"`
}

type Config struct {
	Name     string     `json:"name"`   // 页面标题
	Short    string     `json:"short"`  // 设备切换按钮上的短名
	Listen   string     `json:"listen"` // 默认 0.0.0.0:8780
	Links    []Link     `json:"links"`  // 其他设备用哪些地址连得到这里，「添加设备」里可选
	Services []SvcConf  `json:"services"`
	LLM      LLM        `json:"local_model"`
	Docker   DockerConf `json:"docker"`

	Report string `json:"-"` // 上报脚本和令牌的位置，给页面拼示例命令
	Token  string `json:"-"`
}

type SvcConf struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Group     string    `json:"group"`
	Check     string    `json:"check"` // http tcp launchd job
	Target    string    `json:"target"`
	Expect    int       `json:"expect"`
	Every     int       `json:"every"` // 秒
	Label     string    `json:"label"`
	Port      int       `json:"port"`
	Icon      string    `json:"icon"`
	Note      string    `json:"note"`
	NoRestart bool      `json:"no_restart"`
	Query     *Query    `json:"query"`
	Cameras   *CamConf  `json:"cameras"`
	Subs      *SubConf  `json:"subscriptions"`
	Traffic   *TrafConf `json:"traffic"`
}

var cfg = Config{}

func (c Config) JSON() string {
	links := c.Links
	if links == nil {
		links = []Link{}
	}
	return string(mustJSON(map[string]any{"name": c.Name, "short": c.Short, "links": links, "report": c.Report, "token": c.Token}))
}

func (s SvcConf) item() (Item, error) {
	it := Item{ID: s.ID, Name: s.Name, Group: groupAlias(s.Group), Note: s.Note, Target: s.Target, Expect: s.Expect, Label: s.Label, LinkPort: s.Port, Icon: s.Icon, NoRestart: s.NoRestart, Query: s.Query, Cams: s.Cameras, Subs: s.Subs, Traffic: s.Traffic,
		Every: time.Duration(s.Every) * time.Second}
	if !reExtID.MatchString(s.ID) {
		return it, errors.New(tr("id 只能用小写字母、数字、- 和 _，最长 40"))
	}
	if it.Name == "" {
		it.Name = s.ID
	}
	kind, err := s.pageKind()
	if err != nil {
		return it, err
	}
	if it.Group == "" {
		it.Group = "其他" // i18n:ok
	}
	if s.Every < 0 || s.Every > 0 && s.Every < 15 {
		return it, errors.New(tr("every 至少 15 秒"))
	}
	if it.Every == 0 {
		it.Every = time.Minute
	}
	if s.Label != "" && !reLabel.MatchString(s.Label) {
		return it, errors.New(tr("label 不对"))
	}
	if s.Check == "" && kind != "" {
		it.Kind = kind
		return it, nil
	}
	switch s.Check {
	case "http":
		u, err := url.Parse(s.Target)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return it, errors.New(tr("target 要是 http:// 或 https:// 开头的网址"))
		}
		it.Kind = "http"
	case "tcp":
		if !strings.Contains(s.Target, ":") {
			return it, errors.New(tr("target 要写成 地址:端口"))
		}
		it.Kind = "tcp"
	case "launchd", "job":
		if s.Label == "" {
			return it, errors.New(tr("要填 label"))
		}
		it.Kind = "launchd"
		if s.Check == "job" { // 定时任务：看上次退出码，不给重启
			it.Kind, it.NoRestart = "exit0", true
		}
	default:
		return it, errors.New(tr("check 只能是 http、tcp、launchd、job"))
	}
	return it, nil
}

func parseConfig(b []byte, c Config) (Config, []Item, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields() // 字段名拼错要说出来，不能悄悄忽略
	if err := d.Decode(&c); err != nil {
		return c, nil, err
	}
	if err := c.LLM.checkIdle(); err != nil {
		return c, nil, err
	}
	var list []Item
	seen := map[string]bool{}
	for i, s := range c.Services {
		it, err := s.item()
		if err == nil && seen[it.ID] {
			err = errors.New(tr("id 重复"))
		}
		if p := it.pageKey(); err == nil && p != "" {
			if seen[p] {
				err = errors.New(tr("cameras、subscriptions、traffic 各只能有一个"))
			}
			seen[p] = true
		}
		if err != nil {
			return c, nil, errors.New(tr("第 {0} 个服务（{1}）：{2}", i+1, s.ID, err))
		}
		seen[it.ID] = true
		list = append(list, it)
	}
	return c, list, nil
}

func portOf(addr string) string { return addr[strings.LastIndex(addr, ":")+1:] }

func loadConfig() {
	if b, err := os.ReadFile(filepath.Join(dataDir, "config.json")); err == nil {
		c, list, err := parseConfig(b, cfg)
		if err != nil {
			log.Fatal(tr("config.json 有错：{0}", err))
		}
		cfg = c
		items = append(items, list...)
	}
	if cfg.Name == "" {
		if cfg.Name, _ = sh("/usr/sbin/scutil", "--get", "ComputerName"); cfg.Name == "" {
			cfg.Name = tr("这台 Mac")
		}
	}
	if cfg.Short == "" {
		cfg.Short = cfg.Name
	}
	if listen == "" {
		if listen = cfg.Listen; listen == "" {
			listen = "0.0.0.0:8780"
		}
	}
	if cfg.Report == "" {
		dir := strings.ReplaceAll(strings.Replace(filepath.Dir(dataDir), home, "~", 1), " ", "\\ ")
		cfg.Report, cfg.Token = dir+"/bin/report", dir+"/data/ingest-token"
	}
	if cfg.LLM.URL != "" && itemByID("mlx") == nil {
		items = append(items, Item{ID: "mlx", Name: "本地模型" /* i18n:ok 显示时翻，见 allItems */, Group: "AI", Kind: "http", Target: cfg.LLM.health(), Label: cfg.LLM.Label, Page: "/mlx", Every: time.Minute})
	}
}
