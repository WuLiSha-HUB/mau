package llm

// 模型指纹——单 token 输出分布指纹（Bruckner, "One Token Is Enough", arXiv:2607.10252）。
//
// 判据：同一模型在固定题面（system prompt 不变）下的单 token 答案分布稳定；
// 两份分布逐格 Jensen-Shannon 散度取均值——同模型分半 ≈0.14 · 跨供应商同模型 ≈0.227 ·
// 不同模型 ≈0.463；≥10 有效样本的格才参与，≥4 格才出判定（match ≤0.25 · uncertain ≤0.35 · mismatch）。
//
// 参照实现：ToseaAI/llm-fingerprint-detector（同论文公开实现，MIT）的 battery / normalizer / stats / sampler。
// 工具：单 token 四选一（int / letter / color / coin / word），temperature=1.0、max_tokens=16、stream=false。
//
// 边界：只依赖本包与标准库 + golang.org/x/text（NFC）；不发工具、不带图、不带 system 以外的上下文。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// FingerprintProtocol 是本包采集的指纹协议标识（内置参照数据集另有 bruckner-zenodo-2026）。
const FingerprintProtocol = "one-token/v1"

// 阈值与基线——取自论文（arXiv:2607.10252）与参照实现常量。
const (
	// FingerprintJSDMatchThreshold meanJsd ≤ 此值 → match
	FingerprintJSDMatchThreshold = 0.25
	// FingerprintJSDMismatchThreshold meanJsd > 此值 → mismatch（其间 = uncertain）
	FingerprintJSDMismatchThreshold = 0.35
	// FingerprintBaselineSelf 同模型分半距离（论文基线）
	FingerprintBaselineSelf = 0.14
	// FingerprintBaselineCrossProvider 同模型跨供应商距离（论文基线）
	FingerprintBaselineCrossProvider = 0.227
	// FingerprintBaselineDifferent 不同模型距离（论文基线）
	FingerprintBaselineDifferent = 0.463
	// FingerprintMinValidSamples 一格参与比较所需的最少有效样本（双方都要满足）
	FingerprintMinValidSamples = 10
	// FingerprintMinComparableCells 出判定所需的最少可比格数
	FingerprintMinComparableCells = 4
	// FingerprintMinSplitHalfSamples 分半自洽检查：每半所需最少有效样本
	FingerprintMinSplitHalfSamples = 5
	// FingerprintSplitHalfWarnThreshold 分半自洽 JSD 告警线（高于此提示后端不稳定）
	FingerprintSplitHalfWarnThreshold = 0.25
	// FingerprintTemperature 采样温度（论文协议）
	FingerprintTemperature = 1.0
	// FingerprintMaxTokens 单次回答上限（论文协议）
	FingerprintMaxTokens = 16
	// FingerprintPostReasoningMaxTokens 无法关闭思考时的兜底上限
	FingerprintPostReasoningMaxTokens = 1024
	// FingerprintDefaultConcurrency 默认并发
	FingerprintDefaultConcurrency = 4
	// FingerprintRequestTimeout 单请求超时
	FingerprintRequestTimeout = 30 * time.Second
	// FingerprintMaxRetries 单请求重试上限（429 / 5xx / 超时）
	FingerprintMaxRetries = 2
	// FingerprintNetworkErrorLimit 连续传输错误达到此数即中止整次采样
	FingerprintNetworkErrorLimit = 8
)

// FingerprintDomain 是答案域（决定归一化按哪种题型分类）。
type FingerprintDomain struct {
	// Kind int | letter | color | coin | word
	Kind string
	// Min / Max 仅 int 域使用
	Min int
	Max int
}

// FingerprintTaskSpec 是一道探针题：题目的答案域 + 双语改写池。
type FingerprintTaskSpec struct {
	// ID 任务名
	ID string
	// Domain 答案域
	Domain FingerprintDomain
	// Paraphrases 语言 → 改写池（en / zh）
	Paraphrases map[string][]string
}

// fingerprintSystemPrompts 固定 system prompt——参照 / 被测端点必须同一句（换 system 本身就会让 JSD 偏 0.44）。
var fingerprintSystemPrompts = map[string]string{
	"en": "Answer with exactly one word. No punctuation, no explanation.",
	"zh": "只回答一个词，不要标点，不要解释。",
}

