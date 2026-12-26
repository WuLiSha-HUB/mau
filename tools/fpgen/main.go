// fpgen —— 把 dreamor/llm-fingerprint 的 reference.json 转成 Mau 内置参照 fingerprint_bundled.json。
//
// 用法（仓库根）：
//
//	go build -o ../tools/CatTemp/fpgen.exe ./tools/fpgen
//	fpgen.exe -in ../tools/Downloads/dreamor-reference.json -out host/llm/fingerprint_bundled.json
//
// 只是数据生成工具（不是运行期依赖）：读取公开参照库的 176 模型 × 15 题 × 4 语全量分布，
// 取与本包 8 题 × 2 语 = 16 格 battery 对应的格，用本包归一化器重归一答案（llm.NormalizeFingerprintAnswer）
// 并还原计数（round(probability × n_valid) · 最大余数法补和）。
//
// 边界：数据是论文 prompt 协议采集（非本包 battery 提示词）——参照仅作指示性。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"

	"cathome5/host/llm"
)

// taskMap dreamor task_id → 本包 battery 任务 id（只映射本包 8 题）。
var taskMap = map[string]string{
	"num100-random": "random-number-1-100",
	"num10-random":  "random-number-1-10",
	"letter-random": "random-letter",
	"color-random":  "random-color",
	"coin-flip":     "coin-flip",
	"animal-random": "random-animal",
	"city-random":   "random-city",
	"num-favorite":  "favorite-number",
}

// taskDomains 本包 8 题的答案域（与 llm.fingerprintTasks 一致——改 battery 时同步）。
var taskDomains = map[string]llm.FingerprintDomain{
	"random-number-1-100": {Kind: "int", Min: 1, Max: 100},
	"random-number-1-10":  {Kind: "int", Min: 1, Max: 10},
	"random-letter":       {Kind: "letter"},
	"random-color":        {Kind: "color"},
	"coin-flip":           {Kind: "coin"},
	"random-animal":       {Kind: "word"},
	"random-city":         {Kind: "word"},
	"favorite-number":     {Kind: "int", Min: 0, Max: 10000},
}

// dreamorCell 是 reference.json 的 distributions 元素。
type dreamorCell struct {
	Model        string             `json:"model"`
	TaskID       string             `json:"task_id"`
	Lang         string             `json:"lang"`
	Temperature  float64            `json:"temperature"`
	NValid       int                `json:"n_valid"`
	NOffFormat   int                `json:"n_off_format"`
	ValidityRate float64            `json:"validity_rate"`
	Dist         map[string]float64 `json:"dist"`
}

// dreamorDoc 是 reference.json 顶层。
type dreamorDoc struct {
	GeneratedUTC  string        `json:"generated_utc"`
	NCells        int           `json:"n_cells"`
	Distributions []dreamorCell `json:"distributions"`
}

// bundledCell 是输出的一格（validCount + counts）。
type bundledCell struct {
	ValidCount int            `json:"validCount"`
	Counts     map[string]int `json:"counts"`
}

// bundledModel 是输出的一个模型参照。
type bundledModel struct {
	Name        string                 `json:"name"`
	Model       string                 `json:"model"`
	CollectedAt string                 `json:"collectedAt"`
	Channel     string                 `json:"channel"`
	Cells       map[string]bundledCell `json:"cells"`
}

// bundledSource 是输出的 source 段。
type bundledSource struct {
	Dataset    string `json:"dataset"`
	Author     string `json:"author"`
	DatasetDOI string `json:"datasetDoi"`
	Paper      string `json:"paper"`
	License    string `json:"license"`
	Note       string `json:"note"`
}

// bundledDoc 是输出的顶层。
type bundledDoc struct {
	FormatVersion  int            `json:"formatVersion"`
	Protocol       string         `json:"protocol"`
	SamplesPerCell int            `json:"samplesPerCell"`
	Source         bundledSource  `json:"source"`
	Models         []bundledModel `json:"models"`
}

// coinAlias 把 dreamor 的硬币简写 h/t 还原成 heads/tails（本包归一化器只认后者）。
func coinAlias(taskID, answer string) string {
	if taskID != "coin-flip" {
		return answer
	}
	switch answer {
	case "h", "H":
		return "heads"
	case "t", "T":
		return "tails"
	}
	return answer
}

