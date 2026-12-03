package admin

// Token 用量统计面（A389）——扫 <数据根>/tokennumber/<猫>/<日>.jsonl 聚合出按猫按日快照。
//
// 刷新两条入口：读端点缓存过期即重算（TTL 60 秒——等价 C# HttpHost 每分钟周期任务，
// Go 侧不挂周期任务，少一条机制接线）+ 手动 POST /api/v1/token-stats/refresh。
// 快照只在刷新时重算，读端点直接返回缓存（A390 页面读它）。
// 坏行不静默：计入 badLines 一并返回；目录缺失按空快照返回（首启无用量）。

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"cathome5/host/config"
)

// tokenStatsTTL 快照保鲜期——读端点发现过期即重算（等价 C# HttpHost 每分钟周期刷新）。
const tokenStatsTTL = 60 * time.Second

// tokenStatsCache 是唯一缓存——读端点与手动刷新都经它串行化（无后台周期任务）。
var tokenStatsCache struct {
	// mu 串行化刷新与读取
	mu sync.Mutex
	// json 最近一次快照 JSON（空 = 从未刷新）
	json string
	// atMs 最近一次刷新时刻（Unix 毫秒）
	atMs int64
}

// tokenStatDay 是单日聚合行（按日文件一天一行的合计）。
type tokenStatDay struct {
	// Day 日期（yyyyMMdd——文件名）
	Day string `json:"day"`
	// Requests 请求数
	Requests int64 `json:"requests"`
	// Prompt 输入 token
	Prompt int64 `json:"prompt"`
	// Completion 输出 token
	Completion int64 `json:"completion"`
	// CacheHit 缓存命中 token
	CacheHit int64 `json:"cacheHit"`
	// Miss 未命中 token
	Miss int64 `json:"miss"`
	// LastTs 最后一条记录时刻（Unix 毫秒）
	LastTs int64 `json:"lastTs"`
}

// tokenStatCat 是单猫聚合条目。
type tokenStatCat struct {
	// CatKey 猫 key（目录名）
	CatKey string `json:"catKey"`
	// DisplayName 显示名（读 sessions/<key>/cat.cfg；缺失 = 空串）
	DisplayName string `json:"displayName"`
	// Requests 请求数
	Requests int64 `json:"requests"`
	// Prompt 输入 token
	Prompt int64 `json:"prompt"`
	// Completion 输出 token
	Completion int64 `json:"completion"`
	// CacheHit 缓存命中 token
	CacheHit int64 `json:"cacheHit"`
	// Miss 未命中 token
	Miss int64 `json:"miss"`
	// Days 按日明细（升序——文件名字典序即日期序）
	Days []tokenStatDay `json:"days"`
}

// tokenStatsTotals 是全量合计。
type tokenStatsTotals struct {
	// Requests 请求数
	Requests int64 `json:"requests"`
	// Prompt 输入 token
	Prompt int64 `json:"prompt"`
	// Completion 输出 token
	Completion int64 `json:"completion"`
	// CacheHit 缓存命中 token
	CacheHit int64 `json:"cacheHit"`
	// Miss 未命中 token
	Miss int64 `json:"miss"`
}

// tokenStatsResult 是快照 JSON 顶层（字段与 C# TokenUsage 快照同构——前端 A390 直接消费）。
type tokenStatsResult struct {
	// OK 恒 true
	OK bool `json:"ok"`
	// RefreshedAt 本次重算起点（Unix 毫秒）
	RefreshedAt int64 `json:"refreshedAt"`
	// ScanMs 扫描耗时（毫秒）
	ScanMs int64 `json:"scanMs"`
	// BadLines 解析失败的坏行数（跳过并计数，不静默）
	BadLines int64 `json:"badLines"`
	// Totals 全量合计
	Totals tokenStatsTotals `json:"totals"`
	// Cats 按猫条目（catKey 字典序）
	Cats []tokenStatCat `json:"cats"`
}

// BuildTokenStatsJSON 扫描并聚合用量快照——数据根入参（不读写缓存），刷新与测试共用同一实现。
func BuildTokenStatsJSON(dataRoot string) string {
	startedAt := time.Now()
	result := tokenStatsResult{OK: true, RefreshedAt: startedAt.UnixMilli(), Cats: []tokenStatCat{}}
	if dataRoot != "" {
		root := filepath.Join(dataRoot, "tokennumber")
		if entries, err := os.ReadDir(root); err == nil {
			catDirs := make([]string, 0, len(entries))
			for _, entry := range entries {
				if entry.IsDir() {
					catDirs = append(catDirs, entry.Name())
				}
			}
			sort.Strings(catDirs)
			for _, catKey := range catDirs {
				cat := scanTokenStatsCat(dataRoot, filepath.Join(root, catKey), catKey, &result.BadLines)
				result.Cats = append(result.Cats, cat)
				result.Totals.Requests += cat.Requests
				result.Totals.Prompt += cat.Prompt
				result.Totals.Completion += cat.Completion
				result.Totals.CacheHit += cat.CacheHit
				result.Totals.Miss += cat.Miss
			}
		}
	}
	result.ScanMs = time.Since(startedAt).Milliseconds()
	out, err := json.Marshal(result)
	if err != nil {
		return `{"ok":false,"error":"stats encode failed"}`
	}
	return string(out)
}

