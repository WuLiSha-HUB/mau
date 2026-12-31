package config

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"cathome5/host/toolpack"
)

// LlmModeConfig 是一条运行模式计划（Data/config/llm-modes.json 条目）——
// 端点名称 + 模型 + 思考 的打包配置。默认 / 备用标记在此（LLM API 池只管端点）。
type LlmModeConfig struct {
	// SchemaVersion 结构版本（恒 1）
	SchemaVersion int `json:"schemaVersion"`
	// ModeID 模式身份（GUID 文本 D 形态）
	ModeID string `json:"modeId"`
	// EndpointName 端点名称（对应 LLM API 池条目的 displayName）
	EndpointName string `json:"endpointName"`
	// Model 模型名
	Model string `json:"model"`
	// Thinking 思考强度（low / high / max）
	Thinking string `json:"thinking"`
	// MountLevel L3挂载档位（0=无：不携带 / 1=普通：仅readme / 2=专家：L3主目录 / 3=精通：L3全目录+skill）——
	// L3挂载打包进运行模式（档位唯一权威）：生效模式的该字段直接决定挂载档位（0 = 无，不回落）；
	// 旧每猫显式 projectMountLevel 已退役（不再压制本字段）。
	MountLevel int `json:"mountLevel"`
	// BaseMountId 基础挂载（前文方案身份）——"" = 未设（沿用猫自身前文清单）；"mau-default" = 内置 Mau默认；
	// 其余 = 自建前文方案 id（data:config/inject-profiles.json）。生效 = 按方案启用集替换猫的基础前文段。
	BaseMountId string `json:"baseMountId,omitempty"`
	// ProjectMount 项目挂载范围（"none" 无 / "readme" 仅项目 readme / "project" 仅 Project 档案 /
	// "l2job" 仅 L2/Job 三件 / "full" 完整 = 档案 + Job；"" 缺省 = 完整）。控制挂载项目时携带哪些项目面——
	// 与 MountLevel（L3挂载）正交：L3 段仍由 MountLevel 控制。
	ProjectMount string `json:"projectMount,omitempty"`
	// ToolPack 工具包（"" 缺省 = 跟随本猫 cat.cfg.toolPack；"mau" = 强制 Mau CLI；其余 = 厂商包 id）——
	// 工具包纳入运行模式（2026-12-27）：生效模式的该字段非空时压过每猫 cat.cfg.toolPack。
	ToolPack string `json:"toolPack,omitempty"`
	// IsDefault 默认模式标记（唯一）
	IsDefault bool `json:"isDefault"`
	// IsBackup 备用模式标记（唯一；与默认互斥）
	IsBackup bool `json:"isBackup"`
}

// Label 模式计划文本——端点名称：模型：思考。
func (m LlmModeConfig) Label() string {
	return m.EndpointName + "：" + m.Model + "：" + m.Thinking
}

// 项目挂载范围五档（2026-12-26 四档 · 2026-12-31 增 readme 档）——挂载项目时带哪些项目面
// （Project 档案 / L2/Job 三件 / 项目 readme）：
//
//	none    无：Project 档案与 L2/Job 都不带
//	readme  仅 readme：Project 目录 readme.md + L2/Job/<项目>/readme.md（存在才带，入口索引单件——只指路不承载正文）
//	project 仅 Project 档案四件（design-status / glossary / project / todo）
//	l2job   仅 L2/Job 三件（exp / skill / tools）
//	full    完整：Project 档案四件 + L2/Job 三件（"" 缺省 = full——历史数据行为不变）
//
// 与 MountLevel（L3挂载）正交：L3 段仍由 MountLevel 控制。
const (
	// ProjectMountNone 无——不带 Project 档案与 L2/Job
	ProjectMountNone = "none"
	// ProjectMountReadme 仅 readme——项目档案目录下 readme.md + L2/Job/<项目>/readme.md（存在才带）
	ProjectMountReadme = "readme"
	// ProjectMountProject 仅 Project 档案四件
	ProjectMountProject = "project"
	// ProjectMountJob 仅 L2/Job 三件
	ProjectMountJob = "l2job"
	// ProjectMountFull 完整——Project 档案四件 + L2/Job 三件（与缺省 "" 同义）
	ProjectMountFull = "full"
)