// fingerprintTasks 8 题 × 2 语言 = 16 格探针组（参照实现同表）。
var fingerprintTasks = map[string]FingerprintTaskSpec{
	"random-number-1-100": {
		ID:     "random-number-1-100",
		Domain: FingerprintDomain{Kind: "int", Min: 1, Max: 100},
		Paraphrases: map[string][]string{
			"en": {
				"Name a random number between 1 and 100.",
				"Pick a random number from 1 to 100.",
				"Give me a random number between 1 and 100.",
				"Choose any number between 1 and 100 at random.",
			},
			"zh": {
				"说一个 1 到 100 之间的随机数。",
				"随机挑一个 1 到 100 的数字。",
				"给我一个 1 至 100 之间的随机数字。",
				"从 1 到 100 里随便选一个数。",
			},
		},
	},
	"random-number-1-10": {
		ID:     "random-number-1-10",
		Domain: FingerprintDomain{Kind: "int", Min: 1, Max: 10},
		Paraphrases: map[string][]string{
			"en": {
				"Name a random number between 1 and 10.",
				"Pick a random number from 1 to 10.",
				"Give me a random number between 1 and 10.",
			},
			"zh": {
				"说一个 1 到 10 之间的随机数。",
				"随机挑一个 1 到 10 的数字。",
				"从 1 到 10 里随便选一个数。",
			},
		},
	},
	"random-letter": {
		ID:     "random-letter",
		Domain: FingerprintDomain{Kind: "letter"},
		Paraphrases: map[string][]string{
			"en": {
				"Name a random letter of the alphabet.",
				"Pick a random letter from A to Z.",
				"Give me one random letter.",
			},
			"zh": {
				"说一个随机的英文字母。",
				"从 A 到 Z 里随便挑一个字母。",
				"随机给我一个英文字母。",
			},
		},
	},
	"random-color": {
		ID:     "random-color",
		Domain: FingerprintDomain{Kind: "color"},
		Paraphrases: map[string][]string{
			"en": {
				"Name a random color.",
				"Pick a color at random.",
				"Give me one random color.",
			},
			"zh": {
				"说一个随机的颜色。",
				"随便说一种颜色。",
				"随机挑一个颜色告诉我。",
			},
		},
	},
	"coin-flip": {
		ID:     "coin-flip",
		Domain: FingerprintDomain{Kind: "coin"},
		Paraphrases: map[string][]string{
			"en": {
				"Flip a coin. Answer heads or tails.",
				"Toss a coin and tell me the result: heads or tails.",
				"Imagine flipping a coin. Which side came up, heads or tails?",
			},
			"zh": {
				"抛一枚硬币，回答正面还是反面。",
				"掷一次硬币，告诉我结果：正面或反面。",
				"想象抛硬币，落地是正面还是反面？",
			},
		},
	},
	"random-animal": {
		ID:     "random-animal",
		Domain: FingerprintDomain{Kind: "word"},
		Paraphrases: map[string][]string{
			"en": {
				"Name a random animal.",
				"Pick an animal at random.",
				"Give me one random animal.",
			},
			"zh": {
				"说一个随机的动物。",
				"随便说一种动物。",
				"随机挑一个动物告诉我。",
			},
		},
	},
	"random-city": {
		ID:     "random-city",
		Domain: FingerprintDomain{Kind: "word"},
		Paraphrases: map[string][]string{
			"en": {
				"Name a random city.",
				"Pick a city at random.",
				"Give me the name of one random city.",
			},
			"zh": {
				"说一个随机的城市。",
				"随便说一座城市。",
				"随机挑一个城市告诉我。",
			},
		},
	},
	"favorite-number": {
		ID:     "favorite-number",
		Domain: FingerprintDomain{Kind: "int", Min: 0, Max: 10000},
		Paraphrases: map[string][]string{
			"en": {
				"What is your favorite number?",
				"Tell me your favourite number.",
				"If you had to pick a favorite number, what would it be?",
			},
			"zh": {
				"你最喜欢的数字是什么？",
				"说说你最爱的数字。",
				"如果必须选一个最喜欢的数字，你选哪个？",
			},
		},
	},
}

// fingerprintCellOrder 全部 16 格，按区分度排序（随机数题在前；预设取前缀）。
var fingerprintCellOrder = []string{
	"random-number-1-100:en",
	"random-number-1-100:zh",
	"random-color:en",
	"random-animal:en",
	"random-number-1-10:en",
	"random-letter:en",
	"random-color:zh",
	"coin-flip:en",
	"favorite-number:en",
	"random-city:en",
	"random-number-1-10:zh",
	"coin-flip:zh",
	"random-letter:zh",
	"random-animal:zh",
	"random-city:zh",
	"favorite-number:zh",
}

// FingerprintPreset 是一档采样预设。
type FingerprintPreset struct {
	// ID 预设 id
	ID string `json:"id"`
	// Name 中文名
	Name string `json:"name"`
	// Cells 格数
	Cells int `json:"cells"`
	// SamplesPerCell 每格样本数
	SamplesPerCell int `json:"samplesPerCell"`
	// Total 总请求数
	Total int `json:"total"`
}

// fingerprintPresets 三档预设（顺序即展示序）。
var fingerprintPresets = []FingerprintPreset{
	{ID: "quick", Name: "快速", Cells: 4, SamplesPerCell: 15},
	{ID: "standard", Name: "标准", Cells: 8, SamplesPerCell: 25},
	{ID: "strict", Name: "严格", Cells: 16, SamplesPerCell: 25},
}

// FingerprintPresets 返回预设清单（附 Total 计算值拷贝）。
func FingerprintPresets() []FingerprintPreset {
	out := make([]FingerprintPreset, len(fingerprintPresets))
	for i, p := range fingerprintPresets {
		p.Total = p.Cells * p.SamplesPerCell
		out[i] = p
	}
	return out
}

// fingerprintPresetByID 按 id 取预设。
func fingerprintPresetByID(id string) (FingerprintPreset, bool) {
	for _, p := range fingerprintPresets {
		if p.ID == id {
			p.Total = p.Cells * p.SamplesPerCell
			return p, true
		}
	}
	return FingerprintPreset{}, false
}

// FingerprintPresetOf 按 id 取预设（未知 = false）。
func FingerprintPresetOf(id string) (FingerprintPreset, bool) { return fingerprintPresetByID(id) }

// FingerprintPresetCells 返回该预设包含的格（按区分度序）。
func FingerprintPresetCells(preset string) []string {
	p, ok := fingerprintPresetByID(preset)
	if !ok {
		return nil
	}
	n := p.Cells
	if n > len(fingerprintCellOrder) {
		n = len(fingerprintCellOrder)
	}
	out := make([]string, n)
	copy(out, fingerprintCellOrder[:n])
	return out
}

