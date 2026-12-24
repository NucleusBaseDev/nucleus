package doc

import (
	"errors"
	"strings"
	"testing"
)

// The estimate is a bound on the parser's work: each value below follows from
// a fixed charge per line plus, for each block, its bytes times its
// delimiters. A change here changes what the server accepts.
func TestMarkdownWorkEstimate(t *testing.T) {
	const line = 131072
	for _, tc := range []struct {
		name, md string
		want     int64
	}{
		{"empty", "", line + 1},
		{"text", "abc", line + 4},
		{"two lines of a paragraph", "abc\ndef", 2*line + 8},
		{"delimiters", "*a*", line + 4*3},
		{"every delimiter", "[]()*_~=`<", line + 11*11},
		{"no delimiter", "!#>-+|:.&@{}", line + 13},
		{"escaped delimiters", `\*a\*`, line + 6},
		{"escaped backslash", `\\*`, line + 4*2},
		{"later lines multiply earlier ones", "a\n*", 2*line + 4*2},
		{"a blank line ends the block", "*\n\n*", 3*line + 3*2 + 2*2},
		{"spaces and tabs are blank", "*\n \t\n*", 3*line + 3*2 + 2*2},
		{"a form feed is not blank", "*\n\f\n*", 3*line + 6*3},
		{"a vertical tab is not blank", "*\n\v\n*", 3*line + 6*3},
		{"a heading starts a block", "*\n# a", 2*line + 2*2 + 4},
		{"six hashes", "*\n###### a", 2*line + 2*2 + 9},
		{"seven hashes do not", "*\n####### a", 2*line + 12*2},
		{"hashes alone", "*\n##", 2*line + 2*2 + 3},
		{"hashes and a tab", "*\n#\ta", 2*line + 2*2 + 4},
		{"hashes and text do not", "*\n#a", 2*line + 5*2},
		{"an item starts a block", "*a\n- b", 2*line + 3*2 + 2},
		{"an empty item does not", "a*\n-", 2*line + 5*2},
		{"an empty item with a form feed does", "a*\n- \f", 2*line + 3*2 + 2},
		{"a numbered item from 1 does", "*a\n1. b", 2*line + 3*2 + 2},
		{"a numbered item from 2 does not", "*a\n2. b", 2*line + 5*2},
		{"an item after a tab does not", "*a\n-\tb", 2*line + 5*2},
		{"an indented item does not", "*a\n    - b", 2*line + 5*2},
		{"an item in raw HTML does not", "<div>*\n- b", 2*line + 9*3},
		{"a heading in a quote", "*a\n> # b", 2*line + 3*2 + 4},
		{"a heading quoted in a list does not", "*a\n- > # b", 2*line + 7*2},
		{"code is free", "```\n***\n```\n", 2*line + 4*4 + 1},
		{"code in a quote is free", "> ```\n> ***\n> ```\n", 2*line + 4*4 + 1},
		{"HTML is free", ":::html\n***\n:::\n", 2*line + 8 + 1},
		{"a carriage return is one line", "a\r\nb\rc", 3*line + 6},
	} {
		if got, err := MarkdownWork(tc.md); err != nil || got != tc.want {
			t.Errorf("%s: %q = %d, %v; want %d", tc.name, tc.md, got, err, tc.want)
		}
	}
}

// The cases below are built from these limits, so they wouldn't notice a
// changed one.
func TestMarkdownLimitValues(t *testing.T) {
	if maxOpenBrackets != 256 || maxLineMarkers != 1000 || MaxMarkdownBytes != 4<<20 {
		t.Fatalf("limits are %d brackets, %d line markers and %d bytes", maxOpenBrackets, maxLineMarkers, MaxMarkdownBytes)
	}
}

