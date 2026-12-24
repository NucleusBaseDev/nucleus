package doc

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
)

func TestPreparedSummaryVariantsMatchLegacy(t *testing.T) {
	attachment := NewID()
	html := base64.StdEncoding.EncodeToString([]byte("<p>hi</p>"))
	cases := []struct{ name, md string }{
		{"empty", "# Stable\n\n<details>\nbody\n</details>\n"},
		{"inline", "# Stable\n\n<details><summary>**inline**</summary>\nbody\n</details>\n"},
		{"separate", "# Stable\n\n<details open>\n<summary title=x>_separate_</summary>\nbody\n</details>\n"},
		{"nested", "# Stable\n\n<details>\n<summary>outer</summary>\n<details>\n<summary>[ENG-7]</summary>\ninside\n</details>\n</details>\n"},
		{"stray", "# Stable\n\n<summary>lost</summary>\n</details>\n"},
		{"non paragraph", "# Stable\n\n<details>\n<summary># heading</summary>\nbody\n</details>\n"},
		{"unclosed", "# Stable\n\n<details>\n<summary>unclosed</summary>\nbody\n"},
		{"unknown directive", "# Stable\n\n:::unknown\n<details>\n<summary>inside</summary>\nbody\n</details>\n:::\n"},
		{"attachment body discarded", "# Stable\n\n:::attachment{id=" + attachment + "}\n<details>\n<summary>discard</summary>\nbody\n</details>\n:::\n"},
		{"html body discarded", "# Stable\n\n:::html{base64=" + html + "}\n<details>\n<summary>discard</summary>\nbody\n</details>\n:::\n"},
		{"bad html body retained", "# Stable\n\n:::html{base64=invalid}\n<details>\n<summary>retain</summary>\nbody\n</details>\n:::\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old, err := FromMarkdown("# Stable\n\nold body\n", nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, resolver := range []Resolver{nil, testResolver{}} {
				want, warnings, err := ConvertWithWarnings(old, tc.md, resolver)
				if err != nil {
					t.Fatal(err)
				}
				ctx, release, err := PrepareMarkdown(context.Background(), tc.md)
				if err != nil {
					t.Fatal(err)
				}
				got, gotWarnings, err := ConvertPreparedWithWarnings(ctx, old, tc.md, resolver)
				release()
				if err != nil {
					t.Fatal(err)
				}
				if stripped(t, got) != stripped(t, want) || !reflect.DeepEqual(gotWarnings, warnings) {
					t.Fatalf("prepared differs: got %s / %v, want %s / %v", stripped(t, got), gotWarnings, stripped(t, want), warnings)
				}
				if got.Content[0].Attrs["id"] != old.Content[0].Attrs["id"] {
					t.Fatal("unchanged heading lost its ID")
				}
			}
		})
	}
}

func TestSummaryPreparationVisitsOnlyReachableAndDeduplicates(t *testing.T) {
	html := base64.StdEncoding.EncodeToString([]byte("ok"))
	for _, tc := range []struct {
		name, md string
		want     int
	}{
		{"stray", "<summary>stray</summary>\n", 0},
		{"repeated", "<details><summary>same</summary>\na\n</details>\n\n<details><summary>same</summary>\nb\n</details>\n", 1},
		{"discarded html", ":::html{base64=" + html + "}\n<details><summary>discard</summary>\nbody\n</details>\n:::\n", 0},
		{"invalid html retains", ":::html{base64=invalid}\n<details><summary>retain</summary>\nbody\n</details>\n:::\n", 1},
		{"separate wins", "<details><summary>inline</summary>\n<summary>discard</summary>\nbody\n</details>\n", 1},
		{"blockquote", "> <details><summary>quoted</summary>\n> body\n> </details>\n", 1},
		{"callout", "> [!NOTE]\n>\n> <details><summary>callout</summary>\n> body\n> </details>\n", 1},
		{"ordered list", "1. <details><summary>ordered</summary>\n   body\n   </details>\n", 1},
		{"task list", "- [ ] item\n\n  <details><summary>task</summary>\n  body\n  </details>\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			old := summaryParseHook
			summaryParseHook = func() { count++ }
			defer func() { summaryParseHook = old }()
			ctx, release, err := PrepareMarkdown(context.Background(), tc.md)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			if count != tc.want {
				t.Fatalf("preparation parsed %d fragments, want %d", count, tc.want)
			}
			if _, _, err := ConvertPreparedWithWarnings(ctx, nil, tc.md, nil); err != nil {
				t.Fatal(err)
			}
			if count != tc.want {
				t.Fatalf("conversion reparsed summary: %d", count)
			}
		})
	}
}

