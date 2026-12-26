package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"cathome5/host/session"
)

// 默认输出上限——显式传入（不带 max_tokens 时上游按自家默认截断）。
// 仅作空值兜底；真实上限由模型服务端决定，不设本地硬上界（改判 2026-11-18）。
const defaultMaxTokens = 131072

// 默认兜底模型名。
const fallbackModel = "deepseek-v4-flash"

// noReplyTimeout 请求发出后等待响应头的上限（原 http.Client.Timeout 60 秒语义收敛到此）。
//
// 🔴 http.Client.Timeout 在 Go 里涵盖「读完响应体」——流式长输出会在 60 秒被客户端自己掐断
// （2026-12-17 判例：Kotonoha上工-1 每约 58 秒 STREAM_CLOSED 一次、同上下文重发成死循环）。
// 流式请求不设总时长，只约束「无回应」（本常量）与「无有效输出」（streamIdleGuard）两处。
const noReplyTimeout = 60 * time.Second

// 流内静默监控阈值（60 秒无有效输出 → 再观察 5 秒复核窗）——见 streamIdleGuard。
// 声明为 var 仅为测试可缩短；生产值不改。
var (
	streamIdleWindow = 60 * time.Second
	streamIdleProbe  = 5 * time.Second
)

// 请求重试上限（同端点重试 3 次，共 4 次尝试）。
const maxRetries = 3

// 每轮请求的故障转移次数上限——主备来回切换会重置 retryCount，是无限请求的放大器
// （判例 2026-11-14：端点探针在主备间反复判定可切，每切一次重试计数归零）。
const maxFailovers = 2

// Client 是 DeepSeek 兼容流式客户端——端点 / 模型 / 密钥实时解析（改配置即时生效）。
type Client struct {
	// Pool 端点池（可 nil——回落环境变量）
	Pool *Pool
	// APIConfigID 猫绑定身份（空 / 全零 = 跟随默认端点）
	//
	// 🔴 运行时只经 SetBinding 写（HTTP 线程写 / 轮执行读，加锁保护）；
	// 构造期直接赋值是安全的（尚无并发读者）。
	APIConfigID string
	// ModelOverride 会话级模型覆盖（空 = 跟随端点默认）
	ModelOverride string
	// ReasoningEffort 每猫思考强度覆盖（空 = 跟随全局）——写入口径同 APIConfigID
	ReasoningEffort string
	// Role 会话端点角色状态（自动故障转移窗口 + 手动对调；nil = 不启用——C# ChatSession._apiRole 同语义）
	Role *EndpointRole
	// RunModeProvider 运行模式解析器（nil = 未启用——回退既有端点 / 模型 / 思考解析）。
	// 每请求实时读取：Active 时以其端点 / 模型 / 思考为准（端点未解析到时回落既有端点解析）。
	RunModeProvider func() RunMode
	// Settings 全局配置读取（键 → 值；nil = 全默认）
	Settings func(key string) string
	// Failover 故障转移判定钩子（nil = 内置自动判定——Role + Pool 双打探针；非 nil 覆写；返回 true 表示已切换、可重发）
	Failover func(errorText string) bool
	// SelfTag 入站自报身份提供器（nil = 不发自报头；仅自家 apis——回环 + 18100——生效）
	SelfTag func() session.SelfTag
	// OnImagesDropped 请求体预算摘图回调（nil = 不通知）——入参本轮被摘的图片张数。
	//
	// 用途：向会话推一条可见 systemauto（G23）——工具回执说「已登记」，被摘的图只在请求体里留占位，
	// 工具面不可见；不通知就会出现「回执 OK 但模型看不到图」的假绿。
	OnImagesDropped func(dropped int)
	// lastImageDropNotice 上次已通知的摘图张数（去重——前文持续带图时不逐轮刷提示）
	lastImageDropNotice int
	// HTTP 客户端（nil = 默认流式客户端：无总时长上限 + 响应头 60 秒 + 流内静默监控）
	HTTP *http.Client
	// mu 绑定面读写锁——APIConfigID / ReasoningEffort 的跨线程读写
	mu sync.RWMutex
	// maxTokensWarned 非法 max_tokens 已告警标记（进程内一次）
	maxTokensWarned bool
	// failoverRole 故障转移目标角色文本（默认「备用」）
	failoverRole string
}