// Both sides of each limit.
func TestCheckMarkdownBounds(t *testing.T) {
	r := strings.Repeat
	deep := tooDeep().Error()
	complexity := ErrMarkdownTooComplex.Error()
	for _, tc := range []struct {
		name, md, want string
	}{
		{"line markers in code", "```\n" + r(">", maxLineMarkers) + "\n```", ""},
		{"line markers in code, over", "```\n" + r(">", maxLineMarkers+1) + "\n```", deep},
		{"open square brackets", r("[", maxOpenBrackets), ""},
		{"open square brackets, over", r("[", maxOpenBrackets+1), deep},
		{"open round brackets", r("(", maxOpenBrackets), ""},
		{"open round brackets, over", r("(", maxOpenBrackets+1), deep},
		{"brackets over two lines", r("[", maxOpenBrackets) + "\n[", deep},
		{"brackets over a blank line", r("[", maxOpenBrackets) + "\n\n[", ""},
		{"brackets over a heading", r("[", maxOpenBrackets) + "\n# [", ""},
		{"brackets over an item", r("[", maxOpenBrackets) + "\n- [", ""},
		{"brackets over an empty item", r("(", maxOpenBrackets) + "\n-\n(", deep},
		{"brackets over a fence", r("[", maxOpenBrackets) + "\n```\n```\n[", ""},
		{"extra closers count for nothing", r("]", 10) + r("[", maxOpenBrackets+1), deep},
		{"brackets that close", r("[", maxOpenBrackets) + "][", ""},
		{"escaped brackets", r(`\(`, maxOpenBrackets+1), ""},
		{"indentation under a marker", "- " + r(" ", 2*MaxNesting-1) + "a", ""},
		{"indentation under a marker, over", "- " + r(" ", 2*MaxNesting+1) + "a", deep},
		{"extra round closers count for nothing", r(")", 10) + r("(", maxOpenBrackets+1), deep},
		{"tabs under a marker", "- " + r("\t", 32) + "a", ""},
		{"tabs under a marker, over", "- " + r("\t", 33) + "a", deep},
		{"markers under toggles", r("<details>\n", MaxNesting-2) + "> - a", ""},
		{"markers under toggles, over", r("<details>\n", MaxNesting-1) + "> - a", deep},
		{"a toggle in a quote", r("<details>\n", MaxNesting-2) + "> <details>", ""},
		{"a toggle in a quote, over", r("<details>\n", MaxNesting-1) + "> <details>", deep},
		{"directives that close", r(":::a\n", MaxNesting) + ":::\n:::a\n", ""},
		{"a closer in another container", r(":::a\n", MaxNesting) + "> :::\n\n:::a\n", deep},
		{"closers with none open", r(":::\n", 5) + r(":::a\n", MaxNesting+1), deep},
		{"quoted toggles over a quoted blank line", r("> <details>\n>\n", MaxNesting+1), deep},
		{"work", r("\n", 8190), ""},
		{"work, over", r("\n", 8191), complexity},
		{"work in a fence after it", r("\n", 8191) + "```", complexity},
		{"depth before work on one line", r("\n", 8191) + r(">", MaxNesting+1), deep},
		{"brackets before work on one line", r("\n", 8191) + r("[", maxOpenBrackets+1), deep},
		{"work before depth on a later line", r("\n", 8192) + r(">", MaxNesting+1), complexity},
	} {
		got := ""
		if err := CheckMarkdown(tc.md); err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// A refused document has no estimate.
	if work, err := MarkdownWork(r("[", maxOpenBrackets+1)); work != 0 || err == nil {
		t.Errorf("refused = %d, %v", work, err)
	}
	if err := CheckMarkdown(r(">", MaxMarkdownBytes+1)); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("size comes first: %v", err)
	}
}

// nestedList is a bullet list n levels deep.
func nestedList(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(strings.Repeat("  ", i) + "- a\n")
	}
	return b.String()
}

func TestCheckMarkdownAccepts(t *testing.T) {
	r := strings.Repeat
	ok := map[string]string{
		"empty":                    "",
		"at the size limit":        r("a", MaxMarkdownBytes),
		"quotes at the limit":      r(">", MaxNesting) + " a",
		"lists at the limit":       nestedList(MaxNesting),
		"toggles at the limit":     r("<details>\n", MaxNesting) + r("</details>\n", MaxNesting),
		"many sibling toggles":     r("<details>\n<summary>a</summary>\n</details>\n\n", 500),
		"quoted sibling toggles":   r("> <details>\n> a\n> </details>\n\n", 500),
		"sibling directives":       r(":::note\na\n:::\n", 500),
		"deep code in a fence":     "```yaml\n" + r(" ", 400) + "- a\n" + r("[", 500) + "\n<details>\n```\n",
		"fence in a quote":         "> ```\n> " + r("[", 500) + "\n> ```\n",
		"fence in a list":          "- ```\n  " + r("(", 500) + "\n  ```\n",
		"brackets across blocks":   r("[a\n\n", 500),
		"escaped brackets":         r(`\[`, 500),
		"some open brackets":       r("| ( [ |\n", 200),
		"fence under a list item":  "1. step\n\n   ```\n   " + r("[", 500) + "\n   ```\n",
		"fence after a comment":    "<!-- note -->\n```\n" + r("[", 500) + "\n```\n",
		"fence after raw HTML":     "<br>\n\n```\n" + r("[", 500) + "\n```\n",
		"balanced brackets":        r("[a](u) ", 5000),
		"rules":                    r("- - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - - -\n\n", 3),
		"long rule":                r("*", 500),
		"indented text, no marker": r(" ", 500) + "a",
	}
	for name, md := range ok {
		if err := CheckMarkdown(md); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if name != "at the size limit" {
			if _, err := Convert(nil, md, nil); err != nil {
				t.Errorf("%s: convert: %v", name, err)
			}
		}
	}
	if err := CheckMarkdown(r("a", MaxMarkdownBytes+1)); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("oversized = %v", err)
	}
	if _, err := Convert(nil, r("a", MaxMarkdownBytes+1), nil); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("oversized convert = %v", err)
	}
}

