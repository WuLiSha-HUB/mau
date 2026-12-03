package session

// Token 用量流水存储（A388）——每次 LLM 请求一行 JSONL 追加落盘，供统计面按猫按日汇总。
//
// 落点：<数据根>/tokennumber/<catKey>/<yyyyMMdd>.jsonl（按猫分目录、按本地日期分文件；
// C# 侧多一层 Data/，Go 数据根直挂 config / runs / runtime / sessions 同构——无 Data 层）。
// 契约：UTF-8 无 BOM、一行一条、只追加不改写；行字段 ts（Unix 毫秒）/ round / req / prompt /
// completion / cacheHit / miss（miss = prompt - cacheHit 夹 0）。
// 失败必须可见——落盘失败记 L3（TOKEN 类目），不影响会话主链。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// LogCategoryToken Token 用量流水日志类别（C# "TOKEN" 同值）。
const LogCategoryToken = "TOKEN"

// tokenUsageWriteMu 写锁——同进程多会话并发追加时保证整行不撕裂（C# TokenUsageStore.WriteLock 同语义）。
var tokenUsageWriteMu sync.Mutex

// tokenUsageRecord 是 JSONL 单行结构（字段序与 C# JsonUtil.Object 一致）。
type tokenUsageRecord struct {
	// Ts 记录时刻（Unix 毫秒——文件名按本地日期派生）
	Ts int64 `json:"ts"`
	// Round 轮号（工具轮次；0 起）
	Round int64 `json:"round"`
	// Req 本轮请求号（含重试重发与空回复续传各算一次）
	Req int64 `json:"req"`
	// Prompt 本次请求输入 token（含缓存命中部分）
	Prompt int64 `json:"prompt"`
	// Completion 本次请求输出 token
	Completion int64 `json:"completion"`
	// CacheHit 本次请求缓存命中 token
	CacheHit int64 `json:"cacheHit"`
	// Miss 未命中（prompt - cacheHit 夹 0）
	Miss int64 `json:"miss"`
}

// AppendTokenUsage 追加一条用量记录——单次请求一行（三项全零 = 无用量帧，不落行）。
//
// 返回空串 = 已落盘或按契约跳过；非空 = 失败原因（调用方出声）。
func AppendTokenUsage(dir string, round, req, prompt, completion, cacheHit, nowMs int64) string {
	if dir == "" {
		return ""
	}
	if prompt <= 0 && completion <= 0 && cacheHit <= 0 {
		return ""
	}
	miss := prompt - cacheHit
	if miss < 0 {
		miss = 0
	}
	line, err := json.Marshal(tokenUsageRecord{
		Ts:         nowMs,
		Round:      round,
		Req:        req,
		Prompt:     prompt,
		Completion: completion,
		CacheHit:   cacheHit,
		Miss:       miss,
	})
	if err != nil {
		return "载荷构造失败: " + err.Error()
	}
	day := time.UnixMilli(nowMs).Local().Format("20060102")
	if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
		return "目录不可用: " + mkErr.Error()
	}
	path := filepath.Join(dir, day+".jsonl")
	tokenUsageWriteMu.Lock()
	defer tokenUsageWriteMu.Unlock()
	fh, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openErr != nil {
		return "打开失败: " + openErr.Error()
	}
	defer func() { _ = fh.Close() }()
	if _, writeErr := fh.Write(append(line, '\n')); writeErr != nil {
		return "写入失败: " + writeErr.Error()
	}
	return ""
}

// SetTokenUsageDir 注入用量流水目录解析——猫 key → 目录绝对路径（nil / 空 = 不落盘——测试环境同口径）。
func (s *Session) SetTokenUsageDir(fn func(catKey string) string) {
	s.mu.Lock()
	s.tokenUsageDir = fn
	s.mu.Unlock()
}

// appendTokenUsage 流末差分落盘（A388）——本次请求真实消耗 = 轮累计 - 请求基线；
// 无增量（请求未发出 / 无 usage 帧）不落行；负增量（基线被轮首复位扰乱）记 L2 出声后跳过，不静默。
func (s *Session) appendTokenUsage() {
	r := s.roundState()
	r.mu.Lock()
	prompt := r.usagePrompt - r.reqBasePrompt
	completion := r.usageCompletion - r.reqBaseCompletion
	cacheHit := r.usageCacheHit - r.reqBaseCacheHit
	round := r.round
	request := r.requestCount
	r.mu.Unlock()
	if prompt < 0 || completion < 0 || cacheHit < 0 {
		logAt(LogModuleSession, 2, "Token 用量增量为负，跳过落盘: cat="+s.CatKey+
			" | prompt="+strconv.FormatInt(prompt, 10)+
			" completion="+strconv.FormatInt(completion, 10)+
			" cacheHit="+strconv.FormatInt(cacheHit, 10), LogCategoryToken)
		return
	}
	if prompt == 0 && completion == 0 && cacheHit == 0 {
		return
	}
	s.mu.Lock()
	dirFn := s.tokenUsageDir
	s.mu.Unlock()
	if dirFn == nil {
		return
	}
	dir := dirFn(s.CatKey)
	if dir == "" {
		return
	}
	if fail := AppendTokenUsage(dir, round, request, prompt, completion, cacheHit, s.ViewTimestamp()); fail != "" {
		logAt(LogModuleHost, 3, "Token 用量落盘失败: "+s.CatKey+" | "+fail, LogCategoryToken)
	}
}
