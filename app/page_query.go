// 接口查询页 /q/<id>：输入一段文字 → 调服务自己的 HTTP 接口 → 列出结果。
// 哪个字段是标题、链接、来源，由 config.json 里那个服务的 query 说明，不用写代码。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Query struct {
	URL     string            `json:"url"`     // {q} 换成输入的文字
	Body    json.RawMessage   `json:"body"`    // 填了就用 POST 发 JSON，里面的 {q} 同样会换
	Headers map[string]string `json:"headers"` // 比如令牌
	Hint    string            `json:"hint"`    // 输入框里的提示
	List    string            `json:"list"`    // 结果在返回内容的哪里，如 data.items；* 表示每一个
	Title   string            `json:"title"`
	Link    string            `json:"link"`
	Detail  string            `json:"detail"` // 标题下面的小字
	Time    string            `json:"time"`
	Code    string            `json:"code"`   // 提取码之类，复制链接时一起带上
	Group   string            `json:"group"`  // 按它分类；@key = List 里 * 对应的名字
	Labels  map[string]string `json:"labels"` // 分类的显示名
}

const (
	queryTimeout = 45 * time.Second
	queryMaxBody = 8 << 20
	queryMaxRows = 1000
)

var (
	queryHC = &http.Client{Timeout: queryTimeout}
)

func (q *Query) check() error {
	u, err := url.Parse(strings.ReplaceAll(q.URL, "{q}", "x"))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return errors.New(tr("query.url 要是 http:// 或 https:// 开头的网址"))
	}
	if h, _, _ := strings.Cut(strings.SplitN(q.URL, "://", 2)[1], "/"); strings.Contains(h, "{q}") {
		return errors.New(tr("query.url 的主机名里不能有 {q}"))
	}
	if !strings.Contains(q.URL, "{q}") && !bytes.Contains(q.Body, []byte("{q}")) {
		return errors.New(tr("query 的 url 或 body 里要有 {q}，代表输入的文字"))
	}
	if q.Title == "" {
		return errors.New(tr("query 要填 title"))
	}
	return nil
}

type queryRow struct {
	Title  string `json:"title"`
	Link   string `json:"link,omitempty"`
	Open   bool   `json:"open,omitempty"` // 浏览器能直接打开的链接
	Detail string `json:"detail,omitempty"`
	Time   int64  `json:"time,omitempty"`
	Code   string `json:"code,omitempty"`
	Group  string `json:"group,omitempty"`
}

// 沿 a.b.*.c 往下走，走到的每一条交给 emit；最后停在数组上就逐个交
func walkJSON(v any, path []string, key string, emit func(v any, key string)) {
	if len(path) == 0 {
		if l, ok := v.([]any); ok {
			for _, x := range l {
				emit(x, key)
			}
		} else if v != nil {
			emit(v, key)
		}
		return
	}
	switch x := v.(type) {
	case map[string]any:
		if path[0] != "*" {
			walkJSON(x[path[0]], path[1:], key, emit)
			return
		}
		ks := make([]string, 0, len(x))
		for k := range x {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			walkJSON(x[k], path[1:], k, emit)
		}
	case []any:
		if path[0] == "*" {
			for i, y := range x {
				walkJSON(y, path[1:], strconv.Itoa(i), emit)
			}
		} else if i, err := strconv.Atoi(path[0]); err == nil && i >= 0 && i < len(x) {
			walkJSON(x[i], path[1:], key, emit)
		}
	}
}

func splitPath(p string) []string {
	if p == "" {
		return nil
	}
	return strings.Split(p, ".")
}

func jsonText(v any, path string) string {
	if path == "" {
		return ""
	}
	out := []string{}
	walkJSON(v, splitPath(path), "", func(x any, _ string) {
		switch y := x.(type) {
		case string:
			out = append(out, y)
		case json.Number:
			out = append(out, y.String())
		case bool:
			out = append(out, strconv.FormatBool(y))
		}
	})
	return strings.Join(strings.Fields(strings.Join(out, " ")), " ")
}

func parseWhen(s string) int64 {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if n > 1e11 { // 毫秒
			n /= 1000
		}
		if n > 1e8 {
			return int64(n)
		}
		return 0
	}
	for _, f := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", "2006/01/02"} {
		if t, err := time.ParseInLocation(f, s, time.Local); err == nil && t.Year() > 1971 {
			return t.Unix()
		}
	}
	return 0
}