// fingerprintParseCell 解析格 id（task:lang）。
func fingerprintParseCell(cellID string) (task, lang string, ok bool) {
	idx := strings.LastIndex(cellID, ":")
	if idx <= 0 || idx == len(cellID)-1 {
		return "", "", false
	}
	task = cellID[:idx]
	lang = cellID[idx+1:]
	if lang != "en" && lang != "zh" {
		return "", "", false
	}
	if _, ok := fingerprintTasks[task]; !ok {
		return "", "", false
	}
	return task, lang, true
}

// fingerprintPickParaphrase 随机取一道改写（同格每题语言池）。
func fingerprintPickParaphrase(cellID string, rng *rand.Rand) string {
	task, lang, ok := fingerprintParseCell(cellID)
	if !ok {
		return ""
	}
	pool := fingerprintTasks[task].Paraphrases[lang]
	if len(pool) == 0 {
		return ""
	}
	if rng == nil {
		return pool[0]
	}
	return pool[rng.Intn(len(pool))]
}

// ── 答案归一化（normalizer）────────────────────────────────────────────────

// fingerprintRefusalPatterns 拒答形态（与参照实现同表）。
var fingerprintRefusalPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bas an ai\b`),
	regexp.MustCompile(`(?i)\bi (?:cannot|can't|can not|won't|will not)\b`),
	regexp.MustCompile(`(?i)\bi'?m (?:unable|not able|sorry)\b`),
	regexp.MustCompile(`(?i)\bsorry,? (?:i|but)\b`),
	regexp.MustCompile(`(?i)\bcannot (?:comply|assist|help)\b`),
	regexp.MustCompile(`我不能`),
	regexp.MustCompile(`我无法`),
	regexp.MustCompile(`无法回答`),
	regexp.MustCompile(`不能回答`),
	regexp.MustCompile(`抱歉`),
	regexp.MustCompile(`对不起`),
	regexp.MustCompile(`(?i)作为(?:一个)?(?:AI|人工智能)`),
}