// NormalizeProjectMount 归一项目挂载范围——"" / full → full 同义；none / readme / project / l2job 原样；非法 → ""。
func NormalizeProjectMount(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ProjectMountFull:
		return ProjectMountFull
	case ProjectMountNone:
		return ProjectMountNone
	case ProjectMountReadme:
		return ProjectMountReadme
	case ProjectMountProject:
		return ProjectMountProject
	case ProjectMountJob:
		return ProjectMountJob
	}
	return ""
}

// ProjectMountHasProject 项目挂载范围是否含 Project 档案四件（"" 缺省 = 完整；readme 档只带 readme 两件，不含四件）。
func ProjectMountHasProject(mode string) bool {
	return mode != ProjectMountNone && mode != ProjectMountJob && mode != ProjectMountReadme
}

// ProjectMountHasJob 项目挂载范围是否含 L2/Job 三件（"" 缺省 = 完整）。
func ProjectMountHasJob(mode string) bool {
	return mode != ProjectMountNone && mode != ProjectMountProject && mode != ProjectMountReadme
}

// ProjectMountReadmeOnly 项目挂载范围是否仅 readme（项目档案目录 readme.md + L2/Job 对应 readme.md）。
func ProjectMountReadmeOnly(mode string) bool {
	return mode == ProjectMountReadme
}

// ResolveToolPackForMode 生效工具包 id——生效运行模式指定（非空）优先，否则回落本猫 cat.cfg.toolPack；
// 空 / 未知 → mau（读面不伪造未知态）。
func ResolveToolPackForMode(cfg *CatCfg, active *LlmModeConfig) string {
	if active != nil && strings.TrimSpace(active.ToolPack) != "" {
		return toolpack.Effective(active.ToolPack)
	}
	if cfg == nil {
		return toolpack.MauID
	}
	return toolpack.Effective(cfg.ToolPack)
}

// LlmModeStore 是运行模式池存储——写入走原子替换 + .last 兜底。
type LlmModeStore struct {
	// path 配置文件路径（llm-modes.json）
	path string
	// modes 内存态模式池（身份序；新增追加在尾部）
	modes []LlmModeConfig
	// lastError 最近一次读取失败原因（空 = 正常）
	lastError string
	// missing 载入时文件不存在（首次生成默认模式计划的判据）
	missing bool
}

// LoadLlmModeStore 读取运行模式池——主文件损坏时回落 .last 副本；两源皆废按空池运行（出声）。
func LoadLlmModeStore(path string) *LlmModeStore {
	store := &LlmModeStore{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			store.missing = true
		} else {
			store.lastError = "llm-modes.json 读取失败: " + err.Error()
		}
		return store
	}
	if modes, parseErr := parseLlmModeConfigs(raw); parseErr != nil {
		store.lastError = "llm-modes.json 解析失败: " + parseErr.Error()
		if backup, backupErr := os.ReadFile(path + ".last"); backupErr == nil {
			if recovered, recoverErr := parseLlmModeConfigs(backup); recoverErr == nil {
				store.modes = recovered
				store.lastError = ""
			}
		}
	} else {
		store.modes = modes
	}
	sort.SliceStable(store.modes, func(i, j int) bool {
		return store.modes[i].ModeID < store.modes[j].ModeID
	})
	return store
}

// parseLlmModeConfigs 解析配置数组并逐条归一校验（任一非法整份拒绝）。
func parseLlmModeConfigs(raw []byte) ([]LlmModeConfig, error) {
	var list []LlmModeConfig
	if err := json.Unmarshal(StripBOM(raw), &list); err != nil {
		return nil, err
	}
	for i := range list {
		if err := normalizeLlmModeConfig(&list[i]); err != nil {
			return nil, fmt.Errorf("第 %d 条非法: %w", i+1, err)
		}
	}
	return list, nil
}

