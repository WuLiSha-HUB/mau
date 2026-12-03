package session

import (
	"os"
	"strings"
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
	r.stopRequested = true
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
	if r.emptyReplyRetry != 0 || r.streamClosedRetry || r.toolDone || r.sleepDueFrame != -1 || r.stopRequested {
		t.Fatalf("轮内易失量应清空: retry=%d closed=%v done=%v sleep=%d stop=%v",
			r.emptyReplyRetry, r.streamClosedRetry, r.toolDone, r.sleepDueFrame, r.stopRequested)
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

// TestRequestStopGate A393 停止续推闸门——stopRequested 时 launchLlm 不发请求，转 Done。
func TestRequestStopGate(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	streamer := &fakeStreamer{scripts: [][]StreamEvent{{}}}
	sess.SetStreamer(streamer)
	sess.PostUser("hi", "user", "", "")
	// 启动一轮后立刻置停（等价：轮中收到停止）
	sess.Pump()
	sess.RequestStop()
	// 直接调 launchLlm（闸门面）——不应发起请求，相位转 Done
	sess.launchLlm()
	r := sess.roundState()
	r.mu.Lock()
	phase := r.phase
	stop := r.stopRequested
	r.mu.Unlock()
	if phase != chatPhaseDone {
		t.Fatalf("停止续推后 launchLlm 应转 Done 相位，实际 %d", phase)
	}
	if !stop {
		t.Fatal("stopRequested 应保持到轮末消费")
	}
}

// TestCloseRoundStop A393 轮末——提示气泡 + 抑制 Note 拉起 + 清标记。
func TestCloseRoundStop(t *testing.T) {
	sess, dir := newRoundTestSession(t)
	sess.Note.Restore([]string{"任务一", "任务二"}, 0, 0)
	r := sess.roundState()
	r.mu.Lock()
	r.stopRequested = true
	r.phase = chatPhaseDone
	r.mu.Unlock()
	sess.Pump()
	r.mu.Lock()
	stop := r.stopRequested
	continuing := r.roundContinuing
	r.mu.Unlock()
	if stop {
		t.Fatal("轮末应清 stopRequested")
	}
	if continuing {
		t.Fatal("停止后不应标记续接（Note 拉起被抑制）")
	}
	// 视图落停止提示
	raw := readFileText(t, dir+"/cat.view.jsonl")
	if !strings.Contains(raw, stopNoticeText) {
		t.Fatalf("停止提示未落视图: %s", raw)
	}
	// Note 拉起被抑制——pending 不应新增系统消息
	if sess.pendingCount() != 0 {
		t.Fatalf("停止后续轮不应推 Note 拉起消息，pending=%d", sess.pendingCount())
	}
}

// TestRequestStopIdle 停止指令在 Idle 态防御性不受理（出声不静默）。
func TestRequestStopIdle(t *testing.T) {
	sess, _ := newRoundTestSession(t)
	sess.RequestStop()
	r := sess.roundState()
	r.mu.Lock()
	stop := r.stopRequested
	r.mu.Unlock()
	if stop {
		t.Fatal("Idle 态下停止指令不应置位")
	}
}

// readFileText 读文本文件（测试 helper）。
func readFileText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败 %s: %v", path, err)
	}
	return string(raw)
}
