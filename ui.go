package main

// 页面模板和内联图标。样式和脚本在 web/（内嵌进二进制）。

import (
	"fmt"
	"html/template"
	"strings"
)

type Hero struct{ Sprite, Title, Sub string }

func newHero(sprite, title, sub string) Hero { return Hero{sprite, title, sub} }

func hue(s string) int {
	h := 0
	for _, c := range s {
		h = (h*31 + int(c)) % 360
	}
	return h
}

func initial(s string) string {
	s = strings.TrimPrefix(s, "www.")
	if s == "" {
		return "·"
	}
	if strings.Trim(s, "0123456789.:") == "" {
		return "#"
	}
	return strings.ToUpper(string([]rune(s)[0]))
}

func ms(n int) string {
	if n <= 0 {
		return "超时"
	}
	return fmt.Sprintf("%d ms", n)
}

var funcs = template.FuncMap{"site": func() Config { return cfg }, "scripts": func() []string { return privScripts }, "hue": hue, "initial": initial, "ms": ms, "asset": asset, "hero": newHero, "topNav": func() []navLink { return topNav }, "navAreas": navAreas}

const sprite = `<svg width="0" height="0" style="position:absolute" aria-hidden="true"><defs>
<symbol id="i-globe" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></symbol>
<symbol id="i-refresh" viewBox="0 0 24 24"><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/><path d="M8 16H3v5"/></symbol>
<symbol id="i-down" viewBox="0 0 24 24"><path d="M12 5v14"/><path d="m19 12-7 7-7-7"/></symbol>
<symbol id="i-up" viewBox="0 0 24 24"><path d="M12 19V5"/><path d="m5 12 7-7 7 7"/></symbol>
<symbol id="i-log" viewBox="0 0 24 24"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 13h4"/><path d="M10 17h4"/></symbol>
<symbol id="i-box" viewBox="0 0 24 24"><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/></symbol>
<symbol id="i-restart" viewBox="0 0 24 24"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/></symbol>
<symbol id="i-ext" viewBox="0 0 24 24"><path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/></symbol>
<symbol id="i-rss" viewBox="0 0 24 24"><path d="M4 11a9 9 0 0 1 9 9"/><path d="M4 4a16 16 0 0 1 16 16"/><circle cx="5" cy="19" r="1"/></symbol>
<symbol id="i-chart" viewBox="0 0 24 24"><path d="M3 3v18h18"/><path d="M7 16v-5"/><path d="M12 16V8"/><path d="M17 16v-3"/></symbol>
<symbol id="i-shield" viewBox="0 0 24 24"><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/></symbol>
<symbol id="i-cpu" viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="16" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M15 2v2M15 20v2M2 15h2M2 9h2M20 15h2M20 9h2M9 2v2M9 20v2"/></symbol>
<symbol id="i-bot" viewBox="0 0 24 24"><path d="M12 8V4H8"/><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M2 14h2M20 14h2M15 13v2M9 13v2"/></symbol>
<symbol id="i-spark" viewBox="0 0 24 24"><path d="M12 3l1.9 5.8a2 2 0 0 0 1.3 1.3L21 12l-5.8 1.9a2 2 0 0 0-1.3 1.3L12 21l-1.9-5.8a2 2 0 0 0-1.3-1.3L3 12l5.8-1.9a2 2 0 0 0 1.3-1.3z"/></symbol>
<symbol id="i-film" viewBox="0 0 24 24"><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M7 3v18M17 3v18M3 12h18M3 7.5h4M3 16.5h4M17 7.5h4M17 16.5h4"/></symbol>
<symbol id="i-search" viewBox="0 0 24 24"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></symbol>
<symbol id="i-hdd" viewBox="0 0 24 24"><path d="M22 12H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><path d="M6 16h.01M10 16h.01"/></symbol>
<symbol id="i-eye" viewBox="0 0 24 24"><path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/></symbol>
<symbol id="i-clock" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/></symbol>
<symbol id="i-layout" viewBox="0 0 24 24"><rect x="3" y="3" width="7" height="9"/><rect x="14" y="3" width="7" height="5"/><rect x="14" y="12" width="7" height="9"/><rect x="3" y="16" width="7" height="5"/></symbol>
<symbol id="i-term" viewBox="0 0 24 24"><path d="m4 17 6-6-6-6"/><path d="M12 19h8"/></symbol>
<symbol id="i-link" viewBox="0 0 24 24"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></symbol>
<symbol id="i-copy" viewBox="0 0 24 24"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></symbol>
<symbol id="i-cal" viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/></symbol>
<symbol id="i-laptop" viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="11" rx="2"/><path d="M2 19h20"/></symbol>
<symbol id="i-monitor" viewBox="0 0 24 24"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/></symbol>
<symbol id="i-phone" viewBox="0 0 24 24"><rect x="5" y="2" width="14" height="20" rx="2"/><path d="M12 18h.01"/></symbol>
<symbol id="i-zap" viewBox="0 0 24 24"><path d="M13 2 3 14h9l-1 8 10-12h-9z"/></symbol>
<symbol id="i-check" viewBox="0 0 24 24"><path d="M20 6 9 17l-5-5"/></symbol>
<symbol id="i-alert" viewBox="0 0 24 24"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3z"/><path d="M12 9v4M12 17h.01"/></symbol>
<symbol id="i-gauge" viewBox="0 0 24 24"><path d="m12 14 4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/></symbol>
<symbol id="i-nodes" viewBox="0 0 24 24"><rect x="9" y="2" width="6" height="6" rx="1"/><rect x="2" y="16" width="6" height="6" rx="1"/><rect x="16" y="16" width="6" height="6" rx="1"/><path d="M5 16v-3a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v3M12 12V8"/></symbol>
<symbol id="i-edit" viewBox="0 0 24 24"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/></symbol>
<symbol id="i-chev" viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></symbol>
<symbol id="i-video" viewBox="0 0 24 24"><path d="m22 8-6 4 6 4z"/><rect x="2" y="6" width="14" height="12" rx="2"/></symbol>
<symbol id="i-play" viewBox="0 0 24 24"><path d="m6 4 14 8-14 8z"/></symbol>
<symbol id="i-trash" viewBox="0 0 24 24"><path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></symbol>
<symbol id="i-plus" viewBox="0 0 24 24"><path d="M12 5v14M5 12h14"/></symbol>
<symbol id="i-grid" viewBox="0 0 24 24"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/></symbol>
<symbol id="i-image" viewBox="0 0 24 24"><rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/></symbol>
<symbol id="i-expand" viewBox="0 0 24 24"><path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/></symbol>
<symbol id="i-stop" viewBox="0 0 24 24"><rect x="5" y="5" width="14" height="14" rx="2"/></symbol>
<symbol id="i-gear" viewBox="0 0 24 24"><path d="M4 6h10M18 6h2M4 12h2M10 12h10M4 18h7M15 18h5"/><circle cx="16" cy="6" r="2"/><circle cx="8" cy="12" r="2"/><circle cx="13" cy="18" r="2"/></symbol>
<symbol id="i-x" viewBox="0 0 24 24"><path d="M18 6 6 18M6 6l12 12"/></symbol>
<symbol id="i-plug" viewBox="0 0 24 24"><path d="M12 22v-5M9 8V2M15 8V2"/><path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8z"/></symbol>
<symbol id="i-bell" viewBox="0 0 24 24"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a2 2 0 0 0 3.4 0"/></symbol>
<symbol id="i-send" viewBox="0 0 24 24"><path d="m22 2-7 20-4-9-9-4z"/><path d="M22 2 11 13"/></symbol>
</defs></svg>`

