// 界面语言。源码里写中文，en.json 是「中文 → 英文」；其他语言的文件是「英文 → 那种语言」，翻译的人不用懂中文。
// 整个控制台一种语言（通知、记录也用它），在设置页改，存 data/lang。
// 译文里 {0} {1} 是要填的内容；用「 || 」隔开的两段，前一段给数量 1，后一段给其他数量。
// 同一个中文要译成不同的词时，写成「服务##标题」，中文界面只显示 ## 前面的。
package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

const pluralSep = " || "

type langPack struct {
	Code string            `json:"code"`
	Name string            `json:"name"`
	Dict map[string]string `json:"dict"` // 中文 → 当前语言
}

var (
	pack     atomic.Pointer[langPack]
	langBase = "" // 空 = 跟系统
	reHan    = regexp.MustCompile(`\p{Han}[^\n"']*`)
)

func langFile() string { return filepath.Join(dataDir, "lang") }

func readDict(code string) map[string]string {
	m := map[string]string{}
	if b, err := webFS.ReadFile("web/i18n/" + code + ".json"); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// 能选的语言。每个文件里的 "_name" 是这种语言自己的叫法
func langs() [][2]string {
	out := [][2]string{{"zh", "中文"}, {"en", "English"}}
	l, _ := webFS.ReadDir("web/i18n")
	for _, f := range l {
		code, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || code == "en" {
			continue
		}
		if n := readDict(code)["_name"]; n != "" {
			out = append(out, [2]string{code, n})
		}
	}
	return out
}

func newPack(code string) *langPack {
	p := &langPack{Code: code, Name: code, Dict: map[string]string{}}
	if code == "zh" {
		return p
	}
	p.Dict = readDict("en")
	if code != "en" { // 没翻到的显示英文
		m := readDict(code)
		for k, v := range p.Dict {
			if x := m[v]; x != "" {
				p.Dict[k] = x
			}
		}
	}
	return p
}

// 还没翻的英文，值先填成英文原文
func untranslated(code string) map[string]string {
	have, out := readDict(code), map[string]string{}
	for _, v := range readDict("en") {
		if have[v] == "" {
			out[v] = v
		}
	}
	return out
}

func hasLang(code string) bool {
	return slices.ContainsFunc(langs(), func(l [2]string) bool { return l[0] == code })
}

// zh-Hans-CN → zh，pt-BR → pt-BR 或 pt；都没有就用英文
func matchLang(want string) string {
	for want != "" {
		if hasLang(want) {
			return want
		}
		i := strings.LastIndex(want, "-")
		if i < 0 {
			break
		}
		want = want[:i]
	}
	return "en"
}

func systemLang() string {
	out, _ := sh("/usr/bin/defaults", "read", "-g", "AppleLanguages")
	if m := regexp.MustCompile(`[A-Za-z]{2,3}(-[A-Za-z0-9]+)*`).FindString(out); m != "" {
		return m
	}
	return "en"
}

func loadLang() {
	code := os.Getenv("CONSOLE_LANG")
	if b, err := os.ReadFile(langFile()); code == "" && err == nil {
		code = strings.TrimSpace(string(b))
	}
	if code == "" {
		code = langBase
	}
	if code == "" {
		code = systemLang()
	}
	pack.Store(newPack(matchLang(code)))
}

func setLang(code string) error {
	if !hasLang(code) {
		return errors.New(tr("没有这种语言"))
	}
	if err := os.WriteFile(langFile(), []byte(code+"\n"), 0o600); err != nil {
		return err
	}
	pack.Store(newPack(code))
	return nil
}

func langCode() string {
	if p := pack.Load(); p != nil {
		return p.Code
	}
	return "zh"
}

// tr("中断 {0}", x)
func tr(s string, a ...any) string {
	if p := pack.Load(); p != nil {
		if v := p.Dict[s]; v != "" {
			return fill(v, a)
		}
	}
	s, _, _ = strings.Cut(s, "##")
	return fill(s, a)
}

func fill(s string, a []any) string {
	if one, many, ok := strings.Cut(s, pluralSep); ok {
		if s = many; len(a) > 0 && fmt.Sprint(a[0]) == "1" {
			s = one
		}
	}
	if len(a) == 0 {
		return s
	}
	r := make([]string, 0, len(a)*2)
	for i, x := range a {
		r = append(r, "{"+strconv.Itoa(i)+"}", fmt.Sprint(x))
	}
	return strings.NewReplacer(r...).Replace(s)
}

var reNote = regexp.MustCompile(`\s(#|//)\s.*$`)

// 上报脚本里给人看的话：发出去之前整段替换
func trScript(b []byte) []byte {
	p := pack.Load()
	if p == nil || p.Code == "zh" {
		return b
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if !reHan.MatchString(l) {
			continue
		}
		t := strings.TrimSpace(strings.TrimPrefix(l, "\ufeff"))
		if strings.HasPrefix(t, "//") {
			continue
		}
		if strings.HasPrefix(t, "#") { // 注释只翻整行有译文的：report.sh 的用法是从注释里打印的
			if v := p.Dict[strings.TrimSpace(t[1:])]; v != "" {
				lines[i] = "# " + v
			}
			continue
		}
		note := reNote.FindString(l) // 行尾注释不动，免得短词换出半中半英
		l = strings.TrimSuffix(l, note)
		keys := []string{}
		for k := range p.Dict {
			if strings.Contains(l, k) {
				keys = append(keys, k)
			}
		}
		slices.SortFunc(keys, func(a, b string) int { return len(b) - len(a) }) // 长的先换
		for _, k := range keys {
			l = strings.ReplaceAll(l, k, p.Dict[k])
		}
		lines[i] = l + note
	}
	return []byte(strings.Join(lines, "\n"))
}

// 给网页脚本用的 T()，和 tr 一样的规则
func langJS() []byte {
	p := pack.Load()
	if p == nil {
		p = newPack("zh")
	}
	return []byte(`(function(){var D=` + string(mustJSON(p.Dict)) + `;window.LANG=` + strconv.Quote(p.Code) + `;
window.T=function(s){var a=arguments,v=D[s]||s.split('##')[0],i=v.indexOf(' || ');if(i>=0)v=String(a[1])==='1'?v.slice(0,i):v.slice(i+4);return a.length<2?v:v.replace(/\{(\d)\}/g,function(m,n){n=+n+1;return n<a.length?a[n]:m})}})();`)
}

func serveLangJS(w http.ResponseWriter, r *http.Request) {
	f := langFileNow()
	// 地址里的指纹对得上才让浏览器长期留着；刚换语言时旧页面可能拿旧指纹来取
	if r.URL.Query().Get("v") == f.ver {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	writeFixed(w, r, "text/javascript; charset=utf-8", "lang.js "+f.ver, f.body)
}

type langBuilt struct {
	p    *langPack
	ver  string
	body []byte
}

var langNow atomic.Pointer[langBuilt]

func langFileNow() *langBuilt {
	p := pack.Load()
	if f := langNow.Load(); f != nil && f.p == p {
		return f
	}
	b := langJS()
	f := &langBuilt{p: p, ver: fmt.Sprintf("%x", sha256.Sum256(b))[:12], body: b}
	langNow.Store(f)
	return f
}

func langVer() string { return langFileNow().ver }

// 有固定语言的编译（只写了中文的私人页面）不给切换
func pickLangs() [][2]string {
	if langBase != "" {
		return [][2]string{}
	}
	return langs()
}
