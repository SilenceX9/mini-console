//go:build !private

package main

import (
	"encoding/json"
	"html/template"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// 设成英文后，页面、接入说明和上报脚本里不该再有中文
func TestEnglishOutput(t *testing.T) {
	ingestServer(t)
	defer pack.Store(nil)
	pack.Store(newPack("en"))
	old := cfg
	defer func() { cfg = old }()
	cfg.Name = "Test Mac"

	han := regexp.MustCompile(`\p{Han}+[^\n<"]*`)
	// 分组名是标识，保持中文原值，显示时才翻
	// 页面里脚本的 T('中文') 是键，运行时才翻
	ids := regexp.MustCompile(`data-g="[^"]*"|"(group|area)":"[^"]*"|\bT\('[^']*'`)
	check := func(name, s string) {
		for i, l := range strings.Split(s, "\n") {
			if x := han.FindString(ids.ReplaceAllString(l, "")); x != "" {
				t.Errorf("%s:%d %s", name, i+1, x)
			}
		}
	}
	applyReport(reportIn{ID: "job", Status: "bad"}, time.Now())
	eng.record(*itemByID("job"), false, 0, tr("超时"))
	html := func(name string, v view) {
		w := httptest.NewRecorder()
		render(w, name, v)
		check(name, w.Body.String())
	}
	for _, p := range []string{"settings", "hw", "connect"} {
		html(p, view{Tab: p})
	}
	boot, _ := json.Marshal(buildState("x"))
	html("home", view{Tab: "home", Boot: template.JS(boot)})
	html("mlx", view{Tab: "mlx", Svc: &Item{ID: "mlx"}})
	html("svc", view{Tab: "svc", Svc: itemByID("job")})
	w := httptest.NewRecorder()
	loginPage(w, 401, tr("密码不对"), "/")
	check("login", w.Body.String())
	check("help", ingestHelp())

	trailing := regexp.MustCompile(`(\s#|\s//)\s.*$`)
	for name, b := range map[string][]byte{"device.sh": agentSh, "device.ps1": agentPs1, "report.sh": reportSh} {
		out := string(trScript(b))
		if name == "device.ps1" && strings.HasPrefix(string(b), "\ufeff") != strings.HasPrefix(out, "\ufeff") {
			t.Error("BOM 丢了")
		}
		for i, l := range strings.Split(out, "\n") {
			if s := strings.TrimSpace(strings.TrimPrefix(l, "\ufeff")); strings.HasPrefix(s, "#") && !(name == "report.sh" && i < 6) || strings.HasPrefix(s, "//") {
				continue
			}
			if x := han.FindString(trailing.ReplaceAllString(l, "")); x != "" {
				t.Errorf("%s:%d %s", name, i+1, x)
			}
		}
	}
	if groupAlias("media") != "影视" || groupAlias("Jobs") != "任务" || groupAlias("NAS") != "设备" || groupAlias("x") != "x" {
		t.Error("分组别名")
	}
}
