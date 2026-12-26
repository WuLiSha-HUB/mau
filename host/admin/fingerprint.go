package admin

// 模型指纹 HTTP 面——单 token 输出分布指纹（arXiv:2607.10252 · 参照 ToseaAI/llm-fingerprint-detector）。
//
// 端点（对话页与主管理端口共用同一注册面 RegisterFingerprintRoutes）：
//
//	GET  /api/v1/fingerprint/options   端点池（只给掩码后信息）+ 参照清单（内置论文数据集 + 本机保存）+ 预设
//	POST /api/v1/fingerprint/run       开一次采样任务 {configId? | cat?, model?, preset?} → {runId}
//	GET  /api/v1/fingerprint/runs      已进行过的测试记录（持久化 · 全局共享 · 最新在前）
//	GET  /api/v1/fingerprint/run?id=   轮询任务（done / total / errors / state / result；内存过期 / 重启后从盘上记录读回）
//	POST /api/v1/fingerprint/cancel    {id} 取消
//	POST /api/v1/fingerprint/compare   {id, ref} → meanJsd + verdict + 逐格 JSD
//	POST /api/v1/fingerprint/refs/save {id, name} → 把任务指纹存为参照（data:root/fingerprints/refs/）
//	POST /api/v1/fingerprint/refs/delete {name} → 只删本机保存的参照（内置不可删）
//
// 写面：只写 <DataRoot>/fingerprints/refs/*.json；端点池 / 配置零写。
// 密钥：只从 LlmAPIStore.Secret 取，出站只进 Authorization 头；回执不含 key。

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"cathome5/host/config"
	"cathome5/host/llm"
)

// fingerprintEndpointOption 是可选端点（不含密钥）。
type fingerprintEndpointOption struct {
	// APIConfigID 配置身份
	APIConfigID string `json:"apiConfigId"`
	// DisplayName 显示名
	DisplayName string `json:"displayName"`
	// Endpoint 端点
	Endpoint string `json:"endpoint"`
	// DefaultModel 默认模型
	DefaultModel string `json:"defaultModel"`
	// IsDefault 默认标记
	IsDefault bool `json:"isDefault"`
	// IsBackup 备用标记
	IsBackup bool `json:"isBackup"`
	// HasKey 是否已配置密钥
	HasKey bool `json:"hasKey"`
}

// fingerprintRefOption 是参照清单项（不含分布正文）。
type fingerprintRefOption struct {
	// Name 参照名（唯一键）
	Name string `json:"name"`
	// Model 模型名
	Model string `json:"model"`
	// Source bundled（内置论文数据集）| saved（本机保存）
	Source string `json:"source"`
	// Protocol 采集协议
	Protocol string `json:"protocol,omitempty"`
	// CollectedAt 采集日期 / 时间
	CollectedAt string `json:"collectedAt,omitempty"`
	// CellCount 格数
	CellCount int `json:"cellCount"`
	// SamplesPerCell 每格样本数
	SamplesPerCell int `json:"samplesPerCell,omitempty"`
	// Note 说明
	Note string `json:"note,omitempty"`
}

// fingerprintOptionsResponse 是 GET /api/v1/fingerprint/options 的响应体。
type fingerprintOptionsResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// Endpoints 端点池（不含密钥）
	Endpoints []fingerprintEndpointOption `json:"endpoints"`
	// Refs 参照清单（内置在前）
	Refs []fingerprintRefOption `json:"refs"`
	// Presets 预设三档
	Presets []llm.FingerprintPreset `json:"presets"`
}

// fingerprintRunResponse 是 POST /api/v1/fingerprint/run 的响应体。
type fingerprintRunResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// RunID 任务 id（轮询 GET /api/v1/fingerprint/run?id=）
	RunID string `json:"runId"`
	// Total 总请求数
	Total int `json:"total"`
	// Model 实际模型
	Model string `json:"model"`
	// Preset 预设
	Preset string `json:"preset"`
}

