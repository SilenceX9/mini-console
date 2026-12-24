package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestQuery(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.RequestURI() + " " + r.Header.Get("X-Key") + " " + string(b)
		switch r.URL.Path {
		case "/bad":
			w.WriteHeader(500)
		case "/html":
			io.WriteString(w, "<html>")
		case "/none":
			io.WriteString(w, `{"data":{"m":null}}`)
		default:
			io.WriteString(w, `{"data":{"m":{"baidu":[{"n":"A &amp; B","u":"https://x.com/?a=1&amp;b=2","p":"k1","t":"2026-12-24T08:00:00Z"}],
			"magnet":[{"n":"坏链接","u":"javascript:alert(1)","t":1798000000000},{"n":"","u":"magnet:?xt=1"},{"n":"","u":""}]}}}`)
		}
	}))
	defer srv.Close()
	h := ingestServer(t)
	q := &Query{URL: srv.URL + "/s?kw={q}", Headers: map[string]string{"X-Key": "k"}, List: "data.m.*", Title: "n", Link: "u", Code: "p", Time: "t", Group: "@key", Labels: map[string]string{"baidu": "百度"}}
	was := items
	defer func() { items = was }()
	items = append(append([]Item{}, was...), Item{ID: "find", Name: "Find", Query: q})
	addPages()
	defer delete(ownTabs, "/q/find")
	if homePage(*itemByID("find")) != "/q/find" {
		t.Fatal("入口不对")
	}
	ask := func(text string) (out struct {
		Rows  []queryRow
		Error string
	}) {
		r := httptest.NewRequest("POST", "/api/query", strings.NewReader(url.Values{"id": {"find"}, "q": {text}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://example.com")
		r.SetBasicAuth("x", "pw")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(w.Code, w.Body)
		}
		return
	}
	l := ask(`a b&x="1"`).Rows
	if got != "GET /s?kw=a%20b%26x%3D%221%22 k " {
		t.Fatal(got)
	}
	if len(l) != 3 || l[0].Title != "A & B" || l[0].Link != "https://x.com/?a=1&b=2" || l[0].Group != "百度" || l[0].Code != "k1" || l[0].Time != 1798099200 || !l[0].Open {
		t.Fatalf("%+v", l)
	}
	if l[1].Open || l[1].Time != 1798000000 || l[2].Title != "magnet:?xt=1" || !l[2].Open {
		t.Fatalf("%+v", l[1:])
	}
	q.URL, q.Body = srv.URL+"/s", json.RawMessage(`{"query":"{q}","n":[1,"{q}"]}`)
	ask(`x","admin":"1`)
	if got != `POST /s k {"n":[1,"x\",\"admin\":\"1"],"query":"x\",\"admin\":\"1"}` {
		t.Fatal(got)
	}
	for p, want := range map[string]bool{"/bad": true, "/html": true, "/none": false} {
		q.URL = srv.URL + p
		if o := ask("x"); (o.Error != "") != want || len(o.Rows) != 0 {
			t.Fatal(p, o)
		}
	}
	q.URL = "http://127.0.0.1:1/?key=secret&q={q}"
	if o := ask("x"); o.Error == "" || strings.Contains(o.Error, "secret") {
		t.Fatal("报错里不能带网址", o.Error)
	}
	if ask("  ").Error == "" {
		t.Fatal("空的要拒绝")
	}
}

func TestQueryConfig(t *testing.T) {
	for s, ok := range map[string]bool{
		`{"url":"http://127.0.0.1:8080/search?q={q}&format=json","list":"results","title":"title","link":"url"}`: true,
		`{"url":"http://127.0.0.1/s","body":{"q":"{q}"},"title":"t"}`:                                            true,
		`{"url":"http://127.0.0.1/s","title":"t"}`:                                                               false,
		`{"url":"http://{q}/s","title":"t"}`:                                                                     false,
		`{"url":"file:///etc/{q}","title":"t"}`:                                                                  false,
		`{"url":"http://127.0.0.1/{q}"}`:                                                                         false,
		`{"url":"http://127.0.0.1/{q}","title":"t","tilte":"x"}`:                                                 false,
	} {
		_, l, err := parseConfig([]byte(`{"services":[{"id":"a","check":"tcp","target":"127.0.0.1:1","query":`+s+`}]}`), Config{})
		if (err == nil) != ok || ok && l[0].Query == nil {
			t.Error(s, err)
		}
	}
}
