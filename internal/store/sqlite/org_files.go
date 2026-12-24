package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// The files of organizations between data/orgs/, data/trash/orgs/ and
// data/quarantine/, and the startup reconciliation with the registry (AD-2,
// AD-28).

// QuarantineOrphans moves every org file without a registry row (a create
// org that crashed between its two steps) to data/quarantine/, with its WAL
// files and files/ directory. It runs at startup, before any command.
func (m *Manager) QuarantineOrphans(ctx context.Context) ([]string, error) {
	known := map[string]bool{}
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return eachRow(ctx, q, func(row scanner) error {
			id, err := scanText(row)
			if err != nil {
				return err
			}
			known[id] = true
			return nil
		}, `SELECT org_id FROM org_registry`)
	})
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(m.dir, "orgs"))
	if err != nil {
		return nil, err
	}
	var moved []string
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".db")
		if !ok || e.IsDir() || !orgIDPattern.MatchString(id) || known[id] {
			continue
		}
		if err := m.quarantine(id); err != nil {
			return moved, err
		}
		moved = append(moved, id)
	}
	return moved, nil
}

func (m *Manager) quarantine(id string) error {
	dest := filepath.Join(m.dir, "quarantine", id+"-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	return m.moveOrg(context.Background(), id, filepath.Join(m.dir, "orgs"), dest, true, false)
}

// orgParts are the paths of an org: its files/ directory (the empty suffix),
// its WAL files and its .db. The .db comes last: startup looks for it to
// finish a move or a delete that stopped part-way. The directory comes first:
// Windows won't move it while a file in it is open, and then nothing moves.
var orgParts = []string{"", ".db-wal", ".db-shm", ".db"}

// moveOrg closes the org's open file and renames its parts from src to dest.
// quarantine keeps the old layout there (files/ as files-dir). With wait,
// requests still using the file get up to 10 seconds to finish. The
// rename itself holds m.mu, so a request arriving then finds no file
// (`not_found`); a file never idle in time stays put for ReconcileTrash.
func (m *Manager) moveOrg(ctx context.Context, id, src, dest string, quarantine, wait bool) error {
	if !orgIDPattern.MatchString(id) {
		return fmt.Errorf("sqlite: invalid org id %q", id)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		m.mu.Lock()
		f, open := m.orgs[id]
		if !open || f.refs == 0 {
			break
		}
		m.mu.Unlock()
		if !wait || time.Now().After(deadline) {
			return fmt.Errorf("sqlite: org file %s is in use", id)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	// m.mu is held: no request opens the file while it moves.
	defer m.mu.Unlock()
	if f, open := m.orgs[id]; open {
		delete(m.orgs, id)
		_ = f.close()
	}
	if err := private.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	for _, suffix := range orgParts {
		from := filepath.Join(src, id+suffix)
		if _, err := os.Lstat(from); errors.Is(err, os.ErrNotExist) {
			continue
		}
		name := id + suffix
		if quarantine {
			name = filepath.Base(from)
			if suffix == "" {
				name = "files-dir"
			}
		}
		if err := os.Rename(from, filepath.Join(dest, name)); err != nil {
			return err
		}
	}
	return nil
}

// trashDir holds trashed organizations' files (AD-28).
func (m *Manager) trashDir() string { return filepath.Join(m.dir, "trash", "orgs") }

// TrashOrgFile moves a trashed organization's file to data/trash/orgs/.
func (m *Manager) TrashOrgFile(ctx context.Context, id string) error {
	return m.moveOrg(ctx, id, filepath.Join(m.dir, "orgs"), m.trashDir(), false, true)
}

// RestoreOrgFile moves a restored organization's file back to data/orgs/.
func (m *Manager) RestoreOrgFile(ctx context.Context, id string) error {
	return m.moveOrg(ctx, id, m.trashDir(), filepath.Join(m.dir, "orgs"), false, true)
}

// PurgeOrgFile deletes a permanently deleted organization's trashed file.
func (m *Manager) PurgeOrgFile(id string) error {
	if !orgIDPattern.MatchString(id) {
		return fmt.Errorf("sqlite: invalid org id %q", id)
	}
	for _, suffix := range orgParts {
		if err := os.RemoveAll(filepath.Join(m.trashDir(), id+suffix)); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileTrash puts each organization's file where its registry status
// says (AD-2, AD-28): a trash, restore or permanent delete whose file step
// did not run (a crash, or a file still in use) is finished at startup.
// It returns the ids it moved or deleted.
func (m *Manager) ReconcileTrash(ctx context.Context) ([]string, error) {
	status := map[string]string{}
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return eachRow(ctx, q, func(row scanner) error {
			var id, st string
			if err := row.Scan(&id, &st); err != nil {
				return err
			}
			status[id] = st
			return nil
		}, `SELECT org_id, status FROM org_registry`)
	})
	if err != nil {
		return nil, err
	}
	exists := func(dir, id string) bool {
		_, err := os.Stat(filepath.Join(dir, id+".db"))
		return err == nil
	}
	orgs := filepath.Join(m.dir, "orgs")
	var done []string
	for id, st := range status {
		switch {
		case st == org.StatusTrashed && exists(orgs, id):
			err = m.moveOrg(ctx, id, orgs, m.trashDir(), false, false)
		case st == org.StatusActive && !exists(orgs, id) && exists(m.trashDir(), id):
			err = m.moveOrg(ctx, id, m.trashDir(), orgs, false, false)
		default:
			continue
		}
		if err != nil {
			return done, err
		}
		done = append(done, id)
	}
	entries, err := os.ReadDir(m.trashDir())
	if errors.Is(err, os.ErrNotExist) {
		return done, nil
	} else if err != nil {
		return done, err
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".db")
		if !ok || !orgIDPattern.MatchString(id) || status[id] != "" {
			continue
		}
		if err := m.PurgeOrgFile(id); err != nil {
			return done, err
		}
		done = append(done, id)
	}
	return done, nil
}
