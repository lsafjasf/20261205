package streammd

import (
	"path/filepath"
	"strings"
	"testing"
)

const fence = "``" + "`"

const doc = `# 标题

第一段 ` + "`code`" + ` **bold**。

` + fence + `go
package main

func main() {}
` + fence + `

| a | b |
| - | - |
| 1 | 2 |

> 引用一
> 引用二

结尾段落。
`

// feedAll feeds the doc split into n-byte chunks and finalizes.
func feedAll(t *testing.T, chunk int) *Parser {
	t.Helper()
	var p Parser
	for i := 0; i < len(doc); i += chunk {
		end := i + chunk
		if end > len(doc) {
			end = len(doc)
		}
		p.Feed(doc[i:end])
	}
	p.Finalize()
	return &p
}

func TestChunkSizeInvariance(t *testing.T) {
	want := feedAll(t, len(doc)).Confirmed()
	for _, size := range []int{1, 2, 3, 7, 13, 24, 64} {
		got := feedAll(t, size).Confirmed()
		if strings.Join(got, "") != strings.Join(want, "") {
			t.Fatalf("chunk=%d: blocks differ\nwant: %q\ngot:  %q", size, want, got)
		}
	}
}

func TestCodeBlockStaysIntact(t *testing.T) {
	p := feedAll(t, 3) // tiny packets split the fence and body
	var codeBlocks int
	for _, b := range p.Confirmed() {
		if strings.HasPrefix(b, fence) {
			codeBlocks++
			if !strings.Contains(b, "func main() {}") || !strings.HasSuffix(strings.TrimRight(b, "\n"), fence) {
				t.Fatalf("code block split or unterminated: %q", b)
			}
		}
	}
	if codeBlocks != 1 {
		t.Fatalf("want exactly 1 code block, got %d", codeBlocks)
	}
}

func TestTableAndQuoteAreSingleBlocks(t *testing.T) {
	p := feedAll(t, 5)
	var tables, quotes int
	for _, b := range p.Confirmed() {
		if strings.Contains(b, "| - |") {
			tables++
			if !strings.Contains(b, "| 1 | 2 |") {
				t.Fatalf("table block missing rows: %q", b)
			}
		}
		if strings.HasPrefix(b, ">") {
			quotes++
			if !strings.Contains(b, "引用二") {
				t.Fatalf("quote block incomplete: %q", b)
			}
		}
	}
	if tables != 1 || quotes != 1 {
		t.Fatalf("tables=%d quotes=%d, want 1 each", tables, quotes)
	}
}

func TestInterruptedResumeKeepsConfirmedContent(t *testing.T) {
	// Stream is cut after cutBytes; the parser keeps its confirmed blocks.
	var p1 Parser
	const cutBytes = 97 // lands inside the code block
	p1.Feed(doc[:cutBytes])
	ck := p1.Snapshot(false)

	path := filepath.Join(t.TempDir(), "checkpoint.json")
	if err := SaveCheckpoint(path, ck); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Offset != ck.Offset || loaded.Tail != ck.Tail || loaded.Done {
		t.Fatalf("checkpoint round trip mismatch: %+v vs %+v", loaded, ck)
	}
	if len(loaded.Blocks) != len(ck.Blocks) {
		t.Fatalf("blocks lost in checkpoint")
	}

	// Resume: restore tail, continue from the saved offset.
	var p2 Parser
	p2.Restore(loaded.Offset, loaded.Blocks, loaded.Tail)
	p2.Feed(doc[loaded.Offset+len(loaded.Tail):])
	p2.Finalize()

	resumed := p2.Confirmed()
	want := feedAll(t, len(doc)).Confirmed()
	if strings.Join(resumed, "") != strings.Join(want, "") {
		t.Fatalf("resumed stream mismatch\nwant: %q\ngot:  %q", want, resumed)
	}
	if p2.Offset() != len(doc) {
		t.Fatalf("resumed offset=%d, want absolute %d", p2.Offset(), len(doc))
	}
}

func TestOffsetAccountsConfirmedBytes(t *testing.T) {
	var p Parser
	p.Feed(doc)
	p.Finalize()
	if p.Offset() != len(doc) {
		t.Fatalf("offset=%d, want %d", p.Offset(), len(doc))
	}
	if p.Tail() != "" {
		t.Fatalf("tail not empty after finalize: %q", p.Tail())
	}
}

func TestRenderBlocks(t *testing.T) {
	p := feedAll(t, 4)
	html := RenderBlocks(p.Confirmed())
	for _, want := range []string{
		"<h1>标题</h1>",
		"<pre><code class=\"language-go\">",
		"func main() {}",
		"<table>", "<th>a</th>", "<td>2</td>",
		"<blockquote>",
		"<code>code</code>", "<strong>bold</strong>",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("rendered HTML missing %q:\n%s", want, html)
		}
	}
}
