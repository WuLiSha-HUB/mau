package session

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"
)

// StreamKind 是流式事件类别——数值与 llm.EventKind 一一对应（装配层做零成本转换）。
type StreamKind int

// 流式事件类别常量（与 C# LlmStreamKind 同序）。
const (
	// StreamReasoning 思考增量
	StreamReasoning StreamKind = iota
	// StreamText 回复增量
	StreamText
	// StreamToolCallsStart 工具决策流首帧
	StreamToolCallsStart
	// StreamToolCalls 工具调用完整列表
	StreamToolCalls
	// StreamUsage token 统计
	StreamUsage
	// StreamFinish finish_reason
	StreamFinish
	// StreamDone 正常结束
	StreamDone
	// StreamRetrying 传输层重试开始
	StreamRetrying
	// StreamRetryResume 退避结束、重发开始
	StreamRetryResume
	// StreamFailover 端点切换
	StreamFailover
	// StreamError 错误
	StreamError
	// StreamToolCallsDelta 工具决策流增量（tool_calls arguments 分片——每帧一条；数值对齐 llm.EventToolCallsDelta）
	StreamToolCallsDelta
)

// StreamEvent 是一条流式事件。
type StreamEvent struct {
	// Kind 事件类别
	Kind StreamKind
	// Text 载荷
	Text string
}

// Streamer 是流式对话执行面——消费侧接口（实现见 host/llm）。
type Streamer interface {
	// Stream 发起一次流式对话，事件按到达序回调（错误事件化，不抛）
	Stream(ctx context.Context, messages []Message, tools []ToolSpec, userID string, emit func(StreamEvent))
}

// 七态运行态常量。
const (
	// PhaseIdle 空闲（不计时）
	PhaseIdle = 0
	// PhaseWait 等待（本地退避）
	PhaseWait = 1
	// PhaseLink 链路（远端等待）
	PhaseLink = 2
	// PhaseThink 思考（远端流）
	PhaseThink = 3
	// PhaseTool 工具决策流（远端流）
	PhaseTool = 4
	// PhaseRun 执行（本地）
	PhaseRun = 5
	// PhaseReply 回复（远端流）
	PhaseReply = 6
	// PhaseCount 态数
	PhaseCount = 7
)

// PhaseNames 是七态名表（索引对应）。
var PhaseNames = [PhaseCount]string{"idle", "wait", "link", "think", "tool", "run", "reply"}

// 粗粒度轮相位。
const (
	// chatPhaseIdle 空闲
	chatPhaseIdle = iota
	// chatPhaseLlmRunning LLM 流消费中
	chatPhaseLlmRunning
	// chatPhaseToolBatchRunning 工具批执行中
	chatPhaseToolBatchRunning
	// chatPhaseDone 轮末收尾
	chatPhaseDone
)

// 轮级超时与阈值（C# 帧口径换算：100ms/帧）。
const (
	// llmTimeout 单次请求等待上限（30000 帧 ≈ 50 分钟）
	llmTimeout = 50 * time.Minute
	// streamClosedMaxNoProgress STREAM_CLOSED 续传无进展上限——连续 N 次中断且没有任何内容可保留
	// 即中止（同一请求原样重发不会自愈，∞ 重试即死循环）；有内容保留的续传不受此限
	streamClosedMaxNoProgress = 3
	// toolBatchWait 工具批等待上限（1500 帧 = 150 秒）
	toolBatchWait = 150 * time.Second
	// toolOfficeTimeoutFrames 工具工单时限（1200 帧 = 120 秒；C# ToolOrderDog 同值）
	toolOfficeTimeoutFrames = int64(1200)
	// missAlertThreshold 单次请求未命中缓存告警阈值
	missAlertThreshold = 100000
	// autoContinueMax 上游异常后自动继续上限（仅「真的切换过端点」才续跑——续跑是给换站后的
	// 新端点一次机会，不是给同一个端点反复撞墙；12 轮 × 每轮 4 次请求的旧口径已判为无限重试）
	autoContinueMax = 2
	// autoContinueDelay 自动继续间隔
	autoContinueDelay = 15 * time.Second
)

// roundState 是会话的轮执行状态——相位 / 流槽 / 工具批 / 统计（主线程推进 + 后台流写）。
type roundState struct {
	// mu 保护轮状态（后台流消费与主线程 Pump 并发）
	mu sync.Mutex
	// streamer 流式执行面（nil = 不可用——错误可见）
	streamer Streamer
	// authorizer 授权面实时判定（nil = 回落会话快照）
	authorizer func(name string) bool
	// packToolNotice 工具包工具回执面（nil = 非工具包模式；非 nil = 包内工具无执行面 → 具名 ERR，不进 OA）
	packToolNotice func(name string) string
	// packToolExec 工具包原生执行面（nil = 未接；非 nil = 包内工具直接原生执行——handled=false 才走回执兜底）
	packToolExec func(name, argsJSON string) (string, bool)
	// builtinExec 内置工具直执（nil = 无内置执行面）
	builtinExec func(name, argsJSON string) string
	// isBuiltin 内置工具判定（nil = 无内置）
	isBuiltin func(name string) bool
	// toolExec 非内置工具执行体（宿主直执面 host-* 用；nil = 不可用 → 诚实 ERR，不静默降级）
	toolExec func(name, argsJSON string) string
	// toolOffice 工具工单面（OA 消费侧；nil = 不可用 → 诚实 ERR）
	toolOffice ToolOffice
	// infoProvider info 内置工具数据源（nil = 明示不可用）
	infoProvider func() string
	// flowReloader host-reload 执行面（nil = 明示不可用——语料级热重载归机制面注入）
	flowReloader func(name, mode string) string
	// flowLister host-flows 执行面（nil = 明示不可用）
	flowLister func() string
	// cacheUserID 缓存隔离键（空 = 请求不带 user_id）
	cacheUserID string

	// phase 粗粒度轮相位
	phase int
	// phaseFrames 当前相位帧数（每 Pump 一次 +1）
	phaseFrames int64
	// phaseStartedAt 当前相位开始时刻（相位时长统计与 LLM 等待上限）
	phaseStartedAt time.Time
	// requestStartedAt 本次 LLM 请求起表（超时判据——相位切换不重置）
	requestStartedAt time.Time
	// pullCount 本轮 timeback 未闭合拉起次数（上限 3）
	pullCount int
	// phaseKind 七态当前态（-1 = 无活跃）
	phaseKind int
	// phaseStart 七态开始时刻
	phaseStart time.Time
	// phaseAccum 七态累计毫秒
	phaseAccum [PhaseCount]int64
	// reasonDurMs 本块思考用时（离开 think 态累计；推入视图时取走）
	reasonDurMs int64

	// round 当前工具轮次（0 起）
	round int64
	// roundStartedAt 本轮起算时刻
	roundStartedAt time.Time
	// roundPhases 本轮六态累计（请求结算落盘数据源）
	roundPhases SessionPhases
	// roundElapsedMs 本轮耗时（请求结算快照）
	roundElapsedMs int64

	// llmBusy LLM 后台运行中
	llmBusy bool
	// llmResultText 完整回复文本
	llmResultText string
	// llmReasoning 完整思考文本
	llmReasoning string
	// reasonAccum 思考流式累积
	reasonAccum strings.Builder
	// llmToolCallsJSON 聚合后的 tool_calls
	llmToolCallsJSON string
	// toolCallsLive 工具决策流实时累积（arguments 分片）——live toolcallsse 投影（每次请求起点重置）
	toolCallsLive *toolCallsLive
	// llmError 错误标志
	llmError bool
	// llmErrorText 错误原文
	llmErrorText string
	// streamClosedRetry STREAM_CLOSED 续传标志
	streamClosedRetry bool
	// streamClosedNoProgress STREAM_CLOSED 续传连续无进展计数（无内容可保留）——封顶 streamClosedMaxNoProgress
	streamClosedNoProgress int
	// finishReason 本次请求 finish_reason
	finishReason string
	// lengthContinue 输出达上限（finish_reason=length）tool_calls 续写状态（nil = 无）
	lengthContinue *lengthContinueState
	// lengthContinueCount 本轮已发起的截断续写次数（lengthContinueMaxRounds 封顶）
	lengthContinueCount int

	// requestCount 本轮 API 请求次数
	requestCount int64
	// toolCallCount 本轮工具调用次数
	toolCallCount int64
	// toolDone 本轮工具主动 done
	toolDone bool

	// usagePrompt 本轮累计 prompt
	usagePrompt int64
	// usageCompletion 本轮累计 completion
	usageCompletion int64
	// usageCacheHit 本轮累计 cacheHit
	usageCacheHit int64
	// reqBasePrompt 本次请求 token 基线——prompt（launchLlm 记起点，流末差分出本次请求真实消耗；A388）
	reqBasePrompt int64
	// reqBaseCompletion 本次请求 token 基线——completion（A388）
	reqBaseCompletion int64
	// reqBaseCacheHit 本次请求 token 基线——cache hit（A388）
	reqBaseCacheHit int64

	// sawRetry 本轮发生过重试
	sawRetry bool
	// retryPushed 本轮推过 retry 视图
	retryPushed bool
	// retryAttempt 重试尝试序号
	retryAttempt string
	// retryMax 重试上限文本
	retryMax string
	// retryReason 重试原因
	retryReason string
	// sawFailover 本轮发生过端点切换
	sawFailover bool
	// emptyReplyRetry 空回复续传计数
	emptyReplyRetry int
	// autoContinueCount 连续自动继续计数
	autoContinueCount int
	// autoContinueDue 待自动继续时刻（零值 = 无待继续）
	autoContinueDue time.Time

	// paused 中止请求（HTTP 线程置位，主线程消费）
	paused bool
	// roundContinuing 本轮未结算被自动拉起（Note / timeback）——下次轮首按续接复位，轮起表与累计不动（A416）
	roundContinuing bool
	// drainFrozen 停机态冻结——重启登记后本轮停在批末 / 工具决策处，不发出新的 LLM 请求与工具批；
	// 闸门撤销即自动解冻继续（unfreezeAfterRestart），重启则由 pendingRound 续跑接管。
	drainFrozen bool
	// contentSealed 本次请求的已生成内容已落盘（暂停保留不得重复落）
	contentSealed bool
	// reasonPersisted 本次请求的思考已落成独立 reason 块（轮末派生跳过，避免重复）
	reasonPersisted bool
	// continueRequested 继续请求（HTTP 线程置位）
	continueRequested bool

	// cancel 本轮请求取消
	cancel context.CancelFunc
	// dogs 全量工具单（声明序 = 回填序）
	dogs []*toolDog
	// hostDogs 本批宿主延迟直执清单
	hostDogs []*toolDog
	// batches 分批计划
	batches [][]*toolDog
	// batchIndex 当前批序号（-1 = 无）
	batchIndex int
	// toolBatchActive 工具批执行中
	toolBatchActive bool
	// sleepDueFrame sleep 同轮等待到点帧（-1 = 无；帧计数口径 100ms/帧）
	sleepDueFrame int64
	// sleepReply sleep 到点回执（到点补入工具单结果）
	sleepReply string
}

