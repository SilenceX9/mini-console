//go:build !private

package main

func init() { // 测试用的服务清单，和真实机器无关
	items = []Item{
		{ID: "sub", Name: "Web", Group: "网络", Kind: "tcp", Target: "127.0.0.1:1", Label: "ai.demo.web"},
		{ID: "asr", Name: "Worker", Group: "AI", Kind: "push", Label: "ai.demo.worker"},
		{ID: "hgw", Name: "Gateway", Group: "AI", Kind: "launchd", Label: "ai.demo.gateway"},
		{ID: "guard", Name: "Job", Group: "AI", Kind: "exit0", Label: "ai.demo.job", NoRestart: true},
	}
}
