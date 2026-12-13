package http

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPasteMarkdown(t *testing.T) {
	s := newServer(t, rootPassword)
	const path = "/api/v1/paste/markdown"
	md := []byte("# T\n\n- a\n- b\n\n```mermaid\nflowchart TD\n  A-->B\n```\n\n[x](https://e.com)\n")

	signedOut := s.client()
	if rec := signedOut.raw("POST", path, "text/markdown", md, nil); rec.Code != 401 || errOf(t, rec).Code != "unauthenticated" {
		t.Fatalf("signed out: %d %s", rec.Code, rec.Body)
	}

	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	if rec := c.raw("POST", path, "text/markdown", md, nil); rec.Code != 403 || errOf(t, rec).Code != "forbidden" {
		t.Fatalf("without CSRF: %d %s", rec.Code, rec.Body)
	}
	csrf := map[string]string{csrfHeader: c.csrf}
	rec := c.raw("POST", path, "text/markdown", md, csrf)
	if rec.Code != 200 {
		t.Fatalf("paste: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Doc struct {
			SchemaVersion int `json:"schemaVersion"`
			Content       []struct {
				Type  string         `json:"type"`
				Attrs map[string]any `json:"attrs"`
			} `json:"content"`
		} `json:"doc"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, n := range out.Doc.Content {
		types = append(types, n.Type)
		if id, _ := n.Attrs["id"].(string); id == "" {
			t.Fatalf("%s has no id: %s", n.Type, rec.Body)
		}
	}
	if out.Doc.SchemaVersion != 1 || strings.Join(types, ",") != "heading,bulletList,codeBlock,paragraph" ||
		out.Doc.Content[2].Attrs["language"] != "mermaid" {
		t.Fatalf("paste result = %s", rec.Body)
	}

	big := []byte(strings.Repeat("a", maxBody+1))
	if rec := c.raw("POST", path, "text/markdown", big, csrf); rec.Code != 413 || errOf(t, rec).Code != "too_large" {
		t.Fatalf("too large: %d %s", rec.Code, rec.Body)
	}
}
