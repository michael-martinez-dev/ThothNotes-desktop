package backend

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// The WebView never supplies a filesystem path. A preview keeps the selected
// archive open so confirmation consumes the same manifest, even after a rename.
type NotebookTransfer struct {
	store     *Store
	choose    func() (string, error)
	save      func(string) (string, error)
	mu        sync.Mutex
	pending   *openedArchive
	temporary string
}

func NewNotebookTransfer(s *Store, choose func() (string, error), save func(string) (string, error)) *NotebookTransfer {
	return &NotebookTransfer{store: s, choose: choose, save: save}
}

func (t *NotebookTransfer) reset() {
	if t.pending != nil {
		t.pending.Close()
		t.pending = nil
	}
	if t.temporary != "" {
		os.Remove(t.temporary)
		t.temporary = ""
	}
}

func (t *NotebookTransfer) Cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reset()
}

func (t *NotebookTransfer) Preview() (r ArchiveReport, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reset()
	if err = t.store.open(); err != nil {
		return
	}
	path, err := t.choose()
	if err != nil {
		return r, err
	}
	if path == "" {
		r.Cancelled = true
		return
	}
	// Wails copies the selected Android document to its picker cache.
	if runtime.GOOS == "android" {
		t.temporary = path
	}
	defer func() {
		if err != nil {
			t.reset()
		}
	}()
	t.pending, err = openArchive(path)
	if err != nil {
		return
	}
	err = t.store.db.Transaction(func(tx *gorm.DB) error {
		var e error
		r, _, e = t.pending.plan(tx)
		return e
	})
	return
}

func (t *NotebookTransfer) ImportCopy() (ArchiveReport, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pending == nil {
		return ArchiveReport{}, errors.New("choose a notebook before importing")
	}
	defer t.reset()
	return t.store.importArchive(t.pending)
}

func (t *NotebookTransfer) Export() (ArchiveReport, error) {
	return t.export(true)
}

// ExportNotesOnly writes the original format for older devices.
func (t *NotebookTransfer) ExportNotesOnly() (ArchiveReport, error) {
	return t.export(false)
}

func (t *NotebookTransfer) export(includeKnowledge bool) (ArchiveReport, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.reset()
	var blank ArchiveReport
	if err := t.store.open(); err != nil {
		return blank, err
	}
	mobile := runtime.GOOS == "android"
	var path string
	if mobile {
		// The Android activity streams this private file to ACTION_CREATE_DOCUMENT.
		path = filepath.Join(filepath.Dir(t.store.path), "export-"+rand.Text()+".thoth")
	} else {
		dest, err := t.save("Thoth-" + time.Now().Format("2006-01-02-150405") + ".thoth")
		if err != nil {
			return blank, err
		}
		if dest == "" {
			return ArchiveReport{Cancelled: true}, nil
		}
		path = dest
		if !strings.HasSuffix(strings.ToLower(path), ".thoth") {
			path += ".thoth"
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return blank, errors.New("choose a new name to keep the existing backup")
	}
	if err != nil {
		return blank, err
	}
	report, err := t.store.export(f, includeKnowledge)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return blank, err
	}
	if mobile {
		t.temporary = path
		report.MobileFile = filepath.Base(path)
	}
	return report, nil
}
