package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cathome5/host/llm"
	"cathome5/host/session"
)

// sessionSnapshot 会话快照 v1——后台 30 秒一次的备份落点（纯备份路径，不改 session.new 语义）。
//
// 内容 = 下一次发往 LLM 的原始请求体（预算降级前）+ 上游身份原值 + 本地件原文。
// 落点：<dataRoot>/sessions_ctx/<cat>_<sessionId>.snapshot.json（一会话一份，覆盖式更新）。
type sessionSnapshot struct {
	// V 快照格式版本
	V int `json:"v"`
	// SavedAt 快照落盘时刻（Unix 毫秒）
	SavedAt int64 `json:"savedAt"`
	// Cat 猫 key（本地）
	Cat string `json:"cat"`
	// DisplayName 显示名（本地）
	DisplayName string `json:"displayName"`
	// SessionID 会话世代 ID（19 位 ticks——还原后必须原样）
	SessionID string `json:"sessionId"`
	// CreatedAt 会话创建时刻（Unix 毫秒）
	CreatedAt int64 `json:"createdAt"`
	// CacheUserID 缓存隔离键（user_id / x-opencode-session 原值）
	CacheUserID string `json:"cacheUserId"`
	// ClientID x-client-id 原值（cat-home5/<version>）
	ClientID string `json:"clientId"`
	// SelfTag 入站自报身份全字段（上游看到的猫身份）
	SelfTag session.SelfTag `json:"selfTag"`
	// APIRoleBackup 端点角色（true = 备用）
	APIRoleBackup bool `json:"apiRoleBackup"`
	// ModelOverride 会话级临时模型
	ModelOverride string `json:"modelOverride"`
	// RunModeOverride 会话级运行模式选定
	RunModeOverride string `json:"runModeOverride"`
	// Params 请求参数（model / maxTokens / thinking / reasoningEffort）
	Params llm.Params `json:"params"`
	// UserID 请求体 user_id 原值
	UserID string `json:"userId"`
	// Body 完整请求体原文字节（llm.BuildChatRequestBody 产物）
	Body string `json:"body"`
	// Messages 前文全量消息（全字段，含 CreatedAt）
	Messages []session.Message `json:"messages"`
	// Tools 工具声明面全量（ToolSpec）
	Tools []session.ToolSpec `json:"tools"`
	// Files 本地件原文（cat.cfg / session.json / view.jsonl / pending / pending-round）
	Files snapshotFiles `json:"files"`
}

// snapshotFiles 本地件原文（还原器直接写回）。
type snapshotFiles struct {
	// CatCfg cat.cfg 原文
	CatCfg string `json:"catCfg"`
	// SessionMeta <cat>.session.json 原文
	SessionMeta string `json:"sessionMeta"`
	// ViewJSONL <cat>.view.jsonl 原文
	ViewJSONL string `json:"viewJsonl"`
	// Pending runtime/pending_<cat>.json 原文
	Pending string `json:"pending"`
	// PendingRound <cat>.pending-round.json 原文
	PendingRound string `json:"pendingRound"`
}

// snapshotDir 快照目录——与完整前文留档同根（sessions_ctx）。
func snapshotDir(dataRoot string) string {
	return filepath.Join(dataRoot, "sessions_ctx")
}

// snapshotStamp 快照文件名时戳——会话创建时刻（yyyyMMdd_HHmmss；沿用完整前文留档的文件名样式）。
func snapshotStamp(snap *sessionSnapshot) string {
	ms := snap.CreatedAt
	if ms <= 0 {
		ms = snap.SavedAt
	}
	return time.UnixMilli(ms).Format("20060102_150405")
}

// snapshotPath 快照文件路径——<cat>_<yyyyMMdd_HHmmss>.json（一会话一份，覆盖式）。
func snapshotPath(dataRoot, catKey, stamp string) string {
	return filepath.Join(snapshotDir(dataRoot), catKey+"_"+stamp+".json")
}

// legacySnapshotPath 旧命名（<cat>_<sessionId>.snapshot.json）——写新名时顺手清掉。
func legacySnapshotPath(dataRoot, catKey, sessionID string) string {
	return filepath.Join(snapshotDir(dataRoot), catKey+"_"+sessionID+".snapshot.json")
}

// readFileIfExists 读文本原文（缺失返回空串）。
func readFileIfExists(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}

// buildSessionSnapshot 构建一只猫当前会话的快照（无会话 / 无客户端返回 nil）。
func buildSessionSnapshot(dataRoot string, inst *catInstance) *sessionSnapshot {
	if inst == nil || inst.session == nil || inst.wiring == nil || inst.wiring.Client == nil {
		return nil
	}
	sess := inst.session
	tag := sess.SelfTag()
	params := inst.wiring.Client.Params()
	msgs := sess.Context.Messages()
	tools := sess.ToolSpecs()
	uid := sess.CacheUserID()
	body := llm.BuildChatRequestBody(msgs, tools, params, uid)
	catDir := filepath.Join(dataRoot, "sessions", inst.id)
	return &sessionSnapshot{
		V:               1,
		SavedAt:         time.Now().UnixMilli(),
		Cat:             inst.id,
		DisplayName:     sess.DisplayName,
		SessionID:       sess.SessionInstanceID(),
		CreatedAt:       sess.SessionCreatedAt(),
		CacheUserID:     uid,
		ClientID:        tag.ClientID,
		SelfTag:         tag,
		APIRoleBackup:   sess.APIRoleBackup(),
		ModelOverride:   sess.ModelOverride(),
		RunModeOverride: sess.RunModeOverride(),
		Params:          params,
		UserID:          uid,
		Body:            body,
		Messages:        msgs,
		Tools:           tools,
		Files: snapshotFiles{
			CatCfg:       readFileIfExists(filepath.Join(catDir, "cat.cfg")),
			SessionMeta:  readFileIfExists(filepath.Join(catDir, inst.id+".session.json")),
			ViewJSONL:    readFileIfExists(filepath.Join(catDir, inst.id+".view.jsonl")),
			Pending:      readFileIfExists(filepath.Join(dataRoot, "runtime", "pending_"+inst.id+".json")),
			PendingRound: readFileIfExists(filepath.Join(catDir, inst.id+".pending-round.json")),
		},
	}
}