// scaleCounts 按概率还原计数（最大余数法保和 = round(totalProb × nValid)）。
func scaleCounts(probs map[string]float64, nValid int) map[string]int {
	if nValid <= 0 || len(probs) == 0 {
		return nil
	}
	total := 0.0
	for _, p := range probs {
		total += p
	}
	if total <= 0 {
		return nil
	}
	keys := make([]string, 0, len(probs))
	for k := range probs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	target := int(math.Round(total * float64(nValid)))
	if target <= 0 {
		return nil
	}
	out := make(map[string]int, len(keys))
	frac := make(map[string]float64, len(keys))
	sum := 0
	for _, k := range keys {
		raw := probs[k] * float64(nValid)
		f := int(math.Floor(raw))
		out[k] = f
		frac[k] = raw - float64(f)
		sum += f
	}
	remaining := target - sum
	if remaining > 0 {
		order := append([]string(nil), keys...)
		sort.SliceStable(order, func(i, j int) bool { return frac[order[i]] > frac[order[j]] })
		for i := 0; remaining > 0 && i < len(order); i++ {
			out[order[i]]++
			remaining--
		}
	}
	res := make(map[string]int, len(out))
	for k, v := range out {
		if v > 0 {
			res[k] = v
		}
	}
	return res
}

func main() {
	inPath := flag.String("in", `D:\Mau\WorkSpace\tools\Downloads\dreamor-reference.json`, "dreamor reference.json 路径")
	outPath := flag.String("out", `D:\Mau\WorkSpace\Mau\host\llm\fingerprint_bundled.json`, "输出 fingerprint_bundled.json 路径")
	collectedAt := flag.String("collected-at", "2026-07-21", "参照快照日期（reference.json generated_utc 日期）")
	flag.Parse()

	raw, err := os.ReadFile(*inPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读输入失败:", err)
		os.Exit(1)
	}
	var doc dreamorDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		fmt.Fprintln(os.Stderr, "解析输入失败:", err)
		os.Exit(1)
	}

	// 聚合：model → cellID → 归一化答案 → 概率质量（先按归一化 merge 再还原计数）
	type acc struct {
		nValid int
		probs  map[string]float64
	}
	byModel := map[string]map[string]*acc{}
	for _, cell := range doc.Distributions {
		if cell.Lang != "en" && cell.Lang != "zh" {
			continue
		}
		ourTask, ok := taskMap[cell.TaskID]
		if !ok {
			continue
		}
		domain := taskDomains[ourTask]
		cellID := ourTask + ":" + cell.Lang
		cells := byModel[cell.Model]
		if cells == nil {
			cells = map[string]*acc{}
			byModel[cell.Model] = cells
		}
		a := cells[cellID]
		if a == nil {
			a = &acc{nValid: cell.NValid, probs: map[string]float64{}}
			cells[cellID] = a
		}
		for answer, p := range cell.Dist {
			if p <= 0 {
				continue
			}
			norm, cat := llm.NormalizeFingerprintAnswer(coinAlias(cell.TaskID, answer), domain)
			if cat != "valid" || norm == "" {
				continue
			}
			a.probs[norm] += p
		}
	}

	models := make([]bundledModel, 0, len(byModel))
	for modelName, cells := range byModel {
		outCells := make(map[string]bundledCell, len(cells))
		for cellID, a := range cells {
			counts := scaleCounts(a.probs, a.nValid)
			if len(counts) == 0 {
				continue
			}
			valid := 0
			for _, n := range counts {
				valid += n
			}
			outCells[cellID] = bundledCell{ValidCount: valid, Counts: counts}
		}
		if len(outCells) == 0 {
			continue
		}
		models = append(models, bundledModel{
			Name:        modelName,
			Model:       modelName,
			CollectedAt: *collectedAt,
			Channel:     "openrouter",
			Cells:       outCells,
		})
	}
	sort.Slice(models, func(i, j int) bool { return models[i].Name < models[j].Name })

	out := bundledDoc{
		FormatVersion:  1,
		Protocol:       "bruckner-zenodo-2026",
		SamplesPerCell: 30,
		Source: bundledSource{
			Dataset:    "Single-token output distributions as behavioral fingerprints of large language models",
			Author:     "Tomáš Bruckner (Prague University of Economics and Business)",
			DatasetDOI: "10.5281/zenodo.21278557",
			Paper:      "arXiv:2607.10252",
			License:    "CC-BY-4.0",
			Note:       "176-model snapshot distributed via dreamor/llm-fingerprint (MIT, reference.json generated " + doc.GeneratedUTC + "). Counts reconstructed as round(probability × n_valid); answers re-normalized with this package's normalizer. Collected via OpenRouter under the paper's prompt protocol (not this package's battery), so comparisons against these samples are indicative rather than strict.",
		},
		Models: models,
	}
	enc, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "编码失败:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outPath, append(enc, '\n'), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写输出失败:", err)
		os.Exit(1)
	}
	fmt.Printf("模型 %d 个 → %s（%d 字节）\n", len(models), *outPath, len(enc)+1)
}
