package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The file_upload tool (FR-25, FR-27, AD-20): the same upload path as the
// web app's, with the file sent as base64. There is no download tool.

type fileUploadArgs struct {
	OrgID         string `json:"orgId"`
	PageID        string `json:"pageId"`
	Key           string `json:"key"`
	Name          string `json:"name"`
	ContentBase64 string `json:"contentBase64"`
	ContentType   string `json:"contentType"`
}

// fileHelp tells agents how to use an uploaded file.
const fileHelp = "Reference the file in the same page or issue's Markdown: an image as ![alt text](nucleus://file/<id>), " +
	"any file as an attachment card on its own lines: :::attachment{id=<id>} then :::. "

func (a *adapter) addFileTools(s *sdk.Server) {
	if a.uploader == nil {
		return
	}
	add(s, "file_upload", "Upload a file", "Upload a file (an image or any attachment) into a page (pageId) or an issue (key), "+
		"for its content to show. Give its name and its bytes as base64 (contentBase64), and its MIME type when you know it. "+
		"Files over the instance upload limit (25 MB unless the instance owner changed it) are refused too_large, with the "+
		"limit in bytes in details.limit. Videos are refused (validation, reason video): put a YouTube, Vimeo or Loom link "+
		"in the content instead. Returns {id, name, size, contentType, ref}. "+fileHelp+
		"Uploading changes nothing until you write the reference.", adds,
		[]param{required(text("orgId", "organization id, from org_list")),
			text("pageId", "the page the file is for (or give key)"),
			text("key", "the issue the file is for, by key such as BLD-3 (or give pageId)"),
			required(text("name", "the file name, such as diagram.png")),
			required(text("contentBase64", "the file's bytes, base64 encoded")),
			text("contentType", "the file's MIME type, such as image/png; optional")},
		a.fileUpload)
}

func (a *adapter) fileUpload(ctx context.Context, c call, in fileUploadArgs) (any, error) {
	var item files.Item
	switch {
	case in.PageID != "" && in.Key == "":
		item = files.Item{Kind: files.KindPage, ID: in.PageID}
	case in.Key != "" && in.PageID == "":
		v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
		if err != nil {
			return nil, err
		}
		item = files.Item{Kind: files.KindIssue, ID: v.Issue.ID}
	default:
		return nil, badArguments("give pageId or key, not both")
	}
	data := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, in.ContentBase64)
	enc := base64.StdEncoding
	if !strings.HasSuffix(data, "=") && len(data)%4 != 0 {
		enc = base64.RawStdEncoding
	}
	raw, err := enc.DecodeString(data)
	if err != nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "contentBase64 is not valid base64").
			WithDetails(map[string]any{"reason": "content"})
	}
	return a.uploader.Upload(ctx, a.d, c.token.Actor(c.client), in.OrgID, item, in.Name, in.ContentType,
		int64(len(raw)), bytes.NewReader(raw))
}
