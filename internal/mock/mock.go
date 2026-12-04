// Package mock provides a local scripted Markdown stream source used to
// simulate chunked (cross-packet) responses, interruptions and resume.
package mock

const fence = "``" + "`"

// Document is the built-in sample stream payload. It deliberately mixes
// headings, paragraphs, a fenced code block, a table and a blockquote so
// chunk boundaries land inside every construct.
const Document = `# 流式渲染演示

这是第一个段落，包含 ` + "`inline code`" + ` 和 **加粗** 文本，用于验证行内渲染。

下面是一个跨包到达的代码块：

` + fence + `go
package main

import "fmt"

func main() {
	fmt.Println("hello, stream")
}
` + fence + `

接着是一个跨包到达的表格：

| 名称 | 类型 | 说明 |
| ---- | ---- | ---- |
| offset | int | 已确认字节数 |
| blocks | array | 已确认段落 |
| tail | string | 未确认尾部 |

> 这是一段引用，
> 它同样可能跨多个数据包到达，
> 只有在引用结束后才会被确认。

最后一个段落，标志流即将结束。
`

// Source slices Document into fixed-size chunks to emulate packets.
type Source struct {
	Doc       string
	ChunkSize int
}

// NewSource returns a Source for the built-in document.
func NewSource(chunkSize int) *Source {
	if chunkSize <= 0 {
		chunkSize = 24
	}
	return &Source{Doc: Document, ChunkSize: chunkSize}
}

// Len returns the total length of the underlying document in bytes.
func (s *Source) Len() int { return len(s.Doc) }

// ChunksFrom returns the sequence of chunks covering s.Doc[offset:].
// An offset beyond the document yields no chunks.
func (s *Source) ChunksFrom(offset int) []string {
	if offset < 0 {
		offset = 0
	}
	if offset > len(s.Doc) {
		offset = len(s.Doc)
	}
	var chunks []string
	for pos := offset; pos < len(s.Doc); pos += s.ChunkSize {
		end := pos + s.ChunkSize
		if end > len(s.Doc) {
			end = len(s.Doc)
		}
		chunks = append(chunks, s.Doc[pos:end])
	}
	return chunks
}