func TestCheckMarkdownRefusesDepth(t *testing.T) {
	r := strings.Repeat
	deep := map[string]string{
		"quotes":             r(">", MaxNesting+1) + " a",
		"spaced quotes":      r("> ", 100000),
		"one-line lists":     r("- ", MaxNesting+1) + "a",
		"ordered lists":      r("1. ", MaxNesting+1) + "a",
		"indented lists":     nestedList(MaxNesting + 1),
		"toggles":            r("<details>\n", MaxNesting+1),
		"directives":         r(":::a\n", MaxNesting+1),
		"quoted closers":     r("<details>\n> </details>\n", MaxNesting+1),
		"fenced closers":     r("<details>\n```\n</details>\n```\n", MaxNesting+1),
		"open brackets":      r("[", maxOpenBrackets+1),
		"open images":        r("![a ", maxOpenBrackets+1),
		"open destinations":  r("[a](", 100000),
		"after a fence":      "```\n```\n" + r(">", 70),
		"a fence in a quote": "> ```\n" + r("- ", 70) + "a",
		"a fence in a list":  "- ```\n" + r("[", 300),
		"markers in code":    "```\n" + r(">", maxLineMarkers+1) + "\n```",
		"carriage returns":   r("<details>\r", MaxNesting+1),
		// Lines the parser reads as Markdown that a looser scan took for code.
		"a new item ends a list's fence":  "- ```\n" + r("- ", 900) + "a",
		"an indented fence":               "    ```\n\n" + r("- ", 200) + "a",
		"a fence in a comment":            "<!--\n```\n-->\n\n" + r("- ", 200) + "a",
		"brackets after a comment":        "<!--\n```\n-->\n\n" + r("[a](", 20000),
		"a fence in raw HTML":             "<div>\n```\n\n" + r("- ", 200) + "a",
		"a fence in a later pre":          "text\n<br>\n<pre>\n\n```\n</pre>\n\n" + r("- ", 200) + "a",
		"a number that continues text":    "text\n2. ```\n   " + r("- ", 200) + "a",
		"a closer indented as code":       "```\n      ```\n```\n" + r("- ", 200) + "a",
		"a closer with a no-break space":  "```\n```\u00a0\n```\n" + r("- ", 200) + "a",
		"a quote ended in a list":         "- > ```\n> x\n>    " + r("- ", 200) + "a",
		"a dedent within an indented one": "  ```\ncode\n  ```\n  " + r("- ", 200) + "a",
		"a quote below a list's fence":    "1. ```\n  > " + r("[a](", 300),
		"a bare quote ends a list":        "- ~~~\n>\n> " + r("[a](", 300),
		"a tab after a list marker":       "- -\t```\n\t" + r("- ", 200) + "a",
		"a list's fence inside quotes":    ">>- ```\n" + r("> ", 100) + "a",
	}
	for name, md := range deep {
		var ve *ValidationError
		if err := CheckMarkdown(md); !errors.As(err, &ve) {
			t.Errorf("%s: %v, want too deep", name, err)
		}
	}
}

