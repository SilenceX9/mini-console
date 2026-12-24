package main

// 页面模板和内联图标。样式和脚本在 web/（内嵌进二进制）。

import (
	"fmt"
	"html/template"
	"slices"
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
		return tr("超时")
	}
	return fmt.Sprintf("%d ms", n)
}

// 模板里的 t：参数里有 HTML 时，译文先转义再把 HTML 填进去
func tmplT(s string, a ...any) any {
	if !slices.ContainsFunc(a, func(x any) bool { _, ok := x.(template.HTML); return ok }) {
		return tr(s, a...)
	}
	return template.HTML(fill(template.HTMLEscapeString(tr(s)), a))
}

func codeTag(s string) template.HTML {
	return template.HTML("<code>" + template.HTMLEscapeString(s) + "</code>")
}
func spanID(id string) template.HTML {
	return template.HTML(`<span id="` + template.HTMLEscapeString(id) + `"></span>`)
}

var funcs = template.FuncMap{"linkOf": linkOf, "pageName": pageName, "t": tmplT, "code": codeTag, "span": spanID, "lang": langCode, "langVer": langVer, "site": func() Config { return cfg }, "scripts": func() []string { return privScripts }, "hue": hue, "initial": initial, "ms": ms, "asset": asset, "hero": newHero, "topNav": func() []navLink { return topNav }, "navAreas": navAreas}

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
<symbol id="i-home" viewBox="0 0 24 24"><path d="M3 11l9-8 9 8M5 9.5V21h14V9.5M10 21v-6h4v6"/></symbol><symbol id="i-hdd" viewBox="0 0 24 24"><path d="M22 12H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><path d="M6 16h.01M10 16h.01"/></symbol>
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
{{define "head"}}<!doctype html><html lang="{{lang}}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta name="theme-color" content="#0b0c0e"><meta name="color-scheme" content="dark">
<meta name="apple-mobile-web-app-capable" content="yes"><title>{{site.Name}}</title>
<link rel="stylesheet" href="{{asset "app.css"}}"><script defer src="/static/lang.js?l={{lang}}&v={{langVer}}"></script>{{range scripts}}<script defer src="{{asset .}}"></script>{{end}}<script defer src="{{asset "app.js"}}"></script>{{if or .Dev (eq .Tab "home")}}<script defer src="{{asset "chip.js"}}"></script>{{end}}<script defer src="{{asset "live.js"}}"></script></head><body class="p-{{.Tab}}" data-site="{{site.JSON}}">` + sprite + `
<aside class="side"><div class="side-hd"><a class="brand" href="/"><svg class="ic"><use href="#i-monitor"/></svg>{{site.Name}}</a><a href="/" class="sum {{.SumCls}}" id="sum">{{.Sum}}</a></div>
<button type="button" class="cmd-trigger" data-cmd><svg class="ic"><use href="#i-search"/></svg><span>{{t "搜索"}}</span><kbd>⌘K</kbd></button>
<nav id="nav">{{template "nav" .}}</nav><script>try{JSON.parse(localStorage.navshut||"[]").forEach(function(g){document.querySelectorAll("#nav .ng").forEach(function(e){if(e.dataset.g===g)e.classList.add("shut")})})}catch(e){}(function(){var s=document.querySelector(".side"),o=s.querySelector("nav .on");try{s.scrollTop=+sessionStorage.getItem("navy")||0}catch(e){}if(o){var r=o.getBoundingClientRect();if(r.bottom>innerHeight-20||r.top<0||r.right>innerWidth||r.left<0)o.scrollIntoView({block:"center",inline:"center"})}})()</script>
</aside><main>{{end}}
{{define "nav"}}{{range topNav}}<a href="{{.Href}}" class="pg{{if eq $.Tab .Tab}} on{{end}}"><svg class="ic"><use href="#i-{{.Icon}}"/></svg><span>{{t .Name}}</span></a>{{end}}{{range navAreas .Tab .Svc}}<div class="ng" data-g="{{.Name}}"><button type="button" class="ng-hd" data-ng>{{t .Name}}<em></em><svg class="ic"><use href="#i-chev"/></svg></button><div class="ng-bd">{{range $i, $_ := .Links}}<a href="{{.Href}}" data-id="{{.ID}}" class="{{if .Own}}pg{{end}}{{if ge $i 8}} ov{{end}}{{if .On}} on{{end}}"{{if .On}} aria-current="page"{{end}}><svg class="ic"><use href="#i-{{.Icon}}"/></svg><span>{{.Name}}</span><em{{if .Own}} data-nav="{{.Tab}}"{{else}} data-st="{{.ID}}"{{end}}></em></a>{{end}}{{if gt .Rest 0}}<button type="button" class="navmore" data-more>{{t "其余 {0} 个" .Rest}}</button>{{end}}</div></div>{{end}}{{end}}
{{define "foot"}}</main></body></html>{{end}}
{{define "login"}}<!doctype html><html lang="{{lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta name="theme-color" content="#0b0c0e"><title>{{t "登录"}} · {{site.Name}}</title><link rel="stylesheet" href="{{asset "app.css"}}"></head><body class="p-login">` + sprite + `
<form class="login" method="post" action="/login"><h1><svg class="ic"><use href="#i-monitor"/></svg>{{site.Name}}</h1><input type="hidden" name="next" value="{{.Next}}"><input type="text" name="username" value="mini" autocomplete="username" hidden>
<label for="pw">{{t "密码"}}</label><input id="pw" type="password" name="password" autocomplete="current-password" required autofocus{{if .Msg}} aria-invalid="true" aria-describedby="lmsg"{{end}}>{{if .Msg}}<p id="lmsg" role="alert">{{.Msg}}</p>{{end}}<button class="p">{{t "登录"}}</button><details><summary>{{t "忘了密码？"}}</summary><p>{{t "在运行控制台的 Mac 上看 {0} 文件。" (code "data/password")}}</p></details></form></body></html>{{end}}
{{define "settings"}}{{template "head" .}}
<div class="hero row"><div><h1>{{t "设置"}}</h1><p id="stsub"></p></div><span class="sp"></span><form method="post" action="/logout"><button>{{t "退出登录"}}</button></form></div>
<section class="panel"><div class="bar"><h2>{{t "通知"}}</h2><span class="sp"></span><div class="seg" id="sttype"><button type="button" data-t0="ntfy">ntfy</button><button type="button" data-t0="telegram">Telegram</button><button type="button" data-t0="webhook">Webhook</button></div></div>
<div id="stchans"></div><form class="stform" id="stadd"></form></section>
<section class="panel"><div class="bar"><h2>{{t "心跳"}}</h2><small id="hbst"></small></div><p class="cnote">{{t "每分钟访问一次这个地址。这台 Mac 断电或断网时，由对方来通知你。"}}</p><form class="stform" id="sthb"><label>{{t "心跳地址"}}<input type="url" name="url" placeholder="https://hc-ping.com/…"></label><button class="p">{{t "保存"}}</button></form></section>
<section class="panel" id="account"><div class="bar"><h2>{{t "登录"}}</h2><span class="sp"></span><button type="button" class="link" id="ssall" hidden>{{t "退出其他浏览器"}}</button></div><div id="sslist"></div>
<form class="stform" id="stpass"><input type="text" name="username" value="mini" autocomplete="username" hidden><label>{{t "当前密码"}}<input type="password" name="old" required autocomplete="current-password"></label><label>{{t "新密码"}}<input type="password" name="new" required minlength="8" autocomplete="new-password"></label><label>{{t "再输一次"}}<input type="password" name="again" required minlength="8" autocomplete="new-password"></label><button class="p">{{t "修改密码"}}</button></form></section>
<section class="panel" id="stlang" hidden><div class="bar"><h2>{{t "界面语言"}}</h2><small>{{t "通知也用这种语言"}}</small><span class="sp"></span><div class="seg"></div></div></section>
<section class="panel" id="power"><div class="bar"><h2>{{t "电费"}}</h2><small id="pwst"></small></div><form class="stform" id="stpw"><label>{{t "每度电价"}}<input type="text" inputmode="decimal" name="price" placeholder="0.56" autocomplete="off"></label><label>{{t "货币"}}<select name="unit"></select></label><button class="p">{{t "保存"}}</button></form></section>
<section class="panel"><div class="bar"><h2>{{t "发送到 Home Assistant"}}</h2><small id="hast"></small></div><p class="cnote">{{t "把这台 Mac 的读数和服务状态显示在 HA 里。需要一个 HA 已连接的 MQTT 服务器。"}}</p>
<form class="stform" id="stha"><label>{{t "MQTT 服务器"}}<input type="text" name="addr" placeholder="192.168.1.10:1883" autocomplete="off"></label><label>{{t "用户名"}}<input type="text" name="user" autocomplete="off"></label><label>{{t "密码"}}<input type="password" name="pass" autocomplete="new-password"></label><label class="chk"><input type="checkbox" name="tls" value="1">{{t "加密连接（TLS）"}}</label>
<details class="more1"><summary>{{t "允许从 HA 重启的服务"}}</summary><div class="picks2" id="harst"></div></details><div class="row"><button class="p" name="go">{{t "连接"}}</button><button type="button" id="haoff" hidden>{{t "断开并从 HA 移除"}}</button></div></form></section>
<section class="panel"><div class="bar"><h2>{{t "读数接口"}}</h2><span class="sp"></span><button type="button" id="rdtok"><svg class="ic"><use href="#i-copy"/></svg>{{t "复制只读令牌"}}</button></div><p class="cnote">{{t "Prometheus 抓 {0}，其他程序读 {1}。请求头带 {2}。" (code "/metrics") (code "/api/v1/state") (code (t "Authorization: Bearer 令牌"))}}</p></section>
<section class="panel" id="sttok"><div class="bar"><h2>{{t "令牌"}}</h2><small>{{t "泄露了就重置，旧的马上失效"}}</small></div><div class="tks"></div></section>
<section class="panel" id="stbak"><div class="bar"><h2>{{t "备份"}}</h2><small>{{t "设置、令牌和历史，不含登录密码"}}</small></div><div class="row"><button type="button" id="bkget">{{t "下载备份"}}</button><button type="button" id="bkput">{{t "从备份恢复"}}</button></div></section>
<p class="cnote" id="stver"></p>
<script defer src="{{asset "settings.js"}}"></script>
{{template "foot"}}{{end}}
{{define "missing"}}{{template "head" .}}<div class="hero"><h1>{{.Title}}</h1></div><a class="btn p" href="/">{{t "回概览"}}</a>{{template "foot"}}{{end}}
{{define "hero"}}<div class="hero"><h1>{{.Title}}</h1><p>{{.Sub}}</p></div>{{end}}

