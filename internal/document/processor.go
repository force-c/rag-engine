// Package document 提供文档处理功能
package document

import (
	"bufio"
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/force-c/rag-engine/internal/types"
)

// Processor 文档处理器接口
type Processor interface {
	LoadDocuments(dir string) ([]types.Document, error)
	LoadAndChunkDocument(path string, chunkSize, chunkOverlap int) ([]types.Document, error)
}

// processor 文档处理器实现
type processor struct {
	supportedFormats map[string]bool
}

// NewProcessor 创建文档处理器
// supportedFormats: 支持的文件格式列表
func NewProcessor(supportedFormats []string) Processor {
	formats := make(map[string]bool)
	for _, format := range supportedFormats {
		formats[strings.ToLower(format)] = true
	}

	return &processor{
		supportedFormats: formats,
	}
}

// LoadDocuments 加载文档（不分块，返回完整文档）
// dir: 文档目录
func (p *processor) LoadDocuments(dir string) ([]types.Document, error) {
	var documents []types.Document

	// 遍历目录
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 跳过目录
		if info.IsDir() {
			return nil
		}

		// 检查文件格式
		ext := strings.ToLower(filepath.Ext(path))
		ext = strings.TrimPrefix(ext, ".")

		if !p.supportedFormats[ext] {
			return nil // 跳过不支持的格式
		}

		// 流式读取文件内容
		content, err := p.readFileStreaming(path, ext)
		if err != nil {
			return fmt.Errorf("读取文件失败 %s: %w", path, err)
		}

		// 生成文档ID
		id := generateID(path)

		// 创建文档
		doc := types.Document{
			ID:      id,
			Content: content,
			Metadata: map[string]interface{}{
				"source":   path,
				"filename": filepath.Base(path),
				"format":   ext,
				"size":     info.Size(),
			},
		}

		documents = append(documents, doc)

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("遍历目录失败: %w", err)
	}

	return documents, nil
}

// LoadAndChunkDocument 流式加载并分块单个文档（内存友好）
// path: 文件路径
// chunkSize: 块大小（字符数）
// chunkOverlap: 重叠大小（字符数）
func (p *processor) LoadAndChunkDocument(path string, chunkSize, chunkOverlap int) ([]types.Document, error) {
	// 检查文件格式
	ext := strings.ToLower(filepath.Ext(path))
	ext = strings.TrimPrefix(ext, ".")

	if !p.supportedFormats[ext] {
		return nil, fmt.Errorf("不支持的文件格式: %s", ext)
	}

	// 获取文件信息
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("获取文件信息失败: %w", err)
	}

	// 生成文档ID
	docID := generateID(path)

	// 流式分块处理
	chunks, err := p.chunkFileStreaming(path, ext, chunkSize, chunkOverlap)
	if err != nil {
		return nil, fmt.Errorf("分块处理失败: %w", err)
	}

	// 创建分块文档
	var documents []types.Document
	for i, chunk := range chunks {
		chunkID := fmt.Sprintf("%s_chunk_%d", docID, i)

		doc := types.Document{
			ID:      chunkID,
			Content: chunk,
			Metadata: map[string]interface{}{
				"source":       path,
				"filename":     filepath.Base(path),
				"format":       ext,
				"size":         info.Size(),
				"chunk_index":  i,
				"total_chunks": len(chunks),
			},
		}

		documents = append(documents, doc)
	}

	return documents, nil
}

// readFileStreaming 流式读取文件内容
func (p *processor) readFileStreaming(path, ext string) (string, error) {
	switch ext {
	case "txt", "md":
		return p.readTextFileStreaming(path)
	case "pdf":
		// TODO: 实现 PDF 解析
		return "", fmt.Errorf("PDF 格式暂未实现")
	case "docx":
		// TODO: 实现 DOCX 解析
		return "", fmt.Errorf("DOCX 格式暂未实现")
	case "epub":
		// TODO: 实现 EPUB 解析
		return "", fmt.Errorf("EPUB 格式暂未实现")
	default:
		return "", fmt.Errorf("不支持的格式: %s", ext)
	}
}

