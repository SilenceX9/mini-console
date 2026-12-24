// 第一次启动自动生成密码和令牌；install / uninstall 把自己装成开机自启的后台服务。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const selfLabel = "ai.mini-console"

func readSecret(n string) string {
	b, err := os.ReadFile(filepath.Join(dataDir, n))
	if err != nil && !os.IsNotExist(err) { // 读不到和不存在是两回事，别把原来的密码换掉
		log.Fatal(tr("读不到 {0}：{1}", filepath.Join(dataDir, n), err))
	}
	return strings.TrimSpace(string(b))
}

func makeSecret(n, v string) string {
	if err := os.WriteFile(filepath.Join(dataDir, n), []byte(v+"\n"), 0o600); err != nil {
		log.Fatal(tr("写不了 {0}：{1}", filepath.Join(dataDir, n), err))
	}
	return v
}

func firstRun() {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	if password = readSecret("password"); password == "" {
		password = makeSecret("password", randHex(8))
		log.Print(tr("第一次启动，已生成登录密码，在 {0}", filepath.Join(dataDir, "password")))
	}
	for n, p := range map[string]*string{"push-token": &pushToken, "read-token": &readToken} {
		if *p = readSecret(n); *p == "" {
			*p = makeSecret(n, randHex(24))
		}
	}
}

func setupMain(cmd string) bool {
	log.SetFlags(0)
	if cmd == "install" || cmd == "uninstall" || cmd == "password" {
		keepEnv()
	}
	switch cmd {
	case "install":
		installSelf()
	case "uninstall":
		exec.Command("/bin/launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), selfLabel)).Run()
		if err := os.Remove(filepath.Join(home, "Library/LaunchAgents", selfLabel+".plist")); err != nil && !os.IsNotExist(err) {
			log.Fatal(err)
		}
		log.Print(tr("已停止并取消开机自启。数据还在 {0}，不要了可以自己删", filepath.Dir(dataDir)))
	case "translate": // 列出某种语言还没翻的句子，直接是可以粘进文件的 JSON
		if len(os.Args) < 3 {
			log.Fatal("usage: mini-console translate <code>")
		}
		miss := untranslated(os.Args[2])
		b, _ := json.MarshalIndent(miss, "", " ")
		fmt.Println(strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(b)))
		log.Printf("%d missing in web/i18n/%s.json", len(miss), os.Args[2])
	case "version":
		fmt.Println(version)
	case "password":
		firstRun()
		fmt.Println(password)
	default:
		log.Fatal(tr("不认识的命令 {0}。可用：install、uninstall、password、version、device；不带命令就直接运行", cmd))
	}
	return true
}

// 升级、卸载、查密码时沿用安装时设的数据目录和监听地址，不用每次重新带上环境变量
func keepEnv() {
	old, err := os.ReadFile(filepath.Join(home, "Library/LaunchAgents", selfLabel+".plist"))
	if err != nil {
		return
	}
	changed := false
	for _, k := range []string{"CONSOLE_DATA", "CONSOLE_LISTEN"} {
		m := regexp.MustCompile("<key>" + k + "</key><string>([^<]*)</string>").FindSubmatch(old)
		if m != nil && os.Getenv(k) == "" {
			os.Setenv(k, strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(string(m[1])))
			changed = true
		}
	}
	if self, err := os.Executable(); changed && err == nil {
		log.Fatal(syscall.Exec(self, os.Args, os.Environ())) // 这两项在启动时就读好了，重新来一遍
	}
}

func dialSelf(port string) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second)
	if err == nil {
		c.Close()
	}
	return err == nil
}

func installSelf() {
	self, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	base := filepath.Dir(dataDir)
	bin, logf := filepath.Join(base, "bin"), filepath.Join(base, "logs", "console.log")
	for _, d := range []string{bin, filepath.Dir(logf), filepath.Join(home, "Library/LaunchAgents")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	dst := filepath.Join(bin, "mini-console")
	if self != dst {
		b, err := os.ReadFile(self)
		if err == nil {
			err = os.WriteFile(dst+".new", b, 0o755)
		}
		if err == nil {
			err = os.Rename(dst+".new", dst)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "report"), trScript(reportSh), 0o755); err != nil {
		log.Fatal(err)
	}
	firstRun()
	loadConfig()
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	env := ""
	for _, k := range []string{"CONSOLE_DATA", "CONSOLE_LISTEN"} {
		if v := os.Getenv(k); v != "" {
			env += "<key>" + k + "</key><string>" + esc(v) + "</string>"
		}
	}
	dom := fmt.Sprintf("gui/%d", os.Getuid())
	exec.Command("/bin/launchctl", "bootout", dom+"/"+selfLabel).Run()
	time.Sleep(time.Second)
	port := portOf(listen)
	if dialSelf(port) {
		log.Fatal(tr("端口 {0} 已被别的程序占用。换一个端口再装，例如 CONSOLE_LISTEN=:8781", port))
	}
	plist := filepath.Join(home, "Library/LaunchAgents", selfLabel+".plist")
	body := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>` + selfLabel + `</string><key>ProgramArguments</key><array><string>` + esc(dst) + `</string></array>
<key>EnvironmentVariables</key><dict>` + env + `</dict><key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
<key>StandardOutPath</key><string>` + esc(logf) + `</string><key>StandardErrorPath</key><string>` + esc(logf) + `</string></dict></plist>
`
	if err := os.WriteFile(plist, []byte(body), 0o644); err != nil {
		log.Fatal(err)
	}
	if out, err := exec.Command("/bin/launchctl", "bootstrap", dom, plist).CombinedOutput(); err != nil {
		log.Fatal(tr("启动失败：{0} {1}", err, out))
	}
	for i := 0; !dialSelf(port); i++ {
		if i == 60 { // 新程序第一次运行会被系统查一遍签名，可能要十几秒
			log.Fatal(tr("装好了但没启动起来，看日志：{0}", logf))
		}
		time.Sleep(500 * time.Millisecond)
	}
	log.Print(tr("已在后台运行，开机自动启动。\n  打开  http://127.0.0.1:{0}\n  密码  {1}\n  数据  {2}", port, password, dataDir))
}
