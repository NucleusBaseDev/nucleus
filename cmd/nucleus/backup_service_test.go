package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

func TestBackupServicePersistsS3OutsideRestorableSet(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := sqlite.Open(ctx, dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	parent := t.TempDir()
	service := &backupService{ctx: ctx, parent: parent, data: dir, log: slog.New(slog.DiscardHandler)}

	if _, err := service.Start("s3"); err == nil {
		t.Fatal("S3 start worked without a saved destination")
	}
	cfg := httpadapter.BackupS3Input{Endpoint: "https://objects.example.com", Region: "us-east-1", Bucket: "backups", AccessKey: "fixture-id", SecretKey: "fixture-secret"}
	status, err := service.SaveS3(cfg)
	if err != nil || status.S3 == nil || !status.S3.HasCredentials {
		t.Fatalf("initial save = %+v, %v", status, err)
	}
	settingsPath := filepath.Join(parent, s3SettingsFilename)
	info, err := os.Stat(settingsPath)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("credential file = %v, %v", info, err)
	}
	reopened := &backupService{ctx: ctx, parent: parent, data: dir}
	saved, err := reopened.readS3()
	if err != nil || saved == nil || *saved != cfg {
		t.Fatal("saved credentials were not available after reopening")
	}
	if _, err := reopened.SaveS3(httpadapter.BackupS3Input{Endpoint: "https://other.example.com", Region: cfg.Region, Bucket: cfg.Bucket}); err == nil {
		t.Fatal("endpoint changed without credentials")
	}
	cfg.AccessKey, cfg.SecretKey, cfg.Prefix = "", "", "nucleus"
	if _, err := reopened.SaveS3(cfg); err != nil {
		t.Fatal(err)
	}
	saved, err = reopened.readS3()
	if err != nil || saved == nil || saved.AccessKey != "fixture-id" || saved.SecretKey != "fixture-secret" || saved.Prefix != "nucleus" {
		t.Fatal("credential-preserving update failed")
	}

	if err := os.WriteFile(settingsPath, []byte("malformed"), 0o600); err != nil {
		t.Fatal(err)
	}
	status, err = service.Start("local")
	if err != nil || status.Run == nil || status.Run.Status != "running" || status.S3Error == "" {
		t.Fatalf("local start = %+v, %v", status.Run, err)
	}
	service.wait()
	status, err = service.Status()
	if err != nil || status.Run == nil || status.Run.Status != "completed" {
		t.Fatalf("local result = %+v, %v", status.Run, err)
	}
	set := filepath.Join(parent, status.Run.SetName)
	if err := sqlite.Restore(ctx, set, t.TempDir()); err != nil {
		t.Fatalf("set could not restore: %v", err)
	}
	manifest, err := os.ReadFile(filepath.Join(set, sqlite.ManifestName))
	if err != nil || slices.ContainsFunc([]string{"fixture-id", "fixture-secret", ".nucleus-s3.json"}, func(secret string) bool {
		return bytes.Contains(manifest, []byte(secret))
	}) {
		t.Fatal("could not verify that the manifest excludes credentials")
	}
	cfg.AccessKey, cfg.SecretKey = "replacement-id", "replacement-secret"
	if repaired, err := service.SaveS3(cfg); err != nil || repaired.S3Error != "" || repaired.S3 == nil || !repaired.S3.HasCredentials {
		t.Fatalf("could not replace unreadable settings: %v", err)
	}
}

func TestBackupSettingsRejectSymlinkIntoLiveData(t *testing.T) {
	data := t.TempDir()
	certs := filepath.Join(data, "certs")
	if err := os.Mkdir(certs, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(certs, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("creating a symlink on Windows needs Developer Mode or admin rights: " + err.Error())
		}
		t.Fatal(err)
	}
	service := &backupService{data: data, parent: filepath.Join(link, "uncreated")}
	_, err := service.SaveS3(httpadapter.BackupS3Input{Endpoint: "https://objects.example.com", Region: "us-east-1", Bucket: "backups", AccessKey: "fixture-id", SecretKey: "fixture-secret"})
	if err == nil {
		t.Fatal("saved settings inside live data through a symlink")
	}
	items, err := os.ReadDir(certs)
	if err != nil || len(items) != 0 {
		t.Fatalf("certificate directory changed: %v, %v", items, err)
	}
}

type backupRoundTrip func(*http.Request) (*http.Response, error)

func (roundTrip backupRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return roundTrip(r)
}

