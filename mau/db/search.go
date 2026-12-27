package db

// 本文件是 DB v2 的检索与辅助面——关键词拆词打分 / 向量融合 / 库统计 / 向量表重建 /
// 嵌入服务接入点（对齐 C# DbService.Search/Stats/Reindex + EmbeddingService）。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Embedder 是嵌入服务接口——db.Service 的向量通道依赖（nil = 未注入——向量通道不可用，降级纯词通道）。
type Embedder interface {
	// ModelID 模型标识（写入向量记录，换模型失效判据）。
	ModelID() string
	// TryEmbed 批量嵌入——isQuery=true 走查询侧（加指令前缀）；失败返回 error。
	TryEmbed(texts []string, isQuery bool) ([][]float32, error)
}

// SetEmbedder 注入嵌入服务（nil = 卸载——回到纯词通道）。
func (s *Service) SetEmbedder(embedder Embedder) {
	if s == nil {
		return
	}
	s.gate.Lock()
	s.embedder = embedder
	s.gate.Unlock()
}

// embedderOf 读嵌入服务（nil 安全）。
func (s *Service) embedderOf() Embedder {
	if s == nil {
		return nil
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	return s.embedder
}

// splitWords 关键词组拆词——按空白切分，去重（忽略大小写），保持首现序。
func splitWords(keyword string) []string {
	fields := strings.Fields(keyword)
	words := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, word := range fields {
		key := strings.ToLower(word)
		if seen[key] {
			continue
		}
		seen[key] = true
		words = append(words, word)
	}
	return words
}

// scoreEntry 条目相关度——逐词命中：正文含词 +1；标题含词 +2（标题加权）。
func scoreEntry(entry Entry, words []string) int {
	score := 0
	for _, word := range words {
		if containsFold(entry.Body, word) {
			score++
		}
		if entry.Title != "" && containsFold(entry.Title, word) {
			score += 2
		}
	}
	return score
}

// validateTitle 标题校验——可空（空串放行）；非空时 ≤50 字符且不含控制字符（按 Unicode 字符数计）。
func validateTitle(title string) *Result {
	if title == "" {
		return nil
	}
	if count := charCount(title); count > titleMax {
		fail := Fail("DB_TITLE_TOO_LONG", "标题超长（上限 "+strconv.Itoa(titleMax)+" 字符，实际 "+strconv.Itoa(count)+"）")
		return &fail
	}
	if hasControlChar(title) {
		fail := Fail("BAD_ARGS", "标题不得含控制字符（换行 / 制表 / 其他 <0x20）")
		return &fail
	}
	return nil
}

// validateBody 正文校验——Trim 后非空且 ≤50000 字符（按 Unicode 字符数计）。
func validateBody(body string) *Result {
	if trimText(body) == "" {
		fail := Fail("BAD_ARGS", "正文不能为空")
		return &fail
	}
	if count := charCount(body); count > bodyMax {
		fail := Fail("DB_BODY_TOO_LONG", "正文超长（上限 "+strconv.Itoa(bodyMax)+" 字符，实际 "+strconv.Itoa(count)+"）")
		return &fail
	}
	return nil
}

// round3 保留三位小数的四舍五入（融合分——对齐 C# Math.Round(x, 3)）。
func round3(value float64) float64 {
	return math.Round(value*1000) / 1000
}

// Stats 库统计——单库的活跃 / 墓碑 / 坏行 / 字节数（管理面用）。
func (s *Service) Stats(libID, catID string) Result {
	s.gate.Lock()
	all, badLines, openFail := s.openLib(catID, libID)
	s.gate.Unlock()
	if openFail != nil {
		return *openFail
	}
	active, tombstones := 0, 0
	for _, entry := range all {
		if entry.Del == 0 {
			active++
		} else {
			tombstones++
		}
	}
	lib := normalizeLibID(libID)
	var bytes int64
	if info, err := os.Stat(filepath.Join(s.rootPath(), lib, entriesFile)); err == nil {
		bytes = info.Size()
	}
	payload := objectJSON(
		field{"lib", lib},
		field{"entries", active},
		field{"tombstones", tombstones},
		field{"badLines", badLines},
		field{"bytes", bytes},
	)
	text := "统计 " + lib + "：活跃 " + strconv.Itoa(active) + " / 墓碑 " + strconv.Itoa(tombstones) +
		" / 坏行 " + strconv.Itoa(badLines) + " / 字节 " + strconv.FormatInt(bytes, 10)
	return SuccessBad(text, payload, badLines)
}

// Reindex 重建向量表——按活跃条目逐条嵌入并写 derived/vectors.bin。
func (s *Service) Reindex(libID, catID string) Result {
	embedder := s.embedderOf()
	if embedder == nil {
		return Fail("MODEL_NOT_FOUND", "嵌入服务未注入——向量化不可用")
	}
	s.gate.Lock()
	all, badLines, openFail := s.openLib(catID, libID)
	s.gate.Unlock()
	if openFail != nil {
		return *openFail
	}
	active := make([]Entry, 0, len(all))
	for _, entry := range all {
		if entry.Del == 0 {
			active = append(active, entry)
		}
	}
	start := time.Now()
	texts := make([]string, len(active))
	for i, entry := range active {
		texts[i] = entry.Title + "\n" + entry.Body
	}
	vectors, err := embedder.TryEmbed(texts, false)
	if err != nil {
		return Fail("MODEL_NOT_FOUND", err.Error())
	}
	if len(vectors) != len(active) {
		return Fail("DB_VECTOR_FAIL", "嵌入行数不符（条目 "+strconv.Itoa(len(active))+" / 向量 "+strconv.Itoa(len(vectors))+"）")
	}
	table := VectorTable{ModelID: embedder.ModelID()}
	if len(vectors) > 0 {
		table.Dimension = len(vectors[0])
	}
	for i, entry := range active {
		table.Rows = append(table.Rows, VectorRow{ID: entry.ID, Hash: entryHash(entry), Vector: vectors[i]})
	}
	lib := normalizeLibID(libID)
	libDir := filepath.Join(s.rootPath(), lib)
	if err := writeVectorTable(libDir, table); err != nil {
		return Fail("DB_VECTOR_FAIL", "向量表写入失败: "+err.Error())
	}
	ms := time.Since(start).Milliseconds()
	payload := objectJSON(
		field{"lib", lib},
		field{"entries", len(active)},
		field{"model", table.ModelID},
		field{"dim", table.Dimension},
		field{"ms", int(ms)},
	)
	message := "向量表已重建 " + lib + "：条目 " + strconv.Itoa(len(active)) + " · 模型 " + table.ModelID + " · " +
		strconv.Itoa(table.Dimension) + " 维 · " + strconv.FormatInt(ms, 10) + "ms"
	return SuccessBad(message, payload, badLines)
}

// tryVectorScores 向量通道打分——读向量表 + 查询嵌入 + 余弦；不可用返回 false（note 出声）。
func (s *Service) tryVectorScores(libID string, active []Entry, keywordText string, vectorScores map[int]float64) (bool, string) {
	embedder := s.embedderOf()
	if embedder == nil {
		return false, "向量通道未启用（未注入嵌入服务）"
	}
	lib := normalizeLibID(libID)
	libDir := filepath.Join(s.rootPath(), lib)
	table, err := readVectorTable(libDir)
	if err != nil {
		return false, "向量表损坏（" + err.Error() + "）"
	}
	if table == nil {
		return false, "向量未建（dbAdmin-reindex）"
	}
	if table.ModelID != embedder.ModelID() {
		return false, "向量表模型不符（表 " + table.ModelID + " / 当前 " + embedder.ModelID() + "）——需 dbAdmin-reindex"
	}
	queryVectors, err := embedder.TryEmbed([]string{keywordText}, true)
	if err != nil {
		return false, "向量通道不可用（" + err.Error() + "）"
	}
	if len(queryVectors) != 1 || len(queryVectors[0]) != table.Dimension {
		queryDim := 0
		if len(queryVectors) > 0 {
			queryDim = len(queryVectors[0])
		}
		return false, "向量维度不符（查询 " + strconv.Itoa(queryDim) + " / 表 " + strconv.Itoa(table.Dimension) + "）——需 dbAdmin-reindex"
	}
	byID := make(map[int]VectorRow, len(table.Rows))
	for _, row := range table.Rows {
		byID[row.ID] = row
	}
	for _, entry := range active {
		row, ok := byID[entry.ID]
		if !ok {
			continue
		}
		if row.Hash != entryHash(entry) {
			continue
		}
		dot := 0.0
		for d := 0; d < table.Dimension && d < len(row.Vector); d++ {
			dot += float64(queryVectors[0][d]) * float64(row.Vector[d])
		}
		if dot < 0 {
			dot = 0
		}
		vectorScores[entry.ID] = dot
	}
	return true, ""
}

// entryHash 条目内容哈希——body 的 SHA256 前 16 位（小写十六进制；向量失效判据）。
func entryHash(entry Entry) string {
	sum := sha256.Sum256([]byte(entry.Body))
	return hex.EncodeToString(sum[:])[:16]
}

// errEmbedNotConfigured 嵌入服务未配置（测试 / 调用方判断用）。
var errEmbedNotConfigured = errors.New("嵌入服务未配置（python / script 缺）")