func TestSummaryPreparationPanicReleasesSlot(t *testing.T) {
	old := summaryParseHook
	summaryParseHook = func() { panic("summary panic") }
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected summary panic")
			}
		}()
		_, _, _ = PrepareMarkdown(context.Background(), "<details><summary>x</summary>\n</details>\n")
	}()
	summaryParseHook = old
	defer func() { summaryParseHook = old }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, release1, err := PrepareMarkdown(ctx, "one")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := PrepareMarkdown(ctx, "two")
	if err != nil {
		t.Fatal(err)
	}
	release2()
}

func TestSummaryPreparationSkipsOversizedSource(t *testing.T) {
	old := summaryParseHook
	count := 0
	summaryParseHook = func() { count++ }
	defer func() { summaryParseHook = old }()
	input := "<details><summary>x</summary>\n" + strings.Repeat("x", MaxMarkdownBytes) + "\n</details>\n"
	ctx, release, err := PrepareMarkdown(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if count != 0 {
		t.Fatal("oversized input parsed a summary")
	}
	if _, _, err := ConvertPreparedWithWarnings(ctx, nil, input, nil); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Fatalf("error %v", err)
	}
}

func TestSummaryPreparationWaitCancellationDoesNotParse(t *testing.T) {
	_, first, err := PrepareMarkdown(context.Background(), "first")
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	_, second, err := PrepareMarkdown(context.Background(), "second")
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	old := summaryParseHook
	count := 0
	summaryParseHook = func() { count++ }
	defer func() { summaryParseHook = old }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := PrepareMarkdown(ctx, "<details><summary>x</summary>\n</details>\n"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled wait: %v", err)
	}
	if count != 0 {
		t.Fatal("canceled waiter parsed a summary")
	}
}

func TestBatchSummaryPreparationBoundsRepeatedFragments(t *testing.T) {
	md := strings.Repeat("<details><summary>shared</summary>\nbody\n</details>\n\n", 100)
	other := "<details><summary>shared</summary>\nother\n</details>\n"
	old := summaryParseHook
	count := 0
	summaryParseHook = func() { count++ }
	defer func() { summaryParseHook = old }()
	ctx, release, err := PrepareMarkdownBatch(context.Background(), []string{md, other})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	cache := ctx.Value(preparedKey{}).(preparedSet)
	if count != 1 || len(cache[md].parsed.summaries) != 1 {
		t.Fatalf("retained fragments=%d parses=%d", len(cache[md].parsed.summaries), count)
	}
	for _, input := range []string{md, other} {
		if _, _, err := ConvertPreparedWithWarnings(ctx, nil, input, nil); err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("conversion reparsed summaries %d times", count)
	}
}