{{define "deck"}}<section class="deck" id="tiles" data-dev="{{.}}" aria-label="{{t "整机负载"}}">
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="cpu"><div class="mt-hd"><span>CPU</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="gpu"><div class="mt-hd"><span>GPU</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
<div class="core"><canvas id="chip" aria-hidden="true"></canvas><div class="cname" id="cname"></div><div class="port nin"><span>{{t "下行"}}</span><b>—</b></div><div class="port nout"><span>{{t "上行"}}</span><b>—</b></div><div class="port dr"><span>{{t "磁盘读"}}</span><b>—</b></div><div class="port dw"><span>{{t "磁盘写"}}</span><b>—</b></div></div>
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="mem"><div class="mt-hd"><span>{{t "内存"}}</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
<a class="mtile" href="{{if .}}#svcharts{{else}}/hw{{end}}" data-k="hot"><div class="mt-hd"><span>{{t "芯片温度"}}</span><small></small></div><b>—</b><p></p><canvas aria-hidden="true"></canvas></a>
</section>{{end}}
{{define "home"}}{{template "head" .}}
<div class="hero row"><div><h1 id="headline" class="headline"><i></i><span>{{t "检测中"}}</span></h1><p id="subline"></p></div><span class="sp"></span><div class="seg dsw" id="devs" aria-label="{{t "看哪台设备"}}" hidden></div></div>
<div id="alerts" aria-live="polite"></div>
<div class="nowbox"><section class="panel day" id="day" aria-label="{{t "过去 24 小时"}}"><div class="bar"><h2>{{t "过去 24 小时"}}</h2><span class="dkey"><i></i>CPU<i></i>GPU<i></i>{{t "中断"}}</span><span class="sp"></span><span class="dayact"><span>{{t "点击停在这一刻"}}</span><button type="button" class="link" id="dayback">{{t "回到现在"}}</button></span></div>
<div class="drail" role="slider" tabindex="0" aria-label="{{t "回看时间"}}" aria-valuemin="0" aria-valuemax="1440"><canvas aria-hidden="true"></canvas><div class="dstrip" aria-hidden="true"></div><div class="dlate"></div><div class="dcur"><em>{{t "现在"}}</em></div></div><div class="xax" aria-hidden="true"></div></section>
{{template "deck" ""}}</div>
<div class="cols2">
<section class="panel" aria-label="{{t "服务##标题"}}"><div class="bar"><h2>{{t "服务##标题"}}</h2><div class="seg" id="filter"></div><span class="sp"></span><input type="search" id="q" placeholder="{{t "搜索"}}" aria-label="{{t "搜索服务"}}"><div class="seg" id="view" aria-label="{{t "显示方式"}}"><button type="button" data-view="brief">{{t "概要"}}</button><button type="button" data-view="list">{{t "列表"}}</button><button type="button" data-view="office">{{t "办公室"}}</button></div></div>
<div class="groups" id="list"></div>
<div class="stage" id="stage" aria-label="{{t "办公室"}}" hidden><div class="floors" id="floors" hidden></div><div class="scene" id="office"><img class="bg" loading="lazy" src="{{asset "img/office.webp"}}" alt="" width="1760" height="1074">
<i class="led" style="left:46%;top:20%"></i><i class="led d2" style="left:49%;top:17%"></i><i class="led d3" style="left:36%;top:28%"></i><i class="led d2" style="left:20%;top:37%"></i><i class="led d3" style="left:55%;top:15%"></i>
<div id="people"></div></div></div></section>
<div class="rail"><section aria-label="{{t "占用排行"}}"><div class="bar"><h2 id="whottl">{{t "谁在用"}}</h2><small id="whosub"></small><span class="sp"></span><div class="seg" id="whoby"><button type="button" data-by="cpu">CPU</button><button type="button" data-by="gpu">GPU</button><button type="button" data-by="mb">{{t "内存"}}</button></div></div><div class="who" id="who"><p class="mut">{{t "读取中…"}}</p></div></section>
<section aria-label="{{t "最近发生"}}"><div class="bar"><h2>{{t "最近发生"}}</h2><span class="sp"></span><button type="button" class="link" id="evmore" hidden></button></div><ul class="events" id="evlist"></ul></section></div>
</div>
<script type="application/json" id="boot">{{.Boot}}</script>
<script defer src="{{asset "day.js"}}"></script>
{{template "foot"}}{{end}}

