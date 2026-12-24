// 监控中心 /cams：列出 go2rtc 里的每一路，截图、网页实时观看。
// go2rtc 的接口允许用任意 src 现建流（含执行命令），所以不做透传：只放行固定的几个路径，src 必须是已有的流名。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ffmpegBin = envOr("FFMPEG", filepath.Join(home, ".mini-console", "bin", "ffmpeg")) // 没有就用 go2rtc 自己的截图

type Cam struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	State   string   `json:"state"` // ok / unk / bad
	Pill    string   `json:"pill"`
	Codec   string   `json:"codec"`
	Rate    string   `json:"rate"`
	Viewers []string `json:"viewers"`
	Active  bool     `json:"active"` // 已经在从云端拉流：截图不会新增云端连接
	HEVC    bool     `json:"hevc"`
	Sub     bool     `json:"sub"` // 有子码流
	Addrs   []Addr   `json:"addrs"`
}

type go2rtcStream struct {
	Producers []struct {
		URL       string `json:"url"`
		Source    string `json:"source"`
		BytesRecv int64  `json:"bytes_recv"`
		Receivers []struct {
			Codec struct {
				Name string `json:"codec_name"`
				Type string `json:"codec_type"`
			} `json:"codec"`
		} `json:"receivers"`
	} `json:"producers"`
	Consumers []struct {
		Format     string `json:"format_name"`
		RemoteAddr string `json:"remote_addr"`
		UserAgent  string `json:"user_agent"`
	} `json:"consumers"`
}

func go2rtcStreams() (map[string]go2rtcStream, error) {
	if camConf == nil {
		return nil, errors.New(tr("没有配置"))
	}
	r, err := hc.Get(go2rtcAPI() + "/api/streams")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New("HTTP " + strconv.Itoa(r.StatusCode))
	}
	m := map[string]go2rtcStream{}
	return m, json.NewDecoder(r.Body).Decode(&m)
}

type sample struct {
	t     time.Time
	bytes int64
	rate  string
	stall bool
}

func go2rtcAPI() string { return strings.TrimRight(camConf.URL, "/") }

var (
	rateMu  sync.Mutex
	samples = map[string]sample{}
)

// 用两次读数的字节差算码率；间隔太短时沿用上次结果。
func rateOf(id string, total int64) (string, bool) {
	rateMu.Lock()
	defer rateMu.Unlock()
	p, ok := samples[id]
	now := time.Now()
	if !ok || total < p.bytes || now.Sub(p.t) > 10*time.Minute {
		samples[id] = sample{t: now, bytes: total}
		return "", false
	}
	dt := now.Sub(p.t).Seconds()
	if dt < 3 {
		return p.rate, p.stall
	}
	n := sample{t: now, bytes: total, stall: total == p.bytes}
	if !n.stall {
		n.rate = strconv.FormatFloat(float64(total-p.bytes)*8/dt/1e6, 'f', 1, 64) + " Mbps"
	}
	samples[id] = n
	return n.rate, n.stall
}

// 给别的播放器用的地址
var camAddrs = func(id string) []Addr {
	if camConf.RTSP == "" {
		return []Addr{}
	}
	u, _ := url.Parse(strings.TrimRight(camConf.RTSP, "/") + "/" + id)
	show := *u
	if _, ok := u.User.Password(); ok {
		show.User = url.UserPassword(u.User.Username(), "****")
	}
	return []Addr{{"RTSP", show.String(), u.String()}}
}

func codecLabel(n string) string {
	switch n {
	case "h264":
		return "H.264"
	case "hevc", "h265":
		return "H.265"
	case "aac":
		return tr("AAC 音频")
	}
	return strings.ToUpper(n)
}

func cams() ([]Cam, error) {
	m, err := go2rtcStreams()
	if err != nil {
		return nil, err
	}
	ids := mainIDs(m)
	d := loadCamData()
	out := []Cam{}
	for _, id := range ids {
		s := m[realID(id, inStreams(m))]
		sub, hasSub := m[id+subSuffix]
		c := Cam{ID: id, Name: camName(d, id), State: "unk", Pill: tr("空闲"), Viewers: []string{}, Sub: hasSub, Addrs: camAddrs(id)}
		var total int64
		var codecs []string
		for _, p := range s.Producers {
			total += p.BytesRecv
			for _, rc := range p.Receivers {
				codecs = append(codecs, codecLabel(rc.Codec.Name))
				c.HEVC = c.HEVC || codecLabel(rc.Codec.Name) == "H.265"
			}
		}
		if len(codecs) > 0 {
			c.Active, c.State, c.Pill, c.Codec = true, "ok", tr("传输中"), strings.Join(codecs, " + ")
			rate, stall := rateOf(id, total)
			c.Rate = rate
			if stall {
				c.State, c.Pill = "bad", tr("没有数据")
			}
		}
		if !c.Active && receiving(sub) {
			c.Active, c.State, c.Pill = true, "ok", tr("传输中")
		}
		count := map[string]int{}
		var order []string
		for _, v := range append(s.Consumers, sub.Consumers...) {
			who := tr("网页")
			if ip, _, err := net.SplitHostPort(v.RemoteAddr); err == nil && camConf.Viewers[ip] != "" {
				who = camConf.Viewers[ip]
			} else if strings.HasPrefix(v.Format, "rtsp") {
				who = tr("RTSP 播放器")
			}
			if count[who] == 0 {
				order = append(order, who)
			}
			count[who]++
		}
		sort.Strings(order)
		for _, w := range order {
			if count[w] > 1 {
				w += " ×" + strconv.Itoa(count[w])
			}
			c.Viewers = append(c.Viewers, w)
		}
		out = append(out, c)
	}
	return out, nil
}

