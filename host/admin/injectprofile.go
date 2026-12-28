package admin

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"cathome5/host/config"
)

// 前文方案（基础挂载）管理面——「加载包 + 前文 List」的命名方案池。
//
// 运行模式的「基础挂载」下拉（LlmModeConfig.BaseMountId）从本池选方案；
// 第一项恒为内置「Mau默认」（内容 = cat-default.cfg 的默认加载包 / 前文 List——单一真相源，
// 不落 inject-profiles.json）。自建方案 CRUD 走本三端点。

// injectProfileListItem 前文方案列表项——方案本体 + 语料大小（sizeBytes：方案启用集按注入展开的字节数）。
type injectProfileListItem struct {
	config.InjectProfile
	// SizeBytes 估算语料字节数（GET /api/v1/inject-profiles 附加——前端「基础挂载」下拉的大小显示）
	SizeBytes int64 `json:"sizeBytes"`
}

// injectProfileListResponse 是 GET /api/v1/inject-profiles 的响应体。
type injectProfileListResponse struct {
	// OK 读面恒 true
	OK bool `json:"ok"`
	// Items 方案池（第一项恒为内置「Mau默认」）
	Items []injectProfileListItem `json:"items"`
}

// injectProfileWriteResponse 是 POST /api/v1/inject-profiles 的回执。
type injectProfileWriteResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// ID 落盘后的方案身份
	ID string `json:"id"`
}

// handleInjectProfilesGet 服务 GET /api/v1/inject-profiles——前文方案池（内置 Mau默认 + 自建 + 语料大小）。
func (d *Deps) handleInjectProfilesGet(w http.ResponseWriter, r *http.Request) {
	profiles := config.LoadInjectProfiles(d.DataRoot)
	items := make([]injectProfileListItem, 0, len(profiles))
	for _, p := range profiles {
		items = append(items, injectProfileListItem{InjectProfile: p, SizeBytes: d.injectProfileSizeBytes(p)})
	}
	writeJSON(w, injectProfileListResponse{OK: true, Items: items})
}

// injectProfileSizeBytes 前文方案注入语料字节数——按方案启用集（EnabledProfileInject）展开并只 stat 文件：
// 目录条目取一级 *.md（同 inject.BuildPrompt 展开口径）；寻址失败 / 缺失按 0 计，不阻断。
func (d *Deps) injectProfileSizeBytes(p config.InjectProfile) int64 {
	var total int64
	for _, spec := range config.EnabledProfileInject(p) {
		path := d.resolveSpec(spec)
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			entries, readErr := os.ReadDir(path)
			if readErr != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
					continue
				}
				if fi, err := e.Info(); err == nil {
					total += fi.Size()
				}
			}
			continue
		}
		total += info.Size()
	}
	return total
}

// handleInjectProfilesPost 服务 POST /api/v1/inject-profiles——新建 / 更新自建前文方案。
//
// body {id?, name, packs[], injectList[], injectDisabled[]}：id 空 = 新建（生成 GUID）；
// 有 = 更新该自建方案（内置 Mau默认 不可改——改它走 cat-default）。name 必填且池内唯一。
func (d *Deps) handleInjectProfilesPost(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	name := strings.TrimSpace(fieldString(fields, "name"))
	if name == "" {
		writeErr(w, "方案名不能为空")
		return
	}
	id := strings.TrimSpace(fieldString(fields, "id"))
	if id == config.MauDefaultProfileID {
		writeErr(w, "内置方案 Mau默认 不可改名 / 覆盖（其内容跟 cat-default.cfg 走）")
		return
	}
	custom, err := config.LoadCustomInjectProfiles(d.DataRoot)
	if err != nil {
		writeErr(w, "inject-profiles.json 读取失败: "+err.Error())
		return
	}
	if id == "" {
		id = newGUID()
	}
	// 重名检查——对全池（含内置 Mau默认）
	for _, p := range config.LoadInjectProfiles(d.DataRoot) {
		if p.ID != id && strings.EqualFold(strings.TrimSpace(p.Name), name) {
			writeErr(w, "方案名已存在："+name)
			return
		}
	}
	next := config.InjectProfile{
		ID:             id,
		Name:           name,
		Packs:          trimItems(fieldStringArray(fields, "packs")),
		InjectList:     filterInjectPaths(fieldStringArray(fields, "injectList"), d),
		InjectDisabled: trimItems(fieldStringArray(fields, "injectDisabled")),
	}
	replaced := false
	for i := range custom {
		if custom[i].ID == id {
			custom[i] = next
			replaced = true
			break
		}
	}
	if !replaced {
		custom = append(custom, next)
	}
	if err := config.SaveCustomInjectProfiles(d.DataRoot, custom); err != nil {
		writeErr(w, "inject-profiles.json 写入失败: "+err.Error())
		return
	}
	d.log(1, "前文方案已保存："+name+"（"+id+"）")
	d.AutoNewSessionEmptyCatsForProfile(id)
	writeJSON(w, injectProfileWriteResponse{OK: true, ID: id})
}

// handleInjectProfilesDelete 服务 POST /api/v1/inject-profiles/delete——删除自建前文方案。
//
// body {id}：内置 Mau默认 不可删；删不存在的方案出声。
func (d *Deps) handleInjectProfilesDelete(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	id := strings.TrimSpace(fieldString(fields, "id"))
	if id == "" || id == config.MauDefaultProfileID {
		writeErr(w, "内置方案 Mau默认 不可删除")
		return
	}
	custom, err := config.LoadCustomInjectProfiles(d.DataRoot)
	if err != nil {
		writeErr(w, "inject-profiles.json 读取失败: "+err.Error())
		return
	}
	kept := make([]config.InjectProfile, 0, len(custom))
	found := false
	for _, p := range custom {
		if p.ID == id {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		writeErr(w, "前文方案不存在："+id)
		return
	}
	if err := config.SaveCustomInjectProfiles(d.DataRoot, kept); err != nil {
		writeErr(w, "inject-profiles.json 写入失败: "+err.Error())
		return
	}
	d.log(1, "前文方案已删除："+id)
	d.AutoNewSessionEmptyCatsForProfile(id)
	writeJSON(w, okResponse{OK: true})
}
