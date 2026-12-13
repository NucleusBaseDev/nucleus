// Package files owns uploaded files (FR-25..FR-27, AD-20): content-addressed
// blobs in data/orgs/<org_id>/files/<sha256>, and one `file` row per upload,
// owned by the page or issue it was uploaded into.
//
// An upload goes through Uploader, the one path the HTTP and MCP adapters
// share: it checks the actor may edit the live item before reading a byte,
// refuses videos, enforces the instance upload_limit while streaming, writes
// the blob (temporary name, fsync, rename) and then dispatches
// files.CreateFile, whose handler takes the blob's facts only from the
// context the uploader prepared. Serving goes through Reader, which checks
// the item named in the request with access and that the item references
// the file. Storage is reached only through the interfaces below,
// implemented in store/sqlite. files imports no other domain module.
package files

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// CmdCreateFile records an uploaded blob as a file of a page or issue.
const CmdCreateFile = "files.CreateFile"

// Item kinds a file belongs to (pipeline.ItemRef.Kind, access.Target.Kind).
const (
	KindPage  = "page"
	KindIssue = "issue"
)

// RefPrefix is how content refers to a file: an image's src
// `nucleus://file/<id>`, an attachment's `:::attachment{id=<id>}`.
const RefPrefix = "nucleus://file/"

// MaxNameLen caps a file name, in characters.
const MaxNameLen = 255

// File is one upload.
type File struct {
	ID          string    `json:"id"`
	OrgID       string    `json:"orgId"`
	SHA256      string    `json:"-"`
	Name        string    `json:"name"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	ItemKind    string    `json:"itemKind"`
	ItemID      string    `json:"itemId"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Info is a file as uploads and metadata reads return it: Ref is what
// content writes to refer to it.
type Info struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	Ref         string `json:"ref"`
}

// InfoOf is f as an upload result.
func InfoOf(f File) Info {
	return Info{ID: f.ID, Name: f.Name, Size: f.Size, ContentType: f.ContentType, Ref: RefPrefix + f.ID}
}

// Item names the page or issue a file belongs to or is read through.
type Item struct {
	Kind string
	ID   string
}

// PortFiles is the pipeline.Tx.Port key of Port.
const PortFiles = "files.file"

// Port is the files module's storage on one org file, bound to one write
// transaction (and so holding the org's writer lock, which the cleanup job
// holds too while it deletes blobs).
type Port interface {
	RefPort
	// ItemState reports whether the page or issue has a row (trashed or
	// not) and whether it is live (not trashed, its containers live, a
	// page's KB enabled).
	ItemState(ctx context.Context, kind, id string) (exists, live bool, err error)
	// BlobExists reports whether the org's blob with the sha256 is on disk.
	BlobExists(ctx context.Context, sha256 string) (bool, error)
	// File reads a file row.
	File(ctx context.Context, id string) (File, bool, error)
	// InsertFile stores a file row.
	InsertFile(ctx context.Context, f File) error
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader and Uploader do. An org file that does not exist reads
// as not found.
type Store interface {
	// ItemLive reports whether the page or issue is live.
	ItemLive(ctx context.Context, orgID, kind, id string) (bool, error)
	// File reads a file row.
	File(ctx context.Context, orgID, id string) (File, bool, error)
	// References reports whether the item's current content, one of its
	// retained versions or (for an issue) one of its comments refers to the
	// file.
	References(ctx context.Context, orgID, kind, itemID, fileID string) (bool, error)
	// OpenBlob opens the org's blob with the sha256.
	OpenBlob(ctx context.Context, orgID, sha256 string) (Blob, error)
}

// Blob is an open blob: readable, seekable, with its modification time.
type Blob interface {
	io.ReadSeekCloser
	ModTime() time.Time
}

// BlobStore writes blobs, implemented by store/sqlite.
type BlobStore interface {
	// PutBlob streams r into the org's files/ folder under a temporary
	// name, hashing it, and refuses it `too_large` (removing the temporary
	// file) once it passes limit bytes. Otherwise it fsyncs the file,
	// renames it to its sha256 and fsyncs the folder.
	PutBlob(ctx context.Context, orgID string, r io.Reader, limit int64) (sha256 string, size int64, err error)
}

// IsRaster reports the raster image type of the first bytes of a file:
// PNG, JPEG, GIF, WebP or AVIF, the only types served inline. Anything
// else, SVG included, is "".
func IsRaster(head []byte) string {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		if b := string(head[8:12]); b == "avif" || b == "avis" {
			return "image/avif"
		}
	}
	switch t := http.DetectContentType(head); t {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return t
	}
	return ""
}

// videoExts are the file name extensions refused as video.
var videoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mov": true, ".qt": true, ".webm": true, ".mkv": true, ".avi": true,
	".wmv": true, ".flv": true, ".mpg": true, ".mpeg": true, ".mpe": true, ".3gp": true, ".3g2": true,
	".ogv": true, ".m2ts": true, ".mts": true, ".f4v": true, ".asf": true, ".vob": true,
}

// IsVideo reports whether a file is a video by its declared type, its name's
// extension or its first bytes (when head is given).
func IsVideo(name, declaredType string, head []byte) bool {
	if mt, _, err := mime.ParseMediaType(declaredType); err == nil && strings.HasPrefix(mt, "video/") {
		return true
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(declaredType)), "video/") {
		return true
	}
	if videoExts[strings.ToLower(path.Ext(name))] {
		return true
	}
	if len(head) == 0 {
		return false
	}
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		switch string(head[8:12]) {
		case "avif", "avis", "mif1", "msf1", "heic", "heix", "heim", "heis", "hevc", "hevx", "M4A ", "M4B ", "M4P ", "F4A ", "F4B ":
			return false
		}
		// ISO base media with any other brand (mp4, isom, qt, 3gp...):
		// images and audio are listed above.
		return true
	}
	if bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}) { // Matroska / WebM
		return true
	}
	return strings.HasPrefix(http.DetectContentType(head), "video/")
}

// CleanName is a file name safe to store and show: the last path element,
// control and format characters removed, spaces trimmed, at most MaxNameLen
// characters; "file" when nothing is left.
func CleanName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if !utf8.ValidString(name) {
		name = strings.ToValidUTF8(name, "")
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "." || name == ".." {
		name = ""
	}
	if utf8.RuneCountInString(name) > MaxNameLen {
		r := []rune(name)
		ext := []rune(path.Ext(name))
		if len(ext) > 16 {
			ext = nil
		}
		name = strings.TrimSpace(string(r[:MaxNameLen-len(ext)])) + string(ext)
	}
	if name == "" {
		return "file"
	}
	return name
}

// storedType is the content type kept for a file: a raster's sniffed type;
// else the declared type when it is a valid media type; else the type the
// name's extension gives; else the sniffed type.
func storedType(name, declared string, head []byte) string {
	if t := IsRaster(head); t != "" {
		return t
	}
	if mt, params, err := mime.ParseMediaType(declared); err == nil && strings.Contains(mt, "/") {
		return mime.FormatMediaType(mt, params)
	}
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		return t
	}
	if len(head) == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(head)
}

func invalid(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...).WithDetails(map[string]any{"reason": reason})
}

func notFound(what string) error { return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", what) }

// Dispatcher runs commands (pipeline.Dispatcher).
type Dispatcher interface {
	Dispatch(ctx context.Context, env pipeline.Envelope) (json.RawMessage, error)
}