{{define "hw"}}{{template "head" .}}
<div class="hero row"><div><h1>{{t "硬件"}}</h1><p id="hwsub"></p></div><span class="sp"></span><div class="seg" id="hwrange"><button type="button" data-r="live">{{t "实时"}}</button><button type="button" data-r="1h">{{t "1 小时"}}</button><button type="button" data-r="24h">{{t "24 小时"}}</button><button type="button" data-r="7d">{{t "7 天"}}</button><button type="button" data-r="90d">{{t "90 天"}}</button></div></div>
<div class="charts" id="charts"></div>
<section class="panel power" id="power" hidden><div class="bar"><h2>{{t "用电"}}</h2><small id="pwnote"></small><span class="sp"></span><a class="link" id="pwset" href="/settings#power"></a></div><div class="stat three" id="pwstat"></div><div class="pwbars" id="pwbars" role="img"></div><div class="xax" id="pwax"></div></section>
<section class="panel"><div class="bar"><h2>{{t "进程"}}</h2><small>{{t "CPU、GPU 为 1 分钟平均"}}</small><span class="sp"></span></div><table class="ptable" id="ptable"><thead><tr><th>{{t "名称"}}</th><th><button type="button" class="link" data-sort="cpu">CPU</button></th><th><button type="button" class="link" data-sort="gpu">GPU</button></th><th><button type="button" class="link" data-sort="mb">{{t "内存"}}</button></th></tr></thead><tbody></tbody></table><p class="note1">{{t "CPU 和 GPU 是占整机的比例。内存包含已压缩和换出的部分。"}}</p></section>
<section class="panel" id="peaks"><div class="bar"><h2>{{t "高峰记录"}}</h2><small>{{t "持续偏高时自动记下谁在用"}}</small><span class="sp"></span><button type="button" class="link" id="sysmute"></button></div><div class="peaks" id="peaklist"><p class="mut">{{t "读取中…"}}</p></div></section>
{{template "foot"}}{{end}}

