package main

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"cathome5/host/config"
	"cathome5/host/inject"
	"cathome5/host/session"
)

// 注入面实时刷新（ccbp:Base / Base_e 规矩层）——
//
// 判据只认「确实进了前文」的文件：上一次注入面构建里 Status=ok 且落在 Base / Base_e 两棵树内的那些；
// 未进前文（不在该猫注入清单 / missing）的文件改了不触发；其它树（L2 / L3 / Project 等）也不在监视面。
// 变了 → 重算注入面（buildInjectSurfaceEx）→ 与当前 system 比对，不同才替换（丢前缀缓存只在这一刻）。

// injectWatchDirs 受监视的两棵目录名（ccbp 根下）。
var injectWatchDirs = []string{"Base", "Base_e"}

// injectWatchEntry 一只猫上次注入面里「进了前文的受监视文件」指纹表。
type injectWatchEntry struct {
	// files 绝对路径 → size|mtime（UnixNano）
	files map[string]string
}

// changed 指纹是否变化——逐个 stat（任一缺失 / 大小 / mtime 不同 = 变）。
func (e *injectWatchEntry) changed() bool {
	if e == nil {
		return true
	}
	for path, fp := range e.files {
		info, err := os.Stat(path)
		if err != nil {
			return true
		}
		if fileFingerprint(info) != fp {
			return true
		}
	}
	return false
}

// fileFingerprint 文件指纹——大小 + 修改时刻（UnixNano）。
func fileFingerprint(info os.FileInfo) string {
	return strconv.FormatInt(info.Size(), 10) + "|" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// injectWatcher 进程级指纹表——每猫一条（catKey → 上次注入指纹）。
type injectWatcher struct {
	mu      sync.Mutex
	entries map[string]*injectWatchEntry
}

// newInjectWatcher 建立指纹表。
func newInjectWatcher() *injectWatcher {
	return &injectWatcher{entries: map[string]*injectWatchEntry{}}
}

// get 取某猫上次指纹（nil = 尚未记录）。
func (w *injectWatcher) get(catKey string) *injectWatchEntry {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.entries[catKey]
}

// set 记某猫本次指纹。
func (w *injectWatcher) set(catKey string, e *injectWatchEntry) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.entries[catKey] = e
}

// injectWatchTrees ccbp 根下两棵受监视树的绝对路径（根缺失 = nil）。
func injectWatchTrees(workspace *config.WorkspaceConfig) []string {
	if workspace == nil {
		return nil
	}
	for _, root := range fsRoots(workspace) {
		if !strings.EqualFold(root.ID, "ccbp") || root.Path == "" {
			continue
		}
		out := make([]string, 0, len(injectWatchDirs))
		for _, name := range injectWatchDirs {
			out = append(out, filepath.Join(root.Path, name))
		}
		return out
	}
	return nil
}

// inInjectWatchTree 判定路径是否落在受监视的两棵树内（Windows 路径大小写不敏感）。
func inInjectWatchTree(trees []string, path string) bool {
	if path == "" || len(trees) == 0 {
		return false
	}
	clean := strings.ToLower(filepath.Clean(path))
	for _, tree := range trees {
		prefix := strings.ToLower(filepath.Clean(tree)) + string(os.PathSeparator)
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}

// buildInjectWatchEntry 从一次注入面构建的逐文件结果提取指纹——
// 只取 Status=ok（确实进了前文）且落在两棵树内的文件；其它一律不记、不比对。
func buildInjectWatchEntry(trees []string, files []inject.FileResult) *injectWatchEntry {
	entry := &injectWatchEntry{files: map[string]string{}}
	for _, f := range files {
		if f.Status != inject.StatusOK || f.AbsPath == "" {
			continue
		}
		if !inInjectWatchTree(trees, f.AbsPath) {
			continue
		}
		entry.files[f.AbsPath] = strconv.FormatInt(f.Bytes, 10) + "|" + strconv.FormatInt(f.Mtime, 10)
	}
	return entry
}

// injectRefreshNote 刷新提示文案——列出变动文件（相对 ccbp 根，字典序）。
func injectRefreshNote(trees []string, prev, next *injectWatchEntry) string {
	root := ""
	if len(trees) > 0 {
		root = filepath.Dir(trees[0])
	}
	names := make([]string, 0, 4)
	seen := map[string]bool{}
	add := func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		name := path
		if root != "" {
			if rel, err := filepath.Rel(root, path); err == nil {
				name = filepath.ToSlash(rel)
			}
		}
		names = append(names, name)
	}
	if prev != nil {
		for path, fp := range prev.files {
			if next == nil {
				add(path)
				continue
			}
			if cur, ok := next.files[path]; !ok || cur != fp {
				add(path)
			}
		}
	}
	if next != nil {
		for path := range next.files {
			if prev == nil {
				add(path)
				continue
			}
			if _, ok := prev.files[path]; !ok {
				add(path)
			}
		}
	}
	sort.Strings(names)
	detail := "加载文件已变更"
	if len(names) > 0 {
		detail = "加载文件已变更：" + strings.Join(names, "、")
	}
	return "（系统自动 · 注入面实时刷新）Base / Base_e " + detail + "——本轮起 system 提示词按新内容执行"
}

// injectWatchTable 惰性初始化指纹表。
func (r *commandRouter) injectWatchTable() *injectWatcher {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	if r.injectWatch == nil {
		r.injectWatch = newInjectWatcher()
	}
	return r.injectWatch
}

// refreshInjectFor 注入面热刷新回调——接 session.InjectRefresher（main [段12a] 接线）。
//
// 返回空 prompt = 无变化（零动作——不重写前文、不破前缀缓存）。
func (r *commandRouter) refreshInjectFor(sess *session.Session) (prompt, report, note string) {
	if r == nil || sess == nil || sess.Context == nil || r.Workspace == nil || sess.CatKey == "" {
		return "", "", ""
	}
	trees := injectWatchTrees(r.Workspace)
	if len(trees) == 0 {
		return "", "", ""
	}
	watch := r.injectWatchTable()
	prev := watch.get(sess.CatKey)
	if prev != nil && !prev.changed() {
		return "", "", ""
	}
	cfg := r.loadCfgFor(sess.CatKey)
	res := r.buildInjectSurfaceEx(cfg, sess, sess.ToolSpecs())
	next := buildInjectWatchEntry(trees, res.Files)
	watch.set(sess.CatKey, next)
	if res.Prompt == "" || res.Prompt == sess.Context.SystemPrompt() {
		return "", "", ""
	}
	return res.Prompt, res.Report, injectRefreshNote(trees, prev, next)
}
