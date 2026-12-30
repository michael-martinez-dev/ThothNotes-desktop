//go:build !linux || android || server

package backend

import "errors"

func (h *NotesHandler) WindowsClipboardAvailable() bool { return false }

func (h *NotesHandler) StageClipboardImage() (string, error) {
	return "", errors.New("Windows clipboard unavailable")
}