// snapshotHashes 上次落盘的快照内容哈希（内容不变不重写——30 秒一拍零写盘）。
var (
	snapshotHashMu sync.Mutex
	snapshotHashes = map[string]string{}
)

// writeSnapshot 落盘一次快照——内容哈希不变则零写入；原子写（临时文件 + 改名）。
func writeSnapshot(dataRoot string, snap *sessionSnapshot) (string, bool) {
	if snap == nil {
		return "", false
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	path := snapshotPath(dataRoot, snap.Cat, snapshotStamp(snap))
	snapshotHashMu.Lock()
	prev := snapshotHashes[path]
	snapshotHashMu.Unlock()
	if prev == hash {
		return path, false
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", false
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return "", false
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", false
	}
	// 旧命名（<cat>_<sessionId>.snapshot.json）清理——目录里只留 <cat>_<时戳>.json
	_ = os.Remove(legacySnapshotPath(dataRoot, snap.Cat, snap.SessionID))
	snapshotHashMu.Lock()
	snapshotHashes[path] = hash
	snapshotHashMu.Unlock()
	return path, true
}

// snapshotSigMu / snapshotSigs 变更指纹——无变化的会话不重复构建快照（0 拷贝）。
var (
	snapshotSigMu sync.Mutex
	snapshotSigs  = map[string]string{}
)

// snapshotFileSig 文件指纹（mtime/大小；缺失 = 「-」）。
func snapshotFileSig(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "-"
	}
	return fmt.Sprintf("%d/%d", st.ModTime().UnixNano(), st.Size())
}

// snapshotSignature 便宜指纹——会话状态 + 本地件 mtime，不构建大 JSON。
func snapshotSignature(dataRoot string, inst *catInstance) string {
	sess := inst.session
	tag := sess.SelfTag()
	catDir := filepath.Join(dataRoot, "sessions", inst.id)
	return fmt.Sprintf("%s|%d|%d|%d|%d|%v|%s|%s|%s|%v|%s|%s|%s|%s|%s",
		sess.SessionInstanceID(), sess.SessionCreatedAt(),
		sess.Context.Count(), sess.Context.Chars(), len(sess.ToolSpecs()),
		tag, sess.CacheUserID(), sess.ModelOverride(), sess.RunModeOverride(), sess.APIRoleBackup(),
		snapshotFileSig(filepath.Join(catDir, "cat.cfg")),
		snapshotFileSig(filepath.Join(catDir, inst.id+".session.json")),
		snapshotFileSig(filepath.Join(catDir, inst.id+".view.jsonl")),
		snapshotFileSig(filepath.Join(dataRoot, "runtime", "pending_"+inst.id+".json")),
		snapshotFileSig(filepath.Join(catDir, inst.id+".pending-round.json")),
	)
}

// archiveEventPayload 归档 SSE 事件载荷——新快照落盘后经 /api/v1/stream 的 archive
// 话题推送；管理面板归档页据此自动刷新列表（不手点刷新）。
func archiveEventPayload(file, cat string, savedAt int64) string {
	raw, err := json.Marshal(struct {
		File    string `json:"file"`
		Cat     string `json:"cat"`
		SavedAt int64  `json:"savedAt"`
	}{File: file, Cat: cat, SavedAt: savedAt})
	if err != nil {
		return `{}`
	}
	return string(raw)
}

// sweepSnapshots 全部猫各落一次快照（main ticker 每 300 拍 ≈ 30 秒调用一次）。
//
// 无变化的会话直接跳过（指纹相同不构建 / 不写盘）；有变化才构建。
// onSaved 在真正写盘后逐份回调（用于 SSE 推送新归档；nil = 不推）。
func sweepSnapshots(dataRoot string, entries []*catInstance, onSaved func(file, cat string, savedAt int64)) {
	for _, inst := range entries {
		if inst == nil || inst.session == nil || inst.wiring == nil || inst.wiring.Client == nil {
			continue
		}
		sig := snapshotSignature(dataRoot, inst)
		snapshotSigMu.Lock()
		prev := snapshotSigs[inst.id]
		snapshotSigMu.Unlock()
		if prev == sig {
			continue
		}
		snap := buildSessionSnapshot(dataRoot, inst)
		if snap == nil {
			continue
		}
		path, wrote := writeSnapshot(dataRoot, snap)
		if wrote && onSaved != nil {
			onSaved(filepath.Base(path), snap.Cat, snap.SavedAt)
		}
		snapshotSigMu.Lock()
		snapshotSigs[inst.id] = sig
		snapshotSigMu.Unlock()
	}
}
