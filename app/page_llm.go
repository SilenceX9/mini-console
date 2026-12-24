// 本地模型：试用页 /mlx，以及模型有没有加载。支持 Ollama、mlx-vlm，和其他 OpenAI 兼容接口（LM Studio 等）。
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type LLM struct {
	Type        string `json:"type"` // ollama mlx openai
	URL         string `json:"url"`
	Model       string `json:"model"`        // 默认用哪个；空 = 自动
	Label       string `json:"label"`        // launchd 标签：有了它能看日志、能重启
	IdleMinutes int    `json:"idle_minutes"` // 闲置多少分钟后释放内存，只用于 mlx；0 = 关
}

const mlxSleepNote = "模型未加载。收到请求时自动加载，回答会多等几秒。" // i18n:ok

func (l LLM) base() string { return strings.TrimRight(l.URL, "/") }

func (l LLM) health() string {
	switch l.Type {
	case "mlx":
		return l.base() + "/health"
	case "ollama":
		return l.base() + "/api/version"
	}
	return l.base() + "/v1/models"
}

func getJSON(u string, v any) bool {
	r, err := hc.Get(u)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	return r.StatusCode == 200 && json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v) == nil
}

// up：服务有响应；loaded：已加载的模型（空 = 没加载）
func parseMLXHealth(b []byte) (up bool, loaded string) {
	var h struct {
		Status string `json:"status"`
		Loaded string `json:"loaded_model"`
	}
	if json.Unmarshal(b, &h) != nil || h.Status == "" {
		return false, ""
	}
	return true, h.Loaded
}

func (l LLM) state() (up bool, loaded string) {
	switch l.Type {
	case "mlx":
		var raw json.RawMessage
		if !getJSON(l.health(), &raw) {
			return false, ""
		}
		return parseMLXHealth(raw)
	case "ollama":
		var ps struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if !getJSON(l.base()+"/api/ps", &ps) {
			return false, ""
		}
		if len(ps.Models) > 0 {
			loaded = ps.Models[0].Name
		}
		return true, loaded
	}
	m := l.models() // 通用接口看不出有没有加载
	if len(m) == 0 {
		return false, ""
	}
	return true, m[0]
}

func (l LLM) models() []string {
	out := []string{}
	if l.Type == "ollama" {
		var t struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		getJSON(l.base()+"/api/tags", &t)
		for _, m := range t.Models {
			out = append(out, m.Name)
		}
		return out
	}
	var t struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	getJSON(l.base()+"/v1/models", &t)
	for _, m := range t.Data {
		out = append(out, m.ID)
	}
	return out
}

// 没指定时用哪个模型：已加载的 > 配置里的 > 列表第一个
func (l LLM) pick(want, loaded string, all []string) string {
	if want != "" && (want == loaded || want == l.Model || slices.Contains(all, want)) {
		return want
	}
	if loaded != "" {
		return loaded
	}
	if l.Model != "" {
		return l.Model
	}
	if len(all) > 0 {
		return all[0]
	}
	return ""
}

var (
	sleepMu  sync.Mutex
	sleepNow = map[string]string{} // 服务 id → 休眠说明
)

func refreshSleep() {
	m := map[string]string{}
	if cfg.LLM.URL != "" && cfg.LLM.Type != "openai" {
		if up, loaded := cfg.LLM.state(); up {
			if loaded == "" {
				m["mlx"] = tr(mlxSleepNote)
			}
			if llmIdle.due(loaded, time.Duration(cfg.LLM.IdleMinutes)*time.Minute, time.Now()) {
				go releaseLLM(cfg.LLM)
			}
		}
	}
	privSleep(m)
	sleepMu.Lock()
	sleepNow = m
	sleepMu.Unlock()
}

func sleeping(id string) string {
	sleepMu.Lock()
	defer sleepMu.Unlock()
	return sleepNow[id]
}

func registerLLM(mux *http.ServeMux) {
	mux.HandleFunc("/mlx", func(w http.ResponseWriter, r *http.Request) {
		if cfg.LLM.URL == "" {
			missing(w, tr("还没有配置本地模型"))
			return
		}
		up, loaded := cfg.LLM.state()
		v := view{Tab: "mlx", Svc: itemByID("mlx")}
		if v.Svc == nil {
			missing(w, tr("还没有配置本地模型"))
			return
		}
		if up {
			v.Models = cfg.LLM.models()
		}
		switch {
		case !up:
			v.Model = tr("服务没响应")
		case loaded == "":
			v.Model = tr("{0}，发送后自动加载", filepath.Base(cfg.LLM.pick("", "", v.Models)))
		default:
			v.Model = filepath.Base(loaded)
		}
		render(w, "mlx", v)
	})
	mux.HandleFunc("/mlx/run", runLLM)
}

// 前几轮的文字。图片不重发，太占内存
func chatHistory(s string) ([]any, error) {
	out := []any{}
	if s == "" {
		return out, nil
	}
	var l []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(s), &l); err != nil || len(l) > 20 {
		return nil, errors.New("history")
	}
	for _, x := range l {
		if x.Role != "user" && x.Role != "assistant" {
			return nil, errors.New("history")
		}
		out = append(out, map[string]any{"role": x.Role, "content": cut(x.Content, 4000)})
	}
	return out, nil
}

func runLLM(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 25<<20)
	if err := r.ParseMultipartForm(25 << 20); err != nil {
		jsonOut(w, map[string]any{"error": tr("上传失败：{0}", err.Error())})
		return
	}
	prompt := strings.TrimSpace(r.FormValue("prompt"))
	mt, _ := strconv.Atoi(r.FormValue("max_tokens"))
	if prompt == "" || mt < 16 || mt > 4096 {
		jsonOut(w, map[string]any{"error": tr("参数不对")})
		return
	}
	var content any = prompt
	if f, _, err := r.FormFile("image"); err == nil {
		defer f.Close()
		b, _ := io.ReadAll(f)
		content = []any{map[string]any{"type": "text", "text": prompt},
			map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:" + imageType(b) + ";base64," + base64.StdEncoding.EncodeToString(b)}}}
	}
	msgs, err := chatHistory(r.FormValue("history"))
	if err != nil {
		jsonOut(w, map[string]any{"error": tr("参数不对")})
		return
	}
	llmIdle.touch()
	up, loaded := cfg.LLM.state()
	var all []string
	if up && (loaded == "" || r.FormValue("model") != "") {
		all = cfg.LLM.models()
	}
	model := cfg.LLM.pick(r.FormValue("model"), loaded, all)
	if !up || model == "" {
		jsonOut(w, map[string]any{"error": tr("本地模型服务没有响应")})
		return
	}
	body, _ := json.Marshal(map[string]any{"model": model, "max_tokens": mt, "messages": append(msgs, map[string]any{"role": "user", "content": content})})
	// 页面点了停止或关掉时，一起取消对模型的请求，别让它白跑
	req, _ := http.NewRequestWithContext(r.Context(), "POST", cfg.LLM.base()+"/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("content-type", "application/json")
	resp, err := (&http.Client{Timeout: 4 * time.Minute}).Do(req)
	if err != nil {
		jsonOut(w, map[string]any{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var o struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(b, &o) != nil || len(o.Choices) == 0 {
		jsonOut(w, map[string]any{"error": fmt.Sprintf("HTTP %d %s", resp.StatusCode, cut(string(b), 300))})
		return
	}
	jsonOut(w, map[string]any{"text": o.Choices[0].Message.Content, "tokens": o.Usage.CompletionTokens, "model": filepath.Base(model)})
}
