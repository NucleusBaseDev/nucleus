package doc

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// legacyFlanking is the pre-optimization algorithm, retained as an oracle
// because byte-for-byte projection is part of the document contract.
func legacyFlanking(s string, runs []delimRun) string {
	runs = append([]delimRun(nil), runs...)
	return legacyFlankingInPlace(s, runs)
}

func legacyFlankingInPlace(s string, runs []delimRun) string {
	for {
		pos, r, width := legacyFlankingFix(s, runs)
		if pos < 0 {
			return s
		}
		ref := fmt.Sprintf("&#%d;", r)
		s = s[:pos] + ref + s[pos+width:]
		for i := range runs {
			if runs[i].start > pos {
				runs[i].start += len(ref) - width
				runs[i].end += len(ref) - width
			}
		}
	}
}

func legacyFlankingFix(s string, runs []delimRun) (pos int, r rune, w int) {
	for i := 0; i < len(runs); i++ {
		g := runs[i]
		needOpen, needClose := g.open, !g.open
		for i+1 < len(runs) && runs[i+1].start == g.end && s[runs[i+1].start] == s[g.start] {
			i++
			g.end = runs[i].end
			needOpen = needOpen || runs[i].open
			needClose = needClose || !runs[i].open
		}
		before, bw := utf8.DecodeLastRuneInString(s[:g.start])
		after, aw := utf8.DecodeRuneInString(s[g.end:])
		bSpace := bw == 0 || unicode.IsSpace(before)
		aSpace := aw == 0 || unicode.IsSpace(after)
		bPunct, aPunct := isPunctRune(before), isPunctRune(after)
		left, right := legacyFlanks(s[g.start], bSpace, aSpace, bPunct, aPunct)
		switch {
		case needClose && !right && !aSpace && !aPunct:
			return g.end, after, aw
		case needOpen && !left && !bSpace && !bPunct:
			return g.start - bw, before, bw
		}
	}
	return -1, 0, 0
}

func legacyFlanks(delim byte, bSpace, aSpace, bPunct, aPunct bool) (left, right bool) {
	left = !aSpace && (!aPunct || bSpace || bPunct)
	right = !bSpace && (!bPunct || aSpace || aPunct)
	if delim == '_' {
		left, right = left && (!right || bPunct), right && (!left || aPunct)
	}
	return left, right
}

func TestFlankingMatchesLegacyForMixedRuns(t *testing.T) {
	rng := rand.New(rand.NewSource(378125))
	texts := []string{"", "a", "c", "(", ")", "a(", ")a", " ", "é", "🧡", "字", "1", "!", "\\a", "&#97;", "\n", "\t", "a\u0301", "\xff"}
	marks := []string{"*", "**", "_", "__", "~~", "=="}
	for trial := 0; trial < 50000; trial++ {
		var b strings.Builder
		var runs []delimRun
		for range rng.Intn(24) {
			b.WriteString(texts[rng.Intn(len(texts))])
			start := b.Len()
			b.WriteString(marks[rng.Intn(len(marks))])
			runs = append(runs, delimRun{start: start, end: b.Len(), open: rng.Intn(2) == 0})
		}
		b.WriteString(texts[rng.Intn(len(texts))])
		input := b.String()
		original := append([]delimRun(nil), runs...)
		want := legacyFlanking(input, runs)
		got := fixFlanking(input, runs)
		if got != want {
			t.Fatalf("trial %d input %q runs %+v: got %q, want %q", trial, input, runs, got, want)
		}
		if !reflect.DeepEqual(runs, original) {
			t.Fatalf("trial %d mutated delimiter runs", trial)
		}
	}
}

func flankingValidationFixture(n int) *Doc {
	nodes := make([]*Node, 0, 2*n+1)
	for range n {
		nodes = append(nodes, &Node{Type: TypeText, Text: "a"}, &Node{Type: TypeText, Text: "(b)", Marks: []Mark{{Type: MarkBold}}})
	}
	nodes = append(nodes, &Node{Type: TypeText, Text: "c"})
	return &Doc{SchemaVersion: SchemaVersion, Content: []*Node{{
		Type: TypeParagraph, Attrs: map[string]any{"id": "01900000-0000-7000-8000-000000000000"}, Content: nodes,
	}}}
}

