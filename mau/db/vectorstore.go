package db

// 向量表落盘与读回——库旁边 derived/vectors.bin（定长二进制：文件头 + 行）。
// 对齐 C# DbVectorStore：.NET BinaryWriter 口径（7-bit 长度前缀 UTF-8 字符串 + 小端 4 字节 int/float）。
// 头内带 model_id 与 dim：不匹配即视为不可用（降级 + 出声，禁止静默混用两种模型的向量）。
// 派生件与库本体绑定：随库目录走（删库入 _trash 一并带走）。

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

const (
	// vectorMagic 文件头标识——读回时校验，防误读他物。
	vectorMagic = "CH4VEC1"
	// vectorDerivedDir 派生件目录名（库目录下）。
	vectorDerivedDir = "derived"
	// vectorFileName 向量表文件名。
	vectorFileName = "vectors.bin"
)

// VectorTable 向量表——模型标识 + 维度 + 行集（行序与条目无关，按 Id 匹配）。
type VectorTable struct {
	// ModelID 模型标识（换模型失效判据）
	ModelID string
	// Dimension 向量维度
	Dimension int
	// Rows 行集
	Rows []VectorRow
}

// VectorRow 向量表单行——条目 ID + 内容哈希 + 归一化向量。
type VectorRow struct {
	// ID 条目 ID
	ID int
	// Hash 条目内容哈希（body 的 SHA256 前 16 位——内容变即失效）
	Hash string
	// Vector L2 归一化向量
	Vector []float32
}

// vectorPath 向量表路径——<库目录>/derived/vectors.bin。
func vectorPath(libDir string) string {
	return filepath.Join(libDir, vectorDerivedDir, vectorFileName)
}

// writeVectorTable 覆写落盘向量表。
func writeVectorTable(libDir string, table VectorTable) error {
	path := vectorPath(libDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	writeDotNetString(&buf, vectorMagic)
	writeDotNetString(&buf, table.ModelID)
	_ = binary.Write(&buf, binary.LittleEndian, int32(table.Dimension))
	_ = binary.Write(&buf, binary.LittleEndian, int32(len(table.Rows)))
	for _, row := range table.Rows {
		_ = binary.Write(&buf, binary.LittleEndian, int32(row.ID))
		writeDotNetString(&buf, row.Hash)
		for _, v := range row.Vector {
			_ = binary.Write(&buf, binary.LittleEndian, v)
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// writeDotNetString 写 .NET BinaryWriter 口径字符串（7-bit 长度前缀 + UTF-8 字节）。
func writeDotNetString(buf *bytes.Buffer, text string) {
	length := uint64(len(text))
	for {
		b := byte(length & 0x7F)
		length >>= 7
		if length != 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
		if length == 0 {
			break
		}
	}
	buf.WriteString(text)
}

// readDotNetString 读 .NET BinaryReader 口径字符串。
func readDotNetString(r *bufio.Reader) (string, error) {
	length := 0
	shift := 0
	for {
		b, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		length |= int(b&0x7F) << shift
		if b&0x80 == 0 {
			break
		}
		shift += 7
		if shift > 28 {
			return "", errors.New("字符串长度前缀非法")
		}
	}
	if length < 0 || length > 1<<24 {
		return "", errors.New("字符串长度非法: " + strconv.Itoa(length))
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return "", err
	}
	return string(data), nil
}

// readVectorTable 读回向量表——文件不存在返回 (nil, nil)（调用方据此降级）。
func readVectorTable(libDir string) (*VectorTable, error) {
	path := vectorPath(libDir)
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = file.Close() }()
	r := bufio.NewReader(file)
	magic, err := readDotNetString(r)
	if err != nil {
		return nil, errors.New("向量表文件头不可解析: " + err.Error() + " | " + path)
	}
	if magic != vectorMagic {
		return nil, errors.New("向量表文件头不符（期望 " + vectorMagic + "，实为 " + magic + "）: " + path)
	}
	table := &VectorTable{}
	if table.ModelID, err = readDotNetString(r); err != nil {
		return nil, errors.New("向量表文件被截断: " + err.Error() + " | " + path)
	}
	var dimension, count int32
	if err := binary.Read(r, binary.LittleEndian, &dimension); err != nil {
		return nil, errors.New("向量表文件被截断: " + err.Error() + " | " + path)
	}
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, errors.New("向量表文件被截断: " + err.Error() + " | " + path)
	}
	table.Dimension = int(dimension)
	if dimension < 0 || count < 0 || (count > 0 && dimension <= 0) {
		return nil, errors.New("向量表头非法（dim = " + strconv.Itoa(int(dimension)) + "，count = " + strconv.Itoa(int(count)) + "）: " + path)
	}
	for i := 0; i < int(count); i++ {
		row := VectorRow{}
		var id int32
		if err := binary.Read(r, binary.LittleEndian, &id); err != nil {
			return nil, errors.New("向量表文件被截断: " + err.Error() + " | " + path)
		}
		row.ID = int(id)
		if row.Hash, err = readDotNetString(r); err != nil {
			return nil, errors.New("向量表文件被截断: " + err.Error() + " | " + path)
		}
		row.Vector = make([]float32, table.Dimension)
		if err := binary.Read(r, binary.LittleEndian, row.Vector); err != nil {
			return nil, errors.New("向量表文件被截断: " + err.Error() + " | " + path)
		}
		table.Rows = append(table.Rows, row)
	}
	if _, err := r.ReadByte(); err != io.EOF {
		return nil, errors.New("向量表尾部有多余字节: " + path)
	}
	return table, nil
}
