package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"cathome5/host/config"
	"cathome5/host/session"
)

// snapshotViewStats 视图归一统计——fork 时出声（丢弃块数 / 保留块数）。
type snapshotViewStats struct {
	// Kept 保留块行数
	Kept int
	// DroppedOutOfRange 越界（MsgIndex >= len(messages)）丢弃块数
	DroppedOutOfRange int
	// DroppedBad 解析失败丢弃行数
	DroppedBad int
}

// normalizeSnapshotView 把快照里的视图原文按 messages 长度归一——以 messages 为真相源。
//
// 判据（顺位 2）：fork 出来的猫必须「jsonl 消息数 == 快照 messages 数」且「view 的 MsgIndex 全部可索引」。
// 历史快照的两类不一致在此一次性收敛：
//   - 视图块 MsgIndex >= len(messages)：该块属后一世代（30 s 快照与 Rebuild 并行时拍下的断裂面）→ 丢弃
//   - 视图块 MsgIndex < 0：非前文派生块（注入报告 / 轮末统计等）→ 原样保留
//
// 视图落后（缺块）不在这里补——fork 猫载入时 reconcileViewOnLoad 会按 messages 顶尾补差。
func normalizeSnapshotView(viewJSONL string, msgCount int) (string, snapshotViewStats) {
	var st snapshotViewStats
	if viewJSONL == "" {
		return "", st
	}
	var b strings.Builder
	for _, line := range strings.Split(viewJSONL, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
			st.DroppedBad++
			continue
		}
		idx := -1
		if v, ok := raw["MsgIndex"]; ok {
			var n int
			if json.Unmarshal(v, &n) == nil {
				idx = n
			}
		}
		// 前文派生块越界 → 该块所属世代比 messages 新（撕裂面），丢弃
		if idx >= 0 && idx >= msgCount {
			st.DroppedOutOfRange++
			continue
		}
		b.WriteString(trimmed)
		b.WriteByte('\n')
		st.Kept++
	}
	return b.String(), st
}

// snapshotContextChars 快照前文正文总字符数（rune 数）——与 SessionMeta.ContextChars 同口径。
func snapshotContextChars(messages []session.Message) int64 {
	total := int64(0)
	for _, msg := range messages {
		total += int64(utf8.RuneCountInString(msg.Content))
	}
	return total
}

