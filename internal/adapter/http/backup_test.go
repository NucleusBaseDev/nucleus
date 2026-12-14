package http

import (
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/org"
)

type backupStub struct {
	saved int
	runs  int
}

func (b *backupStub) Status() (BackupStatus, error) {
	return BackupStatus{}, nil
}

func (b *backupStub) SaveS3(input BackupS3Input) (BackupStatus, error) {
	b.saved++
	return BackupStatus{S3: &BackupS3Status{
		Endpoint: input.Endpoint, Region: input.Region, Bucket: input.Bucket, HasCredentials: true,
	}}, nil
}

func (b *backupStub) Start(dest string) (BackupStatus, error) {
	b.runs++
	return BackupStatus{Run: &BackupRun{Destination: dest, Status: "running"}}, nil
}

func TestBackupRoutesRequireRootAndCSRF(t *testing.T) {
	b := &backupStub{}
	s := newServerWith(t, rootPassword, func(cfg *Config) { cfg.Backup = b })
	root := s.client()
	if rec := root.do("GET", "/api/backup", nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous GET = %d", rec.Code)
	}
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}

	account := map[string]string{"username": "normaluser", "password": "another long password", "userId": uuid.NewV7().String()}
	resultOf(t, root.cmd(org.CmdCreateUser, account))
	delete(account, "userId")
	user := s.client()
	if rec := user.cmdWith(org.CmdSignIn, account, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	cfg := BackupS3Input{Endpoint: "https://objects.example.com", Region: "us-east-1", Bucket: "backups", AccessKey: "fixture-id", SecretKey: "fixture-secret"}
	run := map[string]string{"destination": "local"}
	for _, call := range []struct {
		method, path string
		input        any
	}{
		{"GET", "/api/backup", nil},
		{"PUT", "/api/backup/s3", cfg},
		{"POST", "/api/backup/runs", run},
	} {
		if rec := user.do(call.method, call.path, call.input, map[string]string{csrfHeader: user.csrf}); rec.Code != 403 {
			t.Fatalf("non-root %s = %d %s", call.method, rec.Code, rec.Body)
		}
		if call.method != "GET" {
			if rec := root.do(call.method, call.path, call.input, nil); rec.Code != 403 {
				t.Fatalf("no CSRF %s = %d %s", call.method, rec.Code, rec.Body)
			}
		}
	}
	if b.saved != 0 || b.runs != 0 {
		t.Fatalf("unauthorized requests reached the backup service: %+v", b)
	}
	headers := map[string]string{csrfHeader: root.csrf}
	rec := root.do("PUT", "/api/backup/s3", cfg, headers)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), "hasCredentials") {
		t.Fatalf("root save = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), cfg.AccessKey) || strings.Contains(rec.Body.String(), cfg.SecretKey) {
		t.Fatal("response contains credentials")
	}
	if rec := root.do("POST", "/api/backup/runs", run, headers); rec.Code != 202 {
		t.Fatalf("root start = %d %s", rec.Code, rec.Body)
	}
}