// scanTokenStatsCat 扫描单猫目录——按日文件逐个聚合（文件名字典序即日期序）。
func scanTokenStatsCat(dataRoot, catDir, catKey string, badLines *int64) tokenStatCat {
	cat := tokenStatCat{CatKey: catKey, DisplayName: resolveTokenStatsDisplayName(dataRoot, catKey), Days: []tokenStatDay{}}
	entries, err := os.ReadDir(catDir)
	if err != nil {
		return cat
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".jsonl") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	for _, name := range files {
		day := tokenStatDay{Day: strings.TrimSuffix(name, filepath.Ext(name))}
		data, readErr := os.ReadFile(filepath.Join(catDir, name))
		if readErr != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" {
				continue
			}
			if !parseTokenUsageLine(line, &day) {
				*badLines++
			}
		}
		if day.Requests > 0 {
			cat.Days = append(cat.Days, day)
			cat.Requests += day.Requests
			cat.Prompt += day.Prompt
			cat.Completion += day.Completion
			cat.CacheHit += day.CacheHit
			cat.Miss += day.Miss
		}
	}
	return cat
}

// parseTokenUsageLine 单行用量累加——成功返回 true；JSON 非法 / prompt 缺失非数值返回 false（调用方计坏行）。
func parseTokenUsageLine(line string, day *tokenStatDay) bool {
	var root map[string]any
	if err := json.Unmarshal([]byte(line), &root); err != nil {
		return false
	}
	prompt, ok := numericField(root, "prompt")
	if !ok {
		return false
	}
	completion, _ := numericField(root, "completion")
	cacheHit, _ := numericField(root, "cacheHit")
	miss, _ := numericField(root, "miss")
	ts, _ := numericField(root, "ts")
	day.Requests++
	day.Prompt += prompt
	day.Completion += completion
	day.CacheHit += cacheHit
	day.Miss += miss
	if ts > day.LastTs {
		day.LastTs = ts
	}
	return true
}

// numericField 取数值字段——缺失 / 非数值返回 (0, false)。
func numericField(root map[string]any, key string) (int64, bool) {
	value, exists := root[key]
	if !exists {
		return 0, false
	}
	switch v := value.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	}
	return 0, false
}

// resolveTokenStatsDisplayName 显示名解析——读 sessions/<catKey>/cat.cfg（缺失 = 空串）。
func resolveTokenStatsDisplayName(dataRoot, catKey string) string {
	cfg, err := config.LoadCatCfg(filepath.Join(dataRoot, "sessions", catKey, "cat.cfg"))
	if err != nil || cfg == nil {
		return ""
	}
	return cfg.DisplayName
}

// refreshTokenStatsLocked 重算并写缓存（调用方持有 tokenStatsCache.mu）。
func refreshTokenStatsLocked(dataRoot string) string {
	tokenStatsCache.json = BuildTokenStatsJSON(dataRoot)
	tokenStatsCache.atMs = time.Now().UnixMilli()
	return tokenStatsCache.json
}

// tokenStatsSnapshot 取快照——缓存空 / 过期（TTL 60 s）即重算；否则直接返回缓存。
func (d *Deps) tokenStatsSnapshot(force bool) string {
	tokenStatsCache.mu.Lock()
	defer tokenStatsCache.mu.Unlock()
	if force || tokenStatsCache.json == "" || time.Since(time.UnixMilli(tokenStatsCache.atMs)) > tokenStatsTTL {
		return refreshTokenStatsLocked(d.DataRoot)
	}
	return tokenStatsCache.json
}

// handleTokenStatsGet 服务 GET /api/v1/token-stats——快照读取（缓存过期先重算；A390 页面数据源）。
func (d *Deps) handleTokenStatsGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(d.tokenStatsSnapshot(false)))
}

// handleTokenStatsRefresh 服务 POST /api/v1/token-stats/refresh——强制重算并返回新快照。
func (d *Deps) handleTokenStatsRefresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(d.tokenStatsSnapshot(true)))
}