func TestNestedSummarySyntaxReusedAndIDsPreserved(t *testing.T) {
	oldMD := "# Stable\n\n<details><summary>outer</summary>\nold body\n\n<details><summary>inner</summary>\nnested body\n</details>\n</details>\n"
	newMD := strings.Replace(oldMD, "old body", "edited body", 1)
	old, err := FromMarkdown(oldMD, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, wantWarnings, err := ConvertWithWarnings(old, newMD, nil)
	if err != nil {
		t.Fatal(err)
	}
	prev := summaryParseHook
	count := 0
	summaryParseHook = func() { count++ }
	defer func() { summaryParseHook = prev }()
	ctx, release, err := PrepareMarkdown(context.Background(), newMD)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if count != 2 {
		t.Fatalf("prepared %d nested summaries, want 2", count)
	}
	got, warnings, err := ConvertPreparedWithWarnings(ctx, old, newMD, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("nested summaries reparsed during conversion: %d", count)
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(warnings, wantWarnings) {
		t.Fatalf("nested document or IDs differ: got %#v, want %#v", got, want)
	}
	if len(got.Content) < 2 || got.Content[1].Attrs["id"] != old.Content[1].Attrs["id"] {
		t.Fatal("outer toggle ID changed")
	}
	oldToggle, newToggle := old.Content[1], got.Content[1]
	if len(oldToggle.Content) < 3 || len(newToggle.Content) < 3 {
		t.Fatalf("missing toggle body: %+v", newToggle)
	}
	for _, index := range []int{0, 1, 2} {
		if oldToggle.Content[index].Attrs["id"] != newToggle.Content[index].Attrs["id"] {
			t.Fatalf("toggle child %d lost its ID", index)
		}
	}
}

func TestPreparedSummaryWarningsMatchLegacy(t *testing.T) {
	md := "<details>\n<summary>hello ![image](https://example.com/image) [bad](javascript:alert) <span>raw</span></summary>\nbody\n</details>\n"
	want, warnings, err := ConvertWithWarnings(nil, md, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) == 0 {
		t.Fatal("fixture did not produce warnings")
	}
	ctx, release, err := PrepareMarkdown(context.Background(), md)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	got, gotWarnings, err := ConvertPreparedWithWarnings(ctx, nil, md, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stripped(t, got) != stripped(t, want) || !reflect.DeepEqual(gotWarnings, warnings) {
		t.Fatalf("warning parity: got %v want %v", gotWarnings, warnings)
	}
}

func TestSummaryScannerStopsAtConverterNestingLimit(t *testing.T) {
	var b strings.Builder
	for i := 0; i < MaxNesting+2; i++ {
		fmt.Fprintf(&b, "<details><summary>level-%d</summary>\n", i)
	}
	b.WriteString("body\n")
	for i := 0; i < MaxNesting+2; i++ {
		b.WriteString("</details>\n")
	}
	parsed := prepareMarkdown(b.String())
	collector := &summaryCollector{ctx: context.Background()}
	collectReachableSummaries(parsed.root, collector)
	if collector.err != nil {
		t.Fatal(collector.err)
	}
	if len(collector.values) != MaxNesting+1 {
		t.Fatalf("collected %d summaries, want %d", len(collector.values), MaxNesting+1)
	}
	if _, ok := collector.values[fmt.Sprintf("level-%d", MaxNesting)]; !ok {
		t.Fatal("last reachable summary missing")
	}
	if _, ok := collector.values[fmt.Sprintf("level-%d", MaxNesting+1)]; ok {
		t.Fatal("over-depth summary prepared")
	}
	calls := 0
	prev := summaryParseHook
	summaryParseHook = func() { calls++ }
	defer func() { summaryParseHook = prev }()
	converter := &conv{src: parsed.src}
	_ = converter.blocks(parsed.root)
	if !converter.tooDeep || calls != len(collector.values) {
		t.Fatalf("converter depth=%v calls=%d collected=%d", converter.tooDeep, calls, len(collector.values))
	}
}

func TestCancelDuringLastSummaryReleasesCapacity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prev := summaryParseHook
	summaryParseHook = cancel
	defer func() { summaryParseHook = prev }()
	if _, _, err := PrepareMarkdown(ctx, "<details><summary>last</summary>\nbody\n</details>\n"); !errors.Is(err, context.Canceled) {
		t.Fatalf("preparation after cancellation: %v", err)
	}
	summaryParseHook = prev
	check, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	_, release1, err := PrepareMarkdown(check, "one")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := PrepareMarkdown(check, "two")
	if err != nil {
		t.Fatalf("cancellation leaked capacity: %v", err)
	}
	release2()
}

func BenchmarkPreparationWithoutToggles(b *testing.B) {
	fixtures := map[string]string{
		"prose": strings.Repeat("ordinary text and words.\n\n", 3000),
		"html":  ":::html{base64=" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("<p>hello</p>", 75000))) + "}\n:::\n",
	}
	for name, md := range fixtures {
		b.Run(name+"/baseline", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if err := CheckMarkdown(md); err != nil {
					b.Fatal(err)
				}
				_ = prepareMarkdown(md)
			}
		})
		b.Run(name+"/prepared", func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_, release, err := PrepareMarkdown(context.Background(), md)
				if err != nil {
					b.Fatal(err)
				}
				release()
			}
		})
	}
}