func TestFlankingValidationBoundsAllocations(t *testing.T) {
	d := flankingValidationFixture(4000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 192<<20 {
		t.Fatalf("validation allocated %d bytes for the 4,000-transition fixture", used)
	}
	got := d.Content[0].Content
	if len(got) != 8001 {
		t.Fatalf("validation changed the inline sequence: %d nodes", len(got))
	}
	for i, n := range got {
		text, bold := "a", false
		if i%2 == 1 {
			text, bold = "(b)", true
		} else if i == len(got)-1 {
			text = "c"
		}
		if n.Type != TypeText || n.Text != text || (len(n.Marks) == 1 && n.Marks[0].Type == MarkBold) != bold || !bold && len(n.Marks) != 0 {
			t.Fatalf("node %d: got text %q with marks %+v, want %q bold=%t", i, n.Text, n.Marks, text, bold)
		}
	}
}

func TestPreparedMarkdownFlankingBoundsAllocations(t *testing.T) {
	const transitions = 2000
	// Numeric references give CommonMark punctuation boundaries so each bold
	// span actually parses as a bold span, despite its punctuation contents.
	md := strings.Repeat("&#97;**(b)**&#99; ", transitions)
	ctx, release, err := PrepareMarkdown(context.Background(), md)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	d, _, err := ConvertPreparedWithWarnings(ctx, nil, md, nil)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	// Race instrumentation increases conversion allocations substantially;
	// the direct dense-scaling test below enforces the tighter algorithm bound.
	if used := after.TotalAlloc - before.TotalAlloc; used > 384<<20 {
		t.Fatalf("prepared conversion allocated %d bytes for the 2,000-transition fixture", used)
	}
	if len(d.Content) != 1 || len(d.Content[0].Content) != 2*transitions+1 {
		t.Fatalf("unexpected prepared content shape: %d blocks", len(d.Content))
	}
	for i, n := range d.Content[0].Content {
		text, bold := "c a", false
		if i == 0 {
			text = "a"
		} else if i == 2*transitions {
			text = "c"
		} else if i%2 == 1 {
			text, bold = "(b)", true
		}
		if n.Type != TypeText || n.Text != text || (len(n.Marks) == 1 && n.Marks[0].Type == MarkBold) != bold || !bold && len(n.Marks) != 0 {
			t.Fatalf("node %d: got text %q with marks %+v, want %q bold=%t", i, n.Text, n.Marks, text, bold)
		}
	}
}

func TestPreparedFlankingPreservesIDsAndWarnings(t *testing.T) {
	old, err := FromMarkdown("# Heading\n\nOriginal **content**.\n", testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	before, err := MarshalJSON(old)
	if err != nil {
		t.Fatal(err)
	}
	md := "# Heading\n\n&#97;**(b)**&#99; [ENG-7] [bad](javascript:alert)\n"
	want, wantWarnings, err := ConvertWithWarnings(old, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, release, err := PrepareMarkdown(context.Background(), md)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	got, gotWarnings, err := ConvertPreparedWithWarnings(ctx, old, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotWarnings, wantWarnings) {
		t.Fatalf("prepared content or warnings differ: %v / %v", gotWarnings, wantWarnings)
	}
	const expected = "# Heading\n\n&#97;**(b)**&#99; [ENG-7](nucleus://issue/" + testIssueID + ") bad\n"
	if rendered := ToMarkdown(got); rendered != expected || !slices.Equal(gotWarnings, []string{"unsafe_url_dropped"}) {
		t.Fatalf("rendered %q with warnings %v, want %q", rendered, gotWarnings, expected)
	}
	if len(got.Content) != 2 || got.Content[0].Attrs["id"] != old.Content[0].Attrs["id"] || got.Content[1].Attrs["id"] != old.Content[1].Attrs["id"] {
		t.Fatal("unchanged heading or edited paragraph lost its block ID")
	}
	after, err := MarshalJSON(old)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("conversion mutated the old document: %v", err)
	}
}

func TestPreparedDenseFlankingNestedMarksLinksAndIDs(t *testing.T) {
	old, err := FromMarkdown("# Heading\n\nOriginal **content**.\n", testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	before, err := MarshalJSON(old)
	if err != nil {
		t.Fatal(err)
	}
	const spans = 300 // Each span needs two boundary corrections, exceeding the handoff.
	md := "# Heading\n\n" + strings.Repeat("&#97;***(b)***&#99; ", spans) + "[ENG-7] [site](https://example.com) [bad](javascript:alert)\n"
	ctx, release, err := PrepareMarkdown(context.Background(), md)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	got, warnings, err := ConvertPreparedWithWarnings(ctx, old, md, testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	expected := "# Heading\n\n" + strings.Repeat("&#97;**_(b)_**&#99; ", spans) + "[ENG-7](nucleus://issue/" + testIssueID + ") [site](https://example.com) bad\n"
	if rendered := ToMarkdown(got); rendered != expected || !slices.Equal(warnings, []string{"unsafe_url_dropped"}) {
		t.Fatalf("canonical Markdown or warnings differ: got %q with %v", rendered, warnings)
	}
	if len(got.Content) != 2 || got.Content[0].Attrs["id"] != old.Content[0].Attrs["id"] || got.Content[1].Attrs["id"] != old.Content[1].Attrs["id"] {
		t.Fatal("dense conversion changed preserved block IDs")
	}
	for i := 0; i < spans; i++ {
		n := got.Content[1].Content[2*i+1]
		if n.Type != TypeText || n.Text != "(b)" || !reflect.DeepEqual(n.Marks, []Mark{{Type: MarkBold}, {Type: MarkItalic}}) {
			t.Fatalf("span %d lost nested marks: %+v", i, n)
		}
	}
	after, err := MarshalJSON(old)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("dense conversion mutated old document: %v", err)
	}
}

func flankingFixture(n int) (string, []delimRun) {
	var b strings.Builder
	runs := make([]delimRun, 0, 2*n)
	for range n {
		b.WriteString("a")
		start := b.Len()
		b.WriteString("**")
		runs = append(runs, delimRun{start: start, end: b.Len(), open: true})
		b.WriteString("(b)")
		start = b.Len()
		b.WriteString("**")
		runs = append(runs, delimRun{start: start, end: b.Len()})
	}
	b.WriteString("c")
	return b.String(), runs
}

func noCorrectionFixture(n int) (string, []delimRun) {
	s := strings.Repeat("word **bold** ", n)
	runs := make([]delimRun, 0, 2*n)
	for offset := 0; offset < len(s); offset += len("word **bold** ") {
		runs = append(runs, delimRun{start: offset + 5, end: offset + 7, open: true}, delimRun{start: offset + 11, end: offset + 13})
	}
	return s, runs
}

func sparseFlankingFixture(n, corrections int) (string, []delimRun) {
	var b strings.Builder
	var runs []delimRun
	for range corrections {
		start := b.Len()
		b.WriteString("a**(b)** ")
		runs = append(runs, delimRun{start: start + 1, end: start + 3, open: true}, delimRun{start: start + 6, end: start + 8})
	}
	for range n {
		b.WriteString("word ")
		start := b.Len()
		b.WriteString("**bold** ")
		runs = append(runs, delimRun{start: start, end: start + 2, open: true}, delimRun{start: start + 6, end: start + 8})
	}
	return b.String(), runs
}

func TestFlankingNoCorrectionDoesNotAllocate(t *testing.T) {
	s, runs := noCorrectionFixture(1000)
	if got := fixFlanking(s, runs); got != s {
		t.Fatal("ordinary content changed")
	}
	if allocations := testing.AllocsPerRun(10, func() { _ = fixFlanking(s, runs) }); allocations != 0 {
		t.Fatalf("no-correction path allocated %.0f times", allocations)
	}
}

func TestFlankingSparseCorrectionBoundsAllocations(t *testing.T) {
	for _, corrections := range []int{1, 4, 8, 9, 64, 65, 191, 192, 256, 257} {
		t.Run(fmt.Sprint(corrections), func(t *testing.T) {
			s, runs := sparseFlankingFixture(10000, corrections)
			want := legacyFlanking(s, runs)
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			got := fixFlanking(s, runs)
			runtime.ReadMemStats(&after)
			if got != want {
				t.Fatal("sparse correction differs from legacy output")
			}
			// One correction should not copy the 20,000 delimiter runs. Four
			// corrections get more headroom for their rewritten strings.
			// Process-wide counters can include unrelated runtime allocations.
			limit := uint64(1 << 20)
			if corrections > 1 {
				limit = uint64(corrections)*(180<<10) + (2 << 20)
			}
			if corrections >= 192 {
				limit += 12 << 20
			}
			if used := after.TotalAlloc - before.TotalAlloc; used > limit {
				t.Fatalf("sparse correction allocated %d bytes", used)
			}
		})
	}
}

// lateCorrectionFixture is n words that need nothing and then a few spans that
// do: searching again from the start for each would show.
func lateCorrectionFixture(n int) (string, []delimRun) {
	s, runs := noCorrectionFixture(n)
	tail, tailRuns := flankingFixture(n / 100)
	for _, r := range tailRuns {
		runs = append(runs, delimRun{r.start + len(s), r.end + len(s), r.open})
	}
	return s + tail, runs
}

// The work of the correction, counted rather than timed, stays in step with
// the input at every size.
func TestFlankingWorkScalesLinearly(t *testing.T) {
	t.Cleanup(func() { flankingWorkHook = nil })
	fixtures := map[string]func(int) (string, []delimRun){
		"dense": flankingFixture,
		"early corrections, long tail": func(n int) (string, []delimRun) {
			return sparseFlankingFixture(n, 200)
		},
		"late corrections": lateCorrectionFixture,
		"none":             noCorrectionFixture,
	}
	for name, fixture := range fixtures {
		t.Run(name, func(t *testing.T) {
			for _, n := range []int{1000, 2000, 4000} {
				s, runs := fixture(n)
				var examined, written int
				flankingWorkHook = func(r, b int) { examined, written = examined+r, written+b }
				out := fixFlanking(s, runs)
				flankingWorkHook = nil
				// The first search, the check for many pending, the index and
				// the queue each pass over the runs about once.
				if examined == 0 || examined > 6*len(runs) || written > len(out) {
					t.Errorf("n=%d: examined %d of %d runs, wrote %d of %d bytes", n, examined, len(runs), written, len(out))
				} else {
					t.Logf("n=%d: %.2f per run, %d bytes", n, float64(examined)/float64(len(runs)), written)
				}
			}
		})
	}
}

func TestFlankingDenseAllocationScaling(t *testing.T) {
	small, smallRuns := flankingFixture(1000)
	large, largeRuns := flankingFixture(4000)
	measure := func(s string, runs []delimRun) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_ = fixFlanking(s, runs)
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	smallBytes := measure(small, smallRuns)
	largeBytes := measure(large, largeRuns)
	// A fourfold input used ~16 times the memory in the quadratic loop. The
	// additive margin avoids sensitivity to small runtime fluctuations.
	if largeBytes > 8*smallBytes+(2<<20) {
		t.Fatalf("allocation growth is too high: 1,000=%d bytes, 4,000=%d bytes", smallBytes, largeBytes)
	}
}

func TestFlankingLargeDenseMatchesLegacy(t *testing.T) {
	s, runs := flankingFixture(4000)
	original := slices.Clone(runs)
	want := legacyFlanking(s, runs)
	if got := fixFlanking(s, runs); got != want {
		t.Fatal("large dense correction differs from legacy output")
	}
	if !slices.Equal(runs, original) {
		t.Fatal("large dense correction mutated delimiter runs")
	}
}

func TestFlankingLargeDenseUnicodeAndMixedRunsMatchLegacy(t *testing.T) {
	for _, tc := range []struct {
		name       string
		boundaries []string
		marks      [][2]string
	}{
		{"unicode", []string{"界", "界", "é", "\xff"}, [][2]string{{"**", "_"}}},
		{"mixed", []string{"界", "é", "a\u0301", "\xff", "λ"}, [][2]string{
			{"**", "_"}, {"*", "**"}, {"~~", "=="}, {"__", "*"}, {"_", "__"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			var runs []delimRun
			addRun := func(mark string, open bool) {
				start := b.Len()
				b.WriteString(mark)
				runs = append(runs, delimRun{start: start, end: b.Len(), open: open})
			}
			for i := range 600 {
				b.WriteString(tc.boundaries[i%len(tc.boundaries)])
				marks := tc.marks[i%len(tc.marks)]
				addRun(marks[0], true)
				addRun(marks[1], true)
				b.WriteString("(b)")
				addRun(marks[1], false)
				addRun(marks[0], false)
			}
			b.WriteString("界")
			s := b.String()
			original := slices.Clone(runs)

			// Reproduce the first 64 legacy fixes to confirm that enough
			// corrections remain to exercise the indexed dense path.
			probe, probeRuns := s, slices.Clone(runs)
			for range 64 {
				pos, r, width := legacyFlankingFix(probe, probeRuns)
				if pos < 0 {
					t.Fatal("fixture did not reach the dense handoff")
				}
				ref := fmt.Sprintf("&#%d;", r)
				probe = probe[:pos] + ref + probe[pos+width:]
				for i := range probeRuns {
					if probeRuns[i].start > pos {
						probeRuns[i].start += len(ref) - width
						probeRuns[i].end += len(ref) - width
					}
				}
			}
			if !flankingManyPending(probe, probeRuns, 128) {
				t.Fatal("fixture did not trigger the dense handoff")
			}
			want := legacyFlanking(s, runs)
			got := fixFlanking(s, runs)
			if got != want {
				t.Fatal("dense Unicode/mixed delimiter output differs from legacy")
			}
			if !slices.Equal(runs, original) {
				t.Fatal("dense Unicode/mixed delimiter correction mutated input runs")
			}
			if !strings.Contains(got, "\xff") || strings.Count(got, "&#30028;") <= 64 {
				t.Fatal("fixture failed to preserve malformed bytes and exercise dense multibyte escapes")
			}
		})
	}
}

func BenchmarkFlankingCorrection(b *testing.B) {
	for _, n := range []int{1000, 2000, 4000} {
		s, runs := flankingFixture(n)
		b.Run(fmt.Sprintf("%d/legacy", n), func(b *testing.B) {
			b.ReportAllocs()
			scratch := make([]delimRun, len(runs))
			for b.Loop() {
				b.StopTimer()
				copy(scratch, runs)
				b.StartTimer()
				_ = legacyFlankingInPlace(s, scratch)
			}
		})
		b.Run(fmt.Sprintf("%d/prepared", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = fixFlanking(s, runs)
			}
		})
	}
}

func BenchmarkFlankingValidation(b *testing.B) {
	for _, n := range []int{1000, 2000, 4000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				b.StopTimer()
				d := flankingValidationFixture(n)
				b.StartTimer()
				if err := Validate(d); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkFlankingNoCorrections(b *testing.B) {
	s, runs := noCorrectionFixture(1000)
	b.Run("legacy", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			// The legacy loop returned immediately when the first scan found no fix.
			_, _, _ = legacyFlankingFix(s, runs)
		}
	})
	b.Run("current", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = fixFlanking(s, runs)
		}
	})
}

func BenchmarkFlankingSparseCorrection(b *testing.B) {
	for _, corrections := range []int{1, 8, 9, 64, 65, 191, 192, 256, 257} {
		s, runs := sparseFlankingFixture(10000, corrections)
		b.Run(fmt.Sprintf("%d/legacy", corrections), func(b *testing.B) {
			b.ReportAllocs()
			scratch := make([]delimRun, len(runs))
			for b.Loop() {
				b.StopTimer()
				copy(scratch, runs)
				b.StartTimer()
				_ = legacyFlankingInPlace(s, scratch)
			}
		})
		b.Run(fmt.Sprintf("%d/current", corrections), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = fixFlanking(s, runs)
			}
		})
	}
}

// TestFlankingLongPlainTailBoundsCopying: corrections followed by a long
// plain tail are written once by the builder, never by copying the whole
// string once per correction. The tail is set off by a space, so the
// expected output is the legacy result for the short head alone, and the
// bound is on bytes, averaged over several calls.
func TestFlankingLongPlainTailBoundsCopying(t *testing.T) {
	head, runs := flankingFixture(200)
	tail := " " + strings.Repeat("x", 256<<10)
	s := head + tail
	want := legacyFlanking(head, runs) + tail
	if got := fixFlanking(s, runs); got != want {
		t.Fatal("output differs from legacy")
	}
	const calls = 4
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range calls {
		_ = fixFlanking(s, runs)
	}
	runtime.ReadMemStats(&after)
	// One output string plus the correction map per call; a rewrite per
	// correction would be ~400 copies of 256 KiB per call.
	if used := (after.TotalAlloc - before.TotalAlloc) / calls; used > 3*uint64(len(s))+(256<<10) {
		t.Fatalf("allocated %d bytes per call", used)
	}
}
