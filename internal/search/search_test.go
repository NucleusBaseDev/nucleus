package search

import (
	"reflect"
	"testing"
)

func TestMatch(t *testing.T) {
	for q, want := range map[string]string{
		"":                  "",
		"  ":                "",
		"Rocket":            `"rocket"*`,
		"fuel ga":           `"fuel" "ga"*`,
		"a":                 `"a"`,
		`say "hi" OR NOT x`: `"say" "hi" "or" "not" "x"`,
		"one-two_three":     `"one" "two" "three"*`,
		"a b c d e f g h i": `"a" "b" "c" "d" "e" "f" "g" "h"`,
	} {
		if got := Match(q); got != want {
			t.Errorf("Match(%q) = %s, want %s", q, got, want)
		}
	}
}

func TestKey(t *testing.T) {
	for q, want := range map[string]struct {
		prefix string
		n      int
	}{
		"FEN-78": {"FEN", 78}, " fen-78 ": {"FEN", 78}, "A1-2": {"A1", 2},
		"FEN-": {}, "-7": {}, "FEN-0": {}, "FEN-x": {}, "1A-2": {}, "FEN-+2": {}, "FEN 78": {}, "ÉN-2": {},
	} {
		if p, n := Key(q); p != want.prefix || n != want.n {
			t.Errorf("Key(%q) = %s %d, want %s %d", q, p, n, want.prefix, want.n)
		}
	}
}

func TestSegments(t *testing.T) {
	got := Segments("…keep the " + MarkOpen + "rocket" + MarkClose + " fuel " + MarkOpen + "cold" + MarkClose)
	want := []Segment{{Text: "…keep the "}, {Text: "rocket", Match: true}, {Text: " fuel "}, {Text: "cold", Match: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Segments = %+v", got)
	}
	if got := Segments(""); len(got) != 0 {
		t.Fatalf("empty = %+v", got)
	}
}