// RunMode 运行模式快照——请求面读取（Active=false 时回落既有端点 / 模型 / 思考解析）。
type RunMode struct {
	// Active 是否命中运行模式
	Active bool
	// EndpointID 解析到的 LLM API 池配置身份（空 = 未解析到端点 → 回落既有端点解析）
	EndpointID string
	// Model 模型名
	Model string
	// Thinking 思考强度（low / high / max；空 / 非法 = 忽略）
	Thinking string
}

// runMode 读当前运行模式（未接线 = 空快照）。
func (c *Client) runMode() RunMode {
	if c.RunModeProvider == nil {
		return RunMode{}
	}
	return c.RunModeProvider()
}

// SetBinding 切换运行时绑定（端点身份 + 思考强度）——catcfg.apply 的生效半边。
//
// 写面在 HTTP 线程、读面在轮执行线程：经锁写入，读者下一次解析即见新值
// （不改 Pool / Settings，只改本次运行的猫级覆盖）。
func (c *Client) SetBinding(apiConfigID, reasoningEffort string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.APIConfigID = apiConfigID
	c.ReasoningEffort = reasoningEffort
}

// bindingID 读当前端点身份（加锁）。
func (c *Client) bindingID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.APIConfigID
}

// SetModelOverride 会话级临时模型写入——空 = 跟随端点默认；返回归一后的值（不回写端点池配置）。
func (c *Client) SetModelOverride(model string) string {
	value := strings.TrimSpace(model)
	c.mu.Lock()
	c.ModelOverride = value
	c.mu.Unlock()
	return value
}

// ModelOverrideValue 会话级临时模型（空 = 跟随端点默认）。
func (c *Client) ModelOverrideValue() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ModelOverride
}

// effortOverride 读当前思考强度覆盖（加锁）。
func (c *Client) effortOverride() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ReasoningEffort
}

// Params 解析本次请求的生成参数。
func (c *Client) Params() Params {
	return Params{
		Model:           c.model(),
		MaxTokens:       c.maxTokens(),
		Thinking:        c.thinkingEnabled(),
		ReasoningEffort: c.effectiveEffort(),
	}
}

// BaseURL 解析完整 chat completions 端点（实时）。
func (c *Client) BaseURL() string {
	if config := c.target(); config != nil && config.Endpoint != "" {
		return DeriveChatEndpoint(config.Endpoint)
	}
	if env := strings.TrimSpace(os.Getenv("MAU_LLM_BASE_URL")); env != "" {
		return DeriveChatEndpoint(env)
	}
	return ""
}

// APIKey 解析密钥（secrets → 环境变量）。
func (c *Client) APIKey() string {
	if config := c.target(); config != nil {
		if secret := c.Pool.Secret(config.APIConfigID); secret != "" {
			return secret
		}
	}
	if env := strings.TrimSpace(os.Getenv("MAU_LLM_API_KEY")); env != "" {
		return env
	}
	return strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
}

// target 解析目标端点配置——运行模式命中时走模式端点；否则备用态优先备用站；空身份 = 默认端点；
// 显式身份未命中 = nil（回落环境变量）。
//
// 备用角色生效但池内无备用 → 回落原解析并审计一次（C# ResolveTarget 同口径，不静默）。
func (c *Client) target() *APIConfig {
	if mode := c.runMode(); mode.Active && c.Pool != nil && mode.EndpointID != "" {
		if cfg := c.Pool.TryGet(mode.EndpointID); cfg != nil {
			return cfg
		}
	}
	if c.Pool == nil {
		return nil
	}
	if c.Role != nil && c.Role.EffectiveUseBackup() {
		if backup := c.Pool.ResolveBackup(); backup != nil {
			return backup
		}
		logAt(2, "备用角色生效但池内无备用端点——回落原解析")
	}
	return c.primaryTarget()
}

// primaryTarget 解析主要站配置——猫绑定身份（空 = 默认端点语义），不受会话角色影响
// （故障转移的对照站，C# ResolvePrimary 同口径）。
func (c *Client) primaryTarget() *APIConfig {
	if c.Pool == nil {
		return nil
	}
	binding := c.bindingID()
	if IsZeroGUID(binding) {
		return c.Pool.ResolveDefault()
	}
	return c.Pool.TryGet(binding)
}

// model 模型名——运行模式 → 会话覆盖 → 端点默认 → 兜底。
func (c *Client) model() string {
	if mode := c.runMode(); mode.Active && mode.Model != "" {
		return mode.Model
	}
	if override := c.ModelOverrideValue(); override != "" {
		return override
	}
	if config := c.target(); config != nil && config.DefaultModel != "" {
		return config.DefaultModel
	}
	return fallbackModel
}