// 只有这几种能点开；javascript: 之类只当文字
func openable(link string) bool {
	u, err := url.Parse(link)
	return err == nil && ((u.Scheme == "http" || u.Scheme == "https") && u.Host != "" || u.Scheme == "magnet")
}

func (q *Query) rows(body []byte) ([]queryRow, error) {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, errors.New(tr("接口返回的不是 JSON"))
	}
	out := []queryRow{}
	walkJSON(v, splitPath(q.List), "", func(x any, key string) {
		if len(out) >= queryMaxRows {
			return
		}
		r := queryRow{Title: cut(html.UnescapeString(jsonText(x, q.Title)), 300), Link: html.UnescapeString(jsonText(x, q.Link)), Detail: cut(html.UnescapeString(jsonText(x, q.Detail)), 300), Time: parseWhen(jsonText(x, q.Time)), Code: cut(jsonText(x, q.Code), 60)}
		if r.Group = key; q.Group != "@key" {
			r.Group = cut(jsonText(x, q.Group), 40)
		}
		if l := q.Labels[r.Group]; l != "" {
			r.Group = l
		}
		if r.Title == "" {
			if r.Title = r.Link; r.Title == "" {
				return
			}
		}
		if len(r.Link) > 4000 {
			r.Link = ""
		}
		r.Open = openable(r.Link)
		out = append(out, r)
	})
	return out, nil
}

// 把 JSON 里每个字符串的 {q} 换掉。先解析再换，输入里有引号也不会改变结构
func fillBody(v any, text string) any {
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, "{q}", text)
	case []any:
		for i := range x {
			x[i] = fillBody(x[i], text)
		}
	case map[string]any:
		for k := range x {
			x[k] = fillBody(x[k], text)
		}
	}
	return v
}

func (q *Query) run(ctx context.Context, text string) ([]queryRow, error) {
	method, body := "GET", io.Reader(nil)
	if len(q.Body) > 0 {
		var v any
		if err := json.Unmarshal(q.Body, &v); err != nil {
			return nil, err
		}
		b, _ := json.Marshal(fillBody(v, text))
		method, body = "POST", bytes.NewReader(b)
	}
	// 路径里的空格要写成 %20，查询串里两种写法都认
	req, err := http.NewRequestWithContext(ctx, method, strings.ReplaceAll(q.URL, "{q}", strings.ReplaceAll(url.QueryEscape(text), "+", "%20")), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range q.Headers {
		req.Header.Set(k, v)
	}
	resp, err := queryHC.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return nil, errors.New(tr("{0} 秒内没有返回", int(queryTimeout.Seconds())))
		}
		return nil, errors.New(tr("连不上接口：{0}", shortErr(err))) // 完整报错里带网址，可能有密钥
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, queryMaxBody+1))
	if err != nil {
		return nil, errors.New(tr("读取中断：{0}", shortErr(err)))
	}
	if resp.StatusCode/100 != 2 {
		return nil, errors.New(tr("接口返回 {0}", fmt.Sprintf("HTTP %d", resp.StatusCode)))
	}
	if len(b) > queryMaxBody {
		return nil, errors.New(tr("返回内容超过 8 MB"))
	}
	return q.rows(b)
}

func registerQuery(mux *http.ServeMux) {
	mux.HandleFunc("/q/", func(w http.ResponseWriter, r *http.Request) {
		it := itemByID(strings.TrimPrefix(r.URL.Path, "/q/"))
		if it == nil || it.Query == nil {
			missing(w, tr("没有这个查询页"))
			return
		}
		render(w, "query", view{Tab: "q-" + it.ID, Svc: it, Host: hostOf(r)})
	})
	mux.HandleFunc("/api/query", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		it, text := itemByID(r.FormValue("id")), strings.TrimSpace(r.FormValue("q"))
		if it == nil || it.Query == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if text == "" || len([]rune(text)) > 200 {
			jsonOut(w, map[string]any{"error": tr("输入 1 到 200 个字")})
			return
		}
		t0 := time.Now()
		rows, err := it.Query.run(r.Context(), text)
		if err != nil {
			jsonOut(w, map[string]any{"error": err.Error()})
			return
		}
		b, _ := json.Marshal(map[string]any{"rows": rows, "ms": time.Since(t0).Milliseconds(), "cut": len(rows) >= queryMaxRows})
		writeZ(w, r, "application/json", b)
	})
}
