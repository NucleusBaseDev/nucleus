package doc

import (
	"slices"
	"testing"
)

// fileResolver knows some uploaded files (AD-20).
type fileResolver struct{ known map[string]bool }

func (fileResolver) ResolveIssue(string) (string, bool) { return "", false }
func (fileResolver) ResolvePage(string) (string, bool)  { return "", false }
func (r fileResolver) KnownFile(id string) bool         { return r.known[id] }

func TestAttachmentKeptWhenTheResolverKnowsTheFile(t *testing.T) {
	known, unknown := NewID(), NewID()
	md := "Spec\n\n:::attachment{id=" + known + "}\n:::\n\n:::attachment{id=" + unknown + "}\n:::\n\n![chart](nucleus://file/" + known + ")"
	r := fileResolver{known: map[string]bool{known: true}}
	d, warnings, err := ConvertWithWarnings(nil, md, r)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	var images []string
	walkBlocks(d.Content, func(n *Node) {
		switch n.Type {
		case TypeAttachment:
			ids = append(ids, attrString(n, "fileId"))
		case TypeImage:
			images = append(images, attrString(n, "src"))
		}
	})
	if !slices.Equal(ids, []string{known}) {
		t.Fatalf("attachments = %v, want only the known file", ids)
	}
	if !slices.Equal(images, []string{"nucleus://file/" + known}) {
		t.Fatalf("images = %v", images)
	}
	if !slices.Contains(warnings, "unknown_attachment_dropped") {
		t.Fatalf("warnings %v: the unknown file's directive should be reported", warnings)
	}

	// Read back as Markdown and written again, both survive, even with a
	// resolver that knows nothing: the attachment is in the old tree.
	again, warnings, err := ConvertWithWarnings(d, ToMarkdown(d), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 || ToMarkdown(again) != ToMarkdown(d) {
		t.Fatalf("round trip changed the content (warnings %v):\n%s\nvs\n%s", warnings, ToMarkdown(again), ToMarkdown(d))
	}
}
