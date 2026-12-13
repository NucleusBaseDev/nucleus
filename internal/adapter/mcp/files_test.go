package mcp_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// FR-25, FR-27: an agent uploads a file into an issue or a page, references
// it in Markdown, and the reference survives being read and written back.
func TestFileUploadAndReference(t *testing.T) {
	s := newSpace(t)
	key := s.issue("Spec review").str("key")
	pdf := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")
	up := s.ok("file_upload", args{"key": key, "name": "spec.pdf", "contentType": "application/pdf",
		"contentBase64": base64.StdEncoding.EncodeToString(pdf)})
	id := up.str("id")
	if up.str("ref") != "nucleus://file/"+id || up.str("name") != "spec.pdf" || up.num("size") != int64(len(pdf)) ||
		up.str("contentType") != "application/pdf" {
		t.Fatalf("file_upload = %+v", up)
	}
	issue := s.ok("issue_get", args{"key": key})
	desc := "Read the spec.\n\n:::attachment{id=" + id + "}\n:::\n"
	w := s.ok("issue_update_description", args{"key": key, "baseContentRevision": issue.num("contentRevision"), "description": desc})
	if len(w.list("warnings")) != 0 {
		t.Fatalf("warnings = %v", w["warnings"])
	}
	got := s.ok("issue_get", args{"key": key})
	md := got.str("markdown")
	if md == "" {
		md = got.str("description")
	}
	if !strings.Contains(md, ":::attachment{id="+id+"}") {
		t.Fatalf("description lost the attachment:\n%v", got)
	}

	// An image in a page, by its ref; a video is refused.
	page := s.page(s.home, "Diagrams", "")
	png := base64.StdEncoding.EncodeToString(append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 16)...))
	img := s.ok("file_upload", args{"pageId": page, "name": "flow.png", "contentBase64": png})
	if img.str("contentType") != "image/png" {
		t.Fatalf("image = %+v", img)
	}
	read := s.ok("kb_read_page", args{"pageId": page})
	s.ok("kb_update_page", args{"pageId": page, "baseContentRevision": read.num("contentRevision"),
		"markdown": "![Flow](" + img.str("ref") + ")\n"})
	if md := s.ok("kb_read_page", args{"pageId": page}).str("markdown"); !strings.Contains(md, "![Flow](nucleus://file/"+img.str("id")+")") {
		t.Fatalf("page markdown = %q", md)
	}
	e := s.refused(pipeline.CodeValidation, "file_upload", args{"pageId": page, "name": "clip.mp4", "contentBase64": png})
	if e.Details["reason"] != "video" {
		t.Fatalf("video refusal = %+v", e)
	}
	s.refused(pipeline.CodeValidation, "file_upload", args{"pageId": page, "key": key, "name": "x.png", "contentBase64": png})
	s.refused(pipeline.CodeValidation, "file_upload", args{"pageId": page, "name": "x.png", "contentBase64": "not base64!"})
}
