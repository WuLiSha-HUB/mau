package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/host/config"
	"cathome5/host/session"
)

// writeForkTestSnapshot 写一份可 fork 的快照文件到 sessions_ctx/<cat>_<stamp>.json。
func writeForkTestSnapshot(t *testing.T, dataRoot string, snap *sessionSnapshot) string {
	t.Helper()
	dir := snapshotDir(dataRoot)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建快照目录失败: %v", err)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("快照序列化失败: %v", err)
	}
	name := snap.Cat + "_" + snapshotStamp(snap) + ".json"
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
		t.Fatalf("写快照失败: %v", err)
	}
	return name
}

// forkTestSnapshot 构造一份带本地件的快照（身份 / 本地件原值齐全）。
func forkTestSnapshot() *sessionSnapshot {
	return &sessionSnapshot{
		V: 1, SavedAt: 1798345787417, Cat: "639338960408893981", DisplayName: "Mau上工-6",
		SessionID: "639339417188948846", CreatedAt: 1798344918894,
		CacheUserID: "proj-Mau", ClientID: "cat-home5/0.36.9",
		SelfTag: session.SelfTag{
			CatID: "majordomo", CatName: "Mau上工-6", SessionID: "639339417188948846",
			Project: "Mau", MountMode: "expert", Jobs: "Mau", ClientID: "cat-home5/0.36.9",
		},
		UserID:   "proj-Mau",
		Body:     `{"model":"high"}`,
		Messages: []session.Message{{Role: 1, Content: "上工 Mau"}},
		Tools:    []session.ToolSpec{},
		Files: snapshotFiles{
			CatCfg:      `{"id":"639338960408893981","displayName":"Mau上工-6","cacheKey":"proj-Mau"}`,
			SessionMeta: `{"CatId":"639338960408893981","DisplayName":"Mau上工-6","SessionId":"639339417188948846"}`,
			ViewJSONL:   `{"RenderType":"user","Payload":"{\"text\":\"上工 Mau\"}"}` + "\n",
		},
	}
}

// TestArchiveForkFromSnapshot fork 新猫——本地新 cat key（目录 / UI），上游身份原值全保留：
// restore-identity 写原 sessionId / CatID / CatName / ClientID / cacheUserID / 项目挂载三项；
// cat.cfg 换 ID / 显示名，CacheKey 沿用快照原值；jsonl 首行 meta 用新 cat key 世代、后接原消息。
func TestArchiveForkFromSnapshot(t *testing.T) {
	reg, root := newTestCatRegistry(t)
	snap := forkTestSnapshot()
	file := writeForkTestSnapshot(t, root, snap)

	forkID, errText := archiveForkFromSnapshot(root, reg, file, "fork测试")
	if errText != "" || forkID == "" {
		t.Fatalf("fork 失败: %q", errText)
	}
	inst := reg.findCat(forkID)
	if inst == nil || !inst.running {
		t.Fatalf("fork 猫应已登记并运行: %+v", inst)
	}
	catDir := filepath.Join(root, "sessions", forkID)

	// 1) cat.cfg——新 ID / 新显示名 / CacheKey 沿用原值
	cfg, err := config.LoadCatCfg(filepath.Join(catDir, "cat.cfg"))
	if err != nil {
		t.Fatalf("读 fork cat.cfg 失败: %v", err)
	}
	if cfg.ID != forkID || cfg.DisplayName != "fork测试" {
		t.Fatalf("cat.cfg 身份不符: %+v", cfg)
	}
	if cfg.CacheKey != "proj-Mau" {
		t.Fatalf("CacheKey 应沿用快照原值: %q", cfg.CacheKey)
	}

	// 2) jsonl——首行 meta 是新 cat key 世代；后接原消息
	raw, err := os.ReadFile(filepath.Join(catDir, forkID+".jsonl"))
	if err != nil {
		t.Fatalf("读 fork jsonl 失败: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("jsonl 应 2 行（meta + 1 消息）: %d 行\n%s", len(lines), string(raw))
	}
	if !strings.Contains(lines[0], `"SessionId"`+`:`+`"`+forkID+`"`) {
		t.Fatalf("首行 meta 应为新 cat key 世代: %s", lines[0])
	}
	if !strings.Contains(lines[1], "上工 Mau") {
		t.Fatalf("消息行未保留原文: %s", lines[1])
	}

	// 3) restore-identity.json——上游身份原值
	idRaw, err := os.ReadFile(filepath.Join(catDir, "restore-identity.json"))
	if err != nil {
		t.Fatalf("restore-identity 未落盘: %v", err)
	}
	var id restoreIdentity
	if err := json.Unmarshal(idRaw, &id); err != nil {
		t.Fatalf("restore-identity 非法 JSON: %v", err)
	}
	if id.SessionID != snap.SessionID || id.CatID != snap.SelfTag.CatID || id.CatName != snap.SelfTag.CatName {
		t.Fatalf("身份三项不符: %+v", id)
	}
	if id.ClientID != snap.ClientID || id.CacheUserID != snap.CacheUserID {
		t.Fatalf("客户端 / 缓存键不符: %+v", id)
	}
	if id.Project != snap.SelfTag.Project || id.MountMode != snap.SelfTag.MountMode || id.Jobs != snap.SelfTag.Jobs {
		t.Fatalf("项目挂载三项不符: %+v", id)
	}

	// 4) session.json——CatId 换新，其余原样
	metaRaw, err := os.ReadFile(filepath.Join(catDir, forkID+".session.json"))
	if err != nil {
		t.Fatalf("session.json 未写: %v", err)
	}
	var meta map[string]any
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		t.Fatalf("session.json 非法: %v", err)
	}
	if meta["CatId"] != forkID || meta["DisplayName"] != "fork测试" {
		t.Fatalf("session.json 身份未换新: %+v", meta)
	}
	if meta["SessionId"] != snap.SessionID {
		t.Fatalf("session.json 的 SessionId 应保留原值: %+v", meta)
	}

	// 5) 原快照只读不动（fork 不删不改快照文件）
	if _, err := os.Stat(filepath.Join(snapshotDir(root), file)); err != nil {
		t.Fatalf("原快照应原样保留: %v", err)
	}
}

// TestArchiveForkFromSnapshotErrors fork 参数校验——非法文件名 / 缺失快照 / 缺 sessionId 均具名拒绝。
func TestArchiveForkFromSnapshotErrors(t *testing.T) {
	reg, root := newTestCatRegistry(t)
	if _, errText := archiveForkFromSnapshot(root, reg, "../evil.json", "x"); !strings.Contains(errText, "file 参数非法") {
		t.Fatalf("路径穿越应拒: %q", errText)
	}
	if _, errText := archiveForkFromSnapshot(root, reg, "nope.json", "x"); !strings.Contains(errText, "快照读取失败") {
		t.Fatalf("缺快照应拒: %q", errText)
	}
	snap := forkTestSnapshot()
	snap.SessionID = ""
	file := writeForkTestSnapshot(t, root, snap)
	if _, errText := archiveForkFromSnapshot(root, reg, file, "x"); !strings.Contains(errText, "缺 sessionId") {
		t.Fatalf("缺 sessionId 应拒: %q", errText)
	}
	if _, errText := archiveForkFromSnapshot(root, nil, file, "x"); !strings.Contains(errText, "未接线") {
		t.Fatalf("注册表未接线应拒: %q", errText)
	}
}
