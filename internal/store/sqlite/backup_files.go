package sqlite

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// copyTree copies the regular files under src (an org's files/ or certs/)
// into dst (folders 0700, files 0600). A missing src copies nothing;
// symlinks and other special files are skipped, and so is a file that
// disappears during the copy (autocert renames temp files in certs/).
// Every name is copied: SQLite side files live only at the top level and in
// orgs/, which are never copied as folders.
func copyTree(src, dst string) error {
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p != src && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			if err := private.MkdirAll(out, 0o700); err != nil {
				return err
			}
			return private.Restrict(out, 0o700)
		case !d.Type().IsRegular():
			return nil
		}
		in, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = copyFile(in, out, "")
		return err
	})
}

// copyFile writes r to a new file at dst (0600, synced) and returns its
// SHA-256. When want is set, a different checksum is an error and dst is
// removed.
func copyFile(r io.Reader, dst, want string) (string, error) {
	f, err := private.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err == nil && want != "" && sum != want {
		err = fmt.Errorf("content does not match its SHA-256")
	}
	if err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return sum, private.Restrict(dst, 0o600)
}

func writeFileSync(p string, b []byte) error {
	_, err := copyFile(bytes.NewReader(b), p, "")
	return err
}

func hashFile(p string) (int64, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// mkdirs creates the slash-separated folder rel under root, each new
// level 0700.
func mkdirs(root, rel string) error {
	if rel == "." {
		return nil
	}
	cur := root
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		if err := private.Mkdir(cur, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := private.SyncDir(filepath.Dir(cur)); err != nil {
			return err
		}
		if err := private.Restrict(cur, 0o700); err != nil {
			return err
		}
	}
	return nil
}
