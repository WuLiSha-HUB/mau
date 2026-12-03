package session

import (
	"testing"
	"time"
)

// TestResetRoundCountersForContinuation A416 续接复位——易失量清空；轮起表 / Token 与累计不动。
func TestResetRoundCountersForContinuation(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	r := sess.roundState()
	r.mu.Lock()
	r.usagePrompt = 11
	r.usageCompletion = 5
	r.usageCacheHit = 3
	r.requestCount = 2
	r.toolCallCount = 4
	r.roundStartedAt = time.Now().Add(-3 * time.Second)
	r.phaseAccum[PhaseThink] = 1234
	r.emptyReplyRetry = 2
	r.streamClosedRetry = true
	r.toolDone = true
	r.sleepDueFrame = 9
	r.mu.Unlock()

	sess.resetRoundCountersForContinuation()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.usagePrompt != 11 || r.usageCompletion != 5 || r.usageCacheHit != 3 {
		t.Fatalf("续接复位不应清 Token 累计: %d/%d/%d", r.usagePrompt, r.usageCompletion, r.usageCacheHit)
	}
	if r.requestCount != 2 || r.toolCallCount != 4 {
		t.Fatalf("续接复位不应清计数累计: %d/%d", r.requestCount, r.toolCallCount)
	}
	if r.phaseAccum[PhaseThink] != 1234 {
		t.Fatalf("续接复位不应清相位累计: %d", r.phaseAccum[PhaseThink])
	}
	if r.roundStartedAt.IsZero() {
		t.Fatal("续接复位不应清轮起表")
	}
	if r.emptyReplyRetry != 0 || r.streamClosedRetry || r.toolDone || r.sleepDueFrame != -1 {
		t.Fatalf("轮内易失量应清空: retry=%d closed=%v done=%v sleep=%d",
			r.emptyReplyRetry, r.streamClosedRetry, r.toolDone, r.sleepDueFrame)
	}
}

// TestNotePullContinuation A416 轮续接——Note 拉起置标记；下一轮按续接复位（不清 Token 累计）。
func TestNotePullContinuation(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.Note.Restore([]string{"任务一", "任务二"}, 0, 0)
	r := sess.roundState()
	r.mu.Lock()
	r.usagePrompt = 10
	r.phase = chatPhaseDone
	r.mu.Unlock()
	// 轮末：Note 未完成 → 拉起 + 续接标记 + 回 Idle
	sess.Pump()
	r.mu.Lock()
	continuing := r.roundContinuing
	usage := r.usagePrompt
	r.mu.Unlock()
	if !continuing {
		t.Fatal("Note 拉起应置续接标记（A416）")
	}
	if usage != 10 {
		t.Fatalf("轮末不应清 Token 累计: %d", usage)
	}
	// 下一轮启动（pending 有 Note 系统消息）——续接复位不清累计
	sess.SetStreamer(&fakeStreamer{scripts: [][]StreamEvent{{{Kind: StreamDone}}}})
	sess.Pump()
	r.mu.Lock()
	usage = r.usagePrompt
	phase := r.phase
	r.mu.Unlock()
	if usage != 10 {
		t.Fatalf("续接轮首不应清 Token 累计（期望 10），实际 %d", usage)
	}
	if phase == chatPhaseIdle {
		t.Fatal("续接轮应已启动")
	}
}
