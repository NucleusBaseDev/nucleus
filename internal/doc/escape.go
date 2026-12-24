package doc

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/util"
)

var (
	entityRe  = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{0,31});`)
	orderedRe = regexp.MustCompile(`^[0-9]{1,9}[.)]( |\t|$)`)
)

// escText escapes plain text so it reads back as the same text: Markdown
// punctuation, line-start block markers, entity-like `&`, and anything
// GFM would autolink.
func escText(s string, ctx inlineCtx, lineStart bool) string {
	return escTextIn(s, ctx, lineStart, false)
}

// escTextIn is escText; inLink skips the autolink escapes, since GFM does
// not autolink inside a link label.
func escTextIn(s string, ctx inlineCtx, lineStart, inLink bool) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	force := -1 // index of a byte escaped because the text starts a line
	if lineStart {
		force = blockMarkerAt(s)
	}
	written := 0 // how much of s is in b
	for i := 0; i < len(s); i++ {
		esc := false
		switch s[i] {
		case '\\', '*', '`', '[', ']', '<', '~':
			esc = true
		case '#':
			esc = ctx == ctxHeading
		case '|':
			esc = ctx == ctxTable
		case '_':
			esc = !insideWord(s, i)
		case '=':
			esc = mayBeHighlight(s, i)
		case '&':
			esc = entityRe.MatchString(s[i:])
		case '@':
			esc = !inLink && i > 0 && !unicode.IsSpace(rune(s[i-1]))
		case ':':
			esc = !inLink && endsURLScheme(s, i)
		case '.':
			esc = !inLink && hasWordPrefix(s, i, "www")
		}
		if esc || i == force {
			b.WriteString(s[written:i])
			b.WriteByte('\\')
			written = i
		}
	}
	b.WriteString(s[written:])
	return b.String()
}

// blockMarkerAt is the index of the byte to escape so that s, starting a
// line, does not read as a block marker; -1 for none.
func blockMarkerAt(s string) int {
	switch {
	case orderedRe.MatchString(s):
		return strings.IndexAny(s, ".)")
	case strings.HasPrefix(s, ":::"), strings.IndexByte("#>-+|", s[0]) >= 0:
		return 0
	}
	return -1
}

// insideWord reports whether the byte at i has a word character on each side.
func insideWord(s string, i int) bool {
	prev, _ := utf8.DecodeLastRuneInString(s[:i])
	next, _ := utf8.DecodeRuneInString(s[i+1:])
	return i > 0 && i < len(s)-1 && isWordRune(prev) && isWordRune(next)
}

// mayBeHighlight reports whether the `=` at i may be part of a `==` run, with
// the text around s if not in s itself.
func mayBeHighlight(s string, i int) bool {
	return i == 0 || i == len(s)-1 || s[i-1] == '=' || s[i+1] == '='
}

// endsURLScheme reports whether s[:i] ends with a scheme GFM autolinks.
func endsURLScheme(s string, i int) bool {
	return hasWordPrefix(s, i, "http") || hasWordPrefix(s, i, "https") || hasWordPrefix(s, i, "ftp")
}

func isWordRune(r rune) bool {
	return r != utf8.RuneError && !unicode.IsSpace(r) && !unicode.IsPunct(r) && !unicode.IsSymbol(r)
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// hasWordPrefix reports whether s[:i] ends with word and that word is not
// preceded by an ASCII letter or digit.
func hasWordPrefix(s string, i int, word string) bool {
	j := i - len(word)
	return j >= 0 && s[j:i] == word && (j == 0 || !isAlnum(s[j-1]))
}

// unescape resolves backslash escapes and entity references in raw
// Markdown text.
func unescape(b []byte) string {
	if bytes.IndexByte(b, '\\') < 0 && bytes.IndexByte(b, '&') < 0 {
		return string(b)
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		ch := b[i]
		if ch == '\\' && i+1 < len(b) && util.IsPunct(b[i+1]) {
			out = append(out, b[i+1])
			i++
			continue
		}
		if ch == '&' {
			if m := entityRe.Find(b[i:]); m != nil {
				if s, ok := resolveEntity(string(m[1 : len(m)-1])); ok {
					out = append(out, s...)
					i += len(m) - 1
					continue
				}
			}
		}
		out = append(out, ch)
	}
	return string(out)
}

func resolveEntity(name string) (string, bool) {
	if num, ok := strings.CutPrefix(name, "#"); ok {
		base := 10
		if len(num) > 0 && (num[0] == 'x' || num[0] == 'X') {
			base, num = 16, num[1:]
		}
		v, err := strconv.ParseUint(num, base, 32)
		if err != nil {
			return "", false
		}
		r := rune(v)
		if r == 0 || !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		return string(r), true
	}
	if e, ok := util.LookUpHTML5EntityByName(name); ok {
		return string(e.Characters), true
	}
	return "", false
}
