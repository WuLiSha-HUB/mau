package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"cathome5/host/config"
	"cathome5/host/session"
)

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
	if snap.Files.ViewJSONL != "" {
		_ = os.WriteFile(filepath.Join(catDir, forkID+".view.jsonl"), []byte(snap.Files.ViewJSONL), 0o644)
	}
	if snap.Files.SessionMeta != "" {
		var metaMap map[string]any
		if json.Unmarshal(config.StripBOM([]byte(snap.Files.SessionMeta)), &metaMap) == nil {
			metaMap["CatId"] = forkID
			metaMap["DisplayName"] = displayName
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
