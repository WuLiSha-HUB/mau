package session

// 会话图片固化缓存（A451）——图片首次进入前文时把源图字节复制到会话目录 images/（内容寻址），
// 前文引用改指副本：源图此后被覆盖重写，前文展开出的 base64 也不再变化（LLM 前缀缓存稳定）。
// 生命周期随会话——session.new（Rebuild）删除整个目录；不进旧会话归档。
//
// 契约对齐 C# CatHome4.Core/SessionImageCache.cs。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// sessionImagesDirName 缓存子目录名——会话目录下（与 <id>.jsonl 同级）。
const sessionImagesDirName = "images"

// sessionImageHashPrefix 哈希前缀长度——sha256 前 16 位十六进制（与 chat-images 缓存区同口径）。
const sessionImageHashPrefix = 16

// SessionDirectory 会话目录——会话级附属物落点根（图片固化缓存）；未持 store 时为空串。
func (s *Session) SessionDirectory() string {
	if s.Store == nil {
		return ""
	}
	path := s.Store.Path()
	if path == "" {
		return ""
	}
	return filepath.Dir(path)
}

// MaterializeSessionImages 固化一组图片引用——返回改写后的 ImagesJSON（逐条：本地绝对路径 → 副本路径；
// http(s) URL / 空串 / 源图不可读原样保留）。幂等：副本已存在（同内容同哈希）直接复用，不重复写；
// 已在缓存目录内的引用原样返回。sessionDir 空 = 不固化，原样返回。
func MaterializeSessionImages(imagesJSON, sessionDir string) string {
	if imagesJSON == "" || sessionDir == "" {
		return imagesJSON
	}
	cacheDir := filepath.Join(sessionDir, sessionImagesDirName)
	var raw []json.RawMessage
	if err := json.Unmarshal([]byte(imagesJSON), &raw); err != nil {
		return imagesJSON
	}
	paths := make([]string, len(raw))
	for i := range raw {
		var value string
		if err := json.Unmarshal(raw[i], &value); err == nil {
			paths[i] = value
		}
	}
	changed := false
	for i := range paths {
		rewritten := materializeSessionImage(paths[i], cacheDir)
		if rewritten != paths[i] {
			paths[i] = rewritten
			changed = true
		}
	}
	if !changed {
		return imagesJSON
	}
	return buildImagesJSON(paths)
}

// ClearSessionImages 清空会话图片缓存——session.new（Rebuild）时调用。
func ClearSessionImages(sessionDir string) {
	if sessionDir == "" {
		return
	}
	cacheDir := filepath.Join(sessionDir, sessionImagesDirName)
	info, err := os.Stat(cacheDir)
	if err != nil || !info.IsDir() {
		return
	}
	if err := os.RemoveAll(cacheDir); err != nil {
		logAt(LogModuleSession, 2, "会话图片缓存清理失败: "+cacheDir+" | "+err.Error(), imageInjectCategory)
		return
	}
	logAt(LogModuleSession, 1, "会话图片缓存已清空: "+cacheDir, imageInjectCategory)
}

// materializeSessionImage 单图固化——返回副本路径；不满足固化条件（URL / 空 / 已在缓存目录内 /
// 源图不可读）原样返回（失败可见归展开面，不静默改写引用）。
func materializeSessionImage(path, cacheDir string) string {
	if path == "" {
		return path
	}
	lower := strings.ToLower(path)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return path
	}
	if isUnderDirectory(path, cacheDir) {
		return path
	}
	data, err := os.ReadFile(path)
	if err != nil {
		// 源图不在 / 读不到——原样保留，让展开面报 IMAGE_NOT_FOUND（失败可见）
		return path
	}
	digest := sha256.Sum256(data)
	dest := filepath.Join(cacheDir, hex.EncodeToString(digest[:sessionImageHashPrefix/2])+strings.ToLower(filepath.Ext(path)))
	if _, statErr := os.Stat(dest); statErr == nil {
		return dest
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		logAt(LogModuleSession, 2, "图片固化目录创建失败（原引用保留）: "+err.Error(), imageInjectCategory)
		return path
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		logAt(LogModuleSession, 2, "图片固化写入失败（原引用保留）: "+dest+" | "+err.Error(), imageInjectCategory)
		return path
	}
	return dest
}

// isUnderDirectory 路径是否落在指定目录内——带分隔符边界（兄弟目录不误判）。
func isUnderDirectory(path, dir string) bool {
	full, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	root = root + string(filepath.Separator)
	return strings.HasPrefix(strings.ToLower(full), strings.ToLower(root))
}