// readTextFileStreaming 流式读取文本文件
func (p *processor) readTextFileStreaming(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var builder strings.Builder
	reader := bufio.NewReader(file)
	buf := make([]byte, 64*1024) // 64KB 缓冲区

	for {
		n, err := reader.Read(buf)
		if n > 0 {
			builder.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}

	return builder.String(), nil
}

// chunkFileStreaming 流式文件分块（内存友好，适合大文件）
func (p *processor) chunkFileStreaming(path, ext string, chunkSize, chunkOverlap int) ([]string, error) {
	// 参数校验
	if chunkSize <= 0 {
		chunkSize = 800
	}
	if chunkOverlap < 0 {
		chunkOverlap = 0
	}
	if chunkOverlap >= chunkSize {
		chunkOverlap = chunkSize / 2
	}

	// 打开文件
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var chunks []string
	var currentChunk strings.Builder
	var overlapBuffer strings.Builder

	reader := bufio.NewReader(file)
	runeReader := bufio.NewReader(reader)

	currentSize := 0
	overlapSize := 0

	for {
		r, _, err := runeReader.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		// 添加字符到当前块
		currentChunk.WriteRune(r)
		currentSize++

		// 同时添加到重叠缓冲区（用于下一个块）
		if currentSize > chunkSize-chunkOverlap {
			overlapBuffer.WriteRune(r)
			overlapSize++
		}

		// 当前块达到大小
		if currentSize >= chunkSize {
			// 保存当前块
			chunks = append(chunks, currentChunk.String())

			// 准备下一个块（使用重叠部分）
			currentChunk.Reset()
			currentChunk.WriteString(overlapBuffer.String())
			currentSize = overlapSize

			// 重置重叠缓冲区
			overlapBuffer.Reset()
			overlapSize = 0
		}
	}

	// 保存最后一个块（如果有内容）
	if currentChunk.Len() > 0 {
		chunks = append(chunks, currentChunk.String())
	}

	return chunks, nil
}

// generateID 生成文档ID
func generateID(path string) string {
	hash := md5.Sum([]byte(path))
	return fmt.Sprintf("%x", hash)
}

// ChunkDocuments 对文档列表进行分块（内存模式）
// documents: 原始文档列表
// chunkSize: 块大小
// chunkOverlap: 重叠大小
func ChunkDocuments(documents []types.Document, chunkSize, chunkOverlap int) []types.Document {
	var chunkedDocs []types.Document

	for _, doc := range documents {
		chunks := chunkTextInMemory(doc.Content, chunkSize, chunkOverlap)

		for i, chunk := range chunks {
			// 为每个块生成唯一ID
			chunkID := fmt.Sprintf("%s_chunk_%d", doc.ID, i)

			chunkedDoc := types.Document{
				ID:      chunkID,
				Content: chunk,
				Metadata: map[string]interface{}{
					"source":       doc.Metadata["source"],
					"filename":     doc.Metadata["filename"],
					"format":       doc.Metadata["format"],
					"chunk_index":  i,
					"total_chunks": len(chunks),
				},
			}

			chunkedDocs = append(chunkedDocs, chunkedDoc)
		}
	}

	return chunkedDocs
}

// chunkTextInMemory 内存模式文本分块（用于已加载的文档）
func chunkTextInMemory(text string, chunkSize, chunkOverlap int) []string {
	if text == "" {
		return nil
	}

	if chunkSize <= 0 {
		chunkSize = 800
	}

	if chunkOverlap < 0 {
		chunkOverlap = 0
	}

	if chunkOverlap >= chunkSize {
		chunkOverlap = chunkSize / 2
	}

	var chunks []string
	runes := []rune(text) // 使用 rune 以正确处理中文
	length := len(runes)

	start := 0
	for start < length {
		end := start + chunkSize
		if end > length {
			end = length
		}

		chunk := string(runes[start:end])
		chunks = append(chunks, chunk)

		// 如果到达末尾，退出
		if end >= length {
			break
		}

		// 移动到下一个块的起始位置
		start = end - chunkOverlap
	}

	return chunks
}

// CountTokens 粗略估算 token 数量（中文按字符，英文按单词）
func CountTokens(text string) int {
	// 简单实现：中文按字符数，英文按空格分割的单词数
	runes := []rune(text)
	chineseCount := 0
	englishCount := 0

	for _, r := range runes {
		if r >= 0x4e00 && r <= 0x9fff {
			chineseCount++
		}
	}

	words := strings.Fields(text)
	englishCount = len(words)

	// 粗略估算：中文1字符≈1token，英文1词≈1.3token
	return chineseCount + int(float64(englishCount)*1.3)
}