// fingerprintRunView 是 GET /api/v1/fingerprint/run 的响应体。
type fingerprintRunView struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// ID 任务 id
	ID string `json:"id"`
	// State running | done | error | canceled
	State string `json:"state"`
	// Done 已完成样本数
	Done int `json:"done"`
	// Total 总样本数
	Total int `json:"total"`
	// Errors 请求失败数
	Errors int `json:"errors"`
	// Error 失败原因（state=error / canceled）
	Error string `json:"error,omitempty"`
	// Model 模型名
	Model string `json:"model,omitempty"`
	// Endpoint 端点显示名
	Endpoint string `json:"endpoint,omitempty"`
	// Preset 预设 id
	Preset string `json:"preset,omitempty"`
	// StartedAt 开始时间
	StartedAt string `json:"startedAt,omitempty"`
	// ElapsedMs 耗时
	ElapsedMs int64 `json:"elapsedMs,omitempty"`
	// Adapter 思考关闭适配器
	Adapter string `json:"adapter,omitempty"`
	// Result 完成的指纹数据
	Result *llm.FingerprintData `json:"result,omitempty"`
}

// fingerprintCompareResponse 是 POST /api/v1/fingerprint/compare 的响应体。
type fingerprintCompareResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// Ref 参照名
	Ref string `json:"ref"`
	// RefSource bundled | saved
	RefSource string `json:"refSource,omitempty"`
	llm.FingerprintComparison
}

// fingerprintRefSaveResponse 是 POST /api/v1/fingerprint/refs/save 的响应体。
type fingerprintRefSaveResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// Name 保存的参照名
	Name string `json:"name"`
}

// fingerprintJob 是一次指纹采样任务（进程内表，1 小时过期）。
type fingerprintJob struct {
	// mu 保护下面全部字段
	mu sync.Mutex
	// id 任务 id
	id string
	// state running | done | error | canceled
	state string
	// done 已完成样本数
	done int
	// total 总样本数
	total int
	// errors 请求失败数
	errors int
	// errMsg 失败原因
	errMsg string
	// model 模型名
	model string
	// endpointName 端点显示名
	endpointName string
	// configID 端点配置 id（落盘记录用）
	configID string
	// preset 预设 id
	preset string
	// startedAt 开始时间
	startedAt time.Time
	// elapsedMs 完成耗时
	elapsedMs int64
	// adapter 思考关闭适配器
	adapter string
	// cancel 取消函数
	cancel context.CancelFunc
	// result 完成的指纹数据
	result *llm.FingerprintData
}

// fingerprintRunKeep 是已进行过的测试记录保留上限（超出按写入时间删最旧）。
const fingerprintRunKeep = 200

// fingerprintRunRecord 是一次指纹测试的持久化记录（<DataRoot>/fingerprints/runs/<id>.json）。
type fingerprintRunRecord struct {
	// ID 任务 id
	ID string `json:"id"`
	// State done | error | canceled
	State string `json:"state"`
	// Model 模型名
	Model string `json:"model"`
	// Endpoint 端点显示名
	Endpoint string `json:"endpoint,omitempty"`
	// ConfigID 端点配置 id
	ConfigID string `json:"configId,omitempty"`
	// Preset 预设 id
	Preset string `json:"preset,omitempty"`
	// StartedAt 开始时间（RFC3339）
	StartedAt string `json:"startedAt,omitempty"`
	// FinishedAt 结束时间（RFC3339）
	FinishedAt string `json:"finishedAt,omitempty"`
	// ElapsedMs 耗时
	ElapsedMs int64 `json:"elapsedMs,omitempty"`
	// Done 已完成样本数
	Done int `json:"done"`
	// Total 总样本数
	Total int `json:"total"`
	// Errors 请求失败数
	Errors int `json:"errors"`
	// Error 失败原因（state=error / canceled）
	Error string `json:"error,omitempty"`
	// Adapter 思考关闭适配器
	Adapter string `json:"adapter,omitempty"`
	// Result 完成的指纹数据
	Result *llm.FingerprintData `json:"result,omitempty"`
}

// fingerprintRunSummary 是 GET /api/v1/fingerprint/runs 的列表项（不含逐格分布正文）。
type fingerprintRunSummary struct {
	// ID 任务 id
	ID string `json:"id"`
	// State done | error | canceled
	State string `json:"state"`
	// Model 模型名
	Model string `json:"model"`
	// Endpoint 端点显示名
	Endpoint string `json:"endpoint,omitempty"`
	// Preset 预设 id
	Preset string `json:"preset,omitempty"`
	// StartedAt 开始时间（RFC3339）
	StartedAt string `json:"startedAt,omitempty"`
	// FinishedAt 结束时间（RFC3339）
	FinishedAt string `json:"finishedAt,omitempty"`
	// ElapsedMs 耗时
	ElapsedMs int64 `json:"elapsedMs,omitempty"`
	// Done 已完成样本数
	Done int `json:"done"`
	// Total 总样本数
	Total int `json:"total"`
	// Errors 请求失败数
	Errors int `json:"errors"`
	// Error 失败原因
	Error string `json:"error,omitempty"`
	// Adapter 思考关闭适配器
	Adapter string `json:"adapter,omitempty"`
	// SplitHalfJSD 分半自洽 JSD
	SplitHalfJSD *float64 `json:"splitHalfJsd,omitempty"`
	// CellCount 格数
	CellCount int `json:"cellCount,omitempty"`
	// ValidSamples 有效样本合计
	ValidSamples int `json:"validSamples,omitempty"`
}