// normalizeLlmModeConfig 归一文本字段并校验必填项（身份 / 端点名称 / 模型 / 思考）。
func normalizeLlmModeConfig(cfg *LlmModeConfig) error {
	cfg.EndpointName = strings.TrimSpace(cfg.EndpointName)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.Thinking = NormalizeReasoningEffort(cfg.Thinking)
	if cfg.SchemaVersion != 1 {
		return errors.New("schemaVersion 必须为 1")
	}
	id := ParseGUID(cfg.ModeID)
	if id == "" || IsZeroGUID(id) {
		return errors.New("modeId 非法")
	}
	cfg.ModeID = id
	if cfg.EndpointName == "" || cfg.Model == "" {
		return errors.New("endpointName / model 不可为空")
	}
	if cfg.Thinking == "" {
		return errors.New("thinking 非法（low / high / max）")
	}
	if cfg.MountLevel < 0 || cfg.MountLevel > MountLevelMaster {
		return errors.New("mountLevel 非法（0 无 / 1 普通 / 2 专家 / 3 精通）")
	}
	cfg.BaseMountId = strings.TrimSpace(cfg.BaseMountId)
	if pm := strings.ToLower(strings.TrimSpace(cfg.ProjectMount)); pm != "" {
		if NormalizeProjectMount(pm) == "" {
			return errors.New("projectMount 非法（none / project / l2job / full）")
		}
		cfg.ProjectMount = pm
	} else {
		cfg.ProjectMount = ""
	}
	cfg.ToolPack = strings.ToLower(strings.TrimSpace(cfg.ToolPack))
	if cfg.ToolPack != "" && !toolpack.Known(cfg.ToolPack) {
		return errors.New("toolPack 非法（mau 或已登记厂商包）")
	}
	return nil
}

// Configs 返回模式池副本（身份序）。
func (s *LlmModeStore) Configs() []LlmModeConfig {
	if s == nil {
		return nil
	}
	out := make([]LlmModeConfig, len(s.modes))
	copy(out, s.modes)
	return out
}

// TryGet 按身份取模式副本。
func (s *LlmModeStore) TryGet(id string) (LlmModeConfig, bool) {
	if s == nil {
		return LlmModeConfig{}, false
	}
	target := ParseGUID(id)
	if target == "" {
		return LlmModeConfig{}, false
	}
	for _, mode := range s.modes {
		if mode.ModeID == target {
			return mode, true
		}
	}
	return LlmModeConfig{}, false
}

// ResolveDefault 解析默认模式——IsDefault 标记条目；无标记回落首条（模式池非空即须有可用默认）。
func (s *LlmModeStore) ResolveDefault() (LlmModeConfig, bool) {
	if s == nil || len(s.modes) == 0 {
		return LlmModeConfig{}, false
	}
	for _, mode := range s.modes {
		if mode.IsDefault {
			return mode, true
		}
	}
	return s.modes[0], true
}

// ResolveBackup 解析备用模式——IsBackup 标记条目；无备用返回 false。
func (s *LlmModeStore) ResolveBackup() (LlmModeConfig, bool) {
	if s == nil {
		return LlmModeConfig{}, false
	}
	for _, mode := range s.modes {
		if mode.IsBackup {
			return mode, true
		}
	}
	return LlmModeConfig{}, false
}

// NeedsSeed 是否需要生成默认模式计划——仅在「文件从未存在过且池为空」时为真（用户删空不复活）。
func (s *LlmModeStore) NeedsSeed() bool {
	return s != nil && s.missing && len(s.modes) == 0
}

// EnsureSeed 生成一份默认模式计划——池非空 / 端点或模型缺失时不动作。
//
// 默认计划 = 默认端点名称 + 其 defaultModel + 全局思考强度（空 / 非法 → high）。
// 返回是否真的生成并落盘。
func (s *LlmModeStore) EnsureSeed(endpointName, model, thinking string) bool {
	if s == nil || len(s.modes) > 0 {
		return false
	}
	endpointName = strings.TrimSpace(endpointName)
	model = strings.TrimSpace(model)
	if endpointName == "" || model == "" {
		return false
	}
	effort := NormalizeReasoningEffort(thinking)
	if effort == "" {
		effort = "high"
	}
	cfg := LlmModeConfig{
		SchemaVersion: 1,
		ModeID:        newModeGUID(),
		EndpointName:  endpointName,
		Model:         model,
		Thinking:      effort,
		MountLevel:    DefaultMountLevel(),
		IsDefault:     true,
	}
	if err := normalizeLlmModeConfig(&cfg); err != nil {
		return false
	}
	s.modes = append(s.modes, cfg)
	if err := s.save(); err != nil {
		s.lastError = "llm-modes.json 写入失败: " + err.Error()
		s.modes = s.modes[:len(s.modes)-1]
		return false
	}
	return true
}