// round 取轮状态（懒建，测试构造的 Session 也安全）。
func (s *Session) roundState() *roundState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.round == nil {
		s.round = &roundState{batchIndex: -1, phaseKind: -1, sleepDueFrame: -1}
	}
	return s.round
}

// SetStreamer 接线流式执行面。
func (s *Session) SetStreamer(streamer Streamer) {
	r := s.roundState()
	r.mu.Lock()
	r.streamer = streamer
	r.mu.Unlock()
}

// SetAuthorizer 接线授权面实时判定。
func (s *Session) SetAuthorizer(fn func(name string) bool) {
	r := s.roundState()
	r.mu.Lock()
	r.authorizer = fn
	r.mu.Unlock()
}

// SetPackToolNotice 接线工具包工具回执面（nil = 非工具包模式）。
//
// 工具包模式（cat.cfg.toolPack 指向厂商包）激活时，包内工具只有声明、没有执行面：
// 非内置工具在批启动时直接取本函数回执（具名 ERR），**不进 OA**（否则空等 120s 超时，失败不可读）。
// 工具包切回 mau 时必须重置为 nil。
func (s *Session) SetPackToolNotice(fn func(name string) string) {
	r := s.roundState()
	r.mu.Lock()
	r.packToolNotice = fn
	r.mu.Unlock()
}

// SetPackToolExec 接线工具包原生执行面（nil = 未接——回落 SetPackToolNotice 具名 ERR）。
//
// 工具包模式（cat.cfg.toolPack 指向厂商包）激活时，包内工具由包专属执行器原生执行
// （一包一份状态，切包即换执行器）；返回 handled=false 的未知工具名再落回执兜底。
func (s *Session) SetPackToolExec(fn func(name, argsJSON string) (string, bool)) {
	r := s.roundState()
	r.mu.Lock()
	r.packToolExec = fn
	r.mu.Unlock()
}

// SetBuiltinExecutor 接线内置工具直执与判定。
func (s *Session) SetBuiltinExecutor(isBuiltin func(name string) bool, exec func(name, argsJSON string) string) {
	r := s.roundState()
	r.mu.Lock()
	r.isBuiltin = isBuiltin
	r.builtinExec = exec
	r.mu.Unlock()
}

// SetToolExecutor 接线非内置工具执行体（OA 执行面；nil = 不可用）。
func (s *Session) SetToolExecutor(fn func(name, argsJSON string) string) {
	r := s.roundState()
	r.mu.Lock()
	r.toolExec = fn
	r.mu.Unlock()
}

// SetToolOffice 接线工具工单面（OA 消费侧；nil = 不可用 → 诚实 ERR）。
func (s *Session) SetToolOffice(office ToolOffice) {
	r := s.roundState()
	r.mu.Lock()
	r.toolOffice = office
	r.mu.Unlock()
}

// SetCacheUserID 设置缓存隔离键（请求体 user_id + x-opencode-session 头）。
func (s *Session) SetCacheUserID(value string) {
	r := s.roundState()
	r.mu.Lock()
	r.cacheUserID = value
	r.mu.Unlock()
}

// CacheUserID 读缓存隔离键（快照 / 还原用）。
func (s *Session) CacheUserID() string {
	r := s.roundState()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cacheUserID
}

// PostUser 用户消息入队——空输入零受理；Idle 时由 Pump 启动轮次。
func (s *Session) PostUser(content, source, imagesJSON, origin string) bool {
	if content == "" && imagesJSON == "" {
		return false
	}
	if source == "" {
		source = "user"
	}
	if s.Pending == nil {
		return false
	}
	return s.Pending.Post(content, source, imagesJSON, origin)
}

// PostSystemMessage 系统注入入口——类型校验 + 入 sys 队列（固定前缀在落前文单点套）。
func (s *Session) PostSystemMessage(kind, content, imagesJSON string) string {
	if s.Pending == nil {
		return "ERR|BAD_ARGS|待处理队列未就绪"
	}
	return s.Pending.PostSystem(kind, content, imagesJSON)
}

// RequestContinue 继续请求——Idle 时用当前前文重发一轮（不追加消息）。
func (s *Session) RequestContinue() {
	r := s.roundState()
	r.mu.Lock()
	r.continueRequested = true
	r.mu.Unlock()
}