// 页面上列出的摄像头：子码流并在主码流里。
func mainIDs(m map[string]go2rtcStream) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		if baseID(id) == id {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func receiving(s go2rtcStream) bool {
	for _, p := range s.Producers {
		if len(p.Receivers) > 0 {
			return true
		}
	}
	return false
}

func inStreams(m map[string]go2rtcStream) func(string) bool {
	return func(id string) bool { _, ok := m[id]; return ok }
}

func camExists(id string) bool {
	m, err := go2rtcStreams()
	if err != nil {
		return false
	}
	_, ok := m[id]
	return ok
}

// ---------- 截图 ----------

type shot struct {
	mu  sync.Mutex // 同一路的截图排队做
	mem sync.Mutex // 保护下面两个字段
	at  time.Time
	jpg []byte
}

func (s *shot) get() ([]byte, time.Time) {
	s.mem.Lock()
	defer s.mem.Unlock()
	return s.jpg, s.at
}

var (
	shotsMu sync.Mutex
	shots   = map[string]*shot{}
	shotSem = make(chan struct{}, 2) // 同时最多两路在截图
)

// 最后一张画面也存一份到磁盘，控制台重启后首页仍有图可看
func shotPath(id string) string { return filepath.Join(dataDir, "snaps", url.PathEscape(id)+".jpg") }

func shotOf(id string) *shot {
	shotsMu.Lock()
	defer shotsMu.Unlock()
	if shots[id] == nil {
		s := &shot{}
		if fi, err := os.Stat(shotPath(id)); err == nil {
			if b, err := os.ReadFile(shotPath(id)); err == nil {
				s.jpg, s.at = b, fi.ModTime()
			}
		}
		shots[id] = s
	}
	return shots[id]
}

func keepShot(id string, jpg []byte) {
	s := shotOf(id)
	s.mem.Lock()
	s.jpg, s.at = jpg, time.Now()
	s.mem.Unlock()
	if os.MkdirAll(filepath.Dir(shotPath(id)), 0o700) == nil {
		writeFile600(shotPath(id), jpg)
	}
}

func dropShot(id string) {
	shotsMu.Lock()
	delete(shots, id)
	shotsMu.Unlock()
	os.Remove(shotPath(id))
}

// 取一个关键帧（mp4）交给 ffmpeg 转成 JPEG。流空闲时 go2rtc 会现拉云端流，要等几秒到几十秒。
func grab(ctx context.Context, id string) ([]byte, error) {
	_, noFF := os.Stat(ffmpegBin)
	frame := "/api/frame.mp4?src="
	if noFF != nil {
		frame = "/api/frame.jpeg?src="
	}
	req, err := http.NewRequestWithContext(ctx, "GET", go2rtcAPI()+frame+url.QueryEscape(id), nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 20<<20))
	if err != nil || r.StatusCode != 200 || len(b) == 0 {
		return nil, errors.New(tr("go2rtc 没有给出画面（HTTP {0}）", r.StatusCode))
	}
	if noFF != nil {
		if http.DetectContentType(b) != "image/jpeg" {
			return nil, errors.New(tr("go2rtc 给的不是图片"))
		}
		return b, nil
	}
	f, err := os.CreateTemp("", "cam-*.mp4")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	f.Close()
	if err != nil {
		return nil, err
	}
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ffmpegBin, "-v", "error", "-i", f.Name(), "-frames:v", "1", "-vf", `scale=min(960\,iw):-2`, "-q:v", "5", "-f", "image2pipe", "-vcodec", "mjpeg", "-")
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil || out.Len() == 0 {
		return nil, errors.New(tr("解码失败：{0}", strings.TrimSpace(stderr.String())+" "+errString(err)))
	}
	return out.Bytes(), nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// 主码流已经在拉就直接用它；空闲时优先拉子码流，出图快、省带宽。
func snapSource(id string) string {
	m, err := go2rtcStreams()
	if err != nil {
		return id
	}
	if _, ok := m[id+subSuffix]; ok && !receiving(m[realID(id, inStreams(m))]) {
		return id + subSuffix
	}
	return realID(id, inStreams(m))
}

