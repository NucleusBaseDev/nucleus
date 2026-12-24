// Package bodies holds the response bodies that the server writes from a map,
// as structs, so the web app's types can be generated for them too. Nothing
// uses them to write a response: the http adapter's TestAPITypes compares them
// with what it sends.
package bodies

import (
	"encoding/json"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/org"
)

// Health answers GET /healthz.
type Health struct {
	Status string `json:"status"`
}

// Orgs answers GET /api/v1/orgs.
type Orgs struct {
	Orgs []org.OrgSummary `json:"orgs"`
}

// Members answers GET /api/v1/orgs/{orgId}/members.
type Members struct {
	Members []org.MemberJSON `json:"members"`
}

// Users answers GET /api/v1/users.
type Users struct {
	Users []org.UserSummary `json:"users"`
}

// CreatedToken is org.CreateAccessToken's result.
type CreatedToken struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// The secret, shown this once. A repeated command created nothing and has
	// none to show.
	Token string `json:"token,omitempty"`
}

// Trash answers GET /api/v1/o/{orgId}/trash.
type Trash struct {
	Items []history.TrashedContainer `json:"items"`
}

// WorkspaceTrash answers GET /api/v1/o/{orgId}/w/{wsId}/trash.
type WorkspaceTrash struct {
	Items []history.TrashedItem `json:"items"`
}

// TrashedOrgs answers GET /api/v1/trash/orgs.
type TrashedOrgs struct {
	Orgs []org.TrashedOrg `json:"orgs"`
}

// File answers an upload and GET /api/v1/o/{orgId}/files/{fileId}.
type File struct {
	File files.Info `json:"file"`
}

// UploadLimit answers GET /api/v1/upload-limit.
type UploadLimit struct {
	Limit int64 `json:"limit"` // bytes
}

// Pasted answers POST /api/v1/paste/markdown.
type Pasted struct {
	Doc json.RawMessage `json:"doc"` // a document tree
}

// ThemeAsset answers POST /api/v1/theme-assets.
type ThemeAsset struct {
	ID string `json:"id"`
}

// SingleKeyShortcuts answers GET /api/v1/settings/single-key-shortcuts, and is
// settings.SetSingleKeyShortcuts's result.
type SingleKeyShortcuts struct {
	Enabled bool `json:"enabled"`
}
