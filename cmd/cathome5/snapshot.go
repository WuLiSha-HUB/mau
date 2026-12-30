package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

// snapshotPathPathMu / snapshotPathCache 世代 → 快照路径（懒定名缓存——同一世代恒覆盖同一份文件）。
var (
	snapshotPathMu    sync.Mutex
	snapshotPathCache = map[string]string{}
)

// snapshotPathKey 世代键——同猫同世代（sessionId）恒定。
func snapshotPathKey(cat, sessionID string) string { return cat + "|" + sessionID }

// snapshotFileSessionID 读快照文件头部的 sessionId（只读前 8 KB——大快照不整读）。
func snapshotFileSessionID(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	var head struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(buf[:n], &head); err == nil {
		return head.SessionID
	}
	// 头部被截断（字段过长）→ 退回最小提取，不解析整份
	const marker = `"sessionId":"`
	s := string(buf[:n])
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	rest := s[i+len(marker):]
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		return rest[:j]
	}
	return ""
}

// resolveSnapshotPath 决定本次落盘路径——同秒两个世代不互相覆盖。
//
// 命名规则照旧（<cat>_<stamp>.json，stamp 取会话创建时刻）；文件已被**别的世代**占用时加 _N 后缀
// （同 fullctx.ensurePath 的去重口径）。定名结果按世代缓存，30 s 重复扫描仍覆盖同一份。
func resolveSnapshotPath(dataRoot string, snap *sessionSnapshot) string {
	base := snapshotPath(dataRoot, snap.Cat, snapshotStamp(snap))
	key := snapshotPathKey(snap.Cat, snap.SessionID)
	snapshotPathMu.Lock()
	defer snapshotPathMu.Unlock()
	if cached := snapshotPathCache[key]; cached != "" {
		return cached
	}
	path := base
	for seq := 2; ; seq++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		if owner := snapshotFileSessionID(path); owner == "" || owner == snap.SessionID {
			// 空文件 / 同世代 → 沿用（覆盖自己的档，不新增）
			break
		}
		path = strings.TrimSuffix(base, ".json") + "_" + strconv.Itoa(seq) + ".json"
	}
	snapshotPathCache[key] = path
	return path
}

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
	path := resolveSnapshotPath(dataRoot, snap)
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

// snapshotArchiveMu / snapshotArchived 世代归档标记——cat key → 已归档的会话世代 ID。
//
// 语义（用户口径）：点新会话 = 该世代终点 → 强制走一次终态快照 → 此后 30 s 扫描对该世代零动作。
// 新世代 ID 不同 → 扫描自动恢复（不需要清表）。
var (
	snapshotArchiveMu sync.Mutex
	snapshotArchived  = map[string]string{}
)

// snapshotRebuildMu / snapshotRebuilding 重建中标记——cat key → true。
//
// Rebuild 第 5 步 ResetStats 已换新 sessionID、第 11 步才 ClearView：这段窗口里「新世代 ID + 旧视图」
// 会被扫描当成新世代拍下来。标记让扫描在整个重建期间对该猫零动作（不靠长时间持锁挡住主 ticker）。
var (
	snapshotRebuildMu  sync.Mutex
	snapshotRebuilding = map[string]bool{}
)

// markGenerationRebuilding 置 / 清「该猫正在重建」标记。
func markGenerationRebuilding(catKey string, on bool) {
	if catKey == "" {
		return
	}
	snapshotRebuildMu.Lock()
	if on {
		snapshotRebuilding[catKey] = true
	} else {
		delete(snapshotRebuilding, catKey)
	}
	snapshotRebuildMu.Unlock()
}

// generationRebuilding 该猫是否正在重建（重建期间扫描零动作）。
func generationRebuilding(catKey string) bool {
	if catKey == "" {
		return false
	}
	snapshotRebuildMu.Lock()
	defer snapshotRebuildMu.Unlock()
	return snapshotRebuilding[catKey]
}

// snapshotCatMuMu / snapshotCatMu 每猫快照构建锁——同一猫的「30 s 扫描」与「终态拍」互斥。
//
// 无锁时 Rebuild（HTTP goroutine）与扫描（主 ticker）并行 → messages 新 + view.jsonl 旧的撕裂快照。
var (
	snapshotCatMuMu sync.Mutex
	snapshotCatMu   = map[string]*sync.Mutex{}
)

// snapshotCatLock 取某猫的快照构建锁（懒建；同猫恒定同一把）。
func snapshotCatLock(catKey string) *sync.Mutex {
	snapshotCatMuMu.Lock()
	defer snapshotCatMuMu.Unlock()
	mu, ok := snapshotCatMu[catKey]
	if !ok {
		mu = &sync.Mutex{}
		snapshotCatMu[catKey] = mu
	}
	return mu
}