// fingerprintRunsResponse 是 GET /api/v1/fingerprint/runs 的响应体。
type fingerprintRunsResponse struct {
	// OK 受理标志
	OK bool `json:"ok"`
	// Runs 已进行过的测试记录（最新在前）
	Runs []fingerprintRunSummary `json:"runs"`
}

// fingerprintRunsDir 是已进行过的测试记录的落盘目录（<DataRoot>/fingerprints/runs）。
func (d *Deps) fingerprintRunsDir() string {
	if d.DataRoot == "" {
		return ""
	}
	return filepath.Join(d.DataRoot, "fingerprints", "runs")
}

// fingerprintRunFileSafe 判 run id 能否直接当文件名（防路径穿越）。
func fingerprintRunFileSafe(id string) bool {
	if id == "" || strings.Contains(id, "..") {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

// recordSnapshot 取终态快照（running / 空状态 = ok false）。
func (j *fingerprintJob) recordSnapshot() (fingerprintRunRecord, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.state == "" || j.state == "running" {
		return fingerprintRunRecord{}, false
	}
	rec := fingerprintRunRecord{
		ID:        j.id,
		State:     j.state,
		Model:     j.model,
		Endpoint:  j.endpointName,
		ConfigID:  j.configID,
		Preset:    j.preset,
		StartedAt: j.startedAt.Format(time.RFC3339),
		ElapsedMs: j.elapsedMs,
		Done:      j.done,
		Total:     j.total,
		Errors:    j.errors,
		Error:     j.errMsg,
		Adapter:   j.adapter,
		Result:    j.result,
	}
	if !j.startedAt.IsZero() && j.elapsedMs > 0 {
		rec.FinishedAt = j.startedAt.Add(time.Duration(j.elapsedMs) * time.Millisecond).Format(time.RFC3339)
	}
	return rec, true
}

// persistFingerprintRun 把一条测试记录原子落盘（tmp + rename）。
func (d *Deps) persistFingerprintRun(rec fingerprintRunRecord) error {
	dir := d.fingerprintRunsDir()
	if dir == "" {
		return fmt.Errorf("数据根未绑定")
	}
	if !fingerprintRunFileSafe(rec.ID) {
		return fmt.Errorf("run id 非法: %s", rec.ID)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, rec.ID+".json")
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	d.pruneFingerprintRuns(dir)
	return nil
}

// pruneFingerprintRuns 超出保留上限时按写入时间删最旧（fingerprintRunKeep）。
func (d *Deps) pruneFingerprintRuns(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type runItem struct {
		name string
		mod  time.Time
	}
	items := make([]runItem, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, runItem{name: entry.Name(), mod: info.ModTime()})
	}
	if len(items) <= fingerprintRunKeep {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mod.Before(items[j].mod) })
	remove := len(items) - fingerprintRunKeep
	for i := 0; i < remove; i++ {
		_ = os.Remove(filepath.Join(dir, items[i].name))
	}
}

// loadFingerprintRuns 读全部已进行过的测试记录（最新在前；坏文件跳过并出声）。
func (d *Deps) loadFingerprintRuns() []fingerprintRunRecord {
	dir := d.fingerprintRunsDir()
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]fingerprintRunRecord, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			d.log(2, "模型指纹记录读取失败: "+entry.Name()+" — "+err.Error())
			continue
		}
		var rec fingerprintRunRecord
		if err := json.Unmarshal(raw, &rec); err != nil || rec.ID == "" {
			d.log(2, "模型指纹记录解析失败: "+entry.Name())
			continue
		}
		out = append(out, rec)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, _ := time.Parse(time.RFC3339, out[i].StartedAt)
		tj, _ := time.Parse(time.RFC3339, out[j].StartedAt)
		if ti.Equal(tj) {
			return out[i].ID > out[j].ID
		}
		return ti.After(tj)
	})
	return out
}