// setting 读全局配置（键 → 值；Settings 未接线 = 空）。
func (c *Client) setting(key string) string {
	if c.Settings == nil {
		return ""
	}
	return c.Settings(key)
}

// thinkingEnabled 思考模式——全局配置 → 环境变量 → 默认 enabled。
func (c *Client) thinkingEnabled() bool {
	value := c.setting("llm.thinking")
	if value == "" {
		value = strings.TrimSpace(os.Getenv("MAU_LLM_THINKING"))
	}
	if value == "" {
		value = "enabled"
	}
	return strings.ToLower(strings.TrimSpace(value)) == "enabled"
}

// effectiveEffort 推理强度——运行模式 → 每猫覆盖优先（合法才用）→ 全局三层 → 默认 high。
func (c *Client) effectiveEffort() string {
	if mode := c.runMode(); mode.Active {
		if normalized := strings.ToLower(strings.TrimSpace(mode.Thinking)); normalized == "low" || normalized == "high" || normalized == "max" {
			return normalized
		}
	}
	if override := c.effortOverride(); override != "" {
		normalized := strings.ToLower(strings.TrimSpace(override))
		if normalized == "low" || normalized == "high" || normalized == "max" {
			return normalized
		}
	}
	value := c.setting("llm.reasoning_effort")
	if value == "" {
		value = strings.TrimSpace(os.Getenv("MAU_LLM_REASONING_EFFORT"))
	}
	normalized := strings.ToLower(strings.TrimSpace(value))
	if normalized == "low" || normalized == "high" || normalized == "max" {
		return normalized
	}
	return "high"
}

// maxTokens 单次输出上限——全局配置 → 环境变量 → 默认；非法回落默认并告警一次。
func (c *Client) maxTokens() int {
	value := c.setting("llm.max_tokens")
	if value == "" {
		value = strings.TrimSpace(os.Getenv("MAU_LLM_MAX_TOKENS"))
	}
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return defaultMaxTokens
	}
	parsed, err := strconv.Atoi(normalized)
	if err == nil && parsed > 0 {
		return parsed
	}
	if !c.maxTokensWarned {
		c.maxTokensWarned = true
		logAt(2, "llm.max_tokens 非法（"+normalized+"）——回落 "+itoa(defaultMaxTokens))
	}
	return defaultMaxTokens
}

// streamTransport 默认流式传输层——不设客户端总超时（Go 的 Client.Timeout 涵盖读响应体，
// 会掐断超过 60 秒的长输出）；只约束建连 / TLS / 响应头等待。
var streamTransport http.RoundTripper = &http.Transport{
	Proxy: http.ProxyFromEnvironment,
	DialContext: (&net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: noReplyTimeout,
	ExpectContinueTimeout: time.Second,
	MaxIdleConnsPerHost:   4,
	IdleConnTimeout:       90 * time.Second,
}

// httpClient 取 HTTP 客户端（无总时长上限；响应头等待 60 秒 + 流内静默监控）。
func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Transport: streamTransport}
}

