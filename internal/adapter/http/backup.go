package http

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// BackupService is the local and S3 backup control used by root's browser.
type BackupService interface {
	Status() (BackupStatus, error)
	SaveS3(BackupS3Input) (BackupStatus, error)
	Start(destination string) (BackupStatus, error)
}

type BackupStatus struct {
	S3      *BackupS3Status `json:"s3,omitempty"`
	S3Error string          `json:"s3Error,omitempty"`
	Run     *BackupRun      `json:"run,omitempty"`
}

type BackupS3Status struct {
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	Prefix         string `json:"prefix,omitempty"`
	HasCredentials bool   `json:"hasCredentials"`
}

type BackupS3Input struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
}

type BackupRun struct {
	Destination string `json:"destination"`
	Status      string `json:"status"`
	SetName     string `json:"setName,omitempty"`
	Error       string `json:"error,omitempty"`
	// PagesMissing is how many pages of a completed backup have no Markdown
	// copy; its databases hold them.
	PagesMissing int `json:"pagesMissing,omitempty"`
}

func (a *api) backupRoutes(mux *nethttp.ServeMux) {
	if a.backup == nil {
		return
	}
	get(mux, "/api/backup", a.rootBackup(func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		result, err := a.backup.Status()
		writeBackupStatus(w, nethttp.StatusOK, result, err)
	}))
	mux.HandleFunc("PUT /api/backup/s3", a.rootBackup(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		var input BackupS3Input
		if !decodeBackupInput(w, r, &input) {
			return
		}
		result, err := a.backup.SaveS3(input)
		writeBackupStatus(w, nethttp.StatusOK, result, err)
	}))
	mux.HandleFunc("POST /api/backup/runs", a.rootBackup(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		var input struct {
			Destination string `json:"destination"`
		}
		if !decodeBackupInput(w, r, &input) {
			return
		}
		result, err := a.backup.Start(input.Destination)
		writeBackupStatus(w, nethttp.StatusAccepted, result, err)
	}))
}

func (a *api) rootBackup(h nethttp.HandlerFunc) nethttp.HandlerFunc {
	return a.withSession(func(w nethttp.ResponseWriter, r *nethttp.Request, session requestSession) {
		if !session.info.Actor().Root {
			WriteError(w, pipeline.Errorf(pipeline.CodeForbidden, "backups require root"))
			return
		}
		if r.Method != nethttp.MethodGet && r.Method != nethttp.MethodHead &&
			subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(csrfToken(session.raw))) != 1 {
			WriteError(w, pipeline.Errorf(pipeline.CodeForbidden, "missing or wrong CSRF token"))
			return
		}
		h(w, r)
	})
}

func decodeBackupInput(w nethttp.ResponseWriter, r *nethttp.Request, input any) bool {
	dec := json.NewDecoder(nethttp.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(input) != nil || dec.Decode(new(any)) != io.EOF {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "invalid backup request"))
		return false
	}
	return true
}

func writeBackupStatus(w nethttp.ResponseWriter, status int, result BackupStatus, err error) {
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, status, result)
}
