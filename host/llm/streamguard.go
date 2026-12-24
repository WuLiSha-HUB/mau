package llm

import (
	"context"
	"sync/atomic"
	"time"
)

// isEffectiveOutput 该流事件是否算「真实有效输出」——心跳 / 空帧 / 注释行不算。
//
// 工具决策流增量（EventToolCallsDelta）必须在内：长 arguments 流期间只有这一种事件（判例 2026-12-24：
// 上工-11 每 attempt 750 KB / 60 s 的 tool_calls arguments 流被 60+5 s 静默监控取消 → 无限续传）。
func isEffectiveOutput(ev Event) bool {
	switch ev.Kind {
	case EventReasoning, EventText, EventToolCallsStart, EventToolCallsDelta, EventToolCalls, EventUsage, EventFinish:
		return true
	}
	return false
}

// streamIdleGuard 流内静默监控——到阈值后额外观察一个复核窗，确认「真在输出」才放行。
//
// 语义（2026-12-17）：
//   - touch = 一次真实有效输出（思考 / 文本 / 工具决策增量）到达
//   - 连续 streamIdleWindow（60 秒）无有效输出 → 进入 streamIdleProbe（5 秒）复核窗：
//     窗内再出现有效输出 → 继续；整窗仍无 → 调用 cancel 中止本次请求（上层按流中断处理）
//   - 长输出只要持续出字就不会被掐（区别于原先「请求总时长 60 秒」的硬上限——
//     那是 http.Client.Timeout 涵盖读响应体导致的，会把一切超过 60 秒的流拦腰斩断）
//
// 并发：touch 来自流消费协程，watch 是独立协程，经 atomic 时间戳通信。
type streamIdleGuard struct {
	// cancel 中止本次请求（attempt ctx 的 cancel）
	cancel context.CancelFunc
	// last 最近一次有效输出的 UnixNano
	last atomic.Int64
	// done 监控停止信号
	done chan struct{}
	// closed 停止幂等标记
	closed atomic.Bool
	// stats 读层观测计数（可 nil）——取消时把「静默窗内有没有字节 / 心跳」打进日志
	stats *SSEStats
}

// newStreamIdleGuard 启动一个静默监控（起点 = 现在）。stats 可 nil。
func newStreamIdleGuard(cancel context.CancelFunc, stats *SSEStats) *streamIdleGuard {
	guard := &streamIdleGuard{cancel: cancel, done: make(chan struct{}), stats: stats}
	guard.last.Store(time.Now().UnixNano())
	go guard.watch()
	return guard
}

// touch 记一次有效输出。
func (g *streamIdleGuard) touch() {
	g.last.Store(time.Now().UnixNano())
}

// stop 停止监控（幂等）。
func (g *streamIdleGuard) stop() {
	if g.closed.CompareAndSwap(false, true) {
		close(g.done)
	}
}

// watch 监控循环——静默到 window 后进入 probe 复核窗，窗内无新输出则 cancel。
func (g *streamIdleGuard) watch() {
	window := streamIdleWindow
	probe := streamIdleProbe
	tick := window / 8
	if tick > time.Second {
		tick = time.Second
	}
	if tick < 10*time.Millisecond {
		tick = 10 * time.Millisecond
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	var probeSince time.Time
	for {
		select {
		case <-g.done:
			return
		case now := <-ticker.C:
			last := time.Unix(0, g.last.Load())
			if now.Sub(last) < window {
				probeSince = time.Time{}
				continue
			}
			if probeSince.IsZero() {
				// 进入复核窗
				probeSince = now
				continue
			}
			if last.After(probeSince) {
				// 复核窗内出现有效输出——继续
				probeSince = time.Time{}
				continue
			}
			if now.Sub(probeSince) >= probe {
				extra := ""
				if g.stats != nil {
					bytes, lines, comments, ago := g.stats.Snapshot()
					age := "从未收到"
					if ago >= 0 {
						age = ago.Round(time.Millisecond).String() + " 前"
					}
					extra = " | 读层：字节 " + itoa64(bytes) + " · 行 " + itoa64(lines) + " · 注释 " + itoa64(comments) + " · 上次字节 " + age
				}
				logAt(2, "SSE 流静默超过阈值（"+window.String()+" + "+probe.String()+"）——取消本次请求"+extra)
				g.cancel()
				return
			}
		}
	}
}