// Stream 发起流式对话——事件按到达序回调；错误全部事件化（不抛）。
//
// 重试语义与 C# ChatStream 一致：传输错误 / 429 / 5xx 重试至多 3 次；
// 无回应超时不重试（直接进故障转移判定）；4xx 不重试；流中断不重试（事件化给上层续传）。
func (c *Client) Stream(ctx context.Context, messages []session.Message, tools []session.ToolSpec, userID string, emit func(Event)) {
	params := c.Params()
	body, omittedImages, shrunkImages := BuildChatRequestBodyBudget(messages, tools, params, userID)
	if shrunkImages > 0 {
		logAt(1, "请求体预算：降分辨率 "+itoa(shrunkImages)+" 张图片（安全上限 3 MB——优先降级保内容，摘图是最后手段）")
	}
	if omittedImages > 0 {
		logAt(1, "请求体预算：省略 "+itoa(omittedImages)+" 张图片（安全上限 3 MB——本地网关 4 MB 断连实测）")
		// G23：工具回执「已登记」不等于图到了——摘图事实必须回到会话面（去重：张数不变不重复刷）。
		if c.OnImagesDropped != nil && omittedImages != c.lastImageDropNotice {
			c.lastImageDropNotice = omittedImages
			c.OnImagesDropped(omittedImages)
		}
	} else {
		c.lastImageDropNotice = 0
	}
	// 纯文本请求体不再设硬上限（2026-11-18 口径修正）：3 MB 阈值只约束图片预算（BuildChatRequestBodyBudget 负责降级 / 摘图）。
	// 图片已按预算处理（先降分辨率、降到底才摘）；纯文本本身超 3 MB 照发——网关 4 MB 断连实测主因是图占空间，非纯文本。
	// 超长请求若真撞网关断连，走下方传输重试 / 故障转移兜底，不再本地拒发。
	sentWithImages := omittedImages == 0 && requestHasImages(messages)
	imageDowngraded := false
	retryCount := 0
	failoverCount := 0
	for {
		endpoint := c.BaseURL()
		if endpoint == "" {
			emit(Event{Kind: EventError, Text: "ERR|TRANSPORT|未配置 LLM 端点（llm-api.json 无默认端点且 MAU_LLM_BASE_URL 为空）"})
			return
		}
		// 每次尝试独立可取消——流内静默监控只取消本次请求，不影响外层会话 ctx
		attemptCtx, attemptCancel := context.WithCancel(ctx)
		request, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			attemptCancel()
			emit(Event{Kind: EventError, Text: "ERR|TRANSPORT|*url.Error|" + err.Error()})
			return
		}
		request.Header.Set("Authorization", "Bearer "+c.APIKey())
		request.Header.Set("Accept", "text/event-stream")
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
		if strings.Contains(strings.ToLower(endpoint), "mewbius.com") {
			request.Header.Set("User-Agent", "WorkBuddy/1.0")
		}
		sessionKey := "default"
		if userID != "" {
			sessionKey = userID
		}
		request.Header.Set("x-opencode-session", "cat-home4-"+sessionKey)
		// 自家 apis 入站自报——只加新头；上一行缓存隔离键原样保留（换它 = 换上游缓存槽）
		if c.SelfTag != nil {
			tag := c.SelfTag()
			ApplySelfTag(request, endpoint, &tag, "chat")
		}

		response, sendErr := c.httpClient().Do(request)
		if sendErr != nil {
			attemptCancel()
			if ctx.Err() != nil {
				return
			}
			netError := transportErrorText(sendErr, noReplyTimeout)
			// 图片通道自动回避：带图请求传输失败 → 标记降级 + 摘图重发一次（不占重试次数）
			if sentWithImages && !imageDowngraded {
				imageDowngraded = true
				ImageChannelState.Mark(netError, imageChannelCooldown)
				body, omittedImages, shrunkImages = BuildChatRequestBodyBudget(messages, tools, params, userID)
				sentWithImages = false
				logAt(2, "图片通道降级：带图请求传输失败，已摘图重发（省略 "+itoa(omittedImages)+" 张）")
				continue
			}
			replyTimedOut := strings.HasPrefix(netError, "ERR|TRANSPORT|Timeout")
			if !replyTimedOut && retryCount < maxRetries {
				retryCount++
				logAt(2, "LLM 请求传输失败，自动重试（"+itoa(retryCount)+"/"+itoa(maxRetries)+"）："+trimText(netError, 200))
				emit(Event{Kind: EventRetrying, Text: "RETRY|" + itoa(retryCount) + "/" + itoa(maxRetries) + "|" + trimText(netError, 200)})
				if !sleepWithContext(ctx, retryDelay(retryCount-1)) {
					return
				}
				emit(Event{Kind: EventRetryResume, Text: ""})
				continue
			}
			if failoverCount < maxFailovers && c.tryFailover(ctx, netError, emit) {
				failoverCount++
				retryCount = 0
				continue
			}
			emit(Event{Kind: EventError, Text: netError})
			return
		}

		if response.StatusCode < 200 || response.StatusCode >= 300 {
			status := response.StatusCode
			retryable := status == 429 || status >= 500
			if retryable && retryCount < maxRetries {
				retryCount++
				logAt(2, "LLM 请求返回 HTTP "+itoa(status)+"，自动重试（"+itoa(retryCount)+"/"+itoa(maxRetries)+"）")
				closeBody(response)
				attemptCancel()
				emit(Event{Kind: EventRetrying, Text: "RETRY|" + itoa(retryCount) + "/" + itoa(maxRetries) + "|HTTP " + itoa(status)})
				if !sleepWithContext(ctx, retryDelay(retryCount-1)) {
					return
				}
				emit(Event{Kind: EventRetryResume, Text: ""})
				continue
			}
			// 先读完错误响应体再取消本次请求上下文——先 cancel 会把 body 读取打断
			// （大请求体时 400 的报错正文读回 context canceled；G44 学端点上限依赖这段正文）。
			raw, readErr := io.ReadAll(response.Body)
			closeBody(response)
			attemptCancel()
			if readErr != nil {
				if ctx.Err() != nil {
					return
				}
				emit(Event{Kind: EventError, Text: "ERR|TRANSPORT|*url.Error|" + readErr.Error()})
				return
			}
			httpError := ParseErrorText(status, string(raw))
			// 图片通道自动回避②：带图请求 400 prompt_too_long → 摘图重发一次（不占重试）。
			// 视觉模型上下文上限比主模型小（实测 100000；同会话无图 182859 可过）——
			// 这里不学 contextLimit（那是视觉上限，学下去会把整条会话的普通请求也堵死）。
			if sentWithImages && !imageDowngraded && isPromptTooLongError(httpError) {
				imageDowngraded = true
				ImageChannelState.Mark(httpError, imageChannelCooldown)
				body, omittedImages, shrunkImages = BuildChatRequestBodyBudget(messages, tools, params, userID)
				sentWithImages = false
				logAt(2, "图片通道降级：带图请求 prompt too long，已摘图重发（省略 "+itoa(omittedImages)+" 张）")
				continue
			}
			if failoverCount < maxFailovers && c.tryFailover(ctx, httpError, emit) {
				failoverCount++
				retryCount = 0
				continue
			}
			emit(Event{Kind: EventError, Text: httpError})
			return
		}

		if sentWithImages {
			ImageChannelState.Reset()
		}
		// 流内静默监控：60 秒无有效输出 → 再观察 5 秒，仍无有效输出才取消本次请求
		// stats：读层计数（字节 / 注释心跳）——取消日志附现场（静默窗内有没有字节）
		stats := &SSEStats{}
		guard := newStreamIdleGuard(attemptCancel, stats)
		TranslateSSEStats(response.Body, func(ev Event) {
			if isEffectiveOutput(ev) {
				guard.touch()
			}
			emit(ev)
		}, stats)
		guard.stop()
		attemptCancel()
		closeBody(response)
		return
	}
}