// archiveForkFromSnapshot 从会话快照 fork 一个新猫——本地新 cat key（目录 / UI），
// 上游身份（sessionId / cacheUserID / SelfTag / 客户端 id / 会话级覆盖）用快照原值。
//
// 原快照只读不动；fork 自己继续按 30 秒拍快照（可再还原）。
func archiveForkFromSnapshot(dataRoot string, reg *catRegistry, file, name string) (string, string) {
	if reg == nil {
		return "", "多猫注册表未接线"
	}
	if file == "" || strings.ContainsAny(file, "/\\") || !strings.HasSuffix(file, ".json") || strings.HasSuffix(file, ".snapshot.json") {
		return "", "file 参数非法"
	}
	raw, err := os.ReadFile(filepath.Join(dataRoot, "sessions_ctx", file))
	if err != nil {
		return "", "快照读取失败: " + err.Error()
	}
	var snap sessionSnapshot
	if err := json.Unmarshal(config.StripBOM(raw), &snap); err != nil {
		return "", "快照解析失败: " + err.Error()
	}
	if snap.SessionID == "" {
		return "", "快照缺 sessionId"
	}
	forkID := newSessionID()
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		base := snap.DisplayName
		if base == "" {
			base = snap.Cat
		}
		displayName = base + " · fork"
	}
	// 0) 快照一致性归一——以 messages 为真相源（顺位 2）：
	//   - view.jsonl 里 MsgIndex >= len(messages) 的块属后一世代 / 已截断面 → 丢弃（否则 fork 猫视图引用不存在的前文）
	//   - 缺失块（视图落后）不在此补——载入期 reconcileViewOnLoad 会从 messages 顶尾补差
	//   - session.json 的 ContextCount / ContextChars / SessionId 覆写为快照真值（历史快照的元数据可能滞后一拍）
	normalizedView, viewStats := normalizeSnapshotView(snap.Files.ViewJSONL, len(snap.Messages))
	// 1) 正常建猫路径（占位 / 注册表 / 会话装配现成逻辑）
	if _, errText := reg.createCat(displayName, forkID); errText != "" {
		return "", errText
	}
	catDir := filepath.Join(dataRoot, "sessions", forkID)
	// 2) 用快照原文覆盖本地文件面
	var cfg config.CatCfg
	if snap.Files.CatCfg != "" {
		_ = json.Unmarshal(config.StripBOM([]byte(snap.Files.CatCfg)), &cfg)
	}
	cfg.ID = forkID
	cfg.DisplayName = displayName
	if snap.CacheUserID != "" {
		cfg.CacheKey = snap.CacheUserID
	}
	if err := config.SaveCatCfg(filepath.Join(catDir, "cat.cfg"), &cfg); err != nil {
		return "", "写 cat.cfg 失败: " + err.Error()
	}
	var sb strings.Builder
	sb.WriteString(`{"t":"meta","SessionId":` + session.JSONString(forkID) + "}\n")
	for _, m := range snap.Messages {
		sb.WriteString(session.BuildMessageLine(m) + "\n")
	}
	if err := os.WriteFile(filepath.Join(catDir, forkID+".jsonl"), []byte(sb.String()), 0o644); err != nil {
		return "", "写前文 jsonl 失败: " + err.Error()
	}
	if normalizedView != "" {
		_ = os.WriteFile(filepath.Join(catDir, forkID+".view.jsonl"), []byte(normalizedView), 0o644)
	}
	if snap.Files.SessionMeta != "" {
		var metaMap map[string]any
		if json.Unmarshal(config.StripBOM([]byte(snap.Files.SessionMeta)), &metaMap) == nil {
			metaMap["CatId"] = forkID
			metaMap["DisplayName"] = displayName
			// 元数据与快照对齐（顺位 2）——历史快照的 session.json 常常滞后一拍（ContextCount 少 1~3），
			// 直接沿用会让 fork 猫的元数据与真前文不符（归档页 / state 面读数错）。
			if snap.SessionID != "" {
				metaMap["SessionId"] = snap.SessionID
			}
			metaMap["ContextCount"] = len(snap.Messages)
			metaMap["ContextChars"] = snapshotContextChars(snap.Messages)
			if b, mErr := json.Marshal(metaMap); mErr == nil {
				_ = os.WriteFile(filepath.Join(catDir, forkID+".session.json"), b, 0o644)
			}
		}
	}
	if snap.Files.Pending != "" {
		_ = os.WriteFile(filepath.Join(dataRoot, "runtime", "pending_"+forkID+".json"), []byte(snap.Files.Pending), 0o644)
	}
	if snap.Files.PendingRound != "" {
		_ = os.WriteFile(filepath.Join(catDir, forkID+".pending-round.json"), []byte(snap.Files.PendingRound), 0o644)
	}
	// 3) 身份还原面（wiring 之后盖回原值）
	id := restoreIdentity{
		CatID:           snap.SelfTag.CatID,
		CatName:         snap.SelfTag.CatName,
		SessionID:       snap.SessionID,
		ClientID:        snap.ClientID,
		CacheUserID:     snap.CacheUserID,
		Project:         snap.SelfTag.Project,
		MountMode:       snap.SelfTag.MountMode,
		Jobs:            snap.SelfTag.Jobs,
		ModelOverride:   snap.ModelOverride,
		RunModeOverride: snap.RunModeOverride,
		APIRoleBackup:   snap.APIRoleBackup,
	}
	if b, mErr := json.Marshal(id); mErr == nil {
		_ = os.WriteFile(filepath.Join(catDir, "restore-identity.json"), b, 0o644)
	}
	// 4) 丢弃 createCat 那份读覆盖前文件的会话 → startCat 会按磁盘重新装配并起端口
	inst := reg.findCat(forkID)
	if inst == nil {
		return "", "fork 猫未登记"
	}
	if viewStats.DroppedOutOfRange > 0 || viewStats.DroppedBad > 0 {
		reg.log(1, "归档 fork 视图归一: 丢弃越界块 "+strconv.Itoa(viewStats.DroppedOutOfRange)+
			" / 坏行 "+strconv.Itoa(viewStats.DroppedBad)+"（保留 "+strconv.Itoa(viewStats.Kept)+
			" 块，前文 "+strconv.Itoa(len(snap.Messages))+" 条）", "CHAT")
	}
	reg.mu.Lock()
	inst.session = nil
	inst.wiring = nil
	inst.running = false
	reg.mu.Unlock()
	res := reg.startCat(forkID)
	if strings.HasPrefix(res, "cat.start | 未找到") || strings.Contains(res, "失败") {
		return "", "fork 启动失败: " + res
	}
	return forkID, ""
}