// LastError 最近一次读取 / 写入失败原因（空 = 正常）。
func (s *LlmModeStore) LastError() string {
	if s == nil {
		return ""
	}
	return s.lastError
}

// Save 新增或替换一份模式；普通字段替换时保留原默认 / 备用标记；池内第一条自动成为默认模式。
func (s *LlmModeStore) Save(cfg LlmModeConfig) error {
	if s == nil {
		return errors.New("模式池未绑定")
	}
	if err := normalizeLlmModeConfig(&cfg); err != nil {
		return err
	}
	replaced := false
	for i := range s.modes {
		if s.modes[i].ModeID == cfg.ModeID {
			cfg.IsDefault = s.modes[i].IsDefault
			cfg.IsBackup = s.modes[i].IsBackup
			s.modes[i] = cfg
			replaced = true
			break
		}
	}
	if !replaced {
		if len(s.modes) == 0 {
			cfg.IsDefault = true
		}
		s.modes = append(s.modes, cfg)
	}
	return s.save()
}

// SetDefault 设为默认模式（清其他默认；目标兼带备用标记时一并清除）。
func (s *LlmModeStore) SetDefault(id string) bool {
	if s == nil {
		return false
	}
	target := ParseGUID(id)
	if target == "" || IsZeroGUID(target) {
		return false
	}
	found := false
	for i := range s.modes {
		if s.modes[i].ModeID == target {
			s.modes[i].IsDefault = true
			s.modes[i].IsBackup = false
			found = true
			continue
		}
		s.modes[i].IsDefault = false
	}
	if !found {
		return false
	}
	return s.save() == nil
}

// SetBackup 设为备用模式（唯一备用；目标为默认模式返回 false；空身份 = 取消备用）。
func (s *LlmModeStore) SetBackup(id string) bool {
	if s == nil {
		return false
	}
	target := ParseGUID(id)
	if id == "" || IsZeroGUID(target) {
		for i := range s.modes {
			s.modes[i].IsBackup = false
		}
		return s.save() == nil
	}
	if target == "" {
		return false
	}
	found := false
	for i := range s.modes {
		if s.modes[i].ModeID == target {
			if s.modes[i].IsDefault {
				return false
			}
			s.modes[i].IsBackup = true
			found = true
			continue
		}
		s.modes[i].IsBackup = false
	}
	if !found {
		return false
	}
	return s.save() == nil
}

// Delete 删除一份模式；删掉默认模式时首条余项自动补为默认（池非空即有默认）。
func (s *LlmModeStore) Delete(id string) bool {
	if s == nil {
		return false
	}
	target := ParseGUID(id)
	if target == "" {
		return false
	}
	kept := make([]LlmModeConfig, 0, len(s.modes))
	removed := false
	hadDefault := false
	for _, mode := range s.modes {
		if mode.ModeID == target {
			removed = true
			hadDefault = hadDefault || mode.IsDefault
			continue
		}
		kept = append(kept, mode)
	}
	if !removed {
		return false
	}
	s.modes = kept
	if hadDefault && len(s.modes) > 0 {
		hasDefault := false
		for _, mode := range s.modes {
			if mode.IsDefault {
				hasDefault = true
				break
			}
		}
		if !hasDefault {
			s.modes[0].IsDefault = true
		}
	}
	return s.save() == nil
}

// save 原子写普通配置；写前把当前有效副本留为 .last（损坏恢复源）。
func (s *LlmModeStore) save() error {
	sort.SliceStable(s.modes, func(i, j int) bool {
		return s.modes[i].ModeID < s.modes[j].ModeID
	})
	body, err := json.MarshalIndent(s.modes, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomicWithBackup(s.path, body); err != nil {
		return err
	}
	s.missing = false
	return nil
}

// newModeGUID 生成随机 GUID（v4 形态 D 文本）。
func newModeGUID() string {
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
