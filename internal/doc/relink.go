package doc

import "strings"

// FileURLPrefix starts the address of an uploaded file in a tree: an image's
// source or a link's target. The file's id follows.
const FileURLPrefix = "nucleus://file/"

// FileTarget is where a reader outside Nucleus finds an uploaded file, and
// the name it was uploaded with.
type FileTarget struct{ Path, Name string }

// RelinkFiles points d's images, links and attachments at the targets that
// resolve finds for their file ids, for a Markdown copy that is read without
// Nucleus. An attachment also shows its file's name. A file resolve doesn't
// know keeps its address. Text that only mentions an address, in code or in
// an HTML block, stays as it is.
//
// The tree is then good for ToMarkdown only: it is no longer one Validate
// accepts.
func RelinkFiles(d *Doc, resolve func(fileID string) (FileTarget, bool)) {
	relink := func(attrs map[string]any, key string) {
		address, _ := attrs[key].(string)
		id, ok := strings.CutPrefix(address, FileURLPrefix)
		if !ok {
			return
		}
		if to, ok := resolve(id); ok {
			attrs[key] = to.Path
		}
	}
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			switch n.Type {
			case TypeImage:
				relink(n.Attrs, "src")
			case TypeAttachment:
				if to, ok := resolve(attrString(n, "fileId")); ok {
					n.Attrs[attrTargetPath], n.Attrs[attrTargetName] = to.Path, to.Name
				}
			}
			for _, m := range n.Marks {
				if m.Type == MarkLink {
					relink(m.Attrs, "href")
				}
			}
			walk(n.Content)
		}
	}
	walk(d.Content)
}

// Attributes RelinkFiles gives an attachment. No stored tree has them:
// ParseJSON refuses attributes that aren't registered.
const (
	attrTargetPath = "targetPath"
	attrTargetName = "targetName"
)

// renderAttachment renders an attachment's directive, with a link for readers
// that don't know it.
func renderAttachment(n *Node) string {
	id := attrString(n, "fileId")
	target, name := FileURLPrefix+id, ""
	if p := attrString(n, attrTargetPath); p != "" {
		target = linkDest(p, "", ctxPara)
		if s := attrString(n, attrTargetName); s != "" {
			name = ": " + escText(s, ctxPara, false)
		}
	}
	return ":::attachment{id=" + id + "}\n[attachment](" + target + ") (read-only)" + name + "\n:::"
}

// EscapeText escapes plain text so that it shows as itself within a line of
// Markdown.
func EscapeText(s string) string { return escText(s, ctxPara, false) }
