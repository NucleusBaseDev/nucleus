package doc

import (
	"bufio"
	"context"
	"encoding/base64"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// A sibling index pairs each marker type independently, exactly as closing
// does. A parent is indexed once even when many unmatched opens share it.
type summarySiblingIndex struct {
	positions map[ast.Node]int
	ends      map[ast.Node]ast.Node
}

type summaryScanner struct {
	collector *summaryCollector
	indexes   map[ast.Node]*summarySiblingIndex
}

func (s *summaryScanner) stopped() bool {
	if s.collector.err == nil {
		s.collector.err = s.collector.ctx.Err()
	}
	return s.collector.err != nil
}

func (s *summaryScanner) closeMarker(open, stop ast.Node) ast.Node {
	parent := open.Parent()
	idx := s.indexes[parent]
	if idx == nil {
		idx = &summarySiblingIndex{positions: make(map[ast.Node]int), ends: make(map[ast.Node]ast.Node)}
		var details, directives []ast.Node
		for n, i := parent.FirstChild(), 0; n != nil; n, i = n.NextSibling(), i+1 {
			if s.stopped() {
				return nil
			}
			idx.positions[n] = i
			if m, ok := n.(*markerNode); ok {
				switch m.marker {
				case markDetailsOpen:
					details = append(details, n)
				case markDetailsClose:
					if len(details) > 0 {
						idx.ends[details[len(details)-1]] = n
						details = details[:len(details)-1]
					}
				case markDirectiveOpen:
					directives = append(directives, n)
				case markDirectiveClose:
					if len(directives) > 0 {
						idx.ends[directives[len(directives)-1]] = n
						directives = directives[:len(directives)-1]
					}
				}
			}
		}
		s.indexes[parent] = idx
	}
	end := idx.ends[open]
	if end != nil && (stop == nil || idx.positions[end] < idx.positions[stop]) {
		return end
	}
	return nil
}

// containsDetails traverses a sibling range without converting inline text.
func (s *summaryScanner) containsDetails(first, stop ast.Node) bool {
	if first == nil || first == stop {
		return false
	}
	parent := first.Parent()
	for n := first; n != nil && n != stop; {
		if s.stopped() {
			return false
		}
		if m, ok := n.(*markerNode); ok && m.marker == markDetailsOpen {
			return true
		}
		if child := n.FirstChild(); child != nil {
			n = child
			continue
		}
		for n != nil && n != parent {
			if next := n.NextSibling(); next != nil {
				n = next
				break
			}
			n = n.Parent()
		}
		if n == parent {
			return false
		}
	}
	return false
}

type summaryContextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r summaryContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// validHTMLSource matches strict base64 decoding followed by utf8.Valid, but
// streams decoded runes rather than materializing an unrelated HTML payload.
func validHTMLSource(attrs string) bool {
	valid, _ := validHTMLSourceContext(context.Background(), attrs)
	return valid
}

func validHTMLSourceContext(ctx context.Context, attrs string) (bool, error) {
	data, ok := strings.CutPrefix(attrs, "base64=")
	if !ok {
		return false, nil
	}
	// NewDecoder validates each input chunk separately. A padded chunk can
	// therefore be followed by another valid chunk, unlike DecodeString.
	// Check padding across the entire source before streaming the decode.
	position, padding, needSecond := 0, false, false
	for i := 0; i < len(data); i++ {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return false, err
			}
		}
		switch data[i] {
		case '\r', '\n':
			continue
		case '=':
			switch {
			case !padding && position == 2:
				padding, needSecond = true, true
			case !padding && position == 3:
				padding = true
			case padding && needSecond:
				needSecond = false
			default:
				return false, nil
			}
		default:
			if padding {
				return false, nil
			}
			position = (position + 1) % 4
		}
	}
	if needSecond {
		return false, nil
	}
	source := summaryContextReader{ctx: ctx, r: strings.NewReader(data)}
	r := bufio.NewReader(base64.NewDecoder(base64.StdEncoding.Strict(), source))
	for {
		ru, size, err := r.ReadRune()
		if err != nil {
			if canceled := ctx.Err(); canceled != nil {
				return false, canceled
			}
			return err == io.EOF, nil
		}
		if ru == utf8.RuneError && size == 1 {
			if canceled := ctx.Err(); canceled != nil {
				return false, canceled
			}
			return false, nil
		}
	}
}

// collectReachableSummaries follows the converter's block/container and
// marker boundaries without constructing unrelated document nodes.
func collectReachableSummaries(root ast.Node, collector *summaryCollector) {
	s := &summaryScanner{collector: collector, indexes: make(map[ast.Node]*summarySiblingIndex)}
	first := root.FirstChild()
	if !s.containsDetails(first, nil) {
		return
	}
	s.scanBlocks(first, nil, 0)
}

func (s *summaryScanner) scanBlocks(first, stop ast.Node, depth int) {
	for n := first; n != nil && n != stop && !s.stopped(); {
		next := n.NextSibling()
		if m, ok := n.(*markerNode); ok {
			switch m.marker {
			case markDetailsOpen:
				summary := m.text
				start := next
				if firstSummary, ok := start.(*markerNode); !m.hasSummary && ok && firstSummary.marker == markSummary {
					summary = firstSummary.text
					start = start.NextSibling()
				}
				end := s.closeMarker(n, stop)
				if s.stopped() {
					return
				}
				s.collector.collect(summary)
				if depth < MaxNesting {
					regionEnd := end
					if regionEnd == nil {
						regionEnd = stop
					}
					s.scanBlocks(start, regionEnd, depth+1)
				}
				if end == nil {
					return
				}
				next = end.NextSibling()
			case markDirectiveOpen:
				end := s.closeMarker(n, stop)
				if s.stopped() {
					return
				}
				if end == nil {
					n = next // Unclosed directive consumes only its marker.
					continue
				}
				if depth < MaxNesting && m.text != TypeAttachment && s.containsDetails(next, end) {
					valid := false
					if m.text == "html" {
						var err error
						valid, err = validHTMLSourceContext(s.collector.ctx, m.attrs)
						if err != nil {
							s.collector.err = err
							return
						}
					}
					if !valid {
						s.scanBlocks(next, end, depth+1)
					}
				}
				next = end.NextSibling()
			}
		} else {
			s.scanNode(n, depth)
		}
		n = next
	}
}

func (s *summaryScanner) scanNode(n ast.Node, depth int) {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock, *ast.Heading, *ast.ThematicBreak, *ast.FencedCodeBlock, *ast.CodeBlock, *east.Table, *ast.HTMLBlock, *htmlNode:
		return
	case *ast.Blockquote:
		if depth < MaxNesting {
			s.scanBlocks(n.FirstChild(), nil, depth+1)
		}
	case *ast.List:
		if depth < MaxNesting {
			for item := n.FirstChild(); item != nil && !s.stopped(); item = item.NextSibling() {
				s.scanBlocks(item.FirstChild(), nil, depth+1)
			}
		}
	default:
		s.scanBlocks(n.FirstChild(), nil, depth)
	}
}
