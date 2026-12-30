package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cathome5/host/config"
)

// archiveItem 归档列表一行（摘要——快照全文走 detail）。
type archiveItem struct {
	// File 快照文件名（sessions_ctx 下裸名）
	File string `json:"file"`
	// Cat 猫 key
	Cat string `json:"cat"`
	// DisplayName 显示名
	DisplayName string `json:"displayName"`
	// SessionID 会话世代 ID
	SessionID string `json:"sessionId"`
	// SavedAt 快照落盘时刻（Unix 毫秒）
	SavedAt int64 `json:"savedAt"`
	// CreatedAt 会话创建时刻
	CreatedAt int64 `json:"createdAt"`
	// Messages 前文消息条数
	Messages int `json:"messages"`
	// Requests 本回合向 LLM 的调用次数（同「消息序列(调用)」头行「请求（向 LLM 的调用）N 次」）
	Requests int `json:"requests"`
	// RoundStart 本回合起点消息索引（-1 = 未识别到本回合，前端据此显示「—」而非 0）
	RoundStart int `json:"roundStart"`
	// Tools 工具声明条数
	Tools int `json:"tools"`
	// Bytes 快照文件字节
	Bytes int64 `json:"bytes"`
}

// archiveListMessage 列表解包用的最小消息字段（只计调用次数 + 起点同代校验）。
type archiveListMessage struct {
	// Role 消息角色（0 system / 1 user / 2 assistant / 3 tool）
	Role int `json:"Role"`
	// Content 消息正文（只用于回落判 [systemauto]）
	Content string `json:"Content"`
	// CreatedAt 该消息落前文时刻（Unix 毫秒）——与 view 块 Timestamp 对齐即「视图与 messages 同代」
	CreatedAt int64 `json:"CreatedAt"`
}

// archiveViewAnchorTS 视图块的同代校验容差（毫秒）——同一 msg 的视图块时戳与消息 CreatedAt
// 由两个落盘点各取一次 time.Now()，正常差在 1 ms 内；历史批量重排场景实测 ≤2 ms。
const archiveViewAnchorTS int64 = 2000

// archiveListToken 列表解包——只读需要的字段。
type archiveListToken struct {
	Cat         string               `json:"cat"`
	DisplayName string               `json:"displayName"`
	SessionID   string               `json:"sessionId"`
	SavedAt     int64                `json:"savedAt"`
	CreatedAt   int64                `json:"createdAt"`
	Messages    []archiveListMessage `json:"messages"`
	Tools       []json.RawMessage    `json:"tools"`
	Files       struct {
		// ViewJSONL <cat>.view.jsonl 原文（本回合起点口径）
		ViewJSONL string `json:"viewJsonl"`
	} `json:"files"`
}

// archiveRoundStart 本回合起点消息索引——view.jsonl 末条 RenderType=user 的 MsgIndex
// （同会话页「本轮」过滤口径）；回落末条非 [systemauto] 的 Role=1 → 末条 Role=1 → **-1**。
//
// -1 = 本快照里识别不到「本回合」（新会话只有 system / 视图与 messages 不同代）——
// 调用面必须按「无本回合」处理（requests = 0），不得回落 0 把全快照算成本回合。
func archiveRoundStart(viewJSONL string, msgs []archiveListMessage) int {
	best := -1
	for _, line := range strings.Split(viewJSONL, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var o struct {
			RenderType string `json:"RenderType"`
			MsgIndex   *int   `json:"MsgIndex"`
			Timestamp  int64  `json:"Timestamp"`
		}
		if json.Unmarshal([]byte(line), &o) != nil {
			continue
		}
		if o.RenderType != "user" || o.MsgIndex == nil {
			continue
		}
		mi := *o.MsgIndex
		if mi < 0 || mi >= len(msgs) {
			continue
		}
		// 同代校验：索引可索引 ≠ 指向同一条消息（世代错位时索引相同、内容不同）。
		// 视图块的 Timestamp 与消息 CreatedAt 同源同时刻——两者对不上即「视图块属另一世代」，不采信。
		if !archiveAnchorSameBeat(o.Timestamp, msgs[mi].CreatedAt) {
			continue
		}
		best = mi
	}
	if best >= 0 {
		return best
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != 1 || strings.HasPrefix(msgs[i].Content, "[systemauto]") {
			continue
		}
		return i
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == 1 {
			return i
		}
	}
	return -1
}