// tryFailover 故障转移判定——返回 true 时产出 Failover + RetryResume 事件（调用方重发本轮请求）。
//
// 判定来源：Failover 钩子（自定义覆写）优先；nil 走内置自动判定——当前站与候选站双打探针
// （C# DeepSeekLlmRuntime.TryFailoverAsync 等价）。
func (c *Client) tryFailover(ctx context.Context, errorText string, emit func(Event)) bool {
	switched := false
	if c.Failover != nil {
		switched = c.Failover(errorText)
	} else {
		switched = c.tryAutoFailover(ctx, errorText)
	}
	if !switched {
		return false
	}
	emit(Event{Kind: EventFailover, Text: "FAILOVER|" + c.roleText() + "|" + trimText(errorText, 200)})
	emit(Event{Kind: EventRetryResume, Text: ""})
	return true
}

// tryAutoFailover 内置自动故障转移判定——C# DeepSeekLlmRuntime.TryFailoverAsync 等价。
//
// 不切的四种情形（逐条对齐 C#）：无角色面 / 无池 · 两侧配置缺一或同站 · 当前站可用 · 候选站也不可用。
// 双打探针并行（当前站 + 候选站）——当前站无回应且候选站正常才切换（180 秒窗口）。
func (c *Client) tryAutoFailover(ctx context.Context, errorText string) bool {
	if c.Role == nil || c.Pool == nil {
		return false
	}
	useBackup := c.Role.EffectiveUseBackup()
	var current, other *APIConfig
	if useBackup {
		current = c.Pool.ResolveBackup()
		other = c.primaryTarget()
	} else {
		current = c.primaryTarget()
		other = c.Pool.ResolveBackup()
	}
	if current == nil || other == nil {
		return false
	}
	if current.APIConfigID == other.APIConfigID {
		return false
	}
	currentCh := make(chan bool, 1)
	otherCh := make(chan bool, 1)
	go func() { currentCh <- probeConfig(ctx, c.Pool, current) }()
	go func() { otherCh <- probeConfig(ctx, c.Pool, other) }()
	currentOK := <-currentCh
	otherOK := <-otherCh
	if currentOK {
		// 当前站能返回——不改：错误可能出在请求侧，切站无益（C# 文案逐字）
		logAt(2, "端点探针：当前站可用（"+current.DisplayName+"）——不切换。触发原因："+trimText(errorText, 200))
		return false
	}
	if !otherOK {
		// 候选站也无结果——不改：两边都不通，切了同样失败（C# 文案逐字）
		logAt(3, "端点探针：当前站与候选站均无回应（"+current.DisplayName+" / "+other.DisplayName+"）——不切换")
		return false
	}
	c.Role.SetFailover(!useBackup)
	logAt(2, "上游异常——临时切换端点："+current.DisplayName+" → "+other.DisplayName+"（"+itoa(FailoverSeconds)+" 秒后自动回退）。触发原因："+trimText(errorText, 200))
	return true
}