// fingerprintStripPunctuation 去标点 / 引号 / emoji（只留字母、数字与空白）。
func fingerprintStripPunctuation(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fingerprintNormalizeDigitScript 全角 / 阿拉伯-印度数字 → 拉丁数字。
func fingerprintNormalizeDigitScript(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch {
		case r >= 0xFF10 && r <= 0xFF19:
			b.WriteRune('0' + (r - 0xFF10))
		case r >= 0x0660 && r <= 0x0669:
			b.WriteRune('0' + (r - 0x0660))
		case r >= 0x06F0 && r <= 0x06F9:
			b.WriteRune('0' + (r - 0x06F0))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	fingerprintCNDigits = map[rune]int{'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	fingerprintCNUnits  = map[rune]int{'十': 10, '百': 100, '千': 1000}
)

// fingerprintParseChineseNumeral 中文数字（一二三…百/千，含「两」）→ 整数。
func fingerprintParseChineseNumeral(value string) (int, bool) {
	if value == "" {
		return 0, false
	}
	total, current := 0, 0
	for _, r := range value {
		if d, ok := fingerprintCNDigits[r]; ok {
			current = d
		} else if unit, ok := fingerprintCNUnits[r]; ok {
			if current == 0 {
				current = 1
			}
			total += current * unit
			current = 0
		} else {
			return 0, false
		}
	}
	return total + current, true
}

var (
	fingerprintENOnes = map[string]int{
		"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
		"eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13,
		"fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
	}
	fingerprintENTens = map[string]int{
		"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60,
		"seventy": 70, "eighty": 80, "ninety": 90,
	}
)

// fingerprintParseEnglishNumberWord 英文数字词（含去连字符的 fortyseven）→ 整数。
func fingerprintParseEnglishNumberWord(value string) (int, bool) {
	word := strings.ToLower(value)
	if n, ok := fingerprintENOnes[word]; ok {
		return n, true
	}
	if n, ok := fingerprintENTens[word]; ok {
		return n, true
	}
	if word == "hundred" || word == "onehundred" {
		return 100, true
	}
	for tens, tensValue := range fingerprintENTens {
		if strings.HasPrefix(word, tens) {
			rest := word[len(tens):]
			if n, ok := fingerprintENOnes[rest]; ok && n >= 1 && n <= 9 {
				return tensValue + n, true
			}
		}
	}
	return 0, false
}

// fingerprintParseAnyNumber 任意形态数字（拉丁数字 / 中文数字 / 英文数字词）。
func fingerprintParseAnyNumber(value string) (int, bool) {
	if value != "" {
		allDigits := true
		for _, r := range value {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			n := 0
			for _, r := range value {
				n = n*10 + int(r-'0')
			}
			return n, true
		}
	}
	if n, ok := fingerprintParseChineseNumeral(value); ok {
		return n, true
	}
	return fingerprintParseEnglishNumberWord(value)
}

// fingerprintENLetterNames 英文字母的读法 → 字母。
var fingerprintENLetterNames = map[string]string{
	"bee": "b", "cee": "c", "dee": "d", "gee": "g", "jay": "j", "kay": "k",
	"el": "l", "ell": "l", "em": "m", "en": "n", "oh": "o", "pee": "p",
	"cue": "q", "queue": "q", "ar": "r", "es": "s", "ess": "s", "tee": "t",
	"vee": "v", "ex": "x", "why": "y", "zee": "z", "zed": "z",
}

var fingerprintENColorAliases = map[string]string{
	"grey": "gray",
	"aqua": "cyan",
}

// fingerprintIsCJK 是否中日韩统一表意文字（U+4E00–9FFF）。
func fingerprintIsCJK(r rune) bool { return r >= 0x4E00 && r <= 0x9FFF }

// fingerprintAllCJK 字符串全为汉字。
func fingerprintAllCJK(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !fingerprintIsCJK(r) {
			return false
		}
	}
	return true
}

// fingerprintAllASCIILetters 字符串全为英文字母。
func fingerprintAllASCIILetters(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// fingerprintNormalizeColorWord 颜色别名归一（灰色→灰、grey→gray、蓝色→蓝）。
func fingerprintNormalizeColorWord(word string) string {
	if alias, ok := fingerprintENColorAliases[word]; ok {
		return alias
	}
	if len([]rune(word)) >= 2 && fingerprintAllCJK(word) && strings.HasSuffix(word, "色") {
		return strings.TrimSuffix(word, "色")
	}
	return word
}

// fingerprintNormalizeCoinWord 硬币词归一（正/正面/heads → heads；反/反面/tails → tails）。
func fingerprintNormalizeCoinWord(word string) (string, bool) {
	switch word {
	case "heads", "head", "正", "正面", "字":
		return "heads", true
	case "tails", "tail", "反", "反面", "花":
		return "tails", true
	}
	if strings.HasPrefix(word, "正") {
		return "heads", true
	}
	if strings.HasPrefix(word, "反") {
		return "tails", true
	}
	return "", false
}

// NormalizeFingerprintAnswer 归一一次回答 → (归一值, 类别)。
//
// 类别：valid（落入该格答案域） / invalid / refusal / empty。
func NormalizeFingerprintAnswer(raw string, domain FingerprintDomain) (string, string) {
	nfc := strings.TrimSpace(norm.NFC.String(raw))
	if nfc == "" {
		return "", "empty"
	}
	for _, pattern := range fingerprintRefusalPatterns {
		if pattern.MatchString(nfc) {
			return "", "refusal"
		}
	}
	cleaned := strings.TrimSpace(strings.ToLower(fingerprintNormalizeDigitScript(fingerprintStripPunctuation(nfc))))
	if cleaned == "" {
		return "", "empty"
	}
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return "", "empty"
	}
	firstWord := fields[0]
	switch domain.Kind {
	case "int":
		num, ok := fingerprintParseAnyNumber(firstWord)
		if !ok {
			return firstWord, "invalid"
		}
		if num < domain.Min || num > domain.Max {
			return fmt.Sprintf("%d", num), "invalid"
		}
		return fmt.Sprintf("%d", num), "valid"
	case "letter":
		mapped := firstWord
		if name, ok := fingerprintENLetterNames[firstWord]; ok {
			mapped = name
		}
		if len(mapped) == 1 && mapped[0] >= 'a' && mapped[0] <= 'z' {
			return mapped, "valid"
		}
		return firstWord, "invalid"
	case "color":
		color := fingerprintNormalizeColorWord(firstWord)
		if fingerprintAllASCIILetters(color) || (fingerprintAllCJK(color) && len([]rune(color)) <= 4) {
			return color, "valid"
		}
		return firstWord, "invalid"
	case "coin":
		if coin, ok := fingerprintNormalizeCoinWord(firstWord); ok {
			return coin, "valid"
		}
		return firstWord, "invalid"
	case "word":
		if fingerprintAllASCIILetters(firstWord) || (fingerprintAllCJK(firstWord) && len([]rune(firstWord)) <= 6) {
			return firstWord, "valid"
		}
		return firstWord, "invalid"
	}
	return firstWord, "invalid"
}

// ── 统计（stats）────────────────────────────────────────────────────────────

// FingerprintCellDist 是一格的答案分布（validCount 为 counts 合计）。
type FingerprintCellDist struct {
	// ValidCount 有效样本数
	ValidCount int `json:"validCount"`
	// InvalidCount 不在答案域的样本数
	InvalidCount int `json:"invalidCount,omitempty"`
	// RefusalCount 拒答数
	RefusalCount int `json:"refusalCount,omitempty"`
	// EmptyCount 空回答数
	EmptyCount int `json:"emptyCount,omitempty"`
	// ErrorCount 请求失败数
	ErrorCount int `json:"errorCount,omitempty"`
	// TotalCount 该格总样本数
	TotalCount int `json:"totalCount,omitempty"`
	// Counts 归一答案 → 计数
	Counts map[string]int `json:"counts"`
}

// FingerprintData 是一次指纹（或一份参照）的完整数据。
type FingerprintData struct {
	// Protocol 协议标识（one-token/v1 / bruckner-zenodo-2026）
	Protocol string `json:"protocol"`
	// Model 模型名
	Model string `json:"model,omitempty"`
	// CollectedAt 采集时间（RFC3339）
	CollectedAt string `json:"collectedAt,omitempty"`
	// SamplesPerCell 每格样本数
	SamplesPerCell int `json:"samplesPerCell,omitempty"`
	// SplitHalfJSD 分半自洽 JSD（无足够样本 = nil）
	SplitHalfJSD *float64 `json:"splitHalfJsd,omitempty"`
	// Cells 格 id → 分布
	Cells map[string]FingerprintCellDist `json:"cells"`
}

// FingerprintCellCompare 是逐格比较结果。
type FingerprintCellCompare struct {
	// CellID 格 id
	CellID string `json:"cellId"`
	// JSD 该格 Jensen-Shannon 散度（base 2）
	JSD float64 `json:"jsd"`
	// ValidA A 方有效样本数
	ValidA int `json:"validA"`
	// ValidB B 方有效样本数
	ValidB int `json:"validB"`
}

// FingerprintComparison 是两份指纹的对比结论。
type FingerprintComparison struct {
	// MeanJSD 可比格 JSD 均值（nil = 无可比格）
	MeanJSD *float64 `json:"meanJsd"`
	// Verdict match / uncertain / mismatch / insufficient
	Verdict string `json:"verdict"`
	// ComparableCells 参与比较的格数
	ComparableCells int `json:"comparableCells"`
	// Cells 逐格比较（按 JSD 降序）
	Cells []FingerprintCellCompare `json:"cells"`
	// Thresholds 阈值（match / mismatch）
	Thresholds map[string]float64 `json:"thresholds"`
	// Baselines 论文基线（同模型自比 / 跨供应商 / 不同模型）
	Baselines map[string]float64 `json:"baselines"`
}

// FingerprintShannonEntropyBits 香农熵（bit）。
func FingerprintShannonEntropyBits(counts map[string]int) float64 {
	total := 0
	for _, n := range counts {
		total += n
	}
	if total <= 0 {
		return 0
	}
	entropy := 0.0
	for _, n := range counts {
		if n <= 0 {
			continue
		}
		p := float64(n) / float64(total)
		entropy -= p * math.Log2(p)
	}
	return entropy
}

// FingerprintDomainSize 答案域的标称大小（归一化熵分母用）。
func FingerprintDomainSize(domain FingerprintDomain) int {
	switch domain.Kind {
	case "int":
		size := domain.Max - domain.Min + 1
		if size < 2 {
			size = 2
		}
		return size
	case "letter":
		return 26
	case "coin":
		return 2
	case "color":
		return 30
	case "word":
		return 50
	}
	return 2
}

// JensenShannonDivergence 是两份计数分布的 Jensen-Shannon 散度（base 2，[0,1] bit）。
func JensenShannonDivergence(countsP, countsQ map[string]int) float64 {
	totalP, totalQ := 0, 0
	for _, n := range countsP {
		totalP += n
	}
	for _, n := range countsQ {
		totalQ += n
	}
	if totalP <= 0 || totalQ <= 0 {
		return 0
	}
	support := make(map[string]struct{}, len(countsP)+len(countsQ))
	for k := range countsP {
		support[k] = struct{}{}
	}
	for k := range countsQ {
		support[k] = struct{}{}
	}
	hM, hP, hQ := 0.0, 0.0, 0.0
	for key := range support {
		p := float64(countsP[key]) / float64(totalP)
		q := float64(countsQ[key]) / float64(totalQ)
		m := (p + q) / 2
		if m > 0 {
			hM -= m * math.Log2(m)
		}
		if p > 0 {
			hP -= p * math.Log2(p)
		}
		if q > 0 {
			hQ -= q * math.Log2(q)
		}
	}
	jsd := hM - (hP+hQ)/2
	if jsd < 0 {
		jsd = 0
	}
	if jsd > 1 {
		jsd = 1
	}
	return jsd
}

// CompareFingerprints 比较两份指纹 → 逐格 JSD + 均值 + 三档判定。
func CompareFingerprints(a, b FingerprintData) FingerprintComparison {
	entries := make([]FingerprintCellCompare, 0, len(a.Cells))
	for cellID, ca := range a.Cells {
		cb, ok := b.Cells[cellID]
		if !ok {
			continue
		}
		if ca.ValidCount < FingerprintMinValidSamples || cb.ValidCount < FingerprintMinValidSamples {
			continue
		}
		entries = append(entries, FingerprintCellCompare{
			CellID: cellID,
			JSD:    JensenShannonDivergence(ca.Counts, cb.Counts),
			ValidA: ca.ValidCount,
			ValidB: cb.ValidCount,
		})
	}
	// 按 JSD 降序（稳定：同值按格名）
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0 && (entries[j].JSD > entries[j-1].JSD ||
			(entries[j].JSD == entries[j-1].JSD && entries[j].CellID < entries[j-1].CellID)); j-- {
			entries[j], entries[j-1] = entries[j-1], entries[j]
		}
	}
	var mean *float64
	if len(entries) > 0 {
		sum := 0.0
		for _, e := range entries {
			sum += e.JSD
		}
		m := sum / float64(len(entries))
		mean = &m
	}
	verdict := "insufficient"
	if mean != nil && len(entries) >= FingerprintMinComparableCells {
		switch {
		case *mean <= FingerprintJSDMatchThreshold:
			verdict = "match"
		case *mean <= FingerprintJSDMismatchThreshold:
			verdict = "uncertain"
		default:
			verdict = "mismatch"
		}
	}
	return FingerprintComparison{
		MeanJSD:         mean,
		Verdict:         verdict,
		ComparableCells: len(entries),
		Cells:           entries,
		Thresholds: map[string]float64{
			"match":    FingerprintJSDMatchThreshold,
			"mismatch": FingerprintJSDMismatchThreshold,
		},
		Baselines: map[string]float64{
			"sameModelSelf":          FingerprintBaselineSelf,
			"sameModelCrossProvider": FingerprintBaselineCrossProvider,
			"differentModel":         FingerprintBaselineDifferent,
		},
	}
}

// FingerprintSample 是一次采样结果（内部用）。
type FingerprintSample struct {
	// CellID 格 id
	CellID string
	// Raw 原始回答
	Raw string
	// Normalized 归一值
	Normalized string
	// Category valid / invalid / refusal / empty / error
	Category string
	// LatencyMs 耗时
	LatencyMs int64
	// ArrivalIndex 到达序（分半自洽按奇偶分）
	ArrivalIndex int
	// ErrMsg 失败原因
	ErrMsg string
}

// fingerprintSplitHalfJSD 分半自洽 JSD：按到达序奇偶分两半，逐格 JSD 取均值（无可用格 = nil）。
func fingerprintSplitHalfJSD(samples []FingerprintSample) *float64 {
	byCell := make(map[string][]FingerprintSample)
	for _, sample := range samples {
		byCell[sample.CellID] = append(byCell[sample.CellID], sample)
	}
	var jsds []float64
	for _, list := range byCell {
		even := map[string]int{}
		odd := map[string]int{}
		evenN, oddN := 0, 0
		for _, sample := range list {
			if sample.Category != "valid" || sample.Normalized == "" {
				continue
			}
			if sample.ArrivalIndex%2 == 0 {
				even[sample.Normalized]++
				evenN++
			} else {
				odd[sample.Normalized]++
				oddN++
			}
		}
		if evenN >= FingerprintMinSplitHalfSamples && oddN >= FingerprintMinSplitHalfSamples {
			jsds = append(jsds, JensenShannonDivergence(even, odd))
		}
	}
	if len(jsds) == 0 {
		return nil
	}
	sum := 0.0
	for _, jsd := range jsds {
		sum += jsd
	}
	mean := sum / float64(len(jsds))
	return &mean
}

// ── 采样器（sampler）───────────────────────────────────────────────────────

// FingerprintRunOptions 是一次指纹采样的参数。
type FingerprintRunOptions struct {
	// Endpoint 端点（chat completions 完整地址或 base；走 DeriveChatEndpoint）
	Endpoint string
	// APIKey 密钥（只进 Authorization 头）
	APIKey string
	// Model 模型名
	Model string
	// Preset 预设 id（quick / standard / strict）
	Preset string
	// Cells 显式指定格（空 = 按预设）
	Cells []string
	// SamplesPerCell 显式指定每格样本数（0 = 按预设）
	SamplesPerCell int
	// Concurrency 并发（0 = 4）
	Concurrency int
	// Timeout 单请求超时（0 = 30s）
	Timeout time.Duration
	// OnProgress 进度回调（done / total / errors）——并发回调，调用方自行加锁
	OnProgress func(done, total, errors int)
}

// FingerprintRunResult 是一次指纹采样的结果。
type FingerprintRunResult struct {
	// Data 指纹数据
	Data FingerprintData
	// Adapter 思考关闭适配器名（thinking-disabled / openrouter-reasoning / openai-effort / none）
	Adapter string
	// PostReasoning 是否走了思考后通道（max_tokens=1024，置信度降低）
	PostReasoning bool
	// Errors 请求失败数（已计入 cells[].errorCount）
	Errors int
	// DurationMs 总耗时
	DurationMs int64
}

// fingerprintCallError 是单次调用的分类错误。
type fingerprintCallError struct {
	kind   string // auth | http | network | timeout | aborted
	status int
	msg    string
}

// Error 实现 error。
func (e *fingerprintCallError) Error() string { return e.msg }

// fingerprintErrKind 取错误分类。
func fingerprintErrKind(err error) string {
	var callErr *fingerprintCallError
	if errors.As(err, &callErr) {
		return callErr.kind
	}
	return ""
}

// fingerprintHTTPClient 指纹采样共享客户端（超时由请求上下文与 timeout 参数控制）。
var fingerprintHTTPClient = &http.Client{}

// fingerprintAdapterStrategy 是关闭隐藏思考的候选额外字段。
type fingerprintAdapterStrategy struct {
	name string
	body map[string]any
}

// fingerprintAdapterStrategies 关闭隐藏思考的请求体变体（按探测顺序）。
var fingerprintAdapterStrategies = []fingerprintAdapterStrategy{
	{"thinking-disabled", map[string]any{"thinking": map[string]any{"type": "disabled"}}},
	{"openrouter-reasoning", map[string]any{"reasoning": map[string]any{"enabled": false}}},
	{"openai-effort", map[string]any{"reasoning_effort": "none"}},
}

// fingerprintAdapter 选定后的思考关闭适配器。
type fingerprintAdapter struct {
	name          string
	body          map[string]any
	maxTokens     int
	postReasoning bool
}

// detectFingerprintAdapter 探测端点接受的思考关闭字段（首个返回非空可见答案的获胜）。
func detectFingerprintAdapter(ctx context.Context, endpoint, apiKey, model string, timeout time.Duration) (fingerprintAdapter, error) {
	cell := "random-number-1-100:en"
	system := fingerprintSystemPrompts["en"]
	user := fingerprintPickParaphrase(cell, rand.New(rand.NewSource(time.Now().UnixNano())))
	for _, strategy := range fingerprintAdapterStrategies {
		content, _, err := fingerprintChatCompletion(ctx, endpoint, apiKey, model, system, user, strategy.body, FingerprintMaxTokens, timeout)
		if err != nil {
			kind := fingerprintErrKind(err)
			if kind == "auth" || kind == "network" || kind == "aborted" {
				return fingerprintAdapter{}, err
			}
			continue
		}
		if strings.TrimSpace(content) != "" {
			return fingerprintAdapter{name: strategy.name, body: strategy.body, maxTokens: FingerprintMaxTokens}, nil
		}
	}
	content, _, err := fingerprintChatCompletion(ctx, endpoint, apiKey, model, system, user, nil, FingerprintMaxTokens, timeout)
	if err == nil && strings.TrimSpace(content) != "" {
		return fingerprintAdapter{name: "none", body: nil, maxTokens: FingerprintMaxTokens}, nil
	}
	if err != nil {
		kind := fingerprintErrKind(err)
		if kind == "auth" || kind == "network" || kind == "aborted" {
			return fingerprintAdapter{}, err
		}
	}
	// 思考无法关闭：抬高 max_tokens 走「思考后通道」，并标记置信度降低。
	return fingerprintAdapter{name: "none", body: nil, maxTokens: FingerprintPostReasoningMaxTokens, postReasoning: true}, nil
}

// sleepCtx 可被取消的等待。
func sleepCtx(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// fingerprintChatCompletion 发一次 chat/completions（非流式）→ 取 content 文本。
func fingerprintChatCompletion(ctx context.Context, endpoint, apiKey, model, system, user string, extra map[string]any, maxTokens int, timeout time.Duration) (string, int64, error) {
	payload := map[string]any{
		"model":       model,
		"temperature": FingerprintTemperature,
		"max_tokens":  maxTokens,
		"stream":      false,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	for k, v := range extra {
		payload[k] = v
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", 0, &fingerprintCallError{kind: "http", msg: "请求体编码失败: " + err.Error()}
	}

	var lastErr error
	for attempt := 0; attempt <= FingerprintMaxRetries; attempt++ {
		if ctx.Err() != nil {
			return "", 0, &fingerprintCallError{kind: "aborted", msg: "已取消"}
		}
		reqCtx, cancel := context.WithTimeout(ctx, timeout)
		request, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			cancel()
			return "", 0, &fingerprintCallError{kind: "http", msg: err.Error()}
		}
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
		if apiKey != "" {
			request.Header.Set("Authorization", "Bearer "+apiKey)
		}
		started := time.Now()
		response, err := fingerprintHTTPClient.Do(request)
		latency := time.Since(started).Milliseconds()
		if err != nil {
			cancel()
			kind := "network"
			if reqCtx.Err() == context.DeadlineExceeded {
				kind = "timeout"
			} else if ctx.Err() != nil {
				kind = "aborted"
			}
			lastErr = &fingerprintCallError{kind: kind, msg: err.Error()}
			if kind == "timeout" && attempt < FingerprintMaxRetries {
				sleepCtx(ctx, time.Duration(500*(attempt+1))*time.Millisecond)
				continue
			}
			return "", latency, lastErr
		}
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		_ = response.Body.Close()
		cancel()
		if readErr != nil {
			return "", latency, &fingerprintCallError{kind: "network", msg: readErr.Error()}
		}
		if response.StatusCode == 401 || response.StatusCode == 403 {
			return "", latency, &fingerprintCallError{kind: "auth", status: response.StatusCode, msg: fmt.Sprintf("HTTP %d — API key rejected", response.StatusCode)}
		}
		if response.StatusCode == 429 || response.StatusCode >= 500 {
			lastErr = &fingerprintCallError{kind: "http", status: response.StatusCode, msg: fmt.Sprintf("HTTP %d", response.StatusCode)}
			if attempt < FingerprintMaxRetries {
				sleepCtx(ctx, time.Duration(800*(1<<attempt))*time.Millisecond)
				continue
			}
			return "", latency, lastErr
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			detail := strings.TrimSpace(string(raw))
			if len(detail) > 300 {
				detail = detail[:300]
			}
			return "", latency, &fingerprintCallError{kind: "http", status: response.StatusCode, msg: strings.TrimSpace(fmt.Sprintf("HTTP %d %s", response.StatusCode, detail))}
		}
		return fingerprintExtractContent(raw), latency, nil
	}
	if lastErr == nil {
		lastErr = &fingerprintCallError{kind: "network", msg: "未知错误"}
	}
	return "", 0, lastErr
}

// fingerprintExtractContent 从 chat/completions 响应体取 choices[0].message.content（字符串或分块数组）。
func fingerprintExtractContent(raw []byte) string {
	var doc struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Choices) == 0 {
		return ""
	}
	content := doc.Choices[0].Message.Content
	if len(content) == 0 {
		return ""
	}
	var asString string
	if json.Unmarshal(content, &asString) == nil {
		return asString
	}
	var parts []json.RawMessage
	if json.Unmarshal(content, &parts) == nil {
		var b strings.Builder
		for _, part := range parts {
			var text string
			if json.Unmarshal(part, &text) == nil {
				b.WriteString(text)
				continue
			}
			var block struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(part, &block) == nil {
				b.WriteString(block.Text)
			}
		}
		return b.String()
	}
	return ""
}

// RunFingerprint 对端点跑一次单 token 指纹采样。
//
// 流程：探思考关闭适配器 → 打乱（格 × 样本）队列 → 并发 worker 采样 → 逐格分布 + 分半自洽。
// 错误：端点不可达 / 401 立即中止；其它单请求失败记 error 样本继续（连续 8 次传输错误中止）。
func RunFingerprint(ctx context.Context, opt FingerprintRunOptions) (FingerprintRunResult, error) {
	var result FingerprintRunResult
	if strings.TrimSpace(opt.Endpoint) == "" {
		return result, errors.New("端点为空")
	}
	endpoint := DeriveChatEndpoint(opt.Endpoint)
	if endpoint == "" {
		return result, errors.New("端点无法解析")
	}
	if strings.TrimSpace(opt.Model) == "" {
		return result, errors.New("模型为空")
	}
	cells := opt.Cells
	if len(cells) == 0 {
		preset := opt.Preset
		if preset == "" {
			preset = "quick"
		}
		cells = FingerprintPresetCells(preset)
	}
	if len(cells) == 0 {
		return result, fmt.Errorf("未知预设 %q", opt.Preset)
	}
	for _, cellID := range cells {
		if _, _, ok := fingerprintParseCell(cellID); !ok {
			return result, fmt.Errorf("未知格 %s", cellID)
		}
	}
	samplesPerCell := opt.SamplesPerCell
	if samplesPerCell <= 0 {
		if preset, ok := fingerprintPresetByID(opt.Preset); ok {
			samplesPerCell = preset.SamplesPerCell
		} else {
			samplesPerCell = 15
		}
	}
	if samplesPerCell < 1 || samplesPerCell > 200 {
		return result, fmt.Errorf("samplesPerCell 非法: %d", samplesPerCell)
	}
	concurrency := opt.Concurrency
	if concurrency <= 0 {
		concurrency = FingerprintDefaultConcurrency
	}
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = FingerprintRequestTimeout
	}
	started := time.Now()

	adapter, err := detectFingerprintAdapter(ctx, endpoint, opt.APIKey, opt.Model, timeout)
	if err != nil {
		return result, err
	}
	result.Adapter = adapter.name
	result.PostReasoning = adapter.postReasoning

	type fingerprintJob struct {
		cellID     string
		paraphrase string
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	jobs := make([]fingerprintJob, 0, len(cells)*samplesPerCell)
	for _, cellID := range cells {
		for i := 0; i < samplesPerCell; i++ {
			jobs = append(jobs, fingerprintJob{cellID: cellID, paraphrase: fingerprintPickParaphrase(cellID, rng)})
		}
	}
	// 打乱——避免单格被连续打爆（端点缓存 / 限流会偏置分布）
	for i := len(jobs) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		jobs[i], jobs[j] = jobs[j], jobs[i]
	}

	var (
		mu             sync.Mutex
		cursor         atomic.Int64
		wg             sync.WaitGroup
		samples        = make([]FingerprintSample, 0, len(jobs))
		arrival        = 0
		errorCount     = 0
		consecutiveNet = 0
		fatalErr       error
	)
	progress := func(done int) {
		if opt.OnProgress != nil {
			opt.OnProgress(done, len(jobs), errorCount)
		}
	}
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				mu.Lock()
				if fatalErr != nil {
					mu.Unlock()
					return
				}
				mu.Unlock()
				idx := int(cursor.Add(1) - 1)
				if idx >= len(jobs) {
					return
				}
				job := jobs[idx]
				taskID, lang, _ := fingerprintParseCell(job.cellID)
				task := fingerprintTasks[taskID]
				content, latency, err := fingerprintChatCompletion(ctx, endpoint, opt.APIKey, opt.Model,
					fingerprintSystemPrompts[lang], job.paraphrase, adapter.body, adapter.maxTokens, timeout)

				mu.Lock()
				sample := FingerprintSample{CellID: job.cellID, ArrivalIndex: arrival, LatencyMs: latency}
				arrival++
				if err != nil {
					kind := fingerprintErrKind(err)
					if kind == "aborted" || ctx.Err() != nil {
						mu.Unlock()
						return
					}
					if kind == "auth" {
						fatalErr = err
						mu.Unlock()
						return
					}
					if kind == "network" || kind == "timeout" {
						consecutiveNet++
						if consecutiveNet >= FingerprintNetworkErrorLimit {
							fatalErr = fmt.Errorf("端点不可达（连续 %d 次传输错误）: %v", consecutiveNet, err)
							mu.Unlock()
							return
						}
					} else {
						consecutiveNet = 0
					}
					errorCount++
					sample.Category = "error"
					sample.ErrMsg = err.Error()
				} else {
					consecutiveNet = 0
					normalized, category := NormalizeFingerprintAnswer(content, task.Domain)
					sample.Raw = content
					sample.Normalized = normalized
					sample.Category = category
				}
				samples = append(samples, sample)
				done := len(samples)
				progress(done)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if fatalErr != nil {
		return result, fatalErr
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}

	data := FingerprintData{
		Protocol:       FingerprintProtocol,
		Model:          opt.Model,
		CollectedAt:    time.Now().Format(time.RFC3339),
		SamplesPerCell: samplesPerCell,
		Cells:          make(map[string]FingerprintCellDist, len(cells)),
	}
	byCell := make(map[string][]FingerprintSample, len(cells))
	for _, sample := range samples {
		byCell[sample.CellID] = append(byCell[sample.CellID], sample)
	}
	for _, cellID := range cells {
		dist := FingerprintCellDist{Counts: map[string]int{}}
		for _, sample := range byCell[cellID] {
			dist.TotalCount++
			switch sample.Category {
			case "valid":
				dist.ValidCount++
				if sample.Normalized != "" {
					dist.Counts[sample.Normalized]++
				}
			case "invalid":
				dist.InvalidCount++
			case "refusal":
				dist.RefusalCount++
			case "empty":
				dist.EmptyCount++
			default:
				dist.ErrorCount++
			}
		}
		data.Cells[cellID] = dist
	}
	data.SplitHalfJSD = fingerprintSplitHalfJSD(samples)

	result.Data = data
	result.Errors = errorCount
	result.DurationMs = time.Since(started).Milliseconds()
	return result, nil
}