// loadFingerprintRunRecord 按 id 读一条持久记录（不存在 / 坏文件 = nil）。
func (d *Deps) loadFingerprintRunRecord(id string) *fingerprintRunRecord {
	dir := d.fingerprintRunsDir()
	if dir == "" || !fingerprintRunFileSafe(id) {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil
	}
	var rec fingerprintRunRecord
	if err := json.Unmarshal(raw, &rec); err != nil || rec.ID == "" {
		return nil
	}
	return &rec
}

// fingerprintRunSummaryOf 记录 → 列表摘要。
func fingerprintRunSummaryOf(rec fingerprintRunRecord) fingerprintRunSummary {
	s := fingerprintRunSummary{
		ID:         rec.ID,
		State:      rec.State,
		Model:      rec.Model,
		Endpoint:   rec.Endpoint,
		Preset:     rec.Preset,
		StartedAt:  rec.StartedAt,
		FinishedAt: rec.FinishedAt,
		ElapsedMs:  rec.ElapsedMs,
		Done:       rec.Done,
		Total:      rec.Total,
		Errors:     rec.Errors,
		Error:      rec.Error,
		Adapter:    rec.Adapter,
	}
	if rec.Result != nil {
		s.SplitHalfJSD = rec.Result.SplitHalfJSD
		s.CellCount = len(rec.Result.Cells)
		for _, cell := range rec.Result.Cells {
			s.ValidSamples += cell.ValidCount
		}
	}
	return s
}

// fingerprintRunViewFromRecord 持久记录 → 轮询响应形态（内存任务过期 / 宿主重启后的读回）。
func fingerprintRunViewFromRecord(rec fingerprintRunRecord) fingerprintRunView {
	return fingerprintRunView{
		OK:        true,
		ID:        rec.ID,
		State:     rec.State,
		Done:      rec.Done,
		Total:     rec.Total,
		Errors:    rec.Errors,
		Error:     rec.Error,
		Model:     rec.Model,
		Endpoint:  rec.Endpoint,
		Preset:    rec.Preset,
		StartedAt: rec.StartedAt,
		ElapsedMs: rec.ElapsedMs,
		Adapter:   rec.Adapter,
		Result:    rec.Result,
	}
}

// persistFingerprintJob 把内存任务终态落盘（失败出声，不打断任务主流程）。
func (d *Deps) persistFingerprintJob(job *fingerprintJob) {
	rec, ok := job.recordSnapshot()
	if !ok {
		return
	}
	if err := d.persistFingerprintRun(rec); err != nil {
		d.log(2, "模型指纹记录落盘失败："+rec.ID+" — "+err.Error())
	}
}

// backfillFingerprintRuns 把内存任务表中已终态、盘上还没有的记录补写盘（lazy 回填）。
func (d *Deps) backfillFingerprintRuns() {
	dir := d.fingerprintRunsDir()
	if dir == "" {
		return
	}
	d.fingerprintMu.Lock()
	jobs := make([]*fingerprintJob, 0, len(d.fingerprintJobs))
	for _, job := range d.fingerprintJobs {
		jobs = append(jobs, job)
	}
	d.fingerprintMu.Unlock()
	for _, job := range jobs {
		rec, ok := job.recordSnapshot()
		if !ok {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, rec.ID+".json")); err == nil {
			continue
		}
		if err := d.persistFingerprintRun(rec); err != nil {
			d.log(2, "模型指纹记录回填失败："+rec.ID+" — "+err.Error())
		}
	}
}

// handleFingerprintRuns 服务 GET /api/v1/fingerprint/runs——已进行过的测试记录（持久化 · 全局共享 · 最新在前）。
func (d *Deps) handleFingerprintRuns(w http.ResponseWriter, r *http.Request) {
	d.backfillFingerprintRuns()
	records := d.loadFingerprintRuns()
	out := make([]fingerprintRunSummary, 0, len(records))
	for _, rec := range records {
		out = append(out, fingerprintRunSummaryOf(rec))
	}
	writeJSON(w, fingerprintRunsResponse{OK: true, Runs: out})
}

// fingerprintRefDir 是保存参照的目录（<DataRoot>/fingerprints/refs）。
func (d *Deps) fingerprintRefDir() string {
	if d.DataRoot == "" {
		return ""
	}
	return filepath.Join(d.DataRoot, "fingerprints", "refs")
}

