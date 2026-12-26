package llm

// 内置参照指纹——来自论文公开数据集（Zenodo 2026 · CC-BY-4.0）的 176 模型快照
// （dreamor/llm-fingerprint reference.json · MIT · generated 2026-07-21），
// 由 tools/fpgen 按本包 8 题 × 2 语 battery 取 16 格、重归一化答案后生成（172 个模型有数据）。
//
// 注意（必须如实传达给 UI）：数据集用论文自己的 prompt 协议采集，与本包 16 格 battery 的
// 提示词不同——对比只能作「指示性」参考（论文实测换 system prompt 本身会让 JSD 偏 0.44）。
// 严格验证应先在自己信任的端点上跑一次指纹并存为参照，再与可疑端点对比。

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed fingerprint_bundled.json
var fingerprintBundledJSON []byte

// FingerprintRef 是一份参照指纹（内置论文数据集 或 本机保存）。
type FingerprintRef struct {
	// Name 参照名（唯一键；保存的参照用它定位）
	Name string `json:"name"`
	// Model 模型名
	Model string `json:"model"`
	// Source bundled | saved
	Source string `json:"source"`
	// Protocol 采集协议（one-token/v1 / bruckner-zenodo-2026）
	Protocol string `json:"protocol,omitempty"`
	// CollectedAt 采集日期 / 时间
	CollectedAt string `json:"collectedAt,omitempty"`
	// Channel 采集渠道（如 openrouter）
	Channel string `json:"channel,omitempty"`
	// SamplesPerCell 每格样本数
	SamplesPerCell int `json:"samplesPerCell,omitempty"`
	// Note 说明 / 注意
	Note string `json:"note,omitempty"`
	// Cells 格 id → 分布
	Cells map[string]FingerprintCellDist `json:"cells"`
}

var (
	fingerprintBundledOnce sync.Once
	fingerprintBundledRefs []FingerprintRef
	fingerprintBundledErr  error
)

// BundledFingerprintRefs 返回随包内置的公开参照指纹（172 个模型 · dreamor/llm-fingerprint 快照）。
func BundledFingerprintRefs() ([]FingerprintRef, error) {
	fingerprintBundledOnce.Do(func() {
		var doc struct {
			FormatVersion  int    `json:"formatVersion"`
			Protocol       string `json:"protocol"`
			SamplesPerCell int    `json:"samplesPerCell"`
			Source         struct {
				Dataset string `json:"dataset"`
				Author  string `json:"author"`
				DOI     string `json:"datasetDoi"`
				Paper   string `json:"paper"`
				License string `json:"license"`
				Note    string `json:"note"`
			} `json:"source"`
			Models []struct {
				Name        string                         `json:"name"`
				Model       string                         `json:"model"`
				CollectedAt string                         `json:"collectedAt"`
				Channel     string                         `json:"channel"`
				Cells       map[string]FingerprintCellDist `json:"cells"`
			} `json:"models"`
		}
		if err := json.Unmarshal(fingerprintBundledJSON, &doc); err != nil {
			fingerprintBundledErr = err
			return
		}
		out := make([]FingerprintRef, 0, len(doc.Models))
		for _, m := range doc.Models {
			name := m.Name
			if name == "" {
				name = m.Model
			}
			out = append(out, FingerprintRef{
				Name:           name,
				Model:          m.Model,
				Source:         "bundled",
				Protocol:       doc.Protocol,
				CollectedAt:    m.CollectedAt,
				Channel:        m.Channel,
				SamplesPerCell: doc.SamplesPerCell,
				Note:           "论文公开数据集（" + doc.Source.DOI + "，" + doc.Source.License + "）· 论文 prompt 协议采样，与本 battery 提示词不同——仅作指示性参考",
				Cells:          m.Cells,
			})
		}
		fingerprintBundledRefs = out
	})
	return fingerprintBundledRefs, fingerprintBundledErr
}