// RequestPause 中止当前回合——后台流取消 + 主线程收尾（物理取消 + 已生成内容保留）。
func (s *Session) RequestPause() {
	r := s.roundState()
	r.mu.Lock()
	r.paused = true
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// freezeForRestart 停机态冻结本轮——不发出新的 LLM 请求 / 不启动新工具批（重启后续跑接管）。
//
// 判据：停机态 + 非登记会话。返回 true = 已冻结（调用方立即 return，本轮停在当前位置）。
// 登记会话豁免：它本轮照常收尾、发最终回复（闸门的「发起会话 Idle」等的是它）。
func (s *Session) freezeForRestart(reason string) bool {
	if !isHostRestarting() || s.isRestartOwner() {
		return false
	}
	r := s.roundState()
	r.mu.Lock()
	r.drainFrozen = true
	r.mu.Unlock()
	logAt(LogModuleHost, 1, "宿主重启停机态——本轮冻结（"+s.DisplayName+"）："+reason+"；重启后续跑接管，闸门撤销自动解冻", LogCategoryRestart)
	return true
}

// IsFrozenForRestart 停机态冻结判定——宿主重启闸门的会话面判据（冻结 = 已停手，不产生新工作）。
func (s *Session) IsFrozenForRestart() bool {
	if s == nil {
		return false
	}
	r := s.roundState()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.drainFrozen
}

// unfreezeAfterRestart 解冻——闸门撤销（停机态解除）后继续本轮：批末冻结走续轮尾部，LLM 冻结重发请求。
func (s *Session) unfreezeAfterRestart(phase int) {
	r := s.roundState()
	r.mu.Lock()
	r.drainFrozen = false
	r.mu.Unlock()
	logAt(LogModuleHost, 1, "重启已撤销——本轮解冻继续（"+s.DisplayName+"）", LogCategoryRestart)
	switch phase {
	case chatPhaseToolBatchRunning:
		s.resumeAfterBatch()
	case chatPhaseLlmRunning:
		s.launchLlm()
	}
}

// resumeAfterBatch 批末续轮——插话优先（同轮插入续轮），否则 tool 轮 +1 发下一轮 LLM。
//
// 批末冻结点与正常批末共用本函数（回填已完成，两者只有「现在续不续」的差别）。
func (s *Session) resumeAfterBatch() {
	r := s.roundState()
	if s.DrainPendingIntoRound(true) {
		r.mu.Lock()
		r.round = 0
		r.mu.Unlock()
		s.launchLlm()
		return
	}
	r.mu.Lock()
	r.round++
	r.mu.Unlock()
	s.launchLlm()
}

// Pump 推进一帧——Idle 检查排队；Llm 轮询完成槽；工具批轮询；终态收尾。
func (s *Session) Pump() {
	// 轮末总结——在途工单回收（每帧；无在途零成本返回）
	s.pumpRoundSummary()
	r := s.roundState()
	r.mu.Lock()
	paused := r.paused
	phase := r.phase
	frozen := r.drainFrozen
	r.mu.Unlock()
	if paused {
		s.pauseFinalize()
		return
	}
	// 停机态冻结——重启等待期间不推进本轮（在途批已跑完 / 工具决策不再发出）；
	// 闸门撤销（停机态解除）即解冻继续，重启则由 pendingRound 续跑接管。
	if frozen {
		if isHostRestarting() {
			return
		}
		s.unfreezeAfterRestart(phase)
		return
	}
	switch phase {
	case chatPhaseIdle:
		s.pumpIdle()
	case chatPhaseLlmRunning:
		s.pumpLlm()
	case chatPhaseToolBatchRunning:
		s.pumpToolBatch()
	case chatPhaseDone:
		s.closeRound()
	}
}

// pumpIdle 空闲推进——继续请求 / 自动继续到点 / 排队消息启动一轮。
func (s *Session) pumpIdle() {
	// 停机态丢弃在途系统注入——宿主即将重启，不再开新轮（人工队列跨重启保留）
	if s.Pending != nil {
		s.Pending.DropSysIfRestarting()
	}
	// 停机态——不启动任何新轮（继续请求 / 自动继续 / 排队消息都不发出：闸门等的是存量清空，
	// 新工作一律排队到重启后；人工队列已落盘，跨重启保留）
	if isHostRestarting() {
		return
	}
	r := s.roundState()
	r.mu.Lock()
	continueRequested := r.continueRequested
	r.continueRequested = false
	due := r.autoContinueDue
	autoDue := !due.IsZero() && !time.Now().Before(due)
	r.mu.Unlock()

	if continueRequested {
		r.mu.Lock()
		r.autoContinueDue = time.Time{}
		r.mu.Unlock()
		s.startContinueRound()
		return
	}
	if autoDue && s.pendingCount() == 0 {
		r.mu.Lock()
		r.autoContinueDue = time.Time{}
		r.continueRequested = true
		count := r.autoContinueCount
		r.mu.Unlock()
		logAt(LogModuleHost, 1, "端点切换后自动继续（"+strconv.Itoa(count)+"/"+strconv.Itoa(autoContinueMax)+"）——延迟重发", LogCategoryLLM)
		return
	}
	if s.pendingCount() > 0 {
		s.startRoundFromPending()
	}
}

// pendingCount 待处理条目数（两队列合计）。
func (s *Session) pendingCount() int {
	if s.Pending == nil {
		return 0
	}
	user, sys := s.Pending.Len()
	return user + sys
}

// startRoundFromPending 轮首取尽——排队条目全部落前文后启动一轮。
func (s *Session) startRoundFromPending() {
	if s.pendingCount() == 0 {
		return
	}
	// 轮首复位——续接轮（Note / timeback 拉起，本轮未结算）只清易失量，轮起表与累计不动（A416）
	r := s.roundState()
	r.mu.Lock()
	continuing := r.roundContinuing
	r.roundContinuing = false
	r.mu.Unlock()
	if continuing {
		s.resetRoundCountersForContinuation()
	} else {
		s.resetRoundCounters()
	}
	r.mu.Lock()
	r.autoContinueCount = 0
	r.autoContinueDue = time.Time{}
	r.mu.Unlock()
	s.DrainPendingIntoRound(true)
	s.launchLlm()
}

// startContinueRound 继续轮——不追加消息，直接用当前前文发起请求。
func (s *Session) startContinueRound() {
	s.resetRoundCounters()
	s.launchLlm()
}

// resetRoundCounters 轮首计数与相位复位。
func (s *Session) resetRoundCounters() {
	r := s.roundState()
	r.mu.Lock()
	r.usagePrompt = 0
	r.usageCompletion = 0
	r.usageCacheHit = 0
	r.toolCallCount = 0
	r.requestCount = 0
	r.emptyReplyRetry = 0
	r.streamClosedRetry = false
	r.streamClosedNoProgress = 0
	r.sawFailover = false
	r.sawRetry = false
	r.retryPushed = false
	r.retryAttempt = ""
	r.retryMax = ""
	r.retryReason = ""
	r.toolDone = false
	r.sleepDueFrame = -1
	r.sleepReply = ""
	r.lengthContinue = nil
	r.lengthContinueCount = 0
	r.roundStartedAt = time.Now()
	r.roundPhases = SessionPhases{}
	r.roundElapsedMs = 0
	r.phaseAccum = [PhaseCount]int64{}
	r.phaseKind = -1
	r.phaseStart = time.Time{}
	// A416 新轮起点——续接标记不跨轮残留（拉起消息被停机态丢弃时也自洽）
	r.roundContinuing = false
	r.mu.Unlock()
	s.SetContextTokens(0)
	// 轮末总结——本轮缓冲清零（全部 user / 全部 text 按序累积）
	s.resetRoundSummaryBuffers()
	s.enterPhase(PhaseLink)
	// 轮级续跑现场——轮首落盘（宿主重启打断在途轮时，新宿主据此自动续跑一次）
	s.MarkRoundPending()
}

// resetRoundCountersForContinuation 续接轮首复位（A416）——本轮未结算（Note / timeback 自动拉起）时
// 只清轮内易失量；轮起表 / Token 与计数累计 / 相位累计一律不动（与 resetRoundCounters 的差别仅此）。
func (s *Session) resetRoundCountersForContinuation() {
	r := s.roundState()
	r.mu.Lock()
	// 轮内易失量——每次请求起点都该干净，与「本轮是否已结算」无关
	r.emptyReplyRetry = 0
	r.streamClosedRetry = false
	r.streamClosedNoProgress = 0
	r.sawRetry = false
	r.retryPushed = false
	r.retryAttempt = ""
	r.retryMax = ""
	r.retryReason = ""
	r.toolDone = false
	r.sleepDueFrame = -1
	r.sleepReply = ""
	r.lengthContinue = nil
	r.lengthContinueCount = 0
	// 相位——拉起前 phaseSettle 已结清当前段；此处保证无悬挂活跃段后进入 link
	r.phaseKind = -1
	r.phaseStart = time.Time{}
	r.mu.Unlock()
	s.enterPhase(PhaseLink)
	s.MarkRoundPending()
}

// launchLlm 启动 LLM 流——消息序列固化 + 后台消费 + 链路态。
func (s *Session) launchLlm() {
	r := s.roundState()
	r.mu.Lock()
	contMsgs := []Message(nil)
	if r.lengthContinue != nil {
		contMsgs = r.lengthContinue.messages
	}
	r.mu.Unlock()
	var messages []Message
	if contMsgs != nil {
		// 输出达上限续写请求——临时消息序列（不落 Context；不走前文巡检）
		messages = contMsgs
	} else {
		// 注入面热刷新（Base / Base_e 加载文件变动 → 本请求即用新 system）：必须先于巡检——
		// 刷新会把留档头一并改写到新 system，巡检（HeadMatches）才不会把新头当「前文丢头」打回旧版。
		s.applyInjectRefresh()
		// 前文巡检（design-ch4-ctx-rebuild §二）：首段与留档不一致 → 按留档重建；节流 60 s 见 ctxPatrolInterval
		messages = s.PatrolFullContext(s.Context.Messages())
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel = cancel
	r.llmBusy = true
	r.llmResultText = ""
	r.llmReasoning = ""
	r.reasonAccum.Reset()
	r.reasonDurMs = 0
	r.llmToolCallsJSON = ""
	r.toolCallsLive = nil
	r.contentSealed = false
	r.reasonPersisted = false
	r.llmError = false
	r.llmErrorText = ""
	r.finishReason = ""
	r.paused = false
	r.phase = chatPhaseLlmRunning
	r.phaseFrames = 0
	r.requestStartedAt = time.Now()
	r.requestCount++
	// A388 Token 用量流水——记本次请求起点（流末差分出本次请求真实消耗）
	r.reqBasePrompt = r.usagePrompt
	r.reqBaseCompletion = r.usageCompletion
	r.reqBaseCacheHit = r.usageCacheHit
	streamer := r.streamer
	cacheUserID := r.cacheUserID
	tools := s.ToolSpecs()
	r.mu.Unlock()
	// 新请求起点——上一段流式投影（thinksse / replysse / toolcallsse）作废，临时区归空
	// （续传重发时旧段的 live 不应留在屏上；内容由 preservePausedContent 落持久区承载）
	s.ViewBus.SetLive(TypeEmpty, "")

	// G44 前置比较：已知端点上限且估算前文超限（或本会话已连续超限 ≥2 次）→ 不发请求，走错误收尾。
	if limit, over := s.ContextLimit(), s.ContextOverCount(); limit > 0 || over >= 2 {
		est := s.EstimateContextTokens()
		if (limit > 0 && est > limit) || over >= 2 {
			n := s.NoteContextOver()
			r.mu.Lock()
			r.llmBusy = false
			r.llmError = true
			r.llmErrorText = contextOverLimitText(est, limit, n)
			r.mu.Unlock()
			s.enterPhase(PhaseLink)
			return
		}
	}
	s.enterPhase(PhaseLink)
	if streamer == nil {
		r.mu.Lock()
		r.llmBusy = false
		r.llmError = true
		r.llmErrorText = "ERR|LLM_NOT_WIRED|LLM 流执行面未接线"
		r.mu.Unlock()
		return
	}
	go func() {
		defer func() {
			r.mu.Lock()
			r.llmBusy = false
			r.mu.Unlock()
			// A388 Token 用量流水——流结束即落本次请求一行（含重试重发 / 空回复续传各算一次请求）
			s.appendTokenUsage()
		}()
		streamer.Stream(ctx, messages, tools, cacheUserID, func(ev StreamEvent) {
			s.consumeStreamEvent(ev)
		})
	}()
}

// consumeStreamEvent 消费一条流事件——写入轮槽 + 相位推进 + usage 结算。
func (s *Session) consumeStreamEvent(ev StreamEvent) {
	r := s.roundState()
	switch ev.Kind {
	case StreamText:
		r.mu.Lock()
		if r.sawRetry {
			r.sawRetry = false
			r.mu.Unlock()
			s.pushRetryView("resolved")
		} else {
			r.mu.Unlock()
		}
		r.mu.Lock()
		r.llmResultText += ev.Text
		replyText := r.llmResultText
		r.mu.Unlock()
		s.enterPhase(PhaseReply)
		// A196 临时区——状态投影：回复流当前全文整段覆盖（前端按 type 投给渲染结构）
		s.ViewBus.SetLive(TypeReplysse, replyText)
	case StreamReasoning:
		r.mu.Lock()
		if r.sawRetry {
			r.sawRetry = false
			r.mu.Unlock()
			s.pushRetryView("resolved")
		} else {
			r.mu.Unlock()
		}
		r.mu.Lock()
		r.reasonAccum.WriteString(ev.Text)
		reasonText := r.reasonAccum.String()
		r.mu.Unlock()
		s.enterPhase(PhaseThink)
		// A196 临时区——状态投影：思考流当前全文整段覆盖
		s.ViewBus.SetLive(TypeThinksse, reasonText)
	case StreamToolCallsStart:
		s.enterPhase(PhaseTool)
	case StreamToolCalls:
		r.mu.Lock()
		if r.sawRetry {
			r.sawRetry = false
			r.mu.Unlock()
			s.pushRetryView("resolved")
		} else {
			r.mu.Unlock()
		}
		r.mu.Lock()
		r.llmToolCallsJSON = ev.Text
		r.mu.Unlock()
	case StreamToolCallsDelta:
		// 工具决策流增量（arguments 分片）——live toolcallsse 投影（整段覆盖：name / 总字符数 / 尾巴）
		r.mu.Lock()
		resolved := false
		if r.sawRetry {
			r.sawRetry = false
			resolved = true
		}
		if r.toolCallsLive == nil {
			r.toolCallsLive = newToolCallsLive()
		}
		changed := r.toolCallsLive.apply(ev.Text)
		context := ""
		if changed {
			context = r.toolCallsLive.contextJSON()
		}
		r.mu.Unlock()
		if resolved {
			s.pushRetryView("resolved")
		}
		if changed {
			s.ViewBus.SetLive(TypeToolcallsse, context)
		}
	case StreamRetryResume:
		s.enterPhase(PhaseLink)
	case StreamRetrying:
		s.enterPhase(PhaseWait)
		attempt, maxValue, reason := parseRetryText(ev.Text)
		r.mu.Lock()
		r.sawRetry = true
		r.retryAttempt = attempt
		r.retryMax = maxValue
		r.retryReason = ApplyErrorNote(reason)
		r.mu.Unlock()
		s.pushRetryView("retrying")
	case StreamUsage:
		s.applyUsage(ev.Text)
	case StreamFinish:
		r.mu.Lock()
		r.finishReason = ev.Text
		r.mu.Unlock()
	case StreamDone:
		// 流式结束由整块 replace 表达——此处零动作
	case StreamFailover:
		r.mu.Lock()
		r.sawFailover = true
		r.mu.Unlock()
		// 端点切换——双打探针判定临时切换 / 手动对调：独立提示气泡（复用 retry 视图面，不静默）
		// 事件文本 FAILOVER|角色|原因（C# Split('|', 3) 同口径）
		foRole := "主要"
		foReason := ""
		if parts := strings.SplitN(ev.Text, "|", 3); len(parts) >= 3 {
			foRole = parts[1]
			foReason = parts[2]
		}
		s.PushAPIRoleView(foRole, foReason)
	case StreamError:
		r.mu.Lock()
		if r.paused {
			r.mu.Unlock()
			return
		}
		r.llmError = true
		r.llmErrorText = ev.Text
		if strings.HasPrefix(ev.Text, "ERR|STREAM_CLOSED") {
			r.streamClosedRetry = true
		}
		r.mu.Unlock()
		// G44：端点报 prompt-too-long → 学上限 + 记连续超限 + 回执带可执行动作
		if limit, ok := parseContextLimitFromError(ev.Text); ok {
			s.SetContextLimit(limit)
			n := s.NoteContextOver()
			est := s.EstimateContextTokens()
			r.mu.Lock()
			r.llmErrorText = contextOverLimitText(est, limit, n)
			r.mu.Unlock()
		}
	}
	// 结果槽落位（流结束后由 pumpLlm 读；此处持续同步便于观测）
	r.mu.Lock()
	r.llmReasoning = r.reasonAccum.String()
	r.mu.Unlock()
}

// parseRetryText 解析 RETRY|N/3|原因 文本。
func parseRetryText(text string) (string, string, string) {
	attempt := ""
	maxValue := ""
	reason := text
	sep1 := strings.Index(text, "|")
	if sep1 >= 0 {
		rest := text[sep1+1:]
		sep2 := strings.Index(rest, "|")
		if sep2 >= 0 {
			segment := rest[:sep2]
			parts := strings.SplitN(segment, "/", 2)
			attempt = parts[0]
			if len(parts) == 2 {
				maxValue = parts[1]
			}
			reason = rest[sep2+1:]
		}
	}
	return attempt, maxValue, reason
}

// pushRetryView 推一块 retry 视图（retrying / resolved / failed）。
func (s *Session) pushRetryView(state string) {
	if s.Views == nil {
		return
	}
	r := s.roundState()
	r.mu.Lock()
	payload := `{"state":` + jsonStr(state) + `,"attempt":` + jsonStr(r.retryAttempt) +
		`,"max":` + jsonStr(r.retryMax) + `,"text":` + jsonStr(r.retryReason) + `}`
	r.retryPushed = true
	r.mu.Unlock()
	s.Views.AppendRetry(payload, s.ViewTimestamp())
}

// resetRetryView 重试视图态清零。
func (s *Session) resetRetryView() {
	r := s.roundState()
	r.mu.Lock()
	r.retryPushed = false
	r.retryAttempt = ""
	r.retryMax = ""
	r.retryReason = ""
	r.sawRetry = false
	r.mu.Unlock()
}

// ViewTimestamp 当前视图时间戳（Unix 毫秒）——视图排序键。
func (s *Session) ViewTimestamp() int64 { return nowMillis() }

// applyUsage 消费 usage 帧——轮累计 / 会话累计 / 单次前文 / 元数据结算。
func (s *Session) applyUsage(usageJSON string) {
	if usageJSON == "" {
		return
	}
	var parsed SessionTokens
	if !parseUsageJSON(usageJSON, &parsed) {
		return
	}
	r := s.roundState()
	r.mu.Lock()
	r.usagePrompt += parsed.Prompt
	r.usageCompletion += parsed.Completion
	r.usageCacheHit += parsed.CacheHit
	round := SessionTokens{Prompt: r.usagePrompt, CacheHit: r.usageCacheHit, Completion: r.usageCompletion}
	requestCount := r.requestCount
	toolCount := r.toolCallCount
	accum := r.phaseAccum
	if r.phaseKind >= 0 && !r.phaseStart.IsZero() {
		ms := time.Since(r.phaseStart).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		accum[r.phaseKind] += ms
	}
	phases := phasesFromAccum(accum)
	elapsed := int64(0)
	if !r.roundStartedAt.IsZero() {
		elapsed = time.Since(r.roundStartedAt).Milliseconds()
		if elapsed < 0 {
			elapsed = 0
		}
	}
	r.mu.Unlock()

	// A93 实测比值——最近一次请求的真实 prompt token + 当时前文字符数（留档头 token 折算来源）
	chars := s.Context.Chars()

	s.mu.Lock()
	s.sessionTokens.Prompt += parsed.Prompt
	s.sessionTokens.CacheHit += parsed.CacheHit
	s.sessionTokens.Completion += parsed.Completion
	// 本次请求命中率（state 段 tokens.lastRate——[上次调用命中率] 显示位）
	if parsed.Prompt > 0 {
		s.lastCallRate = float64(parsed.CacheHit) / float64(parsed.Prompt)
	} else {
		s.lastCallRate = 0
	}
	s.roundTokens = round
	s.contextTokens = parsed.Prompt
	s.roundRequests = requestCount
	s.roundTools = toolCount
	s.roundPhases = phases
	s.roundElapsedMs = elapsed
	if parsed.Prompt > 0 && chars > 0 {
		s.ctxCharsPerToken = float64(chars) / float64(parsed.Prompt)
	}
	// G44：一次成功 usage 回来 → 连续超限计数清零
	s.contextOverCount = 0
	s.mu.Unlock()
	// A202 唯一常规落盘点——请求边界即物化点
	s.SaveMeta()
}

// parseUsageJSON 解析 usage 对象（prompt/completion/cacheHit）。
func parseUsageJSON(usageJSON string, out *SessionTokens) bool {
	var root map[string]any
	if err := json.Unmarshal([]byte(usageJSON), &root); err != nil {
		return false
	}
	out.Prompt = numberField(root, "prompt")
	out.Completion = numberField(root, "completion")
	out.CacheHit = numberField(root, "cacheHit")
	return true
}

// numberField 取数值字段（缺失 / 非数值 = 0）。
func numberField(root map[string]any, key string) int64 {
	value, exists := root[key]
	if !exists {
		return 0
	}
	switch v := value.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

// pumpLlm 轮询 LLM 完成槽——超时兜底 / 错误中止 / 续传 / 文本收尾 / 工具批入口。
func (s *Session) pumpLlm() {
	r := s.roundState()
	r.mu.Lock()
	r.phaseFrames++
	busy := r.llmBusy
	requestStartedAt := r.requestStartedAt
	r.mu.Unlock()
	if busy && time.Since(requestStartedAt) < llmTimeout {
		return
	}
	r.mu.Lock()
	if busy {
		r.llmBusy = false
		r.llmError = true
		r.llmErrorText = "ERR|LLM_TIMEOUT|LLM 调用超时（帧上限 30000）"
	}
	llmError := r.llmError
	streamClosed := r.streamClosedRetry
	paused := r.paused
	resultText := r.llmResultText
	reasoning := r.reasonAccum.String()
	toolCalls := r.llmToolCallsJSON
	reasonPersisted := r.reasonPersisted
	finishReason := r.finishReason
	lengthContinue := r.lengthContinue
	r.mu.Unlock()

	if paused {
		s.pauseFinalize()
		return
	}
	if llmError {
		if streamClosed && lengthContinue == nil {
			s.retryStreamClosed()
			return
		}
		s.abortRoundError()
		return
	}
	if lengthContinue != nil {
		// 输出达上限截断的续写响应——成功则按正常工具决策进工具批；否则再续/中止
		s.pumpLengthContinue(lengthContinue, resultText, toolCalls)
		return
	}
	// 轮末总结——本轮 text 入缓冲（全部 text 按序：工具轮间隙文本与最终回复同收）
	s.appendRoundSummaryText(resultText)
	if reasoning != "" {
		s.Timeback.NoteEvent()
	}
	if toolCalls == "" {
		// 输出达上限（finish_reason=length）截断正文——保留已生成内容，同上下文续写剩余（同 STREAM_CLOSED 口径）
		if finishReason == "length" && strings.TrimSpace(resultText) != "" {
			if !s.takeLengthContinueBudget() {
				return
			}
			s.preservePausedContent(reasoning, resultText, "", false)
			s.retryEmptyReply("输出达上限（finish_reason=length）——保留已生成内容，续写剩余")
			return
		}
		if strings.TrimSpace(resultText) == "" {
			if reasoning != "" {
				s.finishReasoningOnlyRound(reasoning)
				return
			}
			// 停机态——空回复不再重发（续跑接管重新请求）
			if s.freezeForRestart("空回复续传前冻结（不重发请求）") {
				return
			}
			s.retryEmptyReply("模型未生成回复文本")
			return
		}
		msg := s.Context.AddAssistantMessageWithReasoning(resultText, reasoning)
		if msg != nil {
			s.appendStoredMessage(*msg)
			if s.Views != nil {
				s.Views.OnAssistantTextWith(*msg, s.Context.Count()-1, s.takeReasonDuration(), reasonPersisted)
			}
			r.mu.Lock()
			r.contentSealed = true
			r.mu.Unlock()
		}
		s.Timeback.NoteEvent()
		// A196 临时区——本轮收尾写空态（内容已由持久区承载）
		s.ViewBus.SetLive(TypeEmpty, "")
		// 停机态——不取队列续轮（存量人工消息跨重启保留，新宿主重启后处理）
		if !isHostRestarting() && s.DrainPendingIntoRound(true) {
			r.mu.Lock()
			r.round = 0
			r.mu.Unlock()
			s.launchLlm()
			return
		}
		s.enterPhase(PhaseIdle)
		r.mu.Lock()
		r.phase = chatPhaseDone
		r.mu.Unlock()
		return
	}
	// 工具调用参数校验（落前文前检查）——非法 arguments 不落前文（上游会 400 code 11133）。
	// 输出达上限（finish_reason=length）截断 → 不发工具批，改发续写请求（保留已输出内容，让模型补全）。
	if !toolCallsArgumentsValid(toolCalls) {
		if finishReason == "length" {
			s.startToolCallLengthContinue(toolCalls, reasoning, resultText)
			return
		}
		r.mu.Lock()
		r.llmError = true
		r.llmErrorText = "ERR|TOOLCALL_ARGS_INVALID|工具调用参数不是合法 JSON（finish_reason=" + finishReason + "）——不落前文，本轮中止"
		r.mu.Unlock()
		s.abortRoundError()
		return
	}
	s.commitToolCallDecision(toolCalls, reasoning, resultText, reasonPersisted)
}

// finishReasoningOnlyRound 纯思考轮收尾——只产出 reasoning 无正文（reasoning-only 模型形态）。
//
// 不重试：空回复续传在同上下文重发，只会把同一段思考再烧一遍（无上限重试 + 每次都产 thinking = 无限烧 token）。
// 思考落视图 reason 块（前文不落空 content 的 assistant——上游对空回复的容忍度不一致），本轮按正常终态收尾。
func (s *Session) finishReasoningOnlyRound(reasoning string) {
	// 思考落持久块（幂等：离开 think 态已落过则跳过）；临时区保留到被后续 live 覆盖——不写 empty
	s.sealReasonStream()
	s.Timeback.NoteEvent()
	r := s.roundState()
	r.mu.Lock()
	r.contentSealed = true
	r.mu.Unlock()
	// 停机态——不取队列续轮（存量人工消息跨重启保留）
	if !isHostRestarting() && s.DrainPendingIntoRound(true) {
		r.mu.Lock()
		r.round = 0
		r.mu.Unlock()
		s.launchLlm()
		return
	}
	s.enterPhase(PhaseIdle)
	r.mu.Lock()
	r.phase = chatPhaseDone
	r.mu.Unlock()
}

// retryEmptyReply 空回复续传——同上下文重发（无上限）。
func (s *Session) retryEmptyReply(reason string) {
	r := s.roundState()
	r.mu.Lock()
	r.emptyReplyRetry++
	r.streamClosedRetry = false
	r.retryAttempt = strconv.Itoa(r.emptyReplyRetry)
	r.retryMax = "∞"
	r.retryReason = ApplyErrorNote(reason)
	r.sawRetry = true
	r.mu.Unlock()
	logAt(LogModuleHost, 2, "空回复续传（"+reason+"）——同上下文重发", LogCategoryLLM)
	s.pushRetryView("retrying")
	s.launchLlm()
}

// retryStreamClosed STREAM_CLOSED 续传——保留已生成内容再续发，不回滚。
//
// 与暂停保留同口径：已到达的思考 / 正文先落前文与视图（模型下一轮看得到自己写到哪），
// 再同上下文续传（前文末尾的 assistant 段即断点）。没有内容可保留的连续空中断按
// streamClosedMaxNoProgress 封顶中止——同一请求原样重发不会自愈（判例 2026-12-17：
// 60 秒总超时掐断长输出 + 清槽重发 = 无限循环）。
func (s *Session) retryStreamClosed() {
	r := s.roundState()
	r.mu.Lock()
	reasoning := r.reasonAccum.String()
	text := r.llmResultText
	sealed := r.contentSealed
	r.mu.Unlock()
	preserved := false
	if !sealed && (strings.TrimSpace(text) != "" || reasoning != "") {
		s.preservePausedContent(reasoning, text, "", sealed)
		s.sealReasonStream()
		preserved = true
	}
	// 工具决策流已到达的 arguments 分片同样落块（续传重发前——临时区会被下一请求起点清空）
	s.sealToolCallsLive()
	r.mu.Lock()
	if preserved {
		r.streamClosedNoProgress = 0
	} else {
		r.streamClosedNoProgress++
	}
	noProgress := r.streamClosedNoProgress
	if !preserved && noProgress >= streamClosedMaxNoProgress {
		r.llmErrorText = "ERR|STREAM_CLOSED|SSE 流反复中断且无输出（连续 " + strconv.Itoa(noProgress) + " 次）"
	}
	r.mu.Unlock()
	if !preserved && noProgress >= streamClosedMaxNoProgress {
		s.abortRoundError()
		return
	}
	s.retryEmptyReply("SSE 流中断（未以 [DONE] 结束）")
}

// abortRoundError 错误中止收尾——保留断点上下文 + 错误气泡；不 roundsum。
func (s *Session) abortRoundError() {
	s.sealReasonStream()
	// 工具决策流收口（部分 arguments 也落块）；临时区随后一并归空
	s.sealToolCallsLive()
	// 错误中止——临时区收口（toolcallsse / replysse 等流式残影不留屏）
	s.ViewBus.SetLive(TypeEmpty, "")
	s.phaseSettle()
	r := s.roundState()
	r.mu.Lock()
	errorText := r.llmErrorText
	retried := r.retryPushed
	sawFailover := r.sawFailover
	r.mu.Unlock()
	logAt(LogModuleHost, 2, "本轮运行态统计（中止）: "+s.buildRunStateSummary(), LogCategoryLLM)
	abortKind := "请求失败（未重试）"
	if retried {
		abortKind = "重试耗尽"
	}
	logAt(LogModuleHost, 3, "LLM 错误（"+abortKind+"——本轮中止，上下文保持断点）: "+truncateRunes(errorText, 300), LogCategoryLLM)
	if s.Views != nil {
		s.Views.AppendError(ApplyErrorNote(errorText), s.ViewTimestamp())
	}
	if retried {
		s.pushRetryView("failed")
	}
	r.mu.Lock()
	r.round = 0
	r.phase = chatPhaseIdle
	r.phaseFrames = 0
	r.llmBusy = false
	r.llmError = false
	r.llmErrorText = ""
	r.llmResultText = ""
	r.llmReasoning = ""
	r.llmToolCallsJSON = ""
	r.emptyReplyRetry = 0
	r.streamClosedRetry = false
	r.streamClosedNoProgress = 0
	r.lengthContinue = nil
	// 自动续跑只给「真的切换过端点」的轮——重试耗尽后同端点重发必然再撞同一堵墙
	// （判例：2026-11-14 图片请求 3.75 MB 超网关上限，12 轮 × 4 次 = 48 次空转）
	autoContinuable := sawFailover
	if autoContinuable && r.autoContinueCount < autoContinueMax {
		r.autoContinueCount++
		r.autoContinueDue = time.Now().Add(autoContinueDelay)
	}
	r.mu.Unlock()
	s.resetRetryView()
}

// buildRunStateSummary 运行态摘要行（失败轮留档）。
func (s *Session) buildRunStateSummary() string {
	name, phases, requests := s.GetRunState()
	return "state=" + name +
		" wait=" + itoa64(phases.Wait) + "ms" +
		" link=" + itoa64(phases.Link) + "ms" +
		" think=" + itoa64(phases.Think) + "ms" +
		" tool=" + itoa64(phases.Tool) + "ms" +
		" run=" + itoa64(phases.Run) + "ms" +
		" reply=" + itoa64(phases.Reply) + "ms" +
		" requests=" + itoa64(requests)
}

// closeRound 轮末收尾——timeback / Note 拉起优先，roundsum 落盘，状态复位。
func (s *Session) closeRound() {
	r := s.roundState()
	if s.Timeback.Active() {
		r.mu.Lock()
		pull := r.pullCount
		r.mu.Unlock()
		if pull < 3 {
			r.mu.Lock()
			r.pullCount++
			// A416 本轮未结算——下一次轮首按续接复位（轮起表与累计不动）
			r.roundContinuing = true
			r.mu.Unlock()
			s.phaseSettle()
			s.PostSystemMessage(SysKindSystemAuto, "先回收timeback域再结束工作", "")
			r.mu.Lock()
			r.round = 0
			r.phase = chatPhaseIdle
			r.mu.Unlock()
			return
		}
		r.mu.Lock()
		r.pullCount = 0
		r.mu.Unlock()
	}
	if remain, current, pull := notePullInfo(s.Note); pull {
		s.phaseSettle()
		s.PostSystemMessage(SysKindSystemAuto, "[Note 未完成] 剩余 "+strconv.Itoa(remain)+" 条\n当前任务："+current, "")
		r.mu.Lock()
		// A416 本轮未结算——下一次轮首按续接复位（轮起表与累计不动）
		r.roundContinuing = true
		r.round = 0
		r.phase = chatPhaseIdle
		r.mu.Unlock()
		return
	}
	s.phaseSettle()
	sumTs := s.ViewTimestamp()
	if s.Views != nil {
		s.Views.AppendRoundSummary(s.BuildRoundSumJSON(), sumTs)
	}
	// 轮级续跑现场——正常终态即清（未终态的早退路径不清：timeback / Note 拉起会续轮）
	s.ClearPendingRound()
	// 轮末总结——轮末调度总结服务（开关开 + 配置可用；块固定插在 roundsum 之后 = ts + 1）
	s.PostRoundSummary(sumTs + 1)
	r.mu.Lock()
	r.round = 0
	r.phase = chatPhaseIdle
	r.phaseFrames = 0
	r.mu.Unlock()
	s.resetRetryView()
	r.mu.Lock()
	r.autoContinueCount = 0
	r.autoContinueDue = time.Time{}
	r.usagePrompt = 0
	r.usageCompletion = 0
	r.usageCacheHit = 0
	r.toolDone = false
	r.mu.Unlock()
	s.Note.Restore(nil, 0, 0)
	// 完整前文留档——本轮正常收尾强制采集一次（尾部不再依赖节流窗口或端点读取兜底）
	s.CaptureFullContext(true)
}

// notePullInfo Note 自动拉起判定——剩余 ≥2 条才拉起（最后 1 条不拉起，全部完成天然跳过）。
func notePullInfo(note *NoteTracker) (int, string, bool) {
	if note == nil {
		return 0, "", false
	}
	tasks, current, _ := note.Snapshot()
	if len(tasks) == 0 || current+1 >= len(tasks) {
		return 0, "", false
	}
	return len(tasks) - current, tasks[current], true
}

// noteActive Note 是否有未完成计划。
func noteActive(note *NoteTracker) bool {
	if note == nil {
		return false
	}
	tasks, _, _ := note.Snapshot()
	return len(tasks) > 0
}

// pauseFinalize 中止收尾——取消流 / 工具批放弃 / 已完成与已生成内容保留。
func (s *Session) pauseFinalize() {
	r := s.roundState()
	r.mu.Lock()
	cancel := r.cancel
	r.cancel = nil
	r.paused = false
	r.phase = chatPhaseIdle
	r.phaseFrames = 0
	r.llmBusy = false
	r.toolBatchActive = false
	reasoning := r.reasonAccum.String()
	text := r.llmResultText
	toolCalls := r.llmToolCallsJSON
	sealed := r.contentSealed
	r.lengthContinue = nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.phaseSettle()
	// 停在哪里是哪里——已生成内容落盘（取消只丢未到达的部分）
	s.preservePausedContent(reasoning, text, toolCalls, sealed)
	// A196 临时区——中断收尾写空态（内容已由持久区承载）
	s.sealReasonStream()
	// 工具决策流收口（部分 arguments 也落块）
	s.sealToolCallsLive()
	// 无思考可收口时 sealReasonStream 提前返回——临时区（replysse / toolcallsse）在此兜底归空
	s.ViewBus.SetLive(TypeEmpty, "")
	s.resetRetryView()
	// 用户中止不是重启——现场清掉，下次启动不自动续跑被打断的轮
	s.ClearPendingRound()
}

// preservePausedContent 暂停保留——把已生成的思考与回复落成持久内容。
//
// 语义（「停在哪里是哪里」）：流取消只丢未到达的部分；已到达的 reasoning / text 必须留在界面上。
// sealed = 本次请求的生成内容已由正常收尾落盘（暂停落在收尾之后）——直接跳过，避免重复落。
// 三条分支：
//   - 纯文本路径且正文非空 → 前文与视图同批落（assistant 消息带 reasoning；后续请求随 reasoning_content 回传）
//   - 纯文本路径且只有思考 → 只落视图 reason 块（前文不落空 content 的 assistant——上游对空回复的容忍度不一致）
//   - 工具声明窗口（tool_calls 已到但工具批未开跑）→ 只落视图（reason 块 + 间隙文本）——声明落前文会留下无回执的 tool_calls
func (s *Session) preservePausedContent(reasoning, text, toolCalls string, sealed bool) {
	if sealed {
		return
	}
	hasReason := reasoning != ""
	hasText := strings.TrimSpace(text) != ""
	if !hasReason && !hasText {
		return
	}
	r := s.roundState()
	r.mu.Lock()
	reasonPersisted := r.reasonPersisted
	r.mu.Unlock()
	durMs := s.takeReasonDuration()
	if toolCalls == "" && hasText {
		msg := s.Context.AddAssistantMessageWithReasoning(text, reasoning)
		if msg != nil {
			s.appendStoredMessage(*msg)
			if s.Views != nil {
				s.Views.OnAssistantTextWith(*msg, s.Context.Count()-1, durMs, reasonPersisted)
			}
			r.mu.Lock()
			r.contentSealed = true
			r.mu.Unlock()
		}
		return
	}
	if toolCalls == "" && hasReason {
		// 纯思考暂停（2026-11-15 用户拍板）——思考同批落前文 assistant（content="" + reasoning）：
		// 「继续」时模型能看到上一段思考（否则前文末尾仍是 user = 从头再想一遍）；
		// 视图侧派生 reason 块（已提前落过则跳过，避免同段两条）；空 content 不派生 text 块。
		msg := s.Context.AddAssistantMessageWithReasoning("", reasoning)
		if msg != nil {
			s.appendStoredMessage(*msg)
			if s.Views != nil {
				s.Views.OnAssistantTextWith(*msg, s.Context.Count()-1, durMs, reasonPersisted)
			}
			r.mu.Lock()
			r.contentSealed = true
			r.mu.Unlock()
		}
		return
	}
	if s.Views != nil {
		ts := s.ViewTimestamp()
		if hasReason && !reasonPersisted {
			s.Views.AppendReason(reasoning, durMs, ts)
		}
		if hasText {
			s.Views.AppendGapText(text, ts+1)
		}
	}
	r.mu.Lock()
	if hasReason {
		r.reasonPersisted = true
	}
	r.mu.Unlock()
}

// sealReasonStream 思考段收口——把已生成的思考落成持久块，并把临时区归空。
//
// 用户口径（2026-11-15）：「think 直接显示、不要写成 empty」+「流式区直接映射到上面、不要双份」——
// 思考离开流式态时必须已经在上方（落持久块），且临时区不再保留同一段（否则持久块与临时块同屏两份）。
// 已由前文消息承载（contentSealed）或已提前落块（reasonPersisted）时不重复落，但临时区同样归空。
// 调用面：enterPhase 离开 think 态 + 工具轮 seal + 错误中止 / 暂停收尾。重复调用幂等。
func (s *Session) sealReasonStream() {
	r := s.roundState()
	r.mu.Lock()
	text := r.reasonAccum.String()
	skip := r.reasonPersisted || r.contentSealed
	r.mu.Unlock()
	if text == "" {
		return
	}
	if skip {
		// 已落块 / 已由前文承载——临时区归空（前端据此摘掉消息流内的临时思考块）
		s.ViewBus.SetLive(TypeEmpty, "")
		return
	}
	if s.Views != nil {
		s.Views.AppendReason(text, s.takeReasonDuration(), s.ViewTimestamp())
	}
	r.mu.Lock()
	r.reasonPersisted = true
	r.mu.Unlock()
	// 落块后临时区归空——判例（2026-11-15 真链路）：落块后 live 仍留整段思考，
	// 迟到 / 同批回放的 live.thinksse 帧会让前端把同一段再渲染一份（同一段思考双份）。
	s.ViewBus.SetLive(TypeEmpty, "")
}

// sealToolCallsLive 工具决策流收口——把已累积的 arguments 投影落成持久块，临时区归空。
//
// 与 sealReasonStream 同口径（离开流式态即在上方留块、同一段不留两份）：
// 收口点 = 离开 tool 态（enterPhase）/ 进工具批 / 错误中止 / 暂停收尾 / STREAM_CLOSED 续传前。
// live 段 toolcallsse 本是不落盘的临时投影——落块后立即 SetLive(empty)（前端据此摘掉临时块）。
// 重复调用幂等：第一次落块即把 r.toolCallsLive 置 nil；载荷与 live context 同形
// （{"calls":[{name,chars,tail}]}）——前端 live / persist 两面共用 toolCallsLiveDigest。
func (s *Session) sealToolCallsLive() {
	r := s.roundState()
	r.mu.Lock()
	live := r.toolCallsLive
	r.toolCallsLive = nil
	r.mu.Unlock()
	if live == nil || len(live.order) == 0 {
		return
	}
	if s.Views != nil {
		s.Views.AppendToolCalls(live.contextJSON(), s.ViewTimestamp())
	}
	// 落块后临时区归空（同一段工具决策不留两份）
	s.ViewBus.SetLive(TypeEmpty, "")
}

// takeReasonDuration 取走本块思考用时。
func (s *Session) takeReasonDuration() int64 {
	r := s.roundState()
	r.mu.Lock()
	defer r.mu.Unlock()
	ms := r.reasonDurMs
	r.reasonDurMs = 0
	return ms
}

// enterPhase 运行态切换——结算旧态累计 + 进入新态（同态不重置起表）。
func (s *Session) enterPhase(kind int) {
	if kind < 0 || kind >= PhaseCount {
		return
	}
	r := s.roundState()
	now := time.Now()
	// leaveThink / leaveTool 离开思考 / 工具决策态标记——锁外统一收口临时区（C# PhaseEnter 同口径）
	leaveThink := false
	leaveTool := false
	r.mu.Lock()
	if r.phaseKind == kind {
		r.mu.Unlock()
		return
	}
	if r.phaseKind == PhaseThink && kind != PhaseThink {
		leaveThink = true
	}
	if r.phaseKind == PhaseTool && kind != PhaseTool {
		leaveTool = true
	}
	if r.phaseKind >= 0 && !r.phaseStart.IsZero() {
		ms := now.Sub(r.phaseStart).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		r.phaseAccum[r.phaseKind] += ms
		if r.phaseKind == PhaseThink {
			r.reasonDurMs += ms
		}
	}
	r.phaseKind = kind
	if kind == PhaseIdle {
		r.phaseStart = time.Time{}
	} else {
		r.phaseStart = now
	}
	r.phaseStartedAt = now
	r.mu.Unlock()
	// 锁外推——思考段终结（幂等：无在途思考流式时同值零动作）
	if leaveThink {
		s.sealReasonStream()
	}
	// 工具决策流终结（同上：leaveTool 即落持久 toolcalls 块、临时区归空）
	if leaveTool {
		s.sealToolCallsLive()
	}
}

// phaseSettle 结算当前运行态——累计落七态 + 态标记归零 + 快照留档。
func (s *Session) phaseSettle() {
	r := s.roundState()
	now := time.Now()
	r.mu.Lock()
	if r.phaseKind >= 0 && !r.phaseStart.IsZero() {
		ms := now.Sub(r.phaseStart).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		r.phaseAccum[r.phaseKind] += ms
		if r.phaseKind == PhaseThink {
			r.reasonDurMs += ms
		}
		r.phaseKind = -1
		r.phaseStart = time.Time{}
	}
	r.roundPhases = phasesFromAccum(r.phaseAccum)
	elapsed := int64(0)
	if !r.roundStartedAt.IsZero() {
		elapsed = now.Sub(r.roundStartedAt).Milliseconds()
		if elapsed < 0 {
			elapsed = 0
		}
	}
	r.roundElapsedMs = elapsed
	r.mu.Unlock()
}

// rAccumSnapshot 取七态累计快照（含活跃态增量）。
func rAccumSnapshot(r *roundState) [PhaseCount]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	accum := r.phaseAccum
	if r.phaseKind >= 0 && !r.phaseStart.IsZero() {
		ms := time.Since(r.phaseStart).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		accum[r.phaseKind] += ms
	}
	return accum
}

// phasesFromAccum 七态累计 → 六态落盘形态（idle 不计时故不入）。
func phasesFromAccum(accum [PhaseCount]int64) SessionPhases {
	return SessionPhases{
		Wait:  accum[PhaseWait],
		Link:  accum[PhaseLink],
		Think: accum[PhaseThink],
		Tool:  accum[PhaseTool],
		Run:   accum[PhaseRun],
		Reply: accum[PhaseReply],
	}
}

// GetRunState 读运行态——态名 + 六态毫秒 + 请求次数。
func (s *Session) GetRunState() (string, SessionPhases, int64) {
	r := s.roundState()
	accum := rAccumSnapshot(r)
	r.mu.Lock()
	kind := r.phaseKind
	requests := r.requestCount
	r.mu.Unlock()
	name := "idle"
	if kind >= 0 && kind < PhaseCount {
		name = PhaseNames[kind]
	}
	return name, phasesFromAccum(accum), requests
}

// BuildRoundSumJSON 构建 roundsum 载荷——字段与 C# BuildRoundSumJson 逐字同构。
func (s *Session) BuildRoundSumJSON() string {
	r := s.roundState()
	r.mu.Lock()
	prompt := r.usagePrompt
	completion := r.usageCompletion
	cacheHit := r.usageCacheHit
	toolCount := r.toolCallCount
	toolDone := r.toolDone
	elapsed := int64(0)
	if !r.roundStartedAt.IsZero() {
		elapsed = time.Since(r.roundStartedAt).Milliseconds()
		if elapsed < 0 {
			elapsed = 0
		}
	}
	r.mu.Unlock()
	_, phases, requests := s.GetRunState()
	miss := prompt - cacheHit
	if miss < 0 {
		miss = 0
	}
	doneKind := "stream"
	if toolDone {
		doneKind = "tool"
	}
	return `{"type":"roundsum","data":{"prompt":` + itoa64(prompt) +
		`,"completion":` + itoa64(completion) +
		`,"cacheHit":` + itoa64(cacheHit) +
		`,"miss":` + itoa64(miss) +
		`,"done":` + jsonStr(doneKind) +
		`,"toolCount":` + itoa64(toolCount) +
		`,"requests":` + itoa64(requests) +
		`,"elapsedMs":` + itoa64(elapsed) +
		`,"phases":{"wait":` + itoa64(phases.Wait) +
		`,"link":` + itoa64(phases.Link) +
		`,"think":` + itoa64(phases.Think) +
		`,"tool":` + itoa64(phases.Tool) +
		`,"run":` + itoa64(phases.Run) +
		`,"reply":` + itoa64(phases.Reply) + `}}}`
}

// appendStoredMessage 追加消息落盘（前文 jsonl 增量）。
func (s *Session) appendStoredMessage(msg Message) {
	if s.Store != nil {
		s.Store.Append(msg)
	}
}

// StateEntry 会话状态条目——快照 sessions 段数据源（与 C# BuildStateEntry 同字段面）。
func (s *Session) StateEntry() map[string]any {
	runState, phases, requests := s.GetRunState()
	entry := map[string]any{
		"phase":             s.PhaseText(),
		"runState":          runState,
		"runMs":             phasesMap(phases),
		"requests":          requests,
		"round":             s.RoundValue(),
		"msgCount":          s.Context.Count(),
		"pending":           s.pendingCount(),
		"noteActive":        noteActive(s.Note),
		"contextCount":      s.Context.Count(),
		"context":           s.ContextTokensKnown(),
		"contextChars":      s.Context.Chars(),
		"lastActiveAt":      s.LastActiveAtKnown(),
		"sessionPrompt":     s.sessionTokensValue().Prompt,
		"sessionCacheHit":   s.sessionTokensValue().CacheHit,
		"sessionCompletion": s.sessionTokensValue().Completion,
		"sessionMiss":       s.sessionTokensValue().Miss(),
		"sessionRate":       sessionRate(s.sessionTokensValue()),
	}
	return entry
}

// sessionRate 缓存命中率（0..1；prompt 为空 = 0）。
func sessionRate(tokens SessionTokens) float64 {
	if tokens.Prompt <= 0 {
		return 0
	}
	return float64(tokens.CacheHit) / float64(tokens.Prompt)
}

// phasesMap 六态毫秒 → 快照 runMs 段。
func phasesMap(p SessionPhases) map[string]int64 {
	return map[string]int64{
		"wait": p.Wait, "link": p.Link, "think": p.Think,
		"tool": p.Tool, "run": p.Run, "reply": p.Reply,
	}
}

// sessionTokensValue 会话累计三项。
func (s *Session) sessionTokensValue() SessionTokens {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessionTokens
}

// RoundValue 当前工具轮次。
func (s *Session) RoundValue() int64 {
	r := s.roundState()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.round
}

// PhaseText 粗粒度轮相位文本（Idle / LlmRunning / ToolBatchRunning / Done）。
func (s *Session) PhaseText() string {
	r := s.roundState()
	r.mu.Lock()
	defer r.mu.Unlock()
	switch r.phase {
	case chatPhaseLlmRunning:
		return "LlmRunning"
	case chatPhaseToolBatchRunning:
		return "ToolBatchRunning"
	case chatPhaseDone:
		return "Done"
	}
	return "Idle"
}