// The converter holds quotes and lists to the limit too, whatever the line
// scan lets through.
func TestConvertHoldsNestingLimit(t *testing.T) {
	r := strings.Repeat
	for name, md := range map[string]string{
		"quotes": r(">", MaxNesting) + " a",
		"lists":  nestedList(MaxNesting),
		"mixed":  r("> - ", MaxNesting/2) + "a",
	} {
		if _, err := FromMarkdown(md, nil); err != nil {
			t.Errorf("%s at the limit: %v", name, err)
		}
	}
	for name, md := range map[string]string{
		"quotes":               r(">", MaxNesting+1) + " a",
		"callouts":             r("> [!NOTE]\n", 1) + r(">", MaxNesting+1) + " a",
		"lists":                nestedList(MaxNesting + 1),
		"ordered":              r("1. ", MaxNesting+1) + "a",
		"mixed":                r("> - ", MaxNesting/2) + "> a",
		"a list under toggles": r("<details>\n", MaxNesting) + "- a\n",
	} {
		var ve *ValidationError
		if d, err := FromMarkdown(md, nil); !errors.As(err, &ve) {
			t.Errorf("%s past the limit = %v, %v", name, d != nil, err)
		}
	}
	// The converter stops by itself where the line scan is misled (a closing
	// tag inside raw HTML closes nothing).
	var ve *ValidationError
	if _, err := FromMarkdown(r("<details>\n<div>\n</details>\n\n", 200), nil); !errors.As(err, &ve) {
		t.Errorf("hidden nesting = %v", err)
	}
}

func TestMarkdownComplexityLimit(t *testing.T) {
	hostile := strings.Repeat("[a](<) ", 8192)
	if len(hostile) >= MaxMarkdownBytes {
		t.Fatal("fixture exceeds byte limit")
	}
	if err := CheckMarkdown(hostile); !errors.Is(err, ErrMarkdownTooComplex) {
		t.Fatalf("hostile input: %v", err)
	}
	if _, err := Convert(nil, hostile, nil); !errors.Is(err, ErrMarkdownTooComplex) {
		t.Fatalf("conversion: %v", err)
	}
	code := "```\n" + strings.Repeat("[a](<) ", 8192) + "\n```\n"
	if _, err := Convert(nil, code, nil); err != nil {
		t.Fatalf("fenced literal rejected: %v", err)
	}
}

func TestMarkdownWorkEmptyListContinuations(t *testing.T) {
	for _, marker := range []string{"*", "1."} {
		md := "text\n" + strings.Repeat("[a](<) \n"+marker+"\n", 4000)
		if err := CheckMarkdown(md); !errors.Is(err, ErrMarkdownTooComplex) {
			t.Fatalf("continuations with %q: %v", marker, err)
		}
	}
	if err := CheckMarkdown(strings.Repeat("* ordinary item\n", 4000)); err != nil {
		t.Fatalf("independent list items: %v", err)
	}
}

func TestCheckMarkdownSeparateQuotedToggles(t *testing.T) {
	md := strings.Repeat("> <details>\n\n", MaxNesting+1)
	if err := CheckMarkdown(md); err != nil {
		t.Fatalf("separate quotes rejected: %v", err)
	}
}

// A line counts as code only where the parser is sure to read it as code. Each
// case ends with a line over the bracket limit, which only code may hold.
func TestCheckMarkdownFencePlacement(t *testing.T) {
	over := strings.Repeat("[", maxOpenBrackets+1)
	for _, tc := range []struct {
		name, before string
		code         bool
	}{
		{"a fence", "```\n", true},
		{"a shorter closer", "````\n```\n", true},
		{"a longer closer", "```\n````\n", false},
		{"a closer three columns in", "```\n   ```\n```\n", true},
		{"a closer four columns in", "```\n    ```\n```\n", false},
		{"a quoted fence", "> ```\n> ", true},
		{"a closer in a list in the quote", "> ```\n> - ```\n> ", true},
		{"a closer nearer the quote mark", "> ```\n>```\n> ", false},
		{"a new fence after that closer", "> ```\n>```\n\n```\n", false},
		{"a closer indented as code in a quote", "> > > > > ```\n>>>>>     ```\n\n```\n", false},
		{"a quote moved right", "> ```\n > ", false},
		{"an inner quote moved right", "> > ```\n>  > ", false},
		{"a loose opening quote", ">  > ```\n> > ", false},
		{"an opening fence off its quote", ">  ```\n> ", false},
		{"after a fence quoted in a list", "- > ```\n\n```\n", false},
		{"code in a list item", "-     ```\n      ", false},
		{"a list's fence", "- ```\n  ", true},
		{"a tab in the list's indent", "- ```\n \t", false},
		{"a tab past the list's indent", "- ```\n  \t", true},
		{"HTML after an unplaced fence", "    ```\n\n:::html\n", true},
		{"indented HTML after an unplaced fence", "    ```\n\n :::html\n ", false},
		{"code after an unplaced fence", "    ```\n\n```\n", false},
		{"an HTML closer in capitals", "<pre>\n</PRE>\n\n```\n", true},
	} {
		err := CheckMarkdown(tc.before + over)
		if tc.code != (err == nil) {
			t.Errorf("%s: %q = %v, want code %v", tc.name, tc.before, err, tc.code)
		}
	}
}
