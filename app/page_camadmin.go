// 摄像头的增删改名：经 go2rtc 的接口热生效，它会自己写进配置文件。显示名和删掉的记录在 data/cams.json。
package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const subSuffix = "_sub" // 同一台摄像头的子码流：分辨率低、省带宽，页面上不单独列

// 有 <流名>_live 时，<流名> 本身只是给 NAS 监控中心的静止画面（它会一直连着），真画面在 _live 里。
// 控制台一律看真的；这两种后缀都不单独列。
const liveSuffix = "_live"

func realID(id string, exists func(string) bool) string {
	if !strings.HasSuffix(id, subSuffix) && exists(id+liveSuffix) {
		return id + liveSuffix
	}
	return id
}

func baseID(id string) string {
	return strings.TrimSuffix(strings.TrimSuffix(id, subSuffix), liveSuffix)
}

type RemovedCam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Main string `json:"main"` // go2rtc 的 src，可能带密码，不下发到页面
	Sub  string `json:"sub,omitempty"`
	At   int64  `json:"at"`
}

type camData struct {
	Names   map[string]string `json:"names"`
	Removed []RemovedCam      `json:"removed"`
}

var camMu sync.Mutex // 增删改一次只做一个

func camDataPath() string { return filepath.Join(dataDir, "cams.json") }

// 扩展点：流的定义不全在 go2rtc 接口里时，由私人部分换掉
var (
	camSources = apiSources
	camForget  = func(ids []string) error { return nil } // 删掉后
	camAddCmd  = func(id string, pairs [][2]string) error {
		return errors.New(tr("这一路是用命令定义的，请在 go2rtc 的配置文件里改"))
	} // exec 源
	camAddMore func(r *http.Request) (string, error)
)

func isCmd(src string) bool {
	return strings.HasPrefix(src, "exec:") || strings.HasPrefix(src, "echo:") || strings.HasPrefix(src, "expr:")
}

// 每一路的来源。正在传输时接口给的 url 可能缺密码，宁可说读不到
func apiSources() (map[string]string, error) {
	m, err := go2rtcStreams()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for id, s := range m {
		for _, p := range s.Producers {
			src := p.Source
			if src == "" && len(p.Receivers) == 0 {
				src = p.URL
			}
			if out[id] == "" && !isCmd(src) {
				out[id] = src
			}
		}
	}
	return out, nil
}

func loadCamData() camData {
	var d camData
	if b, err := os.ReadFile(camDataPath()); err == nil {
		json.Unmarshal(b, &d)
	}
	if d.Names == nil {
		d.Names = map[string]string{}
	}
	return d
}

func writeFile600(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func saveCamData(d camData) error {
	b, _ := json.MarshalIndent(d, "", " ")
	return writeFile600(camDataPath(), b)
}

func camName(d camData, id string) string {
	if n := d.Names[id]; n != "" {
		return n
	}
	if n := camConf.Names[id]; n != "" {
		return n
	}
	return id
}

func go2rtcCall(method string, q url.Values) error {
	req, _ := http.NewRequest(method, go2rtcAPI()+"/api/streams?"+q.Encode(), nil)
	r, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 200))
		return errors.New(tr("go2rtc 拒绝了请求（HTTP {0} {1}）", r.StatusCode, strings.TrimSpace(string(b))))
	}
	return nil
}

// ---------- 改名 / 删除 / 恢复 ----------

func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 30 || strings.ContainsFunc(s, unicode.IsControl) {
		return "", errors.New(tr("名称最多 30 个字"))
	}
	return s, nil
}

func isMainCam(id string) bool { return baseID(id) == id && camExists(id) }

func renameCam(id, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if !isMainCam(id) {
		return errors.New(tr("找不到这路摄像头"))
	}
	camMu.Lock()
	defer camMu.Unlock()
	d := loadCamData()
	if name == "" {
		delete(d.Names, id)
	} else {
		d.Names[id] = name
	}
	return saveCamData(d)
}

func deleteCam(id string) error {
	if !isMainCam(id) {
		return errors.New(tr("找不到这路摄像头"))
	}
	camMu.Lock()
	defer camMu.Unlock()
	src, err := camSources()
	if err != nil {
		return err
	}
	if src[id] == "" {
		return errors.New(tr("读不到这一路的来源，删了就恢复不了，没有删除。停止播放后再试"))
	}
	main := src[id]
	if v := src[id+liveSuffix]; v != "" { // 记真的来源，恢复时不带静止画面
		main = v
	}
	d, before := loadCamData(), loadCamData()
	// 先把来源记下来再删，中途出错也能找回
	d.Removed = append([]RemovedCam{{ID: id, Name: camName(d, id), Main: main, Sub: src[id+subSuffix], At: time.Now().Unix()}},
		slices.DeleteFunc(d.Removed, func(r RemovedCam) bool { return r.ID == id })...)
	if len(d.Removed) > 20 {
		d.Removed = d.Removed[:20]
	}
	delete(d.Names, id)
	if err := saveCamData(d); err != nil {
		return err
	}
	ids := []string{id}
	if src[id+subSuffix] != "" {
		ids = append(ids, id+subSuffix)
	}
	if src[id+liveSuffix] != "" {
		ids = append(ids, id+liveSuffix)
	}
	for i, s := range ids {
		if err := go2rtcCall("DELETE", url.Values{"src": {s}}); err != nil {
			if i == 0 { // 主码流还在，名称和删除记录退回原样
				saveCamData(before)
			}
			return err
		}
	}
	dropShot(id)
	// 接口会顺手改配置文件；万一没改掉，这里补删，免得重启后又冒出来
	return camForget(ids)
}