{{define "svc"}}{{template "head" .}}<div id="svc" data-id="{{.Svc.ID}}">
<div class="hero row"><div><h1 id="svttl">{{.Svc.Name}}</h1><p id="svsub"></p></div><span class="sp"></span><div class="svact" id="svact"></div></div>
<div class="svparts" id="svparts" hidden></div>
<div class="svban" id="svban"></div>
{{if .Dev}}{{template "deck" .Dev}}{{end}}
<div class="seg svrange" id="svrange" hidden><button type="button" data-r="1h">{{t "1 小时"}}</button><button type="button" data-r="24h">{{t "24 小时"}}</button><button type="button" data-r="7d">{{t "7 天"}}</button></div>
<div class="charts svcharts" id="svcharts" hidden></div>
<p class="note1" id="svnoload" hidden>{{t "暂无负载数据。上报时带上 pid，控制台会自动统计 CPU、GPU 和内存。"}}</p>
<section class="panel" id="svmet" hidden><div class="bar"><h2>{{t "指标"}}</h2></div><div class="metrics"></div></section>
<div class="svcols"><section class="panel"><div class="bar"><h2>{{t "可用率"}}</h2></div><div id="svup"></div></section>
<section class="panel"><div class="bar"><h2>{{t "记录"}}</h2></div><div id="svev"></div></section></div>
<dl class="svinfo" id="svinfo"></dl></div>
<script defer src="{{asset "svc.js"}}"></script>
{{template "foot"}}{{end}}

