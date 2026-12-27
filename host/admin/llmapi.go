package admin

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"cathome5/host/config"
)

// llmAPIItem 是端点池列表项（字段序对齐 C# HandleLlmApisGet 的匿名对象）。
type llmAPIItem struct {
	// APIConfigID 配置身份
	APIConfigID string `json:"apiConfigId"`
	// DisplayName 显示名
	DisplayName string `json:"displayName"`
	// APIType 协议类型
	APIType string `json:"apiType"`
	// Endpoint 端点
	Endpoint string `json:"endpoint"`
	// DefaultModel 默认模型
	DefaultModel string `json:"defaultModel"`
	// MaxOutputToken 单次输出上限（0=未设置 → 消费侧回落全局 llm.max_tokens）
	MaxOutputToken int `json:"maxOutputToken"`
	// Models 测试绑定的模型清单（运行模式模型下拉候选源；空 = 未绑定）
	Models []string `json:"models,omitempty"`
	// IsDefault 默认标记
	IsDefault bool `json:"isDefault"`
	// IsBackup 备用标记
	IsBackup bool `json:"isBackup"`
	// APIKey 掩码后的密钥（空 = 未配置）
	APIKey string `json:"apiKey"`
	// HasKey 是否已配置密钥
	HasKey bool `json:"hasKey"`
}

// llmAPIListResponse 是 GET /api/v1/llm-apis 的响应体。
type llmAPIListResponse struct {
	// Version 协议版本（恒 1）
	Version int `json:"version"`
	// Items 配置项列表
	Items []llmAPIItem `json:"items"`
}

// llmAPISaveResponse 是新建 / 编辑 / 删除的回执。
type llmAPISaveResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// APIConfigID 目标配置身份
	APIConfigID string `json:"apiConfigId"`
}

// handleLlmApisGet 服务 GET /api/v1/llm-apis——池列表（key 掩码；hasKey 供前端判断是否已配置）。
func (d *Deps) handleLlmApisGet(w http.ResponseWriter, r *http.Request) {
	items := make([]llmAPIItem, 0, 8)
	if d.LLMStore != nil {
		for _, cfg := range d.LLMStore.Configs() {
			secret := d.LLMStore.Secret(cfg.APIConfigID)
			shown := ""
			if secret != "" {
				shown = config.MaskAPIKey(secret)
			}
			items = append(items, llmAPIItem{
				APIConfigID:    cfg.APIConfigID,
				DisplayName:    cfg.DisplayName,
				APIType:        cfg.APIType,
				Endpoint:       cfg.Endpoint,
				DefaultModel:   cfg.DefaultModel,
				MaxOutputToken: cfg.MaxOutputToken,
				Models:         cfg.Models,
				IsDefault:      cfg.IsDefault,
				IsBackup:       cfg.IsBackup,
				APIKey:         shown,
				HasKey:         secret != "",
			})
		}
	}
	writeJSON(w, llmAPIListResponse{Version: 1, Items: items})
}

// defaultLlmAPINameBase 默认端点别名基名——空名新建时使用（占用时依次 默认端点(1) …）。
const defaultLlmAPINameBase = "默认端点"

// nextDefaultAPIName 下一个可用的默认端点别名——空名新建的灰字默认名（池内未占用即基名）。
func nextDefaultAPIName(store *config.LlmAPIStore) string {
	used := map[string]bool{}
	if store != nil {
		for _, cfg := range store.Configs() {
			used[cfg.DisplayName] = true
		}
	}
	if !used[defaultLlmAPINameBase] {
		return defaultLlmAPINameBase
	}
	for i := 1; ; i++ {
		name := defaultLlmAPINameBase + "(" + fmt.Sprintf("%d", i) + ")"
		if !used[name] {
			return name
		}
	}
}