func TestStreamingHTMLValidationMatchesLegacy(t *testing.T) {
	cases := []string{"", "YQ==", "YQ=\n=", "YQ=\r\n=", "YQ", "YQ=", "YQ===", "AB==", "YQ==garbage", "YQ==\n", "////", "8J+YgA==", "77+9", "wA==", "gA==", "AAAA", "SGVsbG8="}
	// The first encoded part occupies one 1,024-byte decoder chunk and ends
	// with padding. A streaming decoder alone can accept the second part.
	chunk := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 766)))
	cases = append(cases, chunk+"Yg==", chunk+"\r\nYg==", chunk+"=", chunk+"\r\n")
	// Split a multibyte UTF-8 sequence and invalid/trailing base64 across
	// the decoder and bufio reader boundaries.
	for _, raw := range [][]byte{
		[]byte(strings.Repeat("a", 4095) + "😀" + strings.Repeat("b", 4096)),
		append([]byte(strings.Repeat("a", 4095)), 0xe2, 0x80),
	} {
		encoded := base64.StdEncoding.EncodeToString(raw)
		cases = append(cases, encoded, encoded+"!", encoded[:len(encoded)-1])
	}
	for _, encoded := range cases {
		raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
		want := err == nil && utf8.Valid(raw)
		if got := validHTMLSource("base64=" + encoded); got != want {
			t.Errorf("%q: got %v want %v (decoded %q err %v)", encoded, got, want, raw, err)
		}
	}
	if validHTMLSource("not-base64") {
		t.Fatal("missing prefix accepted")
	}
	// Include all padding, line-break and invalid-byte arrangements around
	// the decoder's chunk boundary, including multibyte UTF-8 content.
	for _, n := range []int{763, 764, 765, 766, 767, 768, 769, 3071, 3072, 3073} {
		for _, suffix := range []string{"", "Yg==", "=", "==", "\r\n", "\r\nYg==", "!"} {
			for _, text := range []string{strings.Repeat("a", n), strings.Repeat("a", n) + "😀", strings.Repeat("a", n) + "\xff"} {
				encoded := base64.StdEncoding.EncodeToString([]byte(text)) + suffix
				decoded, err := base64.StdEncoding.Strict().DecodeString(encoded)
				want := err == nil && utf8.Valid(decoded)
				if got := validHTMLSource("base64=" + encoded); got != want {
					t.Fatalf("length=%d suffix=%q got=%v want=%v", n, suffix, got, want)
				}
			}
		}
	}
	rng := rand.New(rand.NewSource(89241))
	const alphabet = "AYg9/=\r\n !"
	for i := 0; i < 5000; i++ {
		buf := make([]byte, rng.Intn(40))
		for j := range buf {
			buf[j] = alphabet[rng.Intn(len(alphabet))]
		}
		encoded := string(buf)
		decoded, err := base64.StdEncoding.Strict().DecodeString(encoded)
		want := err == nil && utf8.Valid(decoded)
		if got := validHTMLSource("base64=" + encoded); got != want {
			t.Fatalf("encoded=%q got=%v want=%v", encoded, got, want)
		}
	}
}

func TestPaddedHTMLChunkPreparesReachableSummary(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 766))) + "Yg=="
	md := ":::html{base64=" + encoded + "}\n<details><summary>reachable</summary>\n</details>\n:::\n"
	prev, calls := summaryParseHook, 0
	summaryParseHook = func() { calls++ }
	defer func() { summaryParseHook = prev }()
	ctx, release, err := PrepareMarkdown(context.Background(), md)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if calls != 1 {
		t.Fatalf("prepared %d summaries, want 1", calls)
	}
	if _, _, err := ConvertPreparedWithWarnings(ctx, nil, md, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("conversion reparsed summary, calls=%d", calls)
	}
}

type cancelAfterSummaryChecks struct {
	context.Context
	cancel context.CancelFunc
	checks int
	limit  int
}

func (c *cancelAfterSummaryChecks) Err() error {
	c.checks++
	if c.checks == c.limit {
		c.cancel()
	}
	return c.Context.Err()
}

func TestSummaryDiscoveryAndHTMLStreamingHonorCancellation(t *testing.T) {
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelAfterSummaryChecks{Context: base, cancel: cancel, limit: 50}
	p := prepareMarkdown(strings.Repeat("paragraph\n\n", 1000))
	collector := &summaryCollector{ctx: ctx}
	collectReachableSummaries(p.root, collector)
	if !errors.Is(collector.err, context.Canceled) || ctx.checks > 51 {
		t.Fatalf("discovery cancellation: err=%v checks=%d", collector.err, ctx.checks)
	}

	base2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	ctx2 := &cancelAfterSummaryChecks{Context: base2, cancel: cancel2, limit: 8}
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 100000)))
	if _, err := validHTMLSourceContext(ctx2, "base64="+encoded); !errors.Is(err, context.Canceled) || ctx2.checks > 10 {
		t.Fatalf("HTML cancellation: err=%v checks=%d", err, ctx2.checks)
	}
}