// fingerprintRefFileName 由参照名派生安全文件名（可读前缀 + sha256 前 8 位防撞）。
func fingerprintRefFileName(name string) string {
	sum := sha256.Sum256([]byte(name))
	suffix := hex.EncodeToString(sum[:4])
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == '@' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	base := strings.Trim(b.String(), "._- ")
	if base == "" {
		base = "ref"
	}
	if runes := []rune(base); len(runes) > 48 {
		base = string(runes[:48])
	}
	return base + "-" + suffix + ".json"
}

// savedFingerprintRefs 读本机保存的参照（坏文件跳过并记日志）。
func (d *Deps) savedFingerprintRefs() []llm.FingerprintRef {
	dir := d.fingerprintRefDir()
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]llm.FingerprintRef, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			d.log(2, "模型指纹参照读取失败: "+entry.Name()+" — "+err.Error())
			continue
		}
		var ref llm.FingerprintRef
		if err := json.Unmarshal(raw, &ref); err != nil || ref.Name == "" {
			d.log(2, "模型指纹参照解析失败: "+entry.Name())
			continue
		}
		ref.Source = "saved"
		out = append(out, ref)
	}
	return out
}

// fingerprintRefByName 按名称取参照（先本机保存、再内置）。
func (d *Deps) fingerprintRefByName(name string) (*llm.FingerprintRef, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("参照名为空")
	}
	for _, ref := range d.savedFingerprintRefs() {
		if ref.Name == name {
			copied := ref
			return &copied, nil
		}
	}
	bundled, err := llm.BundledFingerprintRefs()
	if err != nil {
		return nil, err
	}
	for i := range bundled {
		if bundled[i].Name == name {
			copied := bundled[i]
			return &copied, nil
		}
	}
	return nil, fmt.Errorf("参照不存在: %s", name)
}

// fingerprintRefOptions 参照清单（内置 + 本机保存）。
func (d *Deps) fingerprintRefOptions() []fingerprintRefOption {
	out := make([]fingerprintRefOption, 0, 16)
	if bundled, err := llm.BundledFingerprintRefs(); err == nil {
		for _, ref := range bundled {
			out = append(out, fingerprintRefOption{
				Name:           ref.Name,
				Model:          ref.Model,
				Source:         "bundled",
				Protocol:       ref.Protocol,
				CollectedAt:    ref.CollectedAt,
				CellCount:      len(ref.Cells),
				SamplesPerCell: ref.SamplesPerCell,
				Note:           ref.Note,
			})
		}
	}
	for _, ref := range d.savedFingerprintRefs() {
		out = append(out, fingerprintRefOption{
			Name:           ref.Name,
			Model:          ref.Model,
			Source:         "saved",
			Protocol:       ref.Protocol,
			CollectedAt:    ref.CollectedAt,
			CellCount:      len(ref.Cells),
			SamplesPerCell: ref.SamplesPerCell,
			Note:           ref.Note,
		})
	}
	return out
}

// fingerprintJobByID 取任务（nil = 不存在）。
func (d *Deps) fingerprintJobByID(id string) *fingerprintJob {
	d.fingerprintMu.Lock()
	defer d.fingerprintMu.Unlock()
	return d.fingerprintJobs[id]
}

// newFingerprintRunID 生成任务 id（fp-<unix>-<4hex>）。
func newFingerprintRunID() string {
	var buf [2]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("fp-%d-%s", time.Now().Unix(), hex.EncodeToString(buf[:]))
}

// fingerprintCatConfig 读某猫的 cat.cfg（非法 key / 读失败 = nil）。
func (d *Deps) fingerprintCatConfig(catKey string) *config.CatCfg {
	if catKey == "" || !config.IsSafeCatKey(catKey) {
		return nil
	}
	cfg, err := config.LoadCatCfg(d.catCfgPath(catKey))
	if err != nil {
		return nil
	}
	return cfg
}

// handleFingerprintOptions 服务 GET /api/v1/fingerprint/options。
func (d *Deps) handleFingerprintOptions(w http.ResponseWriter, r *http.Request) {
	endpoints := make([]fingerprintEndpointOption, 0, 8)
	if d.LLMStore != nil {
		for _, cfg := range d.LLMStore.Configs() {
			secret := d.LLMStore.Secret(cfg.APIConfigID)
			endpoints = append(endpoints, fingerprintEndpointOption{
				APIConfigID:  cfg.APIConfigID,
				DisplayName:  cfg.DisplayName,
				Endpoint:     cfg.Endpoint,
				DefaultModel: cfg.DefaultModel,
				IsDefault:    cfg.IsDefault,
				IsBackup:     cfg.IsBackup,
				HasKey:       secret != "",
			})
		}
	}
	writeJSON(w, fingerprintOptionsResponse{
		OK:        true,
		Endpoints: endpoints,
		Refs:      d.fingerprintRefOptions(),
		Presets:   llm.FingerprintPresets(),
	})
}

