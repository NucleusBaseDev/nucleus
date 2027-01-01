package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

type backupService struct {
	ctx    context.Context
	log    *slog.Logger
	data   string
	parent string
	upload func(context.Context, httpadapter.BackupS3Input, string) (string, error)
	mu     sync.Mutex
	run    *httpadapter.BackupRun
	done   chan struct{}
}

func (b *backupService) Status() (httpadapter.BackupStatus, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	cfg, err := b.readS3()
	return b.status(cfg, err), nil
}

func (b *backupService) status(cfg *httpadapter.BackupS3Input, configError error) httpadapter.BackupStatus {
	status := httpadapter.BackupStatus{Run: b.run}
	if configError != nil {
		status.S3Error = "Could not read saved S3 settings. Enter the destination and credentials again."
	}
	if cfg != nil {
		status.S3 = &httpadapter.BackupS3Status{
			Endpoint: cfg.Endpoint, Region: cfg.Region, Bucket: cfg.Bucket, Prefix: cfg.Prefix,
			HasCredentials: cfg.AccessKey != "" && cfg.SecretKey != "",
		}
	}
	return status
}

func (b *backupService) SaveS3(cfg httpadapter.BackupS3Input) (httpadapter.BackupStatus, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeConflict, "wait for the active backup before changing S3 settings")
	}
	if err := validateS3(&cfg); err != nil {
		return httpadapter.BackupStatus{}, err
	}
	if cfg.AccessKey == "" && cfg.SecretKey == "" {
		prev, err := b.readS3()
		if err != nil {
			return httpadapter.BackupStatus{}, err
		}
		if prev == nil || prev.Endpoint != cfg.Endpoint {
			return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeValidation, "enter credentials for this S3 endpoint")
		}
		cfg.AccessKey, cfg.SecretKey = prev.AccessKey, prev.SecretKey
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeValidation, "enter both the access key and secret key")
	}
	if err := b.writeS3(cfg); err != nil {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeUnavailable, "could not save S3 settings")
	}
	return b.status(&cfg, nil), nil
}

func (b *backupService) backupDirectory() (string, error) {
	data, err := private.RealPath(b.data)
	if err != nil {
		return "", err
	}
	data, err = filepath.Abs(data)
	if err != nil {
		return "", err
	}
	parent, err := filepath.Abs(b.parent)
	if err != nil {
		return "", err
	}
	parent, err = resolveBackupDirectory(parent)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(data, parent); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", pipeline.Errorf(pipeline.CodeValidation, "the backup directory must be outside the live data directory")
	}
	return parent, nil
}

// Resolve existing ancestors as well as an existing backup directory. A
// new child of a symlink into data must be refused before it is created.
func resolveBackupDirectory(dir string) (string, error) {
	resolved, err := private.RealPath(dir)
	if !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("unresolvable backup directory")
	}
	parent, err := resolveBackupDirectory(filepath.Dir(dir))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(dir)), nil
}

const s3SettingsFilename = ".nucleus-s3.json"

func (b *backupService) readS3() (*httpadapter.BackupS3Input, error) {
	parent, err := b.backupDirectory()
	if err != nil {
		return nil, err
	}
	var cfg httpadapter.BackupS3Input
	data, err := os.ReadFile(filepath.Join(parent, s3SettingsFilename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		return nil, pipeline.Errorf(pipeline.CodeUnavailable, "could not read S3 settings")
	}
	return &cfg, nil
}

// Credentials live in a private 0600 file beside the sets, outside data and
// outside each manifest. Atomically replacing it keeps the previous settings
// usable if a write fails.
func (b *backupService) writeS3(cfg httpadapter.BackupS3Input) error {
	dir, err := b.backupDirectory()
	if err != nil {
		return err
	}
	if err := private.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := private.CreateTemp(dir, ".s3-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cfg)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := private.Rename(f.Name(), filepath.Join(dir, s3SettingsFilename)); err != nil {
		return err
	}
	return private.SyncDir(dir)
}

func (b *backupService) Start(destination string) (httpadapter.BackupStatus, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done != nil {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeConflict, "a backup is already running")
	}
	if b.ctx.Err() != nil {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeUnavailable, "the server is stopping")
	}
	if destination != "local" && destination != "s3" {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeValidation, "choose Local or S3")
	}
	parent, err := b.backupDirectory()
	if err != nil {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeUnavailable, "check the server's local backup directory configuration")
	}
	cfg, configError := b.readS3()
	if destination == "s3" && configError != nil {
		return httpadapter.BackupStatus{}, configError
	}
	if destination == "s3" && (cfg == nil || cfg.AccessKey == "" || cfg.SecretKey == "") {
		return httpadapter.BackupStatus{}, pipeline.Errorf(pipeline.CodeValidation, "save S3 settings before starting an S3 backup")
	}
	b.run = &httpadapter.BackupRun{Destination: destination, Status: "running"}
	b.done = make(chan struct{})
	go b.execute(destination, parent, cfg)
	return b.status(cfg, configError), nil
}

func (b *backupService) wait() {
	b.mu.Lock()
	done := b.done
	b.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (b *backupService) execute(destination, parent string, cfg *httpadapter.BackupS3Input) {
	result := &httpadapter.BackupRun{Destination: destination, Status: "failed"}
	ctx, cancel := context.WithTimeout(b.ctx, 2*time.Hour)
	defer cancel()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.run = result
		close(b.done)
		b.done = nil
	}()
	if destination == "s3" {
		staging, err := private.MkdirTemp("", "nucleus-s3-backup-")
		if err != nil {
			result.Error = "Could not prepare backup staging."
			return
		}
		defer os.RemoveAll(staging)
		parent = staging
	}
	set, err := sqlite.Backup(ctx, b.data, parent, version, time.Now())
	if err != nil {
		b.log.Warn("requested backup snapshot failed", "error", err)
		result.Error = "Could not create the backup set. Check available disk space and the server log."
		return
	}
	if set.PagesMissing > 0 {
		b.log.Warn("requested backup has pages without a Markdown copy", "pages", set.PagesMissing)
	}
	name := filepath.Base(set.Path)
	if destination == "s3" {
		name, err = b.upload(ctx, *cfg, set.Path)
		if err != nil {
			// S3 providers may echo request data in errors. Keep them out
			// of the application log and API.
			b.log.Warn("requested S3 backup upload failed")
			result.SetName = name
			result.Error = "Could not upload the backup. Check the S3 endpoint, credentials, and bucket permissions."
			return
		}
	}
	result.Status, result.SetName, result.PagesMissing = "completed", name, set.PagesMissing
}

func backupParent(dataDir string) string {
	if configured := strings.TrimSpace(os.Getenv("NUCLEUS_LOCAL_BACKUP_DIR")); configured != "" {
		return configured
	}
	return filepath.Clean(dataDir) + "-backups"
}