var page = template.Must(template.New("").Funcs(funcs).Parse(`
{{define "head"}}<!doctype html><html lang="zh"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta name="theme-color" content="#0b0c0e"><meta name="color-scheme" content="dark">
<meta name="apple-mobile-web-app-capable" content="yes"><title>{{site.Name}}</title>
<link rel="stylesheet" href="{{asset "app.css"}}">{{range scripts}}<script defer src="{{asset .}}"></script>{{end}}<script defer src="{{asset "app.js"}}"></script>{{if or .Dev (eq .Tab "home")}}<script defer src="{{asset "chip.js"}}"></script>{{end}}<script defer src="{{asset "live.js"}}"></script></head><body class="p-{{.Tab}}" data-site="{{site.JSON}}">` + sprite + `
<aside class="side"><div class="side-hd"><a class="brand" href="/"><svg class="ic"><use href="#i-monitor"/></svg>{{site.Name}}</a><a href="/" class="sum {{.SumCls}}" id="sum">{{.Sum}}</a></div>
<button type="button" class="cmd-trigger" data-cmd><svg class="ic"><use href="#i-search"/></svg><span>搜索</span><kbd>⌘K</kbd></button>
<nav id="nav">{{template "nav" .}}</nav><script>try{JSON.parse(localStorage.navshut||"[]").forEach(function(g){document.querySelectorAll("#nav .ng").forEach(function(e){if(e.dataset.g===g)e.classList.add("shut")})})}catch(e){}(function(){var s=document.querySelector(".side"),o=s.querySelector("nav .on");try{s.scrollTop=+sessionStorage.getItem("navy")||0}catch(e){}if(o){var r=o.getBoundingClientRect();if(r.bottom>innerHeight-20||r.top<0||r.right>innerWidth||r.left<0)o.scrollIntoView({block:"center",inline:"center"})}})()</script>
</aside><main>{{end}}
{{define "nav"}}{{range topNav}}<a href="{{.Href}}" class="pg{{if eq $.Tab .Tab}} on{{end}}"><svg class="ic"><use href="#i-{{.Icon}}"/></svg><span>{{.Name}}</span></a>{{end}}{{range navAreas .Tab .Svc}}<div class="ng" data-g="{{.Name}}"><button type="button" class="ng-hd" data-ng>{{.Name}}<em></em><svg class="ic"><use href="#i-chev"/></svg></button><div class="ng-bd">{{range $i, $_ := .Links}}<a href="{{.Href}}" data-id="{{.ID}}" class="{{if .Own}}pg{{end}}{{if ge $i 8}} ov{{end}}{{if .On}} on{{end}}"{{if .On}} aria-current="page"{{end}}><svg class="ic"><use href="#i-{{.Icon}}"/></svg><span>{{.Name}}</span><em{{if .Own}} data-nav="{{.Tab}}"{{else}} data-st="{{.ID}}"{{end}}></em></a>{{end}}{{if gt .Rest 0}}<button type="button" class="navmore" data-more>其余 {{.Rest}} 个</button>{{end}}</div></div>{{end}}{{end}}
{{define "foot"}}</main></body></html>{{end}}
{{define "login"}}<!doctype html><html lang="zh"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta name="theme-color" content="#0b0c0e"><title>登录 · {{site.Name}}</title><link rel="stylesheet" href="{{asset "app.css"}}"></head><body class="p-login">` + sprite + `
<form class="login" method="post" action="/login"><h1><svg class="ic"><use href="#i-monitor"/></svg>{{site.Name}}</h1><input type="hidden" name="next" value="{{.Next}}"><input type="text" name="username" value="mini" autocomplete="username" hidden>
<label for="pw">密码</label><input id="pw" type="password" name="password" autocomplete="current-password" required autofocus{{if .Msg}} aria-invalid="true" aria-describedby="lmsg"{{end}}>{{if .Msg}}<p id="lmsg" role="alert">{{.Msg}}</p>{{end}}<button class="p">登录</button></form></body></html>{{end}}
{{define "settings"}}{{template "head" .}}
<div class="hero row"><div><h1>设置</h1><p id="stsub"></p></div><span class="sp"></span><form method="post" action="/logout"><button>退出登录</button></form></div>
<section class="panel"><div class="bar"><h2>通知</h2><span class="sp"></span><div class="seg" id="sttype"><button type="button" data-t0="ntfy">ntfy</button><button type="button" data-t0="telegram">Telegram</button><button type="button" data-t0="webhook">Webhook</button></div></div>
<div id="stchans"></div><form class="stform" id="stadd"></form></section>
<section class="panel"><div class="bar"><h2>心跳</h2><small id="hbst"></small></div><p class="cnote">每分钟访问一次这个地址。这台 Mac 断电或断网时，由对方来通知你。</p><form class="stform" id="sthb"><label>心跳地址<input type="url" name="url" placeholder="https://hc-ping.com/…"></label><button class="p">保存</button></form></section>
<section class="panel"><div class="bar"><h2>Home Assistant</h2><small id="hast"></small></div><p class="cnote">经 MQTT 自动发现。HA 里会多出一个设备：整机读数和每个服务的状态。</p>
<form class="stform" id="stha"><label>MQTT 服务器<input type="text" name="addr" placeholder="192.168.1.10:1883" autocomplete="off"></label><label>用户名<input type="text" name="user" autocomplete="off"></label><label>密码<input type="password" name="pass" autocomplete="new-password"></label><label class="chk"><input type="checkbox" name="tls" value="1">加密连接（TLS）</label>
<details class="more1"><summary>允许从 HA 重启的服务</summary><div class="picks2" id="harst"></div></details><div class="row"><button class="p" name="go">连接</button><button type="button" id="haoff" hidden>断开并从 HA 移除</button></div></form></section>
<section class="panel" id="power"><div class="bar"><h2>电费</h2><small id="pwst"></small></div><form class="stform" id="stpw"><label>每度电价<input type="text" inputmode="decimal" name="price" placeholder="0.56" autocomplete="off"></label><label>货币<select name="unit"></select></label><button class="p">保存</button></form></section>
<section class="panel"><div class="bar"><h2>读数接口</h2><span class="sp"></span><button type="button" id="rdtok"><svg class="ic"><use href="#i-copy"/></svg>复制只读令牌</button></div><p class="cnote">Prometheus 抓 <code>/metrics</code>，其他程序读 <code>/api/v1/state</code>。请求头带 <code>Authorization: Bearer 令牌</code>。</p></section>
<script defer src="{{asset "settings.js"}}"></script>
{{template "foot"}}{{end}}
{{define "missing"}}{{template "head" .}}<div class="hero"><h1>{{.Title}}</h1></div><a class="btn p" href="/">回概览</a>{{template "foot"}}{{end}}
{{define "hero"}}<div class="hero"><h1>{{.Title}}</h1><p>{{.Sub}}</p></div>{{end}}

{{define "deck"}}<section class="deck" id="tiles" data-dev="{{.}}" aria-label="整机负载">
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="cpu"><div class="mt-hd"><span>CPU</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="gpu"><div class="mt-hd"><span>GPU</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
<div class="core"><canvas id="chip" aria-hidden="true"></canvas><div class="cname" id="cname"></div><div class="port nin"><span>下行</span><b>—</b></div><div class="port nout"><span>上行</span><b>—</b></div><div class="port dr"><span>磁盘读</span><b>—</b></div><div class="port dw"><span>磁盘写</span><b>—</b></div></div>
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="mem"><div class="mt-hd"><span>内存</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="hot"><div class="mt-hd"><span>芯片温度</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
</section>{{end}}
{{define "home"}}{{template "head" .}}
<div class="hero row"><div><h1 id="headline" class="headline"><i></i><span>检测中</span></h1><p id="subline"></p></div><span class="sp"></span><div class="seg dsw" id="devs" aria-label="看哪台设备" hidden></div></div>
<div id="alerts" aria-live="polite"></div>
<div class="nowbox"><section class="panel day" id="day" aria-label="过去 24 小时"><div class="bar"><h2>过去 24 小时</h2><span class="dkey"><i></i>CPU<i></i>GPU<i></i>中断</span><span class="sp"></span><button type="button" class="link" id="dayback">回到现在</button></div>
<div class="drail" role="slider" tabindex="0" aria-label="回看时间" aria-valuemin="0" aria-valuemax="1440"><canvas aria-hidden="true"></canvas><div class="dstrip" aria-hidden="true"></div><div class="dlate"></div><div class="dcur"><em>现在</em></div></div><div class="xax" aria-hidden="true"></div></section>
{{template "deck" ""}}</div>
<div class="cols2">
<section class="panel" aria-label="服务"><div class="bar"><h2>服务</h2><div class="seg" id="filter"></div><span class="sp"></span><input type="search" id="q" placeholder="搜索" aria-label="搜索服务"><div class="seg" id="view" aria-label="显示方式"><button type="button" data-view="brief">概要</button><button type="button" data-view="list">列表</button><button type="button" data-view="office">办公室</button></div></div>
<div class="groups" id="list"></div>
<div class="stage" id="stage" aria-label="办公室" hidden><div class="floors" id="floors" hidden></div><div class="scene" id="office"><img class="bg" loading="lazy" src="{{asset "img/office.webp"}}" alt="" width="1760" height="1074">
<i class="led" style="left:46%;top:20%"></i><i class="led d2" style="left:49%;top:17%"></i><i class="led d3" style="left:36%;top:28%"></i><i class="led d2" style="left:20%;top:37%"></i><i class="led d3" style="left:55%;top:15%"></i>
<div id="people"></div></div></div></section>
<div class="rail"><section aria-label="占用排行"><div class="bar"><h2 id="whottl">谁在用</h2><small id="whosub"></small><span class="sp"></span><div class="seg" id="whoby"><button type="button" data-by="cpu">CPU</button><button type="button" data-by="gpu">GPU</button><button type="button" data-by="mb">内存</button></div></div><div class="who" id="who"><p class="mut">读取中…</p></div></section>
<section aria-label="最近发生"><div class="bar"><h2>最近发生</h2><span class="sp"></span><button type="button" class="link" id="evmore" hidden></button></div><ul class="events" id="evlist"></ul></section></div>
</div>
<script type="application/json" id="boot">{{.Boot}}</script>
<script defer src="{{asset "day.js"}}"></script>
{{template "foot"}}{{end}}

{{define "hw"}}{{template "head" .}}
<div class="hero row"><div><h1>硬件</h1><p id="hwsub"></p></div><span class="sp"></span><div class="seg" id="hwrange"><button type="button" data-r="live">实时</button><button type="button" data-r="1h">1 小时</button><button type="button" data-r="24h">24 小时</button><button type="button" data-r="7d">7 天</button><button type="button" data-r="90d">90 天</button></div></div>
<div class="charts" id="charts"></div>
<section class="panel power" id="power" hidden><div class="bar"><h2>用电</h2><small id="pwnote"></small><span class="sp"></span><a class="link" id="pwset" href="/settings#power"></a></div><div class="stat three" id="pwstat"></div><div class="pwbars" id="pwbars" role="img"></div><div class="xax" id="pwax"></div></section>
<section class="panel"><div class="bar"><h2>进程</h2><small>CPU、GPU 为 1 分钟平均</small><span class="sp"></span></div><table class="ptable" id="ptable"><thead><tr><th>名称</th><th><button type="button" class="link" data-sort="cpu">CPU</button></th><th><button type="button" class="link" data-sort="gpu">GPU</button></th><th><button type="button" class="link" data-sort="mb">内存</button></th></tr></thead><tbody></tbody></table><p class="note1">CPU 和 GPU 是占整机的比例。内存包含已压缩和换出的部分。</p></section>
<section class="panel" id="peaks"><div class="bar"><h2>高峰记录</h2><small>持续偏高时自动记下谁在用</small><span class="sp"></span><button type="button" class="link" id="sysmute"></button></div><div class="peaks" id="peaklist"><p class="mut">读取中…</p></div></section>
{{template "foot"}}{{end}}

{{define "svc"}}{{template "head" .}}<div id="svc" data-id="{{.Svc.ID}}">
<div class="hero row"><div><h1 id="svttl">{{.Svc.Name}}</h1><p id="svsub"></p></div><span class="sp"></span><div class="svact" id="svact"></div></div>
<div class="svparts" id="svparts" hidden></div>
<div class="svban" id="svban"></div>
{{if .Dev}}{{template "deck" .Dev}}{{end}}
<div class="seg svrange" id="svrange" hidden><button type="button" data-r="1h">1 小时</button><button type="button" data-r="24h">24 小时</button><button type="button" data-r="7d">7 天</button></div>
<div class="charts svcharts" id="svcharts" hidden></div>
<p class="note1" id="svnoload" hidden>暂无负载数据。上报时带上 pid，控制台会自动统计 CPU、GPU 和内存。</p>
<section class="panel" id="svmet" hidden><div class="bar"><h2>指标</h2></div><div class="metrics"></div></section>
<div class="svcols"><section class="panel"><div class="bar"><h2>可用率</h2></div><div id="svup"></div></section>
<section class="panel"><div class="bar"><h2>记录</h2></div><div id="svev"></div></section></div>
<dl class="svinfo" id="svinfo"></dl></div>
<script defer src="{{asset "svc.js"}}"></script>
{{template "foot"}}{{end}}

{{define "connect"}}{{template "head" .}}
<div class="hero row"><div><h1>接入</h1><p>添加电脑、NAS，或让自己的服务显示在控制台</p></div></div>
<section class="panel" id="add"><div class="bar"><h2>添加设备</h2><span class="sp"></span><div class="seg" id="ados"><button type="button" data-os="win">Windows</button><button type="button" data-os="mac">Mac</button><button type="button" data-os="linux">Linux / NAS</button></div></div>
<div class="adform"><label>显示名称<input type="text" id="adname" maxlength="20" autocomplete="off"></label>
<div class="adnet"><span>它怎么连到这里</span><div class="seg" id="adnet"></div></div><small class="adnote" id="adnote"></small>
<label class="chk"><input type="checkbox" id="adalert">断开时告警</label></div>
<ol class="adstep"><li id="adhow"></li><li>点「复制命令」，粘贴进去，回车。之后开机会自动上报。命令里有令牌，别发给别人。<div class="code"><pre id="adcode"></pre><button type="button" class="p" id="adcopy"><svg class="ic"><use href="#i-copy"/></svg>复制命令</button></div></li>
<li><span id="adst" aria-live="polite"></span></li></ol>
<details class="more1"><summary>连不上，或想停用</summary><ul class="adhelp" id="adhelp"></ul></details></section>
<section class="panel"><div class="bar"><h2>接入服务</h2><span class="sp"></span><div class="seg" id="cnkind"><button type="button" data-n="0">定时任务</button><button type="button" data-n="1">常驻服务</button><button type="button" data-n="2">查本机网址</button><button type="button" data-n="3">发通知</button></div></div>
<p class="cnote" id="cnote"></p><div class="code"><pre id="cncode"></pre><button type="button" id="cncopy"><svg class="ic"><use href="#i-copy"/></svg>复制</button></div>
<p class="cnote" id="cnfar">在别的电脑上运行：地址换成 <span id="cnbase"></span>，TOKEN 换成下面复制的令牌，去掉 pid。</p><div class="adtools"><button type="button" id="cpai"><svg class="ic"><use href="#i-spark"/></svg>复制说明给 AI</button><button type="button" id="cptoken"><svg class="ic"><use href="#i-copy"/></svg>复制令牌</button></div>
<details class="more1"><summary>全部字段</summary><pre id="cnhelp"></pre></details></section>
<section class="panel"><div class="bar"><h2>已接入</h2><small id="cncount"></small></div><div id="cnlist"><p class="mut">读取中…</p></div></section>
<script defer src="{{asset "connect.js"}}"></script>
{{template "foot"}}{{end}}

{{define "mlx"}}{{template "head" .}}{{template "hero" (hero "mlx" "本地模型" "输入文字或图片，直接测试")}}
<div class="card" style="margin-top:12px"><div class="top"><span class="ico"><svg class="ic"><use href="#i-cpu"/></svg></span><div class="nm"><b>本地模型</b><small>{{.Model}}</small></div><span class="pill {{.MStatus}}">{{.MPill}}</span></div>
<div class="mut" style="margin-top:8px">接口 {{.Host}}/v1，兼容 OpenAI。</div>{{if eq .MStatus "bad"}}<div class="row" style="margin-top:10px"><a class="btn" href="/#s=mlx">查看日志或重启</a><span class="mut">服务恢复后刷新本页</span></div>{{end}}</div>
<div class="mlx"><div class="card"><form id="f"><textarea name="prompt" id="prompt" placeholder="想问点什么…" required></textarea>
<div class="row" style="margin-top:8px"><input class="grow" type="file" id="img" accept="image/*">{{if gt (len .Models) 1}}<select id="mdl" style="width:auto;max-width:220px" aria-label="用哪个模型"><option value="">自动选模型</option>{{range .Models}}<option>{{.}}</option>{{end}}</select>{{end}}<select id="mt" style="width:auto" aria-label="回答长度"><option value="256">短答 256</option><option value="768" selected>中等 768</option><option value="2048">长答 2048</option></select></div>
<div class="thumb" id="thumb" hidden><img alt="已选图片"><button type="button" id="drop">移除图片</button></div>
<div class="row" style="margin-top:10px"><button class="p" id="go"{{if eq .MStatus "bad"}} disabled{{end}}><svg class="ic"><use href="#i-send"/></svg>发送</button><button type="button" class="d" id="halt" hidden><svg class="ic"><use href="#i-stop"/></svg>停止</button><span class="mut num" id="st"></span></div></form></div>
<div class="card col"><h3><span>回答</span><button type="button" class="link" id="cpa" hidden>复制回答</button></h3><div class="out" id="out"></div></div></div>
<script>
(function(){function $(i){return document.getElementById(i)}
var f=$('f'),out=$('out'),st=$('st'),go=$('go'),halt=$('halt'),img=$('img'),thumb=$('thumb'),cpa=$('cpa'),ctl=null,tick=null;
function shrink(file,cb){var r=new FileReader();r.onload=function(){var im=new Image();im.onload=function(){var s=Math.min(1,1280/Math.max(im.width,im.height)),c=document.createElement('canvas');c.width=im.width*s;c.height=im.height*s;c.getContext('2d').drawImage(im,0,0,c.width,c.height);c.toBlob(cb,'image/jpeg',.85)};im.onerror=function(){cb(file)};im.src=r.result};r.readAsDataURL(file)}
function preview(){var x=img.files[0],i=thumb.querySelector('img');if(i.src)URL.revokeObjectURL(i.src);thumb.hidden=!x;if(x)i.src=URL.createObjectURL(x)}
img.addEventListener('change',preview);$('drop').onclick=function(){img.value='';preview()};
$('prompt').addEventListener('keydown',function(e){if((e.metaKey||e.ctrlKey)&&e.key==='Enter'){e.preventDefault();if(!go.disabled)f.requestSubmit()}});
cpa.onclick=function(){window.consoleCopy(out.textContent,cpa)};
function done(){ctl=null;clearInterval(tick);go.disabled=false;halt.hidden=true;out.classList.remove('busy')}
halt.onclick=function(){if(!ctl)return;ctl.abort();done();st.textContent='已停止'};
f.addEventListener('submit',function(e){e.preventDefault();if(ctl)return;var mine=ctl=new AbortController(),t0=Date.now();go.disabled=true;halt.hidden=false;cpa.hidden=true;out.textContent='';out.classList.add('busy');
function secs(){return ((Date.now()-t0)/1000).toFixed(1)+' 秒'}
st.textContent='0.0 秒';tick=setInterval(function(){st.textContent=secs()},200);
function send(blob){if(ctl!==mine)return;var fd=new FormData();fd.append('prompt',$('prompt').value);fd.append('max_tokens',$('mt').value);if($('mdl'))fd.append('model',$('mdl').value);if(blob)fd.append('image',blob,'a.jpg');
fetch('/mlx/run',{method:'POST',body:fd,signal:mine.signal}).then(function(r){return r.json()}).then(function(j){if(ctl!==mine)return;done();out.textContent=j.error?('出错：'+j.error):j.text;cpa.hidden=!!j.error;st.textContent=secs()+(j.tokens?' · '+j.tokens+' tokens':'')}).catch(function(x){if(ctl!==mine)return;done();out.textContent='出错：'+x.message;st.textContent=''})}
var file=img.files[0];if(file){shrink(file,send)}else{send(null)}});
})();
</script>
{{template "foot"}}{{end}}

`))
