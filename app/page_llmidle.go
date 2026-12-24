// mlx-vlm 不会自己卸载模型：闲置够久就重启它的服务，把内存还给系统，下一个请求会重新加载。
// 默认关，config.json 的 local_model.idle_minutes 填了才开。Ollama 自己会卸载，不用管。
// 不用它的 /unload：实测每轮会多残留一两百 MB。
package main

import (
	"errors"
	"log"
	"sync"
	"time"
)

func (l LLM) checkIdle() error {
	switch {
	case l.IdleMinutes == 0:
		return nil
	case l.IdleMinutes < 1 || l.IdleMinutes > 1440:
		return errors.New(tr("idle_minutes 要在 1 到 1440 之间，0 = 关闭"))
	case l.Type != "mlx":
		return errors.New(tr("idle_minutes 只用于 mlx；Ollama 自己会卸载闲置的模型"))
	case !reLabel.MatchString(l.Label):
		return errors.New(tr("用 idle_minutes 要填 label，才能重启模型服务"))
	}
	return nil
}

type idleWatch struct {
	mu     sync.Mutex
	loaded time.Time // 这次加载是什么时候发现的
	used   time.Time // 最近一次在干活
	seen   time.Time // 最近一次读到它的占用；读不到就不知道闲没闲，不能动它
	busy   bool      // 正在释放
	off    bool      // 重启后模型又自己加载了，再重启也没用
}

var llmIdle idleWatch

// 占用来自进程采样。闲着的服务只回答健康检查，GPU 为 0，CPU 远低于这条线
func (w *idleWatch) usage(u Usage, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seen = now
	if u.GPU >= 0.3 || u.CPU >= 0.5 {
		w.used = now
	}
}

func (w *idleWatch) touch() {
	w.mu.Lock()
	w.used = time.Now()
	w.mu.Unlock()
}

// 该不该释放。返回 true 时已标成正在释放，做完要调 done
func (w *idleWatch) due(model string, limit time.Duration, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if model == "" {
		w.loaded = time.Time{}
		return false
	}
	if w.loaded.IsZero() {
		w.loaded = now
	}
	last := w.loaded
	if w.used.After(last) {
		last = w.used
	}
	if limit <= 0 || w.off || w.busy || now.Sub(w.seen) > time.Minute || now.Sub(last) < limit {
		return false
	}
	w.busy = true
	return true
}

func (w *idleWatch) done(reloaded bool) {
	w.mu.Lock()
	w.busy, w.off, w.loaded = false, reloaded, time.Time{}
	w.mu.Unlock()
}

func llmMB() int {
	for _, u := range allUsage() {
		if isLLM(u.ID) {
			return u.MB
		}
	}
	return 0
}

func isLLM(id string) bool {
	it := itemByID(id)
	return it != nil && cfg.LLM.Label != "" && it.Label == cfg.LLM.Label
}

func releaseLLM(l LLM) {
	reloaded := false
	defer func() { llmIdle.done(reloaded) }()
	was := llmMB()
	if out, err := kickstart(l.Label); err != nil {
		log.Print(tr("本地模型闲置，但重启失败：{0}", clean(out+" "+err.Error())))
		return
	}
	for i := 0; i < 60; i++ {
		time.Sleep(time.Second)
		up, model := l.state()
		if !up {
			continue
		}
		if model != "" { // 启动参数里写了模型，每次重启都会马上加载
			reloaded = true
			log.Print(tr("模型服务一启动就加载模型，闲置释放已停用。去掉启动命令里的 --model，再重启控制台"))
			return
		}
		log.Print(tr("本地模型闲置 {0} 分钟，已释放内存（之前 {1} MB）", l.IdleMinutes, was))
		return
	}
	log.Print(tr("本地模型重启后没有响应"))
}
