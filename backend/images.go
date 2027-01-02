package backend

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
	"gorm.io/gorm"
)

const (
	maxImageBytes = 12 << 20
	maxDraftBytes = 48 << 20
	imageRoute    = "/thoth-images/"
)

var imageID = regexp.MustCompile("^[0-9a-f]{64}$")
var imageRef = regexp.MustCompile("thoth-asset://([0-9a-f]{64})\\b")

func initializeAssets(tx *gorm.DB) error {
	return tx.Exec(`
        CREATE TABLE IF NOT EXISTS assets (
            hash TEXT PRIMARY KEY, filename TEXT NOT NULL, relative_path TEXT NOT NULL UNIQUE,
            mime_type TEXT NOT NULL, size_bytes INTEGER NOT NULL,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP
        );
        CREATE TABLE IF NOT EXISTS note_assets (
            note_id INTEGER NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
            asset_hash TEXT NOT NULL REFERENCES assets(hash),
            PRIMARY KEY(note_id, asset_hash)
        );
        CREATE INDEX IF NOT EXISTS note_assets_hash ON note_assets(asset_hash);
    `).Error
}

type pendingImage struct {
	name, format string
	data         []byte
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// A single editor owns the pending images. They are never written
// into note content and stay available for preview and failed-save retries.
func (h *NotesHandler) StageImage(name, encoded string) (string, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(maxImageBytes) {
		return "", errors.New("each image must be at most 12 MiB")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid image data")
	}
	return h.stageBytes(name, data)
}

func checkImage(data []byte) (string, error) {
	if len(data) > maxImageBytes {
		return "", errors.New("each image must be at most 12 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !supportedFormat(format) {
		return "", errors.New("choose a PNG, JPEG, GIF or WebP image")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 24000000/cfg.Height {
		return "", errors.New("image exceeds 24 megapixels")
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", errors.New("could not decode the image")
	}
	return format, nil
}

func (h *NotesHandler) stageBytes(name string, data []byte) (string, error) {
	format, err := checkImage(data)
	if err != nil {
		return "", err
	}
	hash := digest(data)
	s := h.store
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	if _, ok := s.staged[hash]; ok {
		return hash, nil
	}
	size := len(data)
	for _, img := range s.staged {
		size += len(img.data)
	}
	if size > maxDraftBytes {
		return "", errors.New("save the note before adding more images (48 MiB per draft)")
	}
	if s.staged == nil {
		s.staged = make(map[string]pendingImage)
	}
	// The original filename is metadata only. No client paths are used for I/O.
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	s.staged[hash] = pendingImage{name, format, data}
	return hash, nil
}

func supportedFormat(f string) bool {
	return f == "png" || f == "jpeg" || f == "gif" || f == "webp"
}

func (h *NotesHandler) DiscardImages() {
	h.store.imagesMu.Lock()
	defer h.store.imagesMu.Unlock()
	h.store.staged = nil
}

func imagePath(hash, format string) string {
	return "assets/images/" + hash + "." + format
}

// Update the note, tags and image references as one transaction. Keep
// unlinked originals so removing one reference never destroys another copy.
func (s *Store) writeNote(note *Note, save func(*gorm.DB) error) error {
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	var created []string
	var root *os.Root
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := save(tx); err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM note_assets WHERE note_id = ?", note.ID).Error; err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, match := range imageRef.FindAllStringSubmatch(note.Content, -1) {
			hash := match[1]
			if seen[hash] {
				continue
			}
			seen[hash] = true
			if img, ok := s.staged[hash]; ok {
				path := imagePath(hash, img.format)
				if err := tx.Exec(`INSERT INTO assets(hash, filename, relative_path, mime_type, size_bytes)
                    VALUES (?, ?, ?, ?, ?) ON CONFLICT(hash) DO NOTHING`,
					hash, img.name, path, "image/"+img.format, len(img.data)).Error; err != nil {
					return err
				}
				if root == nil {
					var err error
					root, err = os.OpenRoot(filepath.Dir(s.path))
					if err != nil {
						return err
					}
					if err := root.MkdirAll("assets/images", 0700); err != nil {
						return err
					}
				}
				added, err := writeImage(root, path, img.data)
				if err != nil {
					return err
				}
				if added {
					created = append(created, path)
				}
			}
			// Unknown references (e.g. pasted from another notebook) stay
			// editable, and the reader shows a missing-image message.
			if err := tx.Exec(`INSERT INTO note_assets(note_id, asset_hash)
                SELECT ?, hash FROM assets WHERE hash = ?`, note.ID, hash).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.staged = nil
		s.index.notify()
	} else {
		for _, path := range created {
			_ = root.Remove(path)
		}
	}
	if root != nil {
		root.Close()
	}
	return err
}

func writeImage(root *os.Root, path string, data []byte) (bool, error) {
	if _, err := root.Lstat(path); err == nil {
		old, err := readImage(root, path)
		if err != nil {
			return false, err
		}
		if !bytes.Equal(old, data) {
			return false, errors.New("existing image has unexpected contents")
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	tmp := "assets/images/.import-" + rand.Text()
	file, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false, err
	}
	defer root.Remove(tmp)
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return false, err
	}
	// Android app storage can reject hard links even in our own directory.
	// The notebook write transaction serializes publishers. Move the synced
	// file into place there, keeping the desktop's no-replace link elsewhere.
	if runtime.GOOS == "android" {
		err = publishByRename(root, tmp, path)
	} else {
		err = root.Link(tmp, path)
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func publishByRename(root *os.Root, tmp, path string) error {
	// Never knowingly replace a file or symlink that appeared during staging.
	if _, err := root.Lstat(path); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return root.Rename(tmp, path)
}

func readImage(root *os.Root, path string) ([]byte, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxImageBytes {
		return nil, errors.New("invalid image file")
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxImageBytes+1))
}

func (s *Store) image(hash string) (pendingImage, error) {
	s.imagesMu.Lock()
	staged, ok := s.staged[hash]
	s.imagesMu.Unlock()
	if ok {
		return staged, nil
	}
	return s.savedImage(hash)
}

func (s *Store) savedImage(hash string) (pendingImage, error) {
	if err := s.open(); err != nil {
		return pendingImage{}, err
	}
	var mime string
	if err := s.db.Raw("SELECT mime_type FROM assets WHERE hash = ?", hash).Row().Scan(&mime); err != nil {
		return pendingImage{}, err
	}
	format := strings.TrimPrefix(mime, "image/")
	if !supportedFormat(format) {
		return pendingImage{}, errors.New("unknown image type")
	}
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return pendingImage{}, err
	}
	defer root.Close()
	data, err := readImage(root, imagePath(hash, format))
	if err != nil || digest(data) != hash {
		return pendingImage{}, errors.New("missing or corrupt image")
	}
	return pendingImage{format: format, data: data}, nil
}

// The webview can request a content ID, never an arbitrary filesystem path.
func (s *Store) ImageMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutPrefix(r.URL.Path, imageRoute)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !imageID.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		img, err := s.image(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/"+img.format)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(img.data))
	})
}
