package main

import "testing"

func TestSleep(t *testing.T) {
	if up, m := parseMLXHealth([]byte(`{"status":"healthy","loaded_model":null}`)); !up || m != "" {
		t.Error("没加载", up, m)
	}
	if up, m := parseMLXHealth([]byte(`{"status":"healthy","loaded_model":"/a/b"}`)); !up || m != "/a/b" {
		t.Error("已加载", up, m)
	}
	if up, _ := parseMLXHealth([]byte(`not found`)); up {
		t.Error("坏响应")
	}
}