// probeConfig 探测一条端点配置是否可用（模型 / 密钥取自配置本身）。
func probeConfig(ctx context.Context, pool *Pool, cfg *APIConfig) bool {
	if cfg == nil || pool == nil {
		return false
	}
	return ProbeEndpoint(ctx, DeriveChatEndpoint(cfg.Endpoint), pool.Secret(cfg.APIConfigID), cfg.DefaultModel)
}

// roleText 当前生效角色文本（主要 / 备用）——切换后取角色面实时值（C# BuildFailoverText 同口径）。
//
// 角色面未接线（Role == nil）时回落 failoverRole（钩子覆写场景的默认目标，空 = 「备用」）。
func (c *Client) roleText() string {
	if c.Role != nil {
		if c.Role.EffectiveUseBackup() {
			return "备用"
		}
		return "主要"
	}
	if c.failoverRole != "" {
		return c.failoverRole
	}
	return "备用"
}

// transportErrorText 传输错误文本——超时与其它错误分档。
func transportErrorText(err error, timeout time.Duration) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Timeout() {
		seconds := int(timeout / time.Second)
		return "ERR|TRANSPORT|Timeout|请求发出后 " + itoa(seconds) + " 秒无回应"
	}
	name := "TransportError"
	if urlErr != nil {
		name = "HttpRequestException"
	}
	return "ERR|TRANSPORT|" + name + "|" + err.Error()
}

// ParseErrorText 解析错误响应——官方 error{type,message} / 代理外层 type 双形态兜底。
func ParseErrorText(statusCode int, raw string) string {
	errorType := ""
	message := ""
	if raw != "" {
		if typeValue, messageValue, ok := parseErrorJSON(raw); ok {
			errorType = typeValue
			message = messageValue
		} else {
			message = trimText(raw, 200)
		}
	}
	if errorType == "" {
		errorType = "HTTP_" + itoa(statusCode)
	}
	detail := message
	if detail == "" {
		detail = raw
	}
	return "ERR|" + errorType + "|" + trimText(detail, 200)
}

// parseErrorJSON 解析错误对象——返回（type, message, 成功）。
func parseErrorJSON(raw string) (string, string, bool) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		return "", "", false
	}
	if nested, exists := root["error"]; exists {
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(nested, &inner); err == nil {
			return rawStringField(inner, "type"), rawStringField(inner, "message"), true
		}
	}
	if value, exists := root["type"]; exists {
		return rawToString(value), "", true
	}
	return "", "", false
}

// rawStringField 取对象字符串字段（缺失 / 非字符串 = 空串）。
func rawStringField(obj map[string]json.RawMessage, key string) string {
	value, exists := obj[key]
	if !exists {
		return ""
	}
	return rawToString(value)
}

// rawToString 原始 JSON 值转字符串（非字符串 = 空串）。
func rawToString(value json.RawMessage) string {
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return ""
	}
	return text
}

// trimText 截断文本（按字符——C# Substring 的字符面等价）。
func trimText(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max])
}

// retryDelay 重试退避——递增（500ms × (attempt+1)，上限 2s）。
func retryDelay(attempt int) time.Duration {
	ms := 500 * (attempt + 1)
	if ms > 2000 {
		ms = 2000
	}
	return time.Duration(ms) * time.Millisecond
}

// sleepWithContext 可取消等待——ctx 取消返回 false。
func sleepWithContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// closeBody 关闭响应体（错误忽略——读取阶段已结束）。
func closeBody(response *http.Response) {
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
}

// isPromptTooLongError 判错误文本是否「prompt 超长」（上游 prompt_too_long / prompt is too long）。
//
// 用途：带图请求撞视觉模型上下文上限（100000）时摘图重发（见 Stream 4xx 分支）；
// 与 session.parseContextLimitFromError 的「学上限」分流——带图 400 不学 limit。
func isPromptTooLongError(errorText string) bool {
	lower := strings.ToLower(errorText)
	return strings.Contains(lower, "prompt_too_long") || strings.Contains(lower, "prompt is too long")
}
