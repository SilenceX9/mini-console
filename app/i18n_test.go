package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestTr(t *testing.T) {
	defer pack.Store(nil)
	pack.Store(&langPack{Code: "en", Dict: map[string]string{"{0} 个，{1}": "{0} service, {1} || {0} services, {1}"}})
	for _, c := range [][2]string{{tr("{0} 个，{1}", 1, "x{0}"), "1 service, x{0}"}, {tr("{0} 个，{1}", 21, "y"), "21 services, y"}, {tr("没翻"), "没翻"}} {
		if c[0] != c[1] {
			t.Error(c)
		}
	}
	if matchLang("zh-Hans-JP") != "zh" || matchLang("en-US") != "en" || matchLang("xx") != "en" {
		t.Error("语言匹配")
	}
}

var (
	reCalls = regexp.MustCompile(`(?:\btr\(|\bT\(|\{\{-?\s*t |\(t )("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`)
	reHole  = regexp.MustCompile(`\{\d\}`)
	reCom   = regexp.MustCompile(`(?m)(^|[ \t])//.*$|/\*.*?\*/|<!--.*?-->`)
	reStr   = regexp.MustCompile("[\\p{Han}]+")
	// 接入说明的中文版整篇保留，其他语言在 web/i18n/help.<语言>.txt
	reHelp = regexp.MustCompile("(?s)const ingestHelpText = `.*?`")
)

func coreFiles() []string {
	out := []string{}
	for _, g := range []string{"*.go", "web/*.js"} {
		l, _ := filepath.Glob(g)
		for _, f := range l {
			b, _ := os.ReadFile(f)
			if !strings.HasSuffix(f, "_test.go") && !strings.HasPrefix(string(b), "//go:build") {
				out = append(out, f)
			}
		}
	}
	return out
}

// 每一句都有英文；没有漏包 tr / T 的中文
func TestI18nComplete(t *testing.T) {
	en, used := readDict("en"), map[string]bool{}
	for _, f := range coreFiles() {
		b, _ := os.ReadFile(f)
		src := reHelp.ReplaceAllStringFunc(string(b), func(m string) string { return strings.Repeat("\n", strings.Count(m, "\n")) })
		s := reCom.ReplaceAllString(src, "")
		for _, m := range reCalls.FindAllStringSubmatch(s, -1) {
			q := m[1]
			if q[0] == '\'' {
				q = `"` + strings.ReplaceAll(strings.ReplaceAll(q[1:len(q)-1], `\'`, `'`), `"`, `\"`) + `"`
			}
			var k string
			if json.Unmarshal([]byte(q), &k) != nil {
				t.Errorf("%s 读不懂 %s", f, q)
				continue
			}
			used[k] = true
			if reStr.MatchString(k) && en[k] == "" {
				t.Errorf("%s 没有英文：%s", f, k)
			}
		}
		if f == "i18n.go" {
			continue
		}
		raw := strings.Split(src, "\n")
		for i, l := range strings.Split(s, "\n") {
			if strings.Contains(raw[i], "i18n:ok") {
				continue
			}
			if x := reStr.FindString(reCalls.ReplaceAllString(l, "")); x != "" {
				t.Errorf("%s:%d 没包翻译：%s", f, i+1, x)
			}
		}
	}
	for k, v := range en {
		a, b := reHole.FindAllString(k, -1), reHole.FindAllString(v, -1)
		for _, h := range a {
			if h == "{0}" && (k == "{0} 剩 {1}" || k == "{0} {1} 天到期") {
				continue // 侧栏放不下，英文有意不写订阅名
			}
			if !slices.Contains(b, h) {
				t.Errorf("英文少了 %s：%s", h, k)
			}
		}
		if reStr.MatchString(v) {
			t.Errorf("英文里有中文：%s", v)
		}
	}
	// 其他语言：键必须是现有的英文，填空要对得上
	vals := map[string]bool{"_name": true}
	for _, v := range en {
		vals[v] = true
	}
	for _, l := range langs() {
		if l[0] == "zh" || l[0] == "en" {
			continue
		}
		for k, v := range readDict(l[0]) {
			if !vals[k] {
				t.Errorf("%s: not an English string in en.json: %q", l[0], k)
			}
			for _, h := range reHole.FindAllString(k, -1) {
				if !strings.Contains(v, h) {
					t.Errorf("%s: %s is missing in %q", l[0], h, v)
				}
			}
		}
	}
}