// handleFingerprintRun 服务 POST /api/v1/fingerprint/run。
func (d *Deps) handleFingerprintRun(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	if d.LLMStore == nil {
		writeErr(w, "端点池未绑定")
		return
	}
	configID := strings.TrimSpace(fieldString(fields, "configId"))
	model := strings.TrimSpace(fieldString(fields, "model"))
	preset := strings.TrimSpace(fieldString(fields, "preset"))
	catKey := strings.TrimSpace(fieldString(fields, "cat"))
	if preset == "" {
		preset = "quick"
	}
	presetSpec, okPreset := llm.FingerprintPresetOf(preset)
	if !okPreset {
		writeErr(w, "未知预设: "+preset)
		return
	}

	var found *config.LlmAPIConfig
	if configID != "" {
		cfg, exists := d.LLMStore.TryGet(configID)
		if !exists {
			writeErr(w, "端点不存在: "+configID)
			return
		}
		found = &cfg
	} else {
		if catCfg := d.fingerprintCatConfig(catKey); catCfg != nil && catCfg.APIConfigID != "" {
			if cfg, exists := d.LLMStore.TryGet(catCfg.APIConfigID); exists {
				found = &cfg
			}
		}
		if found == nil {
			for _, cfg := range d.LLMStore.Configs() {
				if cfg.IsDefault {
					copied := cfg
					found = &copied
					break
				}
			}
		}
		if found == nil {
			for _, cfg := range d.LLMStore.Configs() {
				copied := cfg
				found = &copied
				break
			}
		}
		if found == nil {
			writeErr(w, "端点池为空——先在管理面板配置 LLM API")
			return
		}
	}
	if model == "" {
		model = found.DefaultModel
	}
	if model == "" {
		writeErr(w, "模型为空——请填写模型名")
		return
	}
	if strings.TrimSpace(found.Endpoint) == "" {
		writeErr(w, "端点地址为空: "+found.DisplayName)
		return
	}

	cells := llm.FingerprintPresetCells(preset)
	if len(cells) == 0 {
		writeErr(w, "预设无可用格: "+preset)
		return
	}
	total := len(cells) * presetSpec.SamplesPerCell

	id := newFingerprintRunID()
	ctx, cancel := context.WithCancel(context.Background())
	job := &fingerprintJob{
		id:           id,
		state:        "running",
		total:        total,
		model:        model,
		endpointName: found.DisplayName,
		configID:     found.APIConfigID,
		preset:       preset,
		startedAt:    time.Now(),
		cancel:       cancel,
	}

	d.fingerprintMu.Lock()
	if d.fingerprintJobs == nil {
		d.fingerprintJobs = make(map[string]*fingerprintJob)
	}
	for key, existing := range d.fingerprintJobs {
		existing.mu.Lock()
		expired := existing.state != "running" && time.Since(existing.startedAt) > time.Hour
		running := existing.state == "running"
		existing.mu.Unlock()
		if expired {
			delete(d.fingerprintJobs, key)
			continue
		}
		if running {
			d.fingerprintMu.Unlock()
			cancel()
			writeErr(w, "已有指纹任务在跑（"+existing.id+"）——等它完成或取消后再开")
			return
		}
	}
	d.fingerprintJobs[id] = job
	d.fingerprintMu.Unlock()

	apiKey := d.LLMStore.Secret(found.APIConfigID)
	endpoint := found.Endpoint
	displayName := found.DisplayName
	d.log(1, "模型指纹开始："+id+" · "+displayName+" · "+model+" · "+preset)

	go func() {
		result, err := llm.RunFingerprint(ctx, llm.FingerprintRunOptions{
			Endpoint: endpoint,
			APIKey:   apiKey,
			Model:    model,
			Preset:   preset,
			OnProgress: func(done, total, errors int) {
				job.mu.Lock()
				job.done = done
				job.total = total
				job.errors = errors
				job.mu.Unlock()
			},
		})
		job.mu.Lock()
		job.elapsedMs = time.Since(job.startedAt).Milliseconds()
		if err != nil {
			if ctx.Err() != nil {
				job.state = "canceled"
				job.errMsg = "已取消"
			} else {
				job.state = "error"
				job.errMsg = err.Error()
			}
			job.mu.Unlock()
			d.log(2, "模型指纹失败："+id+" — "+err.Error())
			d.persistFingerprintJob(job)
			return
		}
		data := result.Data
		job.result = &data
		job.adapter = result.Adapter
		job.state = "done"
		job.done = job.total
		job.mu.Unlock()
		d.log(1, "模型指纹完成："+id+" · "+model+" · "+preset+" · "+fmt.Sprintf("%d ms", result.DurationMs))
		d.persistFingerprintJob(job)
	}()

	writeJSON(w, fingerprintRunResponse{OK: true, RunID: id, Total: total, Model: model, Preset: preset})
}

