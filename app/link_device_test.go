package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDevice(t *testing.T) {
	h := ingestServer(t)
	devs = map[string]*devState{}
	post := func(body string) (int, string) {
		w := call(h, "POST", "/api/v1/report", body, ingestToken)
		return w.Code, w.Body.String()
	}
	ok := `{"id":"pc","name":"台式机","every":0,"gpu":30,"mem":16384,"device":{"chip":"i7","cores":4,"types":"PPEE","mem_gb":32,"load":[10,20,30,40],"temp":50,"net_in":1024}}`
	if c, b := post(ok); c != 200 {
		t.Fatal(c, b)
	}
	v := devViews()
	if len(v) != 1 || v[0].HW.GPUCores != 16 || v[0].HW.Types[2] != "E" || v[0].Live.CPU != 25 || v[0].Live.Mem != 50 || v[0].Live.NetOut != -1 || len(v[0].Hist) != 1 {
		b, _ := json.Marshal(v)
		t.Fatal(string(b))
	}
	x, _ := extOf("pc")
	if x.Group != "设备" || devAsleep(x) {
		t.Fatal(x.Group)
	}
	x.Last = time.Now().Unix() - 60
	if !devAsleep(x) {
		t.Fatal("一分钟没消息应算离线")
	}
	if x.Every = 3; devAsleep(x) {
		t.Fatal("要告警的设备走失联，不算休眠")
	}
	for _, bad := range []string{`"cores":0`, `"cores":9999`, `"cores":4,"load":[1,2]`, `"cores":2,"types":"PX"`, `"cores":2,"types":"P"`, `"cores":1,"load":[101]`, `"cores":1,"mem_gb":-1`, `"cores":1,"temp":999`} {
		if c, b := post(`{"id":"bad","device":{` + bad + `}}`); c != 400 {
			t.Fatal(bad, c, b)
		}
	}
	if _, ok := extOf("bad"); ok {
		t.Fatal("校验没过不该登记")
	}
	if c, _ := post(`{"id":"pc","device":{"cores":4}}`); c != 200 || len(devViews()[0].Live.Cores) != 4 {
		t.Fatal("没有每核数据时按总占用画")
	}
	for _, p := range []string{"device.sh", "device.ps1"} {
		if w := call(h, "GET", "/api/v1/"+p, "", "wrong"); w.Code != 401 {
			t.Fatal(p, w.Code)
		}
	}
	if !strings.Contains(string(agentSh), "/api/v1/report") || !removeExt("pc") || len(devViews()) != 0 {
		t.Fatal("移除后不该还在")
	}
}
