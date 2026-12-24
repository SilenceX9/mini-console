// 备份和恢复、重置令牌、控制台自己的日志清理。
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------- 备份 ----------

// 只认这些文件。登录密码和登录记录不在里面：恢复到哪台就用哪台的密码
var backupFiles = []string{"config.json", "notify.json", "feishu.json", "hass.json", "services.json", "containers.json", "subs.json", "subinfo.json", "cams.json", "lang",
	"push-token", "read-token", "ingest-token", "agent-token", "device-tokens.json",
	"history.json", "metrics.json", "svcload.json", "who.json", "peaks.json", "events.json", "energy.json", "mute.json", "direct.tsv"}
var backupDay = regexp.MustCompile(`^traffic/\d{4}-\d\d-\d\d\.json$`)

const backupMax = 128 << 20

func backupName(n string) bool { return slices.Contains(backupFiles, n) || backupDay.MatchString(n) }

func saveAll() {
	saveExts()
	eng.save()
	hist.save(metricsFile())
	meter.save(powerPath())
	peaks.save()
	loads.save(usageFile())
	whos.save(whoFile())
	meterTraffic.save()
}

func writeBackup(w io.Writer) error {
	z := gzip.NewWriter(w)
	t := tar.NewWriter(z)
	names := slices.Clone(backupFiles)
	days, _ := filepath.Glob(filepath.Join(dataDir, "traffic", "????-??-??.json"))
	for _, d := range days {
		names = append(names, "traffic/"+filepath.Base(d))
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(dataDir, n))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: int64(len(b)), ModTime: time.Now()}); err != nil {
			return err
		}
		if _, err := t.Write(b); err != nil {
			return err
		}
	}
	if err := t.Close(); err != nil {
		return err
	}
	return z.Close()
}

// 整包先验完再落盘：有一个文件不认识或读不通就整包不要
func readBackup(r io.Reader) (map[string][]byte, error) {
	bad := errors.New(tr("这不是控制台的备份文件"))
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, bad
	}
	t, out, left := tar.NewReader(z), map[string][]byte{}, int64(backupMax)
	for {
		h, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil || h.Typeflag != tar.TypeReg || !backupName(h.Name) || path.Clean(h.Name) != h.Name {
			return nil, bad
		}
		b, err := io.ReadAll(io.LimitReader(t, left+1))
		if left -= int64(len(b)); err != nil || left < 0 {
			return nil, bad
		}
		if strings.HasSuffix(h.Name, ".json") && !json.Valid(b) {
			return nil, errors.New(tr("备份里的 {0} 坏了", h.Name))
		}
		out[h.Name] = b
	}
	if len(out) == 0 {
		return nil, bad
	}
	return out, nil
}

func restoreDir() string { return filepath.Join(dataDir, "restore") }

// 先放在一边，下次启动、读任何数据之前再换进去；直接覆盖的话会被退出时的保存盖掉
func stageRestore(files map[string][]byte) error {
	tmp := restoreDir() + ".tmp"
	os.RemoveAll(tmp)
	for n, b := range files {
		p := filepath.Join(tmp, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return err
		}
	}
	os.RemoveAll(restoreDir())
	return os.Rename(tmp, restoreDir())
}

// 原来的文件挪到 data/before-restore/，恢复错了可以搬回来
func applyRestore() {
	if _, err := os.Stat(restoreDir()); err != nil {
		return
	}
	names := slices.Clone(backupFiles)
	days, _ := filepath.Glob(filepath.Join(restoreDir(), "traffic", "????-??-??.json"))
	for _, d := range days {
		names = append(names, "traffic/"+filepath.Base(d))
	}
	old := filepath.Join(dataDir, "before-restore")
	os.RemoveAll(old)
	n := 0
	for _, f := range names {
		from, to := filepath.Join(restoreDir(), f), filepath.Join(dataDir, f)
		if _, err := os.Stat(from); err != nil {
			continue
		}
		os.MkdirAll(filepath.Dir(filepath.Join(old, f)), 0o700)
		os.MkdirAll(filepath.Dir(to), 0o700)
		if err := os.Rename(to, filepath.Join(old, f)); err != nil && !os.IsNotExist(err) {
			log.Printf("restore %s: %v", f, err)
			continue
		}
		if err := os.Rename(from, to); err != nil {
			log.Printf("restore %s: %v", f, err)
			os.Rename(filepath.Join(old, f), to)
			continue
		}
		n++
	}
	os.RemoveAll(restoreDir())
	log.Printf("restored %d files, previous ones are in %s", n, old)
}

// 由 launchd 拉起的才能自己退出重来
func managed() bool { return os.Getppid() == 1 }

func checkPassword(r *http.Request) error {
	ok, wait := sess.try(clientIP(r), r.FormValue("password"), time.Now())
	if wait > 0 {
		return errors.New(tr("输错太多次，{0}后再试", waitText(wait)))
	}
	if !ok {
		return errors.New(tr("当前密码不对"))
	}
	return nil
}