// snapshotGenerationArchived 该会话世代是否已归档（已归档 = 扫描零动作）。
func snapshotGenerationArchived(catKey, sessionID string) bool {
	if catKey == "" || sessionID == "" {
		return false
	}
	snapshotArchiveMu.Lock()
	defer snapshotArchiveMu.Unlock()
	return snapshotArchived[catKey] == sessionID
}

// markSnapshotGenerationArchived 标记世代已归档（同猫只留最新一条）。
func markSnapshotGenerationArchived(catKey, sessionID string) {
	if catKey == "" || sessionID == "" {
		return
	}
	snapshotArchiveMu.Lock()
	snapshotArchived[catKey] = sessionID
	snapshotArchiveMu.Unlock()
}

// snapshotReady 快照可达性判据——扫描与终态拍共用（两处判定必须同源，否则会出现「扫得到但归档不到」）。
func snapshotReady(inst *catInstance) bool {
	return inst != nil && inst.session != nil && inst.wiring != nil && inst.wiring.Client != nil
}

// finalizeGenerationSnapshot 世代终态存档——session.new 之前对旧世代走一次快照，并标记该世代已归档。
//
// 返回 (快照路径, 落盘时刻, 是否真的写盘)。构建 / 落盘与扫描同源（buildSessionSnapshot + writeSnapshot），
// 与扫描的差别：① 不走「指纹相同跳过」（终态档不该被省写优化吃掉，仍按内容哈希零写盘）
// ② 与扫描共用每猫构建锁 → 不再产出撕裂快照（messages 新 + view.jsonl 旧）。
//
// 本函数自行取锁；要「加上重建一起持锁」用 finalizeGenerationSnapshotLocked（调用方持锁）。
func finalizeGenerationSnapshot(dataRoot string, inst *catInstance) (string, int64, bool) {
	if !snapshotReady(inst) {
		return "", 0, false
	}
	lock := snapshotCatLock(inst.id)
	lock.Lock()
	defer lock.Unlock()
	return finalizeGenerationSnapshotLocked(dataRoot, inst)
}

// finalizeGenerationSnapshotLocked 世代终态存档（调用方已持该猫构建锁）。
//
// 顺序是「先标记后拍」：标记必须先于释放锁，否则扫描会在 Rebuild 清前文期间插进来拍出撕裂档。
// 写盘失败时旧世代仍标记为已归档——内容不丢（.txt / .md 两路在 Rebuild 内落盘），只是没有 .json。
func finalizeGenerationSnapshotLocked(dataRoot string, inst *catInstance) (string, int64, bool) {
	if !snapshotReady(inst) {
		return "", 0, false
	}
	markSnapshotGenerationArchived(inst.id, inst.session.SessionInstanceID())
	sig := snapshotSignature(dataRoot, inst)
	snap := buildSessionSnapshot(dataRoot, inst)
	if snap == nil {
		return "", 0, false
	}
	path, wrote := writeSnapshot(dataRoot, snap)
	snapshotSigMu.Lock()
	snapshotSigs[inst.id] = sig
	snapshotSigMu.Unlock()
	return path, snap.SavedAt, wrote
}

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
		if !snapshotReady(inst) {
			continue
		}
		// 世代已归档（session.new 已走终态存档）或正在重建 → 本世代零动作，避免与重建并行
		if generationRebuilding(inst.id) || snapshotGenerationArchived(inst.id, inst.session.SessionInstanceID()) {
			continue
		}
		// 每猫构建锁——与 finalizeGenerationSnapshot / Rebuild 互斥：扫描期间不会有 Rebuild 插进来把
		// messages 与 view.jsonl 拆成两代（撕裂签名的成因），反之亦然。
		// TryLock：抢不到就本轮跳过——不阻塞主 ticker（Rebuild 在 HTTP goroutine 里持锁时整轮不得停）。
		lock := snapshotCatLock(inst.id)
		if !lock.TryLock() {
			continue
		}
		if generationRebuilding(inst.id) || snapshotGenerationArchived(inst.id, inst.session.SessionInstanceID()) {
			// 等锁期间该猫进入重建（或该世代被归档）→ 本轮不再拍
			lock.Unlock()
			continue
		}
		sig := snapshotSignature(dataRoot, inst)
		snapshotSigMu.Lock()
		prev := snapshotSigs[inst.id]
		snapshotSigMu.Unlock()
		if prev == sig {
			lock.Unlock()
			continue
		}
		snap := buildSessionSnapshot(dataRoot, inst)
		if snap == nil {
			lock.Unlock()
			continue
		}
		path, wrote := writeSnapshot(dataRoot, snap)
		snapshotSigMu.Lock()
		snapshotSigs[inst.id] = sig
		snapshotSigMu.Unlock()
		lock.Unlock()
		if wrote && onSaved != nil {
			onSaved(filepath.Base(path), snap.Cat, snap.SavedAt)
		}
	}
}