// handleFingerprintRunGet 服务 GET /api/v1/fingerprint/run?id=<id>。
func (d *Deps) handleFingerprintRunGet(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeErr(w, "缺 id")
		return
	}
	job := d.fingerprintJobByID(id)
	if job == nil {
		// 内存任务已过期 / 宿主重启 → 从盘上持久记录读回（已进行过的测试不丢）
		if rec := d.loadFingerprintRunRecord(id); rec != nil {
			writeJSON(w, fingerprintRunViewFromRecord(*rec))
			return
		}
		writeErr(w, "任务不存在或已过期: "+id)
		return
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	view := fingerprintRunView{
		OK:        true,
		ID:        job.id,
		State:     job.state,
		Done:      job.done,
		Total:     job.total,
		Errors:    job.errors,
		Error:     job.errMsg,
		Model:     job.model,
		Endpoint:  job.endpointName,
		Preset:    job.preset,
		StartedAt: job.startedAt.Format(time.RFC3339),
		ElapsedMs: job.elapsedMs,
		Adapter:   job.adapter,
		Result:    job.result,
	}
	if job.state == "running" {
		view.ElapsedMs = time.Since(job.startedAt).Milliseconds()
	}
	writeJSON(w, view)
}

// handleFingerprintCancel 服务 POST /api/v1/fingerprint/cancel {id}。
func (d *Deps) handleFingerprintCancel(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	id := strings.TrimSpace(fieldString(fields, "id"))
	if id == "" {
		writeErr(w, "缺 id")
		return
	}
	job := d.fingerprintJobByID(id)
	if job == nil {
		writeErr(w, "任务不存在或已过期: "+id)
		return
	}
	job.mu.Lock()
	if job.state == "running" && job.cancel != nil {
		job.cancel()
	}
	job.mu.Unlock()
	writeJSON(w, okResponse{OK: true})
}

// handleFingerprintCompare 服务 POST /api/v1/fingerprint/compare {id, ref}。
func (d *Deps) handleFingerprintCompare(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	id := strings.TrimSpace(fieldString(fields, "id"))
	refName := strings.TrimSpace(fieldString(fields, "ref"))
	if id == "" || refName == "" {
		writeErr(w, "缺 id 或 ref")
		return
	}
	var data *llm.FingerprintData
	if job := d.fingerprintJobByID(id); job != nil {
		job.mu.Lock()
		data = job.result
		job.mu.Unlock()
		if data == nil {
			writeErr(w, "任务未完成，无指纹可比较")
			return
		}
	} else if rec := d.loadFingerprintRunRecord(id); rec != nil {
		if rec.Result == nil {
			writeErr(w, "任务未完成，无指纹可比较")
			return
		}
		data = rec.Result
	} else {
		writeErr(w, "任务不存在或已过期: "+id)
		return
	}
	ref, err := d.fingerprintRefByName(refName)
	if err != nil {
		writeErr(w, err.Error())
		return
	}
	comparison := llm.CompareFingerprints(*data, llm.FingerprintData{
		Protocol: ref.Protocol,
		Model:    ref.Model,
		Cells:    ref.Cells,
	})
	writeJSON(w, fingerprintCompareResponse{OK: true, Ref: ref.Name, RefSource: ref.Source, FingerprintComparison: comparison})
}

