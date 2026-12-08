package doc

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
)

func TestMarkdownConversionReportsActualLoss(t *testing.T) {
	issueID := NewID()
	html := base64.StdEncoding.EncodeToString([]byte("<p>safe payload</p>"))
	for _, tc := range []struct {
		name, input, output string
		warnings            []string
	}{
		{"supported html", ":::html{base64=" + html + "}\n:::\n", ":::html{base64=" + html + "}\n:::\n", nil},
		{"html body discarded", ":::html{base64=" + html + "}\nextra body\n:::\n", ":::html{base64=" + html + "}\n:::\n", []string{"directive_body_dropped"}},
		{"invalid html directive", ":::html{base64=not-base64}\nbody\n:::\n", "body\n", []string{"malformed_html_directive_dropped"}},
		{"unknown directive", ":::chart{foo=1}\nbody\n:::\n", "body\n", []string{"unknown_directive_dropped"}},
		{"stray summary", "<summary>lost summary</summary>\n", "", []string{"stray_marker_dropped"}},
		{"inline image", "before ![cat](https://x.y/cat.png) after", "before [cat](https://x.y/cat.png) after\n", []string{"inline_image_converted"}},
		{"lone image preserved", "![cat](https://x.y/cat.png)", "![cat](https://x.y/cat.png)\n", nil},
		{"unsafe image dropped", "![cat](javascript:alert)", "", []string{"unsafe_url_dropped"}},
		{"resolved reference metadata", "[**strong**](nucleus://issue/" + issueID + " \"title\")", "[strong](nucleus://issue/" + issueID + ")\n", []string{"reference_title_dropped", "reference_formatting_dropped"}},
		{"unresolved link retained", "[**strong**](nucleus://issue/NO-1 \"title\")", "[**strong**](nucleus://issue/NO-1 \"title\")\n", []string{"unresolved_link:nucleus://issue/NO-1"}},
		{"fence info", "```go title=ignored\nhi\n```", "```go\nhi\n```\n", []string{"code_info_dropped"}},
		{"fence language preserved", "```go\nhi\n```", "```go\nhi\n```\n", nil},
		{"extra table cell", "| a | b |\n|---|---|\n| one | two | three |\n", "| a | b |\n| --- | --- |\n| one | two |\n", []string{"table_cells_dropped"}},
		{"empty extra table cell", "| a | b |\n|---|---|\n| one | two ||\n", "| a | b |\n| --- | --- |\n| one | two |\n", []string{"table_cells_dropped"}},
		{"nested table cell", "> | a | b |\n> |---|---|\n> | one | two | three |\n", "> | a | b |\n> | --- | --- |\n> | one | two |\n", []string{"table_cells_dropped"}},
		{"table alignment", "| a | b |\n|:---|---:|\n| one | two |\n", "| a | b |\n| --- | --- |\n| one | two |\n", []string{"table_alignment_dropped"}},
		{"escaped table pipe", "| a | b |\n|---|---|\n| one \\| two | three |\n", "| a | b |\n| --- | --- |\n| one \\| two | three |\n", nil},
		{"details attributes", "<details open>\n<summary title=hi>Sum</summary>\nbody\n</details>\n", "<details>\n<summary>Sum</summary>\n\nbody\n\n</details>\n", []string{"html_attributes_dropped"}},
		{"details spacing", "<details >\n<summary >Sum</summary>\nbody\n</details>\n", "<details>\n<summary>Sum</summary>\n\nbody\n\n</details>\n", nil},
		{"ordered task", "1. [x] task\n", "1. task\n", []string{"task_checkbox_dropped"}},
		{"unordered task", "- [x] task\n", "- [x] task\n", nil},
		{"heading break dropped", "# a<br>b\n", "# a b\n", []string{"hard_break_dropped"}},
		{"supported inline break", "x<br>y", "x\\\ny\n", nil},
		{"trailing break dropped", "A<br>", "A\n", []string{"hard_break_dropped"}},
		{"invalid text", "A\x00B", "A�B\n", []string{"invalid_text_replaced"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, warnings, err := ConvertWithWarnings(nil, tc.input, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := ToMarkdown(d); got != tc.output {
				t.Errorf("output = %q, want %q", got, tc.output)
			}
			if !slices.Equal(warnings, tc.warnings) {
				t.Errorf("warnings = %v, want %v", warnings, tc.warnings)
			}
		})
	}
}

func TestAttachmentWarningsDistinguishCanonicalPreview(t *testing.T) {
	id := NewID()
	old := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{block(TypeAttachment, map[string]any{"fileId": id})}}
	AssignIDs(old)
	if err := Validate(old); err != nil {
		t.Fatal(err)
	}
	canonical := ToMarkdown(old)
	for _, tc := range []struct {
		name, input string
		warnings    []string
	}{
		{"canonical preview", canonical, nil},
		{"case-normalized preview", strings.ReplaceAll(canonical, id, strings.ToUpper(id)), nil},
		{"extra body", ":::attachment{id=" + id + "}\ncustom body\n:::\n", []string{"directive_body_dropped"}},
		{"extra attributes", ":::attachment{id=" + id + " extra=ignored}\n:::\n", []string{"attachment_attributes_dropped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, warnings, err := ConvertWithWarnings(old, tc.input, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := ToMarkdown(next); got != canonical {
				t.Errorf("attachment = %q, want %q", got, canonical)
			}
			if !slices.Equal(warnings, tc.warnings) {
				t.Errorf("warnings = %v, want %v", warnings, tc.warnings)
			}
		})
	}
}
