package sqlite

import (
	"path/filepath"
	"testing"
)

// An organization file from before v1 (restored from the trash after the
// release) is refused when opened, without stopping startup.
func TestStartupSkipsAnOrgFileTooOldToOpen(t *testing.T) {
	e := newBackupEnv(t)
	old, current := e.createOrg("Old"), e.createOrg("Current")
	if err := e.m.Close(); err != nil {
		t.Fatal(err)
	}
	w, err := openWritable(filepath.Join(e.dir, "orgs", old.id+".db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Exec("PRAGMA user_version = 13"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	again := newBackupEnvIn(t, e.dir)
	if err := NewSettingsStore(again.m).ApplyInstanceSettings(t.Context(), nil); err != nil {
		t.Fatalf("startup: %v", err)
	}
	if _, _, _, err := NewOrgStore(again.m).OrgFile(t.Context(), old.id); !refusedAsTooOld(err) {
		t.Fatalf("old file: %v", err)
	}
	if _, _, found, err := NewOrgStore(again.m).OrgFile(t.Context(), current.id); err != nil || !found {
		t.Fatalf("current file: %v %v", found, err)
	}
}