// handleLlmApisPost 服务 POST /api/v1/llm-apis——新建配置。
//
// 端点别名（displayName）可不填 = 用默认名新建；类型 / 模型不再是必填（运行模式接管）。
func (d *Deps) handleLlmApisPost(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	displayName := strings.TrimSpace(fieldString(fields, "displayName"))
	apiType := strings.TrimSpace(fieldString(fields, "apiType"))
	endpoint := strings.TrimSpace(fieldString(fields, "endpoint"))
	defaultModel := strings.TrimSpace(fieldString(fields, "defaultModel"))
	apiKey := fieldString(fields, "apiKey")
	maxOutputToken, maxOutputTokenErr := readMaxOutputToken(fields)
	if maxOutputTokenErr != "" {
		writeErr(w, maxOutputTokenErr)
		return
	}
	if endpoint == "" {
		writeErr(w, "endpoint 为空")
		return
	}
	if d.LLMStore == nil {
		writeErr(w, "配置池未绑定")
		return
	}
	if displayName == "" {
		displayName = nextDefaultAPIName(d.LLMStore)
	}
	if apiType == "" {
		apiType = "deepseek"
	}
	cfg := config.LlmAPIConfig{
		SchemaVersion:  1,
		APIConfigID:    newGUID(),
		DisplayName:    displayName,
		APIType:        apiType,
		Endpoint:       endpoint,
		DefaultModel:   defaultModel,
		MaxOutputToken: maxOutputToken,
	}
	if err := d.LLMStore.Save(cfg, apiKey); err != nil {
		writeErr(w, err.Error())
		return
	}
	d.log(1, "LLM API 池新增配置「"+displayName+"」（"+cfg.APIConfigID+"），单次输出上限 "+strconv.Itoa(maxOutputToken))
	writeJSON(w, llmAPISaveResponse{OK: true, APIConfigID: cfg.APIConfigID})
}

// handleLlmApisEdit 服务 POST /api/v1/llm-apis/edit——编辑配置（apiKey 空 = 保留原 key）。
//
// 字段级：apiType / defaultModel 未出现在请求体 = 保留原值（配置页已不填这两项）；Models 同样保留原绑定。
func (d *Deps) handleLlmApisEdit(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	apiConfigID := fieldString(fields, "apiConfigId")
	displayName := strings.TrimSpace(fieldString(fields, "displayName"))
	endpoint := strings.TrimSpace(fieldString(fields, "endpoint"))
	apiKey := fieldString(fields, "apiKey")
	maxOutputToken, maxOutputTokenErr := readMaxOutputToken(fields)
	if maxOutputTokenErr != "" {
		writeErr(w, maxOutputTokenErr)
		return
	}
	parsed := config.ParseGUID(apiConfigID)
	if parsed == "" || config.IsZeroGUID(parsed) {
		writeErr(w, "apiConfigId 非法")
		return
	}
	if displayName == "" {
		writeErr(w, "displayName 为空")
		return
	}
	if endpoint == "" {
		writeErr(w, "endpoint 为空")
		return
	}
	if d.LLMStore == nil {
		writeErr(w, "配置池未绑定")
		return
	}
	apiType := ""
	defaultModel := ""
	if existing, exists := d.LLMStore.TryGet(parsed); exists {
		apiType = existing.APIType
		defaultModel = existing.DefaultModel
	}
	if _, present := fields["apiType"]; present {
		apiType = strings.TrimSpace(fieldString(fields, "apiType"))
	}
	if _, present := fields["defaultModel"]; present {
		defaultModel = strings.TrimSpace(fieldString(fields, "defaultModel"))
	}
	cfg := config.LlmAPIConfig{
		SchemaVersion:  1,
		APIConfigID:    parsed,
		DisplayName:    displayName,
		APIType:        apiType,
		Endpoint:       endpoint,
		DefaultModel:   defaultModel,
		MaxOutputToken: maxOutputToken,
	}
	if err := d.LLMStore.Save(cfg, apiKey); err != nil {
		writeErr(w, err.Error())
		return
	}
	keyNote := "保持原值"
	if apiKey != "" {
		keyNote = "已更换"
	}
	d.log(1, "LLM API 池「"+displayName+"」已更新（"+parsed+"），密钥"+keyNote+"，单次输出上限 "+strconv.Itoa(maxOutputToken))
	writeJSON(w, llmAPISaveResponse{OK: true, APIConfigID: parsed})
}

