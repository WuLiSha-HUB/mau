package db

// 嵌入服务——模型目录 / Python 解释器 / 脚本路径 + 一次性子进程批量嵌入（对齐 C# EmbeddingService）。
// 模型缺失或加载失败不 panic：TryEmbed 返回 error（调用方据此降级并出声）。
// 推理走外部 Python 子进程（onnxruntime）：stdin 传 JSON 请求，stdout 读 JSON 响应（见 tools/py/bge_embed.py）。

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// DefaultModelID 默认模型标识（bge-small-zh-v1.5）。
const DefaultModelID = "bge-small-zh-v1.5"

// requiredModelFiles 模型必需件（缺任一即不可用）。
var requiredModelFiles = []string{"model.onnx", "tokenizer.json", "vocab.txt", "config.json"}

// EmbeddingService 嵌入服务——模型目录 + Python 解释器 + 脚本（懒加载：每次嵌入起一次子进程）。
type EmbeddingService struct {
	// modelDir 模型目录绝对路径
	modelDir string
	// modelID 模型标识
	modelID string
	// python Python 解释器路径（须带 onnxruntime）
	python string
	// script 嵌入脚本路径（tools/py/bge_embed.py）
	script string
	// logf 观测日志出口（nil = 不出声）
	logf func(level int, message string)
	// mu 串行保护（一次一个子进程）
	mu sync.Mutex
}

// NewEmbeddingService 构造——只记路径，不加载模型。
func NewEmbeddingService(modelDir, modelID, python, script string) *EmbeddingService {
	if modelID == "" {
		modelID = DefaultModelID
	}
	return &EmbeddingService{modelDir: modelDir, modelID: modelID, python: python, script: script}
}

// ModelID 模型标识。
func (e *EmbeddingService) ModelID() string { return e.modelID }

// ModelDir 模型目录。
func (e *EmbeddingService) ModelDir() string { return e.modelDir }

// SetLogger 设置观测日志出口。
func (e *EmbeddingService) SetLogger(logf func(level int, message string)) { e.logf = logf }

// IsAvailable 模型必需件与解释器 / 脚本是否齐备（只查文件存在性，不加载模型）。
func (e *EmbeddingService) IsAvailable() bool {
	if e == nil || e.python == "" || e.script == "" {
		return false
	}
	if _, err := os.Stat(e.python); err != nil {
		return false
	}
	if _, err := os.Stat(e.script); err != nil {
		return false
	}
	for _, name := range requiredModelFiles {
		if _, err := os.Stat(filepath.Join(e.modelDir, name)); err != nil {
			return false
		}
	}
	return true
}

// embedRequest 是给 Python 子进程的 JSON 请求。
type embedRequest struct {
	// IsQuery true = 查询侧（加指令前缀）；false = 文档侧
	IsQuery bool `json:"isQuery"`
	// Texts 待嵌入文本
	Texts []string `json:"texts"`
}

// embedResponse 是 Python 子进程的 JSON 响应。
type embedResponse struct {
	// OK 成功标志
	OK bool `json:"ok"`
	// Error 失败原因
	Error string `json:"error"`
	// Dim 向量维度
	Dim int `json:"dim"`
	// Vectors 与 texts 同序的 L2 归一化向量
	Vectors [][]float32 `json:"vectors"`
}

// TryEmbed 批量嵌入——起一次 Python 子进程（stdin JSON → stdout JSON）。
func (e *EmbeddingService) TryEmbed(texts []string, isQuery bool) ([][]float32, error) {
	if e == nil {
		return nil, errors.New("嵌入服务未注入")
	}
	for _, name := range requiredModelFiles {
		if _, err := os.Stat(filepath.Join(e.modelDir, name)); err != nil {
			return nil, errors.New("模型文件缺失（" + name + "）: " + e.modelDir)
		}
	}
	if e.python == "" || e.script == "" {
		return nil, errEmbedNotConfigured
	}
	payload, err := json.Marshal(embedRequest{IsQuery: isQuery, Texts: texts})
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	cmd := exec.Command(e.python, "-u", e.script, "--model", e.modelDir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(payload)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(firstLine(errBuf.String()))
		if detail != "" {
			return nil, errors.New("嵌入推理失败: " + err.Error() + "（" + detail + "）")
		}
		return nil, errors.New("嵌入推理失败: " + err.Error())
	}
	var resp embedResponse
	if err := json.Unmarshal(outBuf.Bytes(), &resp); err != nil {
		return nil, errors.New("嵌入输出解析失败: " + err.Error())
	}
	if !resp.OK {
		return nil, errors.New(resp.Error)
	}
	return resp.Vectors, nil
}

// firstLine 取首行（错误摘要用）。
func firstLine(text string) string {
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		return text[:idx]
	}
	return text
}