func writeShot(w http.ResponseWriter, jpg []byte, at time.Time) {
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Shot-Unix", strconv.FormatInt(at.Unix(), 10))
	w.Write(jpg)
}

// cached=1 只给缓存（多旧都给），不连云端；fresh=1 要新的。
func snapHandler(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("src")
	if !isMainCam(id) {
		http.NotFound(w, r)
		return
	}
	s := shotOf(id)
	if r.URL.Query().Get("cached") == "1" {
		if jpg, at := s.get(); jpg != nil {
			writeShot(w, jpg, at)
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	s.mu.Lock() // 后到的并发请求直接用缓存
	defer s.mu.Unlock()
	maxAge := 30 * time.Second
	if r.URL.Query().Get("fresh") == "1" {
		maxAge = 3 * time.Second
	}
	if jpg, at := s.get(); jpg == nil || time.Since(at) > maxAge {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		select {
		case shotSem <- struct{}{}:
		case <-ctx.Done():
			http.Error(w, tr("排队超时"), 503)
			return
		}
		jpg, err := grab(ctx, snapSource(id))
		<-shotSem
		if err != nil {
			log.Printf("snap %s: %v", id, err)
			http.Error(w, tr("拉不到画面"), 502)
			return
		}
		keepShot(id, jpg)
	}
	jpg, at := s.get()
	writeShot(w, jpg, at)
}

// ---------- 实时画面（只读代理） ----------

var hlsID = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)

// 返回允许转给 go2rtc 的路径和重新拼出来的查询串；不在清单里返回 false。
func liveTarget(path string, q url.Values, exists func(string) bool) (string, url.Values, bool) {
	out := url.Values{}
	switch path {
	case "stream.m3u8", "stream.mp4", "ws": // ws 是网页播放用的 MSE 通道
		src := q["src"]
		if len(src) != 1 || !exists(src[0]) {
			return "", nil, false
		}
		out.Set("src", realID(src[0], exists))
		// iPhone 实测：H.264 走默认的 TS 分片正常，fMP4 分片会灰屏或首片 404；H.265 只能走 fMP4。
		if path == "stream.m3u8" && q.Has("mp4") {
			out.Set("mp4", "")
		}
	case "hls/playlist.m3u8", "hls/init.mp4", "hls/segment.m4s", "hls/segment.ts":
		if !hlsID.MatchString(q.Get("id")) {
			return "", nil, false
		}
		out.Set("id", q.Get("id"))
		if n := q.Get("n"); n != "" {
			if _, err := strconv.Atoi(n); err != nil {
				return "", nil, false
			}
			out.Set("n", n)
		}
	default:
		return "", nil, false
	}
	return "/api/" + path, out, true
}

const liveMax = 10 * time.Minute

func liveHandler(w http.ResponseWriter, r *http.Request) {
	p, q, ok := liveTarget(strings.TrimPrefix(r.URL.Path, "/cams/live/"), r.URL.Query(), camExists)
	if !ok || (r.Method != "GET" && r.Method != "HEAD") {
		http.NotFound(w, r)
		return
	}
	// WebSocket 握手是 GET，不经过 auth 里的 POST 来源校验，这里单独查
	if p == "/api/ws" {
		if u, err := url.Parse(r.Header.Get("Origin")); err != nil || u.Host != r.Host {
			http.Error(w, tr("来源不对"), 403)
			return
		}
	}
	target, err := url.Parse(go2rtcAPI())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), liveMax) // 忘关的页面不能一直占着带宽
	defer cancel()
	rp := &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path, pr.Out.URL.RawPath = p, ""
			pr.Out.URL.RawQuery = q.Encode()
			pr.Out.Header.Del("Authorization")
			pr.Out.Header.Del("Cookie")
			if p, ok := target.User.Password(); ok {
				pr.Out.SetBasicAuth(target.User.Username(), p)
			}
			pr.Out.Header.Del("Origin") // 来源已经在上面查过；go2rtc 自己的同源判断对代理不适用
		},
		ErrorLog: log.New(io.Discard, "", 0),
	}
	rp.ServeHTTP(w, r.WithContext(ctx))
}

func registerCams(mux *http.ServeMux) {
	mux.HandleFunc("/cams", func(w http.ResponseWriter, r *http.Request) {
		it := pageItem("/cams")
		if camConf == nil || it == nil {
			missing(w, tr("没有配置摄像头"))
			return
		}
		render(w, "cams", view{Tab: "cams", Svc: it, Host: hostOf(r)})
	})
	mux.HandleFunc("/cams/state", func(w http.ResponseWriter, r *http.Request) {
		list, err := cams()
		if err != nil {
			noStoreJSON(w, r, map[string]any{"error": shortErr(err)})
			return
		}
		noStoreJSON(w, r, map[string]any{"cams": list, "removed": loadCamData().Removed})
	})
	mux.HandleFunc("/cams/snap", snapHandler)
	mux.HandleFunc("/cams/live/", liveHandler)
	registerCamAdmin(mux)
}