func registerBackup(mux *http.ServeMux) {
	mux.HandleFunc("/settings/backup", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := checkPassword(r); err != nil {
			jsonOut(w, map[string]any{"ok": false, "msg": err.Error()})
			return
		}
		saveAll()
		var b bytes.Buffer
		if err := writeBackup(&b); err != nil {
			jsonOut(w, map[string]any{"ok": false, "msg": tr("没备份成：{0}", shortErr(err))})
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `attachment; filename="mini-console-`+time.Now().Format("2006-01-02")+`.tar.gz"`)
		w.Write(b.Bytes())
	})
	mux.HandleFunc("/settings/restore", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		fail := func(err error) { jsonOut(w, map[string]any{"ok": false, "msg": err.Error()}) }
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			fail(errors.New(tr("上传失败：{0}", shortErr(err))))
			return
		}
		defer r.MultipartForm.RemoveAll()
		if err := checkPassword(r); err != nil {
			fail(err)
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			fail(errors.New(tr("先选备份文件")))
			return
		}
		defer f.Close()
		files, err := readBackup(f)
		if err != nil {
			fail(err)
			return
		}
		if err := stageRestore(files); err != nil {
			fail(errors.New(tr("没恢复成：{0}", shortErr(err))))
			return
		}
		log.Printf("restore staged by %s, %d files", clientIP(r), len(files))
		jsonOut(w, map[string]any{"ok": true, "restart": managed()})
		if managed() {
			time.AfterFunc(time.Second, func() {
				hass.stop()
				os.Exit(0)
			})
		}
	})
	mux.HandleFunc("/settings/token/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		if err := resetToken(r.FormValue("name")); err != nil {
			jsonOut(w, map[string]any{"ok": false, "msg": err.Error()})
			return
		}
		log.Printf("%s reset by %s", r.FormValue("name"), clientIP(r))
		jsonOut(w, map[string]any{"ok": true})
	})
}

// ---------- 令牌 ----------

var (
	tokMu    sync.RWMutex
	tokNames = []string{"ingest-token", "read-token", "push-token", "agent-token"}
	tokVars  = map[string]*string{"ingest-token": &ingestToken, "read-token": &readToken, "push-token": &pushToken, "agent-token": &agentToken}
)

func token(name string) string {
	tokMu.RLock()
	defer tokMu.RUnlock()
	return *tokVars[name]
}

func hasToken(r *http.Request, name string) bool {
	t := token(name)
	return t != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+t)) == 1
}

func tokenList() []string {
	out := []string{}
	for _, n := range tokNames {
		if token(n) != "" {
			out = append(out, n)
		}
	}
	return out
}

func resetToken(name string) error {
	if tokVars[name] == nil || token(name) == "" {
		return errors.New(tr("没有这个令牌"))
	}
	t := randHex(24)
	if err := writeFile600(filepath.Join(dataDir, name), []byte(t+"\n")); err != nil {
		return errors.New(tr("没保存成：{0}", err))
	}
	tokMu.Lock()
	*tokVars[name] = t
	tokMu.Unlock()
	return nil
}

// ---------- 日志 ----------

const (
	logMax  = 10 << 20
	logKeep = 1 << 20
)

// 只管自己正在写的那个文件（launchd 把输出接到哪就是哪），别的服务的日志不碰
func ownLog() string {
	fi, err := os.Stderr.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	b := make([]byte, 1024)
	if _, _, e := syscall.Syscall(syscall.SYS_FCNTL, os.Stderr.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&b[0]))); e != 0 {
		return ""
	}
	return string(b[:bytes.IndexByte(b, 0)])
}

// 原地截短，不换文件：换了的话已经打开的输出还会写到旧文件里
func trimLog(file string, limit, keep int64) error {
	f, err := os.OpenFile(file, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() <= limit {
		return err
	}
	b := make([]byte, keep)
	n, err := f.ReadAt(b, fi.Size()-keep)
	if err != nil && err != io.EOF {
		return err
	}
	b = b[:n]
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		b = b[i+1:]
	}
	if _, err := f.WriteAt(b, 0); err != nil {
		return err
	}
	return f.Truncate(int64(len(b)))
}

func logLoop() {
	file := ownLog()
	if file == "" {
		return
	}
	// 保证总是接在末尾写，截短后不会留下空洞
	for _, fd := range []uintptr{os.Stdout.Fd(), os.Stderr.Fd()} {
		if fl, _, e := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_GETFL, 0); e == 0 {
			syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_SETFL, fl|syscall.O_APPEND)
		}
	}
	for ; ; time.Sleep(time.Hour) {
		if err := trimLog(file, logMax, logKeep); err != nil {
			log.Print("trim log: ", err)
		}
	}
}