{{define "connect"}}{{template "head" .}}
<div class="hero row"><div><h1>{{t "接入"}}</h1><p>{{t "添加电脑、NAS，或让自己的服务显示在控制台"}}</p></div></div>
<section class="panel" id="add"><div class="bar"><h2>{{t "添加设备"}}</h2><span class="sp"></span><div class="seg" id="ados"><button type="button" data-os="win">Windows</button><button type="button" data-os="mac">Mac</button><button type="button" data-os="linux">Linux / NAS</button></div></div>
<div class="adform"><label>{{t "显示名称"}}<input type="text" id="adname" maxlength="20" autocomplete="off"></label>
<div class="adnet"><span>{{t "它怎么连到这里"}}</span><div class="seg" id="adnet"></div></div><small class="adnote" id="adnote"></small>
<label class="chk"><input type="checkbox" id="adalert">{{t "断开时告警"}}</label></div>
<ol class="adstep"><li id="adhow"></li><li>{{t "点「复制命令」，粘贴进去，回车。之后开机会自动上报。命令里有令牌，别发给别人。"}}<div class="code"><pre id="adcode"></pre><button type="button" class="p" id="adcopy"><svg class="ic"><use href="#i-copy"/></svg>{{t "复制命令"}}</button></div></li>
<li><span id="adst" aria-live="polite"></span></li></ol>
<details class="more1"><summary>{{t "连不上，或想停用"}}</summary><ul class="adhelp" id="adhelp"></ul></details></section>
<section class="panel"><div class="bar"><h2>{{t "接入服务"}}</h2><span class="sp"></span><div class="seg" id="cnkind"><button type="button" data-n="0">{{t "定时任务"}}</button><button type="button" data-n="1">{{t "常驻服务"}}</button><button type="button" data-n="2">{{t "查本机网址"}}</button><button type="button" data-n="3">{{t "发通知"}}</button></div></div>
<p class="cnote" id="cnote"></p><div class="code"><pre id="cncode"></pre><button type="button" id="cncopy"><svg class="ic"><use href="#i-copy"/></svg>{{t "复制"}}</button></div>
<p class="cnote" id="cnfar">{{t "在别的电脑上运行：地址换成 {0}，TOKEN 换成下面复制的令牌，去掉 pid。" (span "cnbase")}}</p><div class="adtools"><button type="button" id="cpai"><svg class="ic"><use href="#i-spark"/></svg>{{t "复制说明给 AI"}}</button><button type="button" id="cptoken"><svg class="ic"><use href="#i-copy"/></svg>{{t "复制令牌"}}</button></div>
<details class="more1"><summary>{{t "全部字段"}}</summary><pre id="cnhelp"></pre></details></section>
<section class="panel"><div class="bar"><h2>{{t "已接入"}}</h2><small id="cncount"></small></div><div id="cnlist"><p class="mut">{{t "读取中…"}}</p></div></section>
<script defer src="{{asset "connect.js"}}"></script>
{{template "foot"}}{{end}}