// archiveAnchorSameBeat 视图块与消息是否同一拍（同代）——任一侧缺时戳时按「不可验证」处理：
// 视图块缺 Timestamp → 不采信（宁可走 messages 回落链，也不拿错位索引当起点）；
// 消息缺 CreatedAt → 采信（旧档 CreatedAt 恒有值，缺的是异常面，不因它把可用视图全丢掉）。
func archiveAnchorSameBeat(viewTS, msgCreated int64) bool {
	if viewTS <= 0 {
		return false
	}
	if msgCreated <= 0 {
		return true
	}
	d := viewTS - msgCreated
	if d < 0 {
		d = -d
	}
	return d <= archiveViewAnchorTS
}

// archiveRequestCount 本回合向 LLM 的调用次数——一条 assistant 消息 = 一次上游 request。
//
// from < 0（无本回合）→ 0：不得把全快照的 assistant 计入本回合。
func archiveRequestCount(msgs []archiveListMessage, from int) int {
	if from < 0 {
		return 0
	}
	n := 0
	for i := from; i < len(msgs); i++ {
		if msgs[i].Role == 2 {
			n++
		}
	}
	return n
}

// handleArchiveList 列出 sessions_ctx 下的会话快照（savedAt 降序）。
func (d *Deps) handleArchiveList(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(d.DataRoot, "sessions_ctx")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		writeJSON(w, map[string]any{"ok": false, "error": "快照目录读取失败: " + err.Error()})
		return
	}
	items := make([]archiveItem, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || strings.HasSuffix(e.Name(), ".snapshot.json") {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(dir, e.Name()))
		if readErr != nil {
			continue
		}
		var tok archiveListToken
		if json.Unmarshal(config.StripBOM(raw), &tok) != nil {
			continue
		}
		start := archiveRoundStart(tok.Files.ViewJSONL, tok.Messages)
		items = append(items, archiveItem{
			File:        e.Name(),
			Cat:         tok.Cat,
			DisplayName: tok.DisplayName,
			SessionID:   tok.SessionID,
			SavedAt:     tok.SavedAt,
			CreatedAt:   tok.CreatedAt,
			Messages:    len(tok.Messages),
			Requests:    archiveRequestCount(tok.Messages, start),
			RoundStart:  start,
			Tools:       len(tok.Tools),
			Bytes:       int64(len(raw)),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].SavedAt > items[j].SavedAt })
	writeJSON(w, map[string]any{"ok": true, "items": items, "count": len(items)})
}

// handleArchiveDetail 读一份会话快照全文。
func (d *Deps) handleArchiveDetail(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("file")
	if name == "" || strings.ContainsAny(name, "/\\") || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".snapshot.json") {
		writeJSON(w, map[string]any{"ok": false, "error": "file 参数非法"})
		return
	}
	raw, err := os.ReadFile(filepath.Join(d.DataRoot, "sessions_ctx", name))
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": "快照不存在: " + name})
		return
	}
	body := config.StripBOM(raw)
	if !json.Valid(body) {
		writeJSON(w, map[string]any{"ok": false, "error": "快照不是合法 JSON: " + name})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// handleArchiveFork 从快照 fork 一个新猫（上游身份原样）。
func (d *Deps) handleArchiveFork(w http.ResponseWriter, r *http.Request) {
	if d.ArchiveFork == nil {
		writeJSON(w, map[string]any{"ok": false, "error": "fork 未接线"})
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var req struct {
		File string `json:"file"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.File) == "" {
		writeJSON(w, map[string]any{"ok": false, "error": "请求体需 {\"file\":\"…\",\"name\":\"…\"}"})
		return
	}
	key, errText := d.ArchiveFork(req.File, req.Name)
	if errText != "" {
		writeJSON(w, map[string]any{"ok": false, "error": errText})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "cat": key})
}
