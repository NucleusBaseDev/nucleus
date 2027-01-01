package kb

import (
	"cmp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// CompareNames is the order folders and pages are listed in, given their
// names as FoldName returns them:
//
//  1. Accents apart, character by character, with a run of the digits 0 to 9
//     compared by its value: 2, 10. Any length works, as no number is parsed.
//     Digits of other scripts are text.
//  2. Of equal numbers, the first that differs in leading zeros: 1, 01.
//  3. The folded names themselves, so only equal names compare as 0. A list
//     then ends in the id.
//
// The web app has the same order in web/src/data/nameOrder.ts; both are tested
// with testdata/name-order.json.
func CompareNames(a, b string) int {
	x, y := letters{rest: a}, letters{rest: b}
	x.next()
	y.next()
	zeros := 0
	for x.at != end && y.at != end {
		if isDigit(x.at) && isDigit(y.at) {
			value, z := compareNumbers(&x, &y)
			if value != 0 {
				return value
			}
			zeros = cmp.Or(zeros, z)
			continue
		}
		if x.at != y.at {
			break
		}
		x.next()
		y.next()
	}
	return cmp.Or(cmp.Compare(x.at, y.at), zeros, strings.Compare(a, b))
}

// compareNumbers compares the numbers x and y are at, by value and by leading
// zeros, and moves both past them.
func compareNumbers(x, y *letters) (value, zeros int) {
	zeros = cmp.Compare(x.skipZeros(), y.skipZeros())
	for isDigit(x.at) && isDigit(y.at) {
		value = cmp.Or(value, cmp.Compare(x.at, y.at))
		x.next()
		y.next()
	}
	// The longer number is the larger one.
	switch {
	case isDigit(x.at):
		return 1, zeros
	case isDigit(y.at):
		return -1, zeros
	}
	return value, zeros
}

func isDigit(r rune) bool { return '0' <= r && r <= '9' }

// end is what letters is at after the last one, and sorts before any letter.
const end rune = -1

// letters reads a name's characters without their accents, one at a time: a
// comparison mostly ends within a few, and runs many times for a long list.
type letters struct {
	at   rune
	rest string
}

func (l *letters) next() {
	for l.rest != "" {
		if c := l.rest[0]; c < utf8.RuneSelf {
			l.at, l.rest = rune(c), l.rest[1:]
			return
		}
		r, size := utf8.DecodeRuneInString(l.rest)
		d := norm.NFD.PropertiesString(l.rest).Decomposition()
		l.rest = l.rest[size:]
		if isAccent(r) {
			continue
		}
		if base, n := utf8.DecodeRune(d); n < len(d) {
			if mark, _ := utf8.DecodeRune(d[n:]); isAccent(mark) {
				r = base
			}
		}
		l.at = r
		return
	}
	l.at = end
}

func (l *letters) skipZeros() (n int) {
	for ; l.at == '0'; l.next() {
		n++
	}
	return n
}

// isAccent: the combining marks of Latin, Greek and Cyrillic. The vowel signs
// of other scripts are letters, not accents.
func isAccent(r rune) bool { return 0x300 <= r && r <= 0x36F }

// comparePaths orders folder paths as the tree shows them, folder by folder: a
// folder's own items before those of its folders.
func comparePaths(a, b string) int {
	for a != "" && b != "" {
		var x, y string
		x, a, _ = strings.Cut(a, "/")
		y, b, _ = strings.Cut(b, "/")
		if c := CompareNames(FoldName(x), FoldName(y)); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}
