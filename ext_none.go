//go:build !private

// 扩展点。想加自己的页面和检查类型，又不想改核心代码：照着这个文件另写一份，用编译标记 private 替换它。
package main

import (
	"errors"
	"net/http"
)

type (
	PrivView  struct{}
	PrivState struct{}
)

var privScripts []string

func privAsset(string) ([]byte, error)            { return nil, errors.New("not found") }
func privState() PrivState                        { return PrivState{} }
func privDetail(string) string                    { return "" }
func privProbe(Item) (known, ok bool, msg string) { return false, false, "" }
func privHow(Item) string                         { return "" }
func privSleep(map[string]string)                 {}
func privRegister(*http.ServeMux)                 {}
func alertHint(Item, string) string               { return "" }
func privProcs(map[int]Proc, map[int]string, int, int64) {
}
