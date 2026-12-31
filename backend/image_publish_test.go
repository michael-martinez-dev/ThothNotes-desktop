package backend

import (
	"errors"
	"os"
	"testing"
)

// Exercise Android's publish step on the desktop test runner too.
func TestPublishByRename(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const tmp, path = ".import-new", "photo.png"
	if err := root.WriteFile(tmp, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishByRename(root, tmp, path); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Lstat(tmp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary file still present: %v", err)
	}

	// A file which appeared since the initial existence check must survive.
	if err := root.WriteFile(tmp, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishByRename(root, tmp, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected a destination conflict, got %v", err)
	}
	if data, err := root.ReadFile(path); err != nil || string(data) != "first" {
		t.Fatalf("destination changed: %q, %v", data, err)
	}
}