// handleLlmApisDelete 服务 POST /api/v1/llm-apis/delete——删除配置（普通配置 + key 同删）。
func (d *Deps) handleLlmApisDelete(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	parsed := config.ParseGUID(fieldString(fields, "apiConfigId"))
	if parsed == "" || config.IsZeroGUID(parsed) {
		writeErr(w, "apiConfigId 非法")
		return
	}
	if d.LLMStore == nil {
		writeErr(w, "配置池未绑定")
		return
	}
	if !d.LLMStore.Delete(parsed) {
		writeErr(w, "配置不存在")
		return
	}
	d.log(1, "LLM API 池配置已删除："+parsed)
	writeJSON(w, llmAPISaveResponse{OK: true, APIConfigID: parsed})
}

// handleLlmApisDefault 服务 POST /api/v1/llm-apis/default——设为默认端点（唯一默认）。
func (d *Deps) handleLlmApisDefault(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	parsed := config.ParseGUID(fieldString(fields, "apiConfigId"))
	if parsed == "" || config.IsZeroGUID(parsed) {
		writeErr(w, "apiConfigId 无效")
		return
	}
	if d.LLMStore == nil {
		writeErr(w, "配置池未绑定")
		return
	}
	if !d.LLMStore.SetDefault(parsed) {
		writeErr(w, "配置不存在")
		return
	}
	d.log(1, "LLM API 池已设为默认："+parsed)
	writeJSON(w, okResponse{OK: true})
}

// handleLlmApisBackup 服务 POST /api/v1/llm-apis/backup——设为 / 取消备用端点（唯一备用）。
func (d *Deps) handleLlmApisBackup(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	raw := fieldString(fields, "apiConfigId")
	parsed := ""
	if raw != "" {
		parsed = config.ParseGUID(raw)
		if parsed == "" {
			writeErr(w, "apiConfigId 无效")
			return
		}
	}
	if d.LLMStore == nil {
		writeErr(w, "配置池未绑定")
		return
	}
	if !d.LLMStore.SetBackup(parsed) {
		writeErr(w, "配置不存在或已是默认端点（默认与备用互斥）")
		return
	}
	if parsed == "" {
		d.log(1, "LLM API 池已取消备用端点")
	} else {
		d.log(1, "LLM API 池已设为备用："+parsed)
	}
	writeJSON(w, okResponse{OK: true})
}

// readMaxOutputToken 读取端点单次输出上限 maxOutputToken——接受数字与数字字符串，
// 缺字段 / null / 空串 = 未设置（0）；非法形态出声（返回错误文案，不静默回落 0）。
func readMaxOutputToken(fields map[string]json.RawMessage) (int, string) {
	raw, ok := fields["maxOutputToken"]
	if !ok {
		return 0, ""
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, ""
	}
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		if number < 0 {
			return 0, "maxOutputToken 不能为负数（0=未设置）"
		}
		return number, ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return 0, ""
		}
		parsed, convErr := strconv.Atoi(text)
		if convErr != nil {
			return 0, "maxOutputToken 非整数：" + text
		}
		if parsed < 0 {
			return 0, "maxOutputToken 不能为负数（0=未设置）"
		}
		return parsed, ""
	}
	return 0, "maxOutputToken 类型非法（只接受数字或数字字符串）"
}

// newGUID 生成随机 GUID（v4 形态 D 文本）。
func newGUID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		raw[0], raw[1], raw[2], raw[3], raw[4], raw[5], raw[6], raw[7],
		raw[8], raw[9], raw[10], raw[11], raw[12], raw[13], raw[14], raw[15])
}
