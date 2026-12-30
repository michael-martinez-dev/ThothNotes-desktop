package backend

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// A custom notebook never imports data from a different notebook.
func NewNotebook(home, customRoot string) *Store {
	root := customRoot
	if root == "" {
		root = filepath.Join(home, ".thoth")
	}
	s := NewStore(filepath.Join(root, "notes.db"))
	if customRoot == "" {
		s.legacy = filepath.Join(home, "notes.db")
	}
	return s
}

// Bind the path as a SQLite URI so '?' and '#' in a folder name stay literal.
func databaseURI(path string, readOnly bool) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	name := filepath.ToSlash(absolute)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	u := url.URL{Scheme: "file", Path: name}
	if readOnly {
		u.RawQuery = "mode=ro"
	}
	return u.String(), nil
}

func (s *Store) prepare() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(s.path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", s.path)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if s.legacy != "" {
		legacy, err := os.Stat(s.legacy)
		if err == nil {
			if !legacy.Mode().IsRegular() || legacy.Size() == 0 {
				return fmt.Errorf("cannot import empty or invalid %s", s.legacy)
			}
			return s.importLegacy(dir)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}

func (s *Store) importLegacy(dir string) error {
	uri, err := databaseURI(s.legacy, true)
	if err != nil {
		return err
	}
	source, err := sql.Open("sqlite3", uri)
	if err != nil {
		return err
	}
	defer source.Close()

	tmp, err := os.CreateTemp(dir, ".import-*.db")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Close(); err != nil {
		return err
	}
	// A consistent SQLite snapshot includes committed WAL pages. Copying the
	// main file alone can silently lose recent writes.
	if _, err := source.Exec("VACUUM INTO ?", name); err != nil {
		return fmt.Errorf("copy legacy notebook: %w", err)
	}
	if err := validateSnapshot(name); err != nil {
		return fmt.Errorf("check legacy notebook: %w", err)
	}
	// Publish only a complete snapshot, without replacing a concurrent import.
	return os.Link(name, s.path)
}

func validateSnapshot(path string) error {
	uri, err := databaseURI(path, true)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite3", uri)
	if err != nil {
		return err
	}
	defer db.Close()
	var status string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&status); err != nil {
		return err
	}
	if status != "ok" {
		return errors.New(status)
	}
	var badLinks int
	if err := db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&badLinks); err != nil {
		return err
	}
	if badLinks != 0 {
		return fmt.Errorf("%d invalid foreign keys", badLinks)
	}
	rows, err := db.Query(notebookColumns)
	if err != nil {
		return err
	}
	return rows.Close()
}
