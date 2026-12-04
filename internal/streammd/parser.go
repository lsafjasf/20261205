// Package streammd implements an incremental, chunk-safe Markdown block
// parser. It only relies on the Go standard library.
//
// The parser consumes arbitrarily split chunks (packets) of a Markdown
// stream and emits "confirmed" blocks only when they are structurally
// complete: fenced code blocks stay intact until their closing fence,
// tables until a non-table line, blockquotes until a non-quote line, and
// paragraphs until a blank line. Everything not yet confirmable is kept
// in a tail buffer so an interrupted stream can resume losslessly.
package streammd

import "strings"

type blockKind int

const (
	kindNone blockKind = iota
	kindParagraph
	kindCode
	kindQuote
	kindTableHead // a line containing '|', awaiting the delimiter row
	kindTable
)

// Parser is an incremental Markdown block parser. The zero value is ready
// to use.
type Parser struct {
	tail    string   // unterminated trailing partial line
	pending []string // lines of the currently open (unconfirmed) block
	kind    blockKind

	inFence bool
	fence   string // "```" or "~~~"

	confirmed      []string // all confirmed blocks, raw Markdown
	confirmedBytes int      // source bytes covered by confirmed blocks
}

// Feed appends one chunk of the stream and returns any blocks that became
// confirmed by it. Chunks may split the stream at any byte boundary.
func (p *Parser) Feed(chunk string) []string {
	before := len(p.confirmed)
	p.tail += chunk
	for {
		idx := strings.IndexByte(p.tail, '\n')
		if idx < 0 {
			break
		}
		line := p.tail[:idx]
		p.tail = p.tail[idx+1:]
		p.consumeLine(line)
	}
	return p.confirmed[before:]
}

// Finalize flushes any remaining input at a clean end of stream, confirming
// the trailing open block (if any).
func (p *Parser) Finalize() []string {
	before := len(p.confirmed)
	if p.tail != "" {
		line := p.tail
		p.tail = ""
		p.consumeLine(line)
	}
	p.confirmBlock()
	return p.confirmed[before:]
}

// Confirmed returns every block confirmed so far, in order.
func (p *Parser) Confirmed() []string { return p.confirmed }

// Offset returns the number of source bytes covered by confirmed blocks.
// Re-feeding the source from this offset together with Tail reproduces the
// exact parser state.
func (p *Parser) Offset() int { return p.confirmedBytes }

// Tail returns the unconfirmed remainder of the stream (open block lines
// plus the partial trailing line).
func (p *Parser) Tail() string {
	var b strings.Builder
	for _, line := range p.pending {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString(p.tail)
	return b.String()
}

// RestoreTail re-feeds a previously saved Tail into a fresh parser so a
// stream can resume from a saved Offset.
func (p *Parser) RestoreTail(tail string) {
	p.Feed(tail)
}

// Restore re-seeds a fresh parser from a checkpoint: the confirmed blocks
// and absolute offset are adopted, and the saved tail is re-fed. Streaming
// can then continue at Offset+len(Tail) of the source.
func (p *Parser) Restore(offset int, blocks []string, tail string) {
	p.confirmed = append([]string{}, blocks...)
	p.confirmedBytes = offset
	p.Feed(tail)
}

func (p *Parser) consumeLine(line string) {
	if p.inFence {
		p.pending = append(p.pending, line)
		if isFenceClose(line, p.fence) {
			p.inFence = false
			p.confirmBlock()
		}
		return
	}

	if strings.TrimSpace(line) == "" {
		p.confirmBlock()
		p.confirmedBytes++ // the blank separator line itself
		return
	}

	if p.kind == kindTableHead {
		if isTableDelimiter(line) {
			p.kind = kindTable
			p.pending = append(p.pending, line)
			return
		}
		p.kind = kindParagraph // no delimiter row: it was a paragraph
	}

	if marker, ok := fenceOpen(line); ok {
		p.confirmBlock()
		p.inFence = true
		p.fence = marker
		p.kind = kindCode
		p.pending = append(p.pending, line)
		return
	}

	if isHeading(line) {
		p.confirmBlock()
		p.pending = []string{line}
		p.confirmBlock()
		return
	}

	if isQuoteLine(line) {
		if p.kind != kindQuote {
			p.confirmBlock()
			p.kind = kindQuote
		}
		p.pending = append(p.pending, line)
		return
	}

	if p.kind == kindTable {
		if strings.Contains(line, "|") {
			p.pending = append(p.pending, line)
		} else {
			p.confirmBlock()
			p.kind = kindParagraph
			p.pending = append(p.pending, line)
		}
		return
	}

	if p.kind == kindQuote {
		p.confirmBlock()
	}

	if p.kind == kindNone {
		if strings.Contains(line, "|") {
			p.kind = kindTableHead
		} else {
			p.kind = kindParagraph
		}
	}
	p.pending = append(p.pending, line)
}

func (p *Parser) confirmBlock() {
	if len(p.pending) == 0 {
		return
	}
	block := strings.Join(p.pending, "\n") + "\n"
	p.confirmed = append(p.confirmed, block)
	p.confirmedBytes += len(block)
	p.pending = nil
	p.kind = kindNone
}

func fenceOpen(line string) (string, bool) {
	t := strings.TrimSpace(line)
	for _, marker := range []string{"```", "~~~"} {
		if strings.HasPrefix(t, marker) {
			return marker, true
		}
	}
	return "", false
}

func isFenceClose(line, marker string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, marker) {
		return false
	}
	for _, r := range t {
		if r != rune(marker[0]) {
			return false
		}
	}
	return true
}

func isHeading(line string) bool {
	t := strings.TrimLeft(line, " ")
	if len(t)-len(strings.TrimLeft(t, "#")) > 6 {
		return false
	}
	return strings.HasPrefix(t, "#") && strings.Contains(t, " ")
}

func isQuoteLine(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, " "), ">")
}

func isTableDelimiter(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.Contains(t, "|") || !strings.Contains(t, "-") {
		return false
	}
	for _, r := range t {
		switch r {
		case '|', '-', ':', ' ':
		default:
			return false
		}
	}
	return true
}