// 加一路流：exec 源写配置并重启，其余经接口热添加。
func addStreams(id, main, sub string) error {
	pairs := [][2]string{{id, main}}
	if sub != "" {
		pairs = append(pairs, [2]string{id + subSuffix, sub})
	}
	if isCmd(main) {
		return camAddCmd(id, pairs)
	}
	for i, p := range pairs {
		if err := go2rtcCall("PUT", url.Values{"name": {p[0]}, "src": {p[1]}}); err != nil {
			if i > 0 { // 子码流加不上就整路撤掉，不留半截
				go2rtcCall("DELETE", url.Values{"src": {id}})
				camForget([]string{id})
			}
			return err
		}
	}
	return nil
}

func takenIDs(d camData) (map[string]bool, error) {
	m, err := go2rtcStreams()
	if err != nil {
		return nil, err
	}
	t := map[string]bool{}
	for id := range m {
		t[baseID(id)] = true
	}
	if src, err := camSources(); err == nil {
		for id := range src {
			t[baseID(id)] = true
		}
	}
	return t, nil
}

func freeID(taken map[string]bool, prefix string) string {
	for n := 1; ; n++ {
		if id := prefix + strconv.Itoa(n); !taken[id] {
			return id
		}
	}
}

func restoreCam(id string) (string, error) {
	camMu.Lock()
	defer camMu.Unlock()
	d := loadCamData()
	i := slices.IndexFunc(d.Removed, func(r RemovedCam) bool { return r.ID == id })
	if i < 0 {
		return "", errors.New(tr("没有这条删除记录"))
	}
	r := d.Removed[i]
	taken, err := takenIDs(d)
	if err != nil {
		return "", err
	}
	to := r.ID
	if taken[to] {
		to = freeID(taken, "cam")
	}
	if err := addStreams(to, r.Main, r.Sub); err != nil {
		return "", err
	}
	d.Removed = slices.Delete(d.Removed, i, i+1)
	if r.Name != r.ID {
		d.Names[to] = r.Name
	}
	return to, saveCamData(d)
}

// ---------- 添加：RTSP 地址 ----------

// 只收普通的 rtsp 地址。go2rtc 的 src 能带参数和环境变量（# 和 ${}），exec:/ffmpeg: 能跑命令，一律挡掉。
func checkRTSP(s string) (string, error) {
	s = strings.TrimSpace(s)
	bad := errors.New(tr("请填完整的 rtsp:// 地址，不能带空格、引号、# 和 $"))
	if len(s) > 500 || strings.ContainsAny(s, " \t\r\n\"'`#$\\{}<>|") || strings.ContainsFunc(s, unicode.IsControl) {
		return "", bad
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "rtsp" && u.Scheme != "rtsps") || u.Hostname() == "" || !strings.HasPrefix(s, u.Scheme+"://") {
		return "", bad
	}
	return s, nil
}

func addRTSP(name, main, sub string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	if main, err = checkRTSP(main); err != nil {
		return "", err
	}
	if strings.TrimSpace(sub) != "" {
		if sub, err = checkRTSP(sub); err != nil {
			return "", err
		}
	} else {
		sub = ""
	}
	camMu.Lock()
	defer camMu.Unlock()
	d := loadCamData()
	taken, err := takenIDs(d)
	if err != nil {
		return "", err
	}
	for _, r := range d.Removed {
		taken[r.ID] = true
	}
	id := freeID(taken, "cam")
	if err := addStreams(id, main, sub); err != nil {
		return "", err
	}
	if name != "" {
		d.Names[id] = name
	}
	return id, saveCamData(d)
}

// ---------- 接口 ----------

// POST 的来源校验在 auth 里统一做了。
func camPost(mux *http.ServeMux, path string, f func(r *http.Request) (string, error)) {
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		id, err := f(r)
		navReset()
		if err != nil {
			jsonOut(w, map[string]any{"error": err.Error()})
			return
		}
		jsonOut(w, map[string]any{"ok": true, "id": id})
	})
}

func registerCamAdmin(mux *http.ServeMux) {
	camPost(mux, "/cams/rename", func(r *http.Request) (string, error) {
		return r.FormValue("id"), renameCam(r.FormValue("id"), r.FormValue("name"))
	})
	camPost(mux, "/cams/delete", func(r *http.Request) (string, error) {
		return r.FormValue("id"), deleteCam(r.FormValue("id"))
	})
	camPost(mux, "/cams/restore", func(r *http.Request) (string, error) {
		return restoreCam(r.FormValue("id"))
	})
	camPost(mux, "/cams/add", func(r *http.Request) (string, error) {
		if r.FormValue("type") == "rtsp" {
			return addRTSP(r.FormValue("name"), r.FormValue("url"), r.FormValue("sub"))
		}
		if camAddMore != nil {
			return camAddMore(r)
		}
		return "", errors.New(tr("参数不对"))
	})
}