// handleFingerprintRefSave 服务 POST /api/v1/fingerprint/refs/save {id, name}。
func (d *Deps) handleFingerprintRefSave(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	id := strings.TrimSpace(fieldString(fields, "id"))
	name := strings.TrimSpace(fieldString(fields, "name"))
	if id == "" {
		writeErr(w, "缺 id")
		return
	}
	var data *llm.FingerprintData
	var model string
	if job := d.fingerprintJobByID(id); job != nil {
		job.mu.Lock()
		data = job.result
		model = job.model
		job.mu.Unlock()
		if data == nil {
			writeErr(w, "任务未完成，无指纹可保存")
			return
		}
	} else if rec := d.loadFingerprintRunRecord(id); rec != nil {
		if rec.Result == nil {
			writeErr(w, "任务未完成，无指纹可保存")
			return
		}
		data = rec.Result
		model = rec.Model
	} else {
		writeErr(w, "任务不存在或已过期: "+id)
		return
	}
	if name == "" {
		name = model
	}
	if len([]rune(name)) > 80 {
		writeErr(w, "name 过长（≤80 字符）")
		return
	}
	if bundled, err := llm.BundledFingerprintRefs(); err == nil {
		for _, ref := range bundled {
			if ref.Name == name {
				writeErr(w, "名称与内置参照冲突，换一个: "+name)
				return
			}
		}
	}
	dir := d.fingerprintRefDir()
	if dir == "" {
		writeErr(w, "数据根未绑定")
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, "参照目录创建失败: "+err.Error())
		return
	}
	ref := llm.FingerprintRef{
		Name:           name,
		Model:          model,
		Source:         "saved",
		Protocol:       data.Protocol,
		CollectedAt:    data.CollectedAt,
		SamplesPerCell: data.SamplesPerCell,
		Note:           "本机保存的参照（同一 battery 提示协议，可直接对比）",
		Cells:          data.Cells,
	}
	body, err := json.MarshalIndent(ref, "", "  ")
	if err != nil {
		writeErr(w, "参照编码失败: "+err.Error())
		return
	}
	target := filepath.Join(dir, fingerprintRefFileName(name))
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		writeErr(w, "参照写入失败: "+err.Error())
		return
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		writeErr(w, "参照落盘失败: "+err.Error())
		return
	}
	d.log(1, "模型指纹参照已保存："+name+"（"+model+"）")
	writeJSON(w, fingerprintRefSaveResponse{OK: true, Name: name})
}

// handleFingerprintRefDelete 服务 POST /api/v1/fingerprint/refs/delete {name}。
func (d *Deps) handleFingerprintRefDelete(w http.ResponseWriter, r *http.Request) {
	fields, ok := readBodyFields(r)
	if !ok {
		writeErr(w, "body 非 JSON")
		return
	}
	name := strings.TrimSpace(fieldString(fields, "name"))
	if name == "" {
		writeErr(w, "缺 name")
		return
	}
	if bundled, err := llm.BundledFingerprintRefs(); err == nil {
		for _, ref := range bundled {
			if ref.Name == name {
				writeErr(w, "内置参照不可删: "+name)
				return
			}
		}
	}
	dir := d.fingerprintRefDir()
	if dir == "" {
		writeErr(w, "数据根未绑定")
		return
	}
	target := filepath.Join(dir, fingerprintRefFileName(name))
	if _, err := os.Stat(target); err != nil {
		writeErr(w, "参照不存在: "+name)
		return
	}
	if err := os.Remove(target); err != nil {
		writeErr(w, "删除失败: "+err.Error())
		return
	}
	d.log(1, "模型指纹参照已删除："+name)
	writeJSON(w, okResponse{OK: true})
}

// RegisterFingerprintRoutes 登记模型指纹七条端点（管理面与对话页共用）。
func RegisterFingerprintRoutes(mux *http.ServeMux, d *Deps) {
	mux.HandleFunc("GET /api/v1/fingerprint/options", d.handleFingerprintOptions)
	mux.HandleFunc("POST /api/v1/fingerprint/run", d.handleFingerprintRun)
	mux.HandleFunc("GET /api/v1/fingerprint/runs", d.handleFingerprintRuns)
	mux.HandleFunc("GET /api/v1/fingerprint/run", d.handleFingerprintRunGet)
	mux.HandleFunc("POST /api/v1/fingerprint/cancel", d.handleFingerprintCancel)
	mux.HandleFunc("POST /api/v1/fingerprint/compare", d.handleFingerprintCompare)
	mux.HandleFunc("POST /api/v1/fingerprint/refs/save", d.handleFingerprintRefSave)
	mux.HandleFunc("POST /api/v1/fingerprint/refs/delete", d.handleFingerprintRefDelete)
}
