// Package formatter 提供文档格式化功能
package formatter

import (
	"fmt"
	"strings"

	"github.com/force-c/rag-engine/internal/types"
)

// DocumentFormatter 文档格式化器
type DocumentFormatter struct {
	format FormatType
}

// FormatType 格式化类型
type FormatType string

const (
	// FormatNumbered 编号格式：[文档1]、[文档2]
	FormatNumbered FormatType = "numbered"
	// FormatXML XML 格式：<document></document>
	FormatXML FormatType = "xml"
	// FormatMarkdown Markdown 格式：### 文档1
	FormatMarkdown FormatType = "markdown"
	// FormatPlain 纯文本格式（简单拼接）
	FormatPlain FormatType = "plain"
)

// NewFormatter 创建文档格式化器
func NewFormatter(format FormatType) *DocumentFormatter {
	if format == "" {
		format = FormatNumbered // 默认使用编号格式
	}
	return &DocumentFormatter{format: format}
}

// Format 格式化文档列表为字符串
func (f *DocumentFormatter) Format(docs []types.Document) string {
	if len(docs) == 0 {
		return "（无相关参考资料）"
	}

	switch f.format {
	case FormatNumbered:
		return f.formatNumbered(docs)
	case FormatXML:
		return f.formatXML(docs)
	case FormatMarkdown:
		return f.formatMarkdown(docs)
	case FormatPlain:
		return f.formatPlain(docs)
	default:
		return f.formatNumbered(docs)
	}
}

// FormatWithScore 格式化文档列表（带相似度分数）
func (f *DocumentFormatter) FormatWithScore(docs []types.DocumentWithScore, showScore bool) string {
	if len(docs) == 0 {
		return "（无相关参考资料）"
	}

	var builder strings.Builder

	for i, doc := range docs {
		if showScore {
			builder.WriteString(fmt.Sprintf("[文档%d] (相似度: %.2f)\n", i+1, doc.Score))
		} else {
			builder.WriteString(fmt.Sprintf("[文档%d]\n", i+1))
		}

		builder.WriteString(doc.Document.Content)
		builder.WriteString("\n\n")
	}

	return strings.TrimSpace(builder.String())
}

// formatNumbered 编号格式
func (f *DocumentFormatter) formatNumbered(docs []types.Document) string {
	var builder strings.Builder

	for i, doc := range docs {
		builder.WriteString(fmt.Sprintf("[文档%d]\n", i+1))
		builder.WriteString(doc.Content)
		builder.WriteString("\n\n")
	}

	return strings.TrimSpace(builder.String())
}

// formatXML XML 格式
func (f *DocumentFormatter) formatXML(docs []types.Document) string {
	var builder strings.Builder

	builder.WriteString("<documents>\n")
	for i, doc := range docs {
		builder.WriteString(fmt.Sprintf("<document id=\"%d\">\n", i+1))
		builder.WriteString(fmt.Sprintf("  <content>%s</content>\n", doc.Content))
		builder.WriteString("</document>\n")
	}
	builder.WriteString("</documents>")

	return builder.String()
}

// formatMarkdown Markdown 格式
func (f *DocumentFormatter) formatMarkdown(docs []types.Document) string {
	var builder strings.Builder

	for i, doc := range docs {
		builder.WriteString(fmt.Sprintf("### 文档 %d\n\n", i+1))
		builder.WriteString(doc.Content)
		builder.WriteString("\n\n---\n\n")
	}

	return strings.TrimSpace(builder.String())
}

// formatPlain 纯文本格式
func (f *DocumentFormatter) formatPlain(docs []types.Document) string {
	var builder strings.Builder

	for i, doc := range docs {
		if i > 0 {
			builder.WriteString("\n\n")
		}
		builder.WriteString(doc.Content)
	}

	return builder.String()
}
