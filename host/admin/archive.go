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
	// Tools 工具声明条数
	Tools int `json:"tools"`
	// Bytes 快照文件字节
	Bytes int64 `json:"bytes"`
}

// archiveListToken 列表解包——只读需要的字段。
type archiveListToken struct {
	Cat         string            `json:"cat"`
	DisplayName string            `json:"displayName"`
	SessionID   string            `json:"sessionId"`
	SavedAt     int64             `json:"savedAt"`
	CreatedAt   int64             `json:"createdAt"`
	Messages    []json.RawMessage `json:"messages"`
	Tools       []json.RawMessage `json:"tools"`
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
		items = append(items, archiveItem{
			File:        e.Name(),
			Cat:         tok.Cat,
			DisplayName: tok.DisplayName,
			SessionID:   tok.SessionID,
			SavedAt:     tok.SavedAt,
			CreatedAt:   tok.CreatedAt,
			Messages:    len(tok.Messages),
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
