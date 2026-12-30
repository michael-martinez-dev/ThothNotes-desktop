package backend

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type imageDrop struct {
	sync.Mutex
	token   string
	paths   []string
	expires time.Time
}

// Only the desktop event handler supplies paths. Bind a one-use token to the
// latest drop so the editor can lock the current draft before staging starts.
func QueueImageDrop(h *NotesHandler, paths []string) string {
	d := &h.drop
	d.Lock()
	defer d.Unlock()
	d.token, d.paths, d.expires = rand.Text(), paths, time.Now().Add(30*time.Second)
	return d.token
}

type DroppedImage struct {
	Name  string `json:"name"`
	ID    string `json:"id"`
	Error string `json:"error"`
}

func (h *NotesHandler) StageDroppedImages(token string) ([]DroppedImage, error) {
	d := &h.drop
	d.Lock()
	if token == "" || d.token != token || time.Now().After(d.expires) {
		d.Unlock()
		return nil, errors.New("drop expired, please drop the images again")
	}
	paths := d.paths
	d.paths, d.token = nil, ""
	d.Unlock()

	var results []DroppedImage
	for _, path := range paths {
		img := DroppedImage{Name: filepath.Base(path)}
		id, err := h.stageDroppedFile(path)
		if err != nil {
			img.Error = err.Error()
		} else {
			img.ID = id
		}
		results = append(results, img)
	}
	return results, nil
}

func (h *NotesHandler) stageDroppedFile(path string) (string, error) {
	unavailable := errors.New("cannot open this file here. Try Add image")
	if !filepath.IsAbs(path) {
		return "", unavailable
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return "", unavailable
	}
	defer root.Close()
	name := filepath.Base(path)
	data, err := readImage(root, name)
	if err != nil {
		return "", errors.New("choose a regular image file up to 12 MiB")
	}
	return h.stageBytes(name, data)
}