func TestS3BackupServiceWithSimulatedObjectStore(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	store, err := sqlite.Open(ctx, data, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := &backupService{ctx: ctx, parent: t.TempDir(), data: data, log: slog.New(slog.DiscardHandler)}
	cfg := httpadapter.BackupS3Input{Endpoint: "https://objects.example.com", Region: "us-east-1", Bucket: "backups", Prefix: "sets", AccessKey: "fixture-id", SecretKey: "fixture-secret"}
	if _, err := service.SaveS3(cfg); err != nil {
		t.Fatal(err)
	}
	for _, failUpload := range []bool{false, true} {
		var uploaded []string
		objects := map[string][]byte{}
		client := &http.Client{Transport: backupRoundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method != "PUT" || r.URL.Scheme != "https" || r.URL.Host != "objects.example.com" ||
				!strings.HasPrefix(r.URL.Path, "/backups/sets/") || !strings.Contains(r.Header.Get("Authorization"), "Credential=fixture-id/") {
				return nil, errors.New("unexpected request to the simulated object store")
			}
			defer r.Body.Close()
			payload, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}
			if failUpload {
				resp.StatusCode = http.StatusForbidden
				return resp, nil
			}
			uploaded = append(uploaded, r.URL.Path)
			objects[r.URL.Path] = payload
			return resp, nil
		})}
		service.upload = func(ctx context.Context, cfg httpadapter.BackupS3Input, set string) (string, error) {
			return uploadS3BackupWithClient(ctx, cfg, set, client)
		}
		if _, err := service.Start("s3"); err != nil {
			t.Fatal(err)
		}
		service.wait()
		status, err := service.Status()
		if err != nil || status.Run == nil || !strings.HasPrefix(status.Run.SetName, "sets/") {
			t.Fatalf("S3 run failed to report its prefix: %+v, %v", status.Run, err)
		}
		if failUpload {
			if status.Run.Status != "failed" || len(uploaded) != 0 {
				t.Fatalf("failed upload published a set: %+v, %v", status.Run, uploaded)
			}
			continue
		}
		prefix := "/backups/" + status.Run.SetName + "/"
		if status.Run.Status != "completed" || !slices.Equal(uploaded, []string{prefix + "instance.db", prefix + sqlite.ManifestName}) {
			t.Fatalf("expected manifest after database: %+v, %v", status.Run, uploaded)
		}
		downloaded := t.TempDir()
		for key, payload := range objects {
			if err := os.WriteFile(filepath.Join(downloaded, strings.TrimPrefix(key, prefix)), payload, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := sqlite.Restore(ctx, downloaded, t.TempDir()); err != nil {
			t.Fatalf("downloaded S3 set failed restore: %v", err)
		}
	}
}

func TestS3UploadPublishesManifestOnlyAfterData(t *testing.T) {
	set := t.TempDir()
	for _, name := range []string{"instance.db", sqlite.ManifestName, "z-last"} {
		if err := os.WriteFile(filepath.Join(set, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var completed []string
	if err := uploadBackupSet(t.Context(), set, func(_ context.Context, name string, r io.Reader) error {
		body, err := io.ReadAll(r)
		if err != nil || string(body) != name {
			t.Errorf("unreadable upload %q", name)
		}
		mu.Lock()
		defer mu.Unlock()
		completed = append(completed, name)
		return nil
	}); err != nil || len(completed) != 3 || completed[2] != sqlite.ManifestName {
		t.Fatalf("publication order = %v, %v", completed, err)
	}
	failed := errors.New("upload failed")
	if err := uploadBackupSet(t.Context(), set, func(_ context.Context, name string, _ io.Reader) error {
		if name == sqlite.ManifestName {
			t.Error("manifest reached after a failed file upload")
		}
		return failed
	}); !errors.Is(err, failed) {
		t.Fatalf("upload returned %v", err)
	}
}

func TestBackupEndpointPublicAddressPolicy(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "10.0.0.1", "100.64.0.1", "169.254.1.2", "::1", "::ffff:127.0.0.1", "fc00::1"} {
		if publicBackupIP(netip.MustParseAddr(addr)) {
			t.Errorf("accepted private or special address %s", addr)
		}
	}
	for _, addr := range []string{"8.8.8.8", "2606:4700::1"} {
		if !publicBackupIP(netip.MustParseAddr(addr)) {
			t.Errorf("refused public address %s", addr)
		}
	}
}
