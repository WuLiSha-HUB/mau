package admin

// 对话路径定位（A459 图片查看器「定位」按钮用）——POST /api/v1/paths/reveal。
// 重校验：受控根归属 + 存在性——前端标注结果不作授权依据（不可信输入）。
// 只定位不执行（不运行目标文件）。状态码：200 已定位 / 400 参数非法 / 403 根外 / 404 不存在 / 501 平台不支持。
// 契约对齐 C# AdminService.Paths.cs（HandlePathsReveal）。

import (
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strings"
)

// revealResponse 是定位成功回执。
type revealResponse struct {
	// OK 恒 true
	OK bool `json:"ok"`
	// Path 定位到的绝对路径
	Path string `json:"path"`
}

// handlePathsReveal 服务 POST /api/v1/paths/reveal（body: {"path":"…"}）。
func (d *Deps) handlePathsReveal(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeCodeStatus(w, http.StatusBadRequest, "BAD_ARGS")
		return
	}
	path := strings.TrimSpace(fieldString(fields, "path"))
	if path == "" {
		writeCodeStatus(w, http.StatusBadRequest, "BAD_ARGS")
		return
	}
	if d.Workspace == nil {
		d.log(2, "路径定位失败：工作区配置不可用")
		writeCodeStatus(w, http.StatusInternalServerError, "NO_WORKSPACE")
		return
	}
	full, resolved := d.resolveInsideRoots(path)
	if !resolved {
		d.log(1, "路径定位拒绝（根外）："+path)
		writeCodeStatus(w, http.StatusForbidden, "OUT_OF_ROOT")
		return
	}
	if _, err := os.Stat(full); err != nil {
		writeCodeStatus(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	if !d.revealPath(full) {
		writeCodeStatus(w, http.StatusNotImplemented, "REVEAL_UNSUPPORTED")
		return
	}
	d.log(1, "路径定位："+full)
	writeJSON(w, revealResponse{OK: true, Path: full})
}

// writeCodeStatus 带 HTTP 状态码的失败回执（{ok:false,code}）。
func writeCodeStatus(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	payload, _ := json.Marshal(map[string]any{"ok": false, "code": code})
	_, _ = w.Write(payload)
}

// revealPath 在文件管理器中定位（只定位不执行）——RevealPath 钩子可替换（测试不弹窗）。
func (d *Deps) revealPath(full string) bool {
	info, err := os.Stat(full)
	if err != nil {
		return false
	}
	if d.RevealPath != nil {
		return d.RevealPath(full) == nil
	}
	if runtime.GOOS != "windows" {
		return false
	}
	if err := revealInExplorer(full, info.IsDir()); err != nil {
		d.log(2, "定位路径失败："+full+" | "+err.Error())
		return false
	}
	return true
}