{{define "side"}}<aside class="srail panel" data-id="{{.Svc.ID}}"{{if .Svc.LinkPort}} data-link="{{linkOf .Svc .Host}}"{{end}} aria-label="{{t "运行状态"}}"></aside><script defer src="{{asset "side.js"}}"></script>{{end}}
{{define "query"}}{{template "head" .}}<div class="hero"><h1>{{pageName .Svc}}</h1></div><div class="fpage"><div id="qr" data-id="{{.Svc.ID}}">
<form class="qbar" role="search"><svg class="ic"><use href="#i-search"/></svg><input type="search" name="q" maxlength="200" autocomplete="off" enterkeyhint="search" aria-label="{{t "搜索"}}" placeholder="{{or .Svc.Query.Hint (t "想找什么？")}}"><button class="p">{{t "搜索##按钮"}}</button></form>
<p class="qst" role="status"></p><div class="qchips" hidden></div><ul class="qlist empty"></ul><button type="button" class="qmore" hidden></button></div>{{template "side" .}}</div>
<script defer src="{{asset "query.js"}}"></script>{{template "foot"}}{{end}}
{{define "cams"}}{{template "head" .}}<div id="cams"><div class="hero row"><div><h1>{{pageName .Svc}}</h1><p class="csum"></p></div><span class="sp"></span><div class="ctools"><div class="seg cmode" hidden></div><div class="seg cq" hidden></div><button type="button" class="cfull" data-do="full" title="{{t "全屏"}}" aria-label="{{t "全屏"}}" hidden><svg class="ic"><use href="#i-expand"/></svg><span>{{t "全屏"}}</span></button><button type="button" data-do="add" title="{{t "添加"}}" aria-label="{{t "添加"}}"><svg class="ic"><use href="#i-plus"/></svg><span>{{t "添加"}}</span></button></div></div>
<div class="fpage cpage"><div><div class="cstage" data-n="1"><div class="cnone"><span>{{t "读取中…"}}</span></div></div><div class="cinfo"></div><details class="more1 cgone" hidden></details></div>
<div class="fside"><div class="cthumbs"></div>{{template "side" .}}</div></div></div>
<script defer src="{{asset "cam.js"}}"></script><script defer src="{{asset "cams.js"}}"></script>{{template "foot"}}{{end}}
{{define "subs"}}{{template "head" .}}<div id="subs"><div class="hero row"><div><h1>{{pageName .Svc}}</h1><p class="ssum"></p></div><span class="sp"></span><button type="button" class="sadd" data-do="add" hidden><svg class="ic"><use href="#i-plus"/></svg>{{t "添加"}}</button><button type="button" class="sall" data-do="all" hidden><svg class="ic"><use href="#i-refresh"/></svg><span>{{t "刷新全部"}}</span></button></div>
<div class="fpage"><div><div class="sgrid"><section class="scard sk"></section><section class="scard sk"></section><section class="scard sk"></section></div><section class="panel snodes" hidden></section><section class="panel sshare" hidden></section></div>{{template "side" .}}</div></div>
<script defer src="{{asset "subs.js"}}"></script>{{template "foot"}}{{end}}
{{define "traffic"}}{{template "head" .}}<div class="hero"><h1>{{pageName .Svc}}</h1></div><div class="fpage"><div id="traf"><nav class="tpick" aria-label="{{t "筛选"}}"></nav><div class="tmain"><section class="panel"><div class="t-hd"></div><div class="tbars" role="group" aria-label="{{t "选日期"}}"></div></section>
<section class="panel"><div class="bar"><h2>{{t "去了哪"}}</h2><span class="sp"></span><label class="chk"><input type="checkbox" class="tgroup">{{t "合并同一网站"}}</label></div><ul class="thosts"></ul><button type="button" class="tmore" hidden></button><p class="tcut mut" hidden></p><details class="tdirect" hidden><summary></summary><ul class="thosts"></ul></details></section></div></div>{{template "side" .}}</div>
<script defer src="{{asset "traffic.js"}}"></script>{{template "foot"}}{{end}}
{{define "mlx"}}{{template "head" .}}<div class="hero row"><div><h1>{{t "本地模型"}}</h1><p>{{.Model}}</p></div><span class="sp"></span><button type="button" id="cclr" hidden>{{t "清空"}}</button>{{if gt (len .Models) 1}}<select id="mdl" aria-label="{{t "用哪个模型"}}"><option value="">{{t "自动选模型"}}</option>{{range .Models}}<option>{{.}}</option>{{end}}</select>{{end}}<select id="mt" aria-label="{{t "回答长度"}}"><option value="256">{{t "短答"}}</option><option value="768" selected>{{t "中等"}}</option><option value="2048">{{t "长答"}}</option></select></div>
<div class="fpage"><div id="chat"><div class="clog" role="log" aria-live="polite"></div><div class="ctry"><b>{{t "问它一句试试"}}</b><div><button type="button">{{t "用三句话介绍你自己"}}</button><button type="button">{{t "写一个给文件批量改名的脚本"}}</button><button type="button">{{t "把「明天下午三点开会」翻成英文"}}</button></div></div>
<form class="cbox"><div class="cpic1" hidden><img alt="{{t "已选图片"}}"><button type="button" class="ib" aria-label="{{t "移除图片"}}"><svg class="ic"><use href="#i-x"/></svg></button></div><textarea name="prompt" rows="1" maxlength="20000" placeholder="{{t "想问点什么…"}}" aria-label="{{t "想问点什么…"}}"></textarea><div class="crow"><input type="file" accept="image/*" hidden><button type="button" class="addpic"><svg class="ic"><use href="#i-image"/></svg>{{t "图片"}}</button><span class="sp"></span><button class="p go"><svg class="ic"><use href="#i-send"/></svg>{{t "发送"}}</button></div></form><div class="cdrop">{{t "松手放进图片"}}</div></div>{{template "side" .}}</div>
<script defer src="{{asset "mlx.js"}}"></script>{{template "foot"}}{{end}}

`))
