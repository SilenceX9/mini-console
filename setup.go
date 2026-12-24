// 第一次启动自动生成密码和令牌；install / uninstall 把自己装成开机自启的后台服务。
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const selfLabel = "ai.mini-console"

func readSecret(n string) string {
	b, err := os.ReadFile(filepath.Join(dataDir, n))
	if err != nil && !os.IsNotExist(err) { // 读不到和不存在是两回事，别把原来的密码换掉
		log.Fatalf("读不到 %s：%v", filepath.Join(dataDir, n), err)
	}
	return strings.TrimSpace(string(b))
}

func makeSecret(n, v string) string {
	if err := os.WriteFile(filepath.Join(dataDir, n), []byte(v+"\n"), 0o600); err != nil {
		log.Fatalf("写不了 %s：%v", filepath.Join(dataDir, n), err)
	}
	return v
}

func firstRun() {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	if password = readSecret("password"); password == "" {
		password = makeSecret("password", randHex(8))
		log.Printf("第一次启动，已生成登录密码，在 %s", filepath.Join(dataDir, "password"))
	}
	for n, p := range map[string]*string{"push-token": &pushToken, "read-token": &readToken} {
		if *p = readSecret(n); *p == "" {
			*p = makeSecret(n, randHex(24))
		}
	}
}

func setupMain(cmd string) bool {
	log.SetFlags(0)
	switch cmd {
	case "install":
		installSelf()
	case "uninstall":
		exec.Command("/bin/launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), selfLabel)).Run()
		if err := os.Remove(filepath.Join(home, "Library/LaunchAgents", selfLabel+".plist")); err != nil && !os.IsNotExist(err) {
			log.Fatal(err)
		}
		log.Printf("已停止并取消开机自启。数据还在 %s，不要了可以自己删", filepath.Dir(dataDir))
	case "password":
		firstRun()
		fmt.Println(password)
	default:
		log.Fatalf("不认识的命令 %s。可用：install、uninstall、password、device；不带命令就直接运行", cmd)
	}
	return true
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
	if err := os.WriteFile(filepath.Join(bin, "report"), reportSh, 0o755); err != nil {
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
	dom := fmt.Sprintf("gui/%d", os.Getuid())
	exec.Command("/bin/launchctl", "bootout", dom+"/"+selfLabel).Run()
	time.Sleep(time.Second)
	if out, err := exec.Command("/bin/launchctl", "bootstrap", dom, plist).CombinedOutput(); err != nil {
		log.Fatalf("启动失败：%v %s", err, out)
	}
	port := portOf(listen)
	log.Printf("已在后台运行，开机自动启动。\n  打开  http://127.0.0.1:%s\n  密码  %s\n  数据  %s", port, password, dataDir)
}