func TestSummaryMarkerIndexReusedForUnclosedDirectives(t *testing.T) {
	md := strings.Repeat(":::unknown\n</details>\n", 2000) + "<details><summary>ok</summary>\n</details>\n"
	if err := CheckMarkdown(md); err != nil {
		t.Fatalf("fixture rejected: %v", err)
	}
	p := prepareMarkdown(md)
	s := &summaryScanner{collector: &summaryCollector{ctx: context.Background()}, indexes: make(map[ast.Node]*summarySiblingIndex)}
	var previous *summarySiblingIndex
	count := 0
	for n := p.root.FirstChild(); n != nil; n = n.NextSibling() {
		m, ok := n.(*markerNode)
		if !ok || m.marker != markDirectiveOpen {
			continue
		}
		if end := s.closeMarker(n, nil); end != nil {
			t.Fatal("unclosed directive paired with a details closer")
		}
		idx := s.indexes[n.Parent()]
		if previous != nil && previous != idx {
			t.Fatal("sibling marker index was rebuilt")
		}
		previous = idx
		count++
	}
	if count != 2000 || previous == nil {
		t.Fatalf("found %d directives, want 2000", count)
	}
	collector := &summaryCollector{ctx: context.Background()}
	collectReachableSummaries(p.root, collector)
	if collector.err != nil || len(collector.values) != 1 {
		t.Fatalf("reachable summary: %v %d", collector.err, len(collector.values))
	}
}

func TestSummaryScannerMatchesConverterOnMixedMarkers(t *testing.T) {
	rng := rand.New(rand.NewSource(84157))
	prev := summaryParseHook
	defer func() { summaryParseHook = prev }()
	for trial := 0; trial < 1000; trial++ {
		var input strings.Builder
		for i, count := 0, 1+rng.Intn(45); i < count; i++ {
			switch rng.Intn(10) {
			case 0:
				fmt.Fprintf(&input, "<details><summary>unique-%d-%d</summary>\n", trial, i)
			case 1:
				input.WriteString("</details>\n")
			case 2:
				input.WriteString(":::unknown\n")
			case 3:
				input.WriteString(":::html{base64=invalid}\n")
			case 4:
				input.WriteString(":::html{base64=YQ==}\n")
			case 5:
				input.WriteString(":::attachment{id=01900000-0000-7000-8000-000000000000}\n")
			case 6:
				input.WriteString(":::\n")
			case 7:
				fmt.Fprintf(&input, "> <details><summary>unique-%d-%d</summary>\n> body\n> </details>\n\n", trial, i)
			case 8:
				input.WriteString("<summary>stray</summary>\n")
			default:
				input.WriteString("ordinary body\n\n")
			}
		}
		parsed := prepareMarkdown(input.String())
		collector := &summaryCollector{ctx: context.Background()}
		collectReachableSummaries(parsed.root, collector)
		if collector.err != nil {
			t.Fatal(collector.err)
		}
		calls := 0
		summaryParseHook = func() { calls++ }
		_ = (&conv{src: parsed.src}).blocks(parsed.root)
		summaryParseHook = nil
		if calls != len(collector.values) {
			t.Fatalf("trial %d: converter parsed %d, scanner prepared %d\n%s", trial, calls, len(collector.values), input.String())
		}
		// Equal counts alone can hide one missing and one extra summary.
		// Every summary visited by the converter must use the prepared map.
		calls = 0
		summaryParseHook = func() { calls++ }
		_ = (&conv{src: parsed.src, summaries: collector.values}).blocks(parsed.root)
		summaryParseHook = nil
		if calls != 0 {
			t.Fatalf("trial %d: conversion reparsed %d summaries\n%s", trial, calls, input.String())
		}
	}
}

func TestPreparedSummaryNearAcceptedNestingLimit(t *testing.T) {
	var md strings.Builder
	md.WriteString("> - item\n>\n")
	const levels = MaxNesting - 4
	for i := 0; i < levels; i++ {
		fmt.Fprintf(&md, ">   <details><summary>level-%d</summary>\n", i)
	}
	md.WriteString(">   body\n")
	for i := 0; i < levels; i++ {
		md.WriteString(">   </details>\n")
	}
	input := md.String()
	if err := CheckMarkdown(input); err != nil {
		t.Fatalf("near-limit fixture rejected: %v", err)
	}
	prev, calls := summaryParseHook, 0
	summaryParseHook = func() { calls++ }
	defer func() { summaryParseHook = prev }()
	ctx, release, err := PrepareMarkdown(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if calls != levels {
		t.Fatalf("prepared %d summaries, want %d", calls, levels)
	}
	if _, _, err := ConvertPreparedWithWarnings(ctx, nil, input, nil); err != nil {
		t.Fatal(err)
	}
	if calls != levels {
		t.Fatalf("conversion reparsed summaries: %d calls", calls)
	}
}
