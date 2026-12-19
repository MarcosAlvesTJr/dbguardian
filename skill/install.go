package skill

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Status is what Install did.
type Status int

const (
	Created Status = iota
	Updated
	Unchanged
)

// Install writes SKILL.md into dir, replacing a different copy.
func Install(dir string) (Status, error) {
	path := filepath.Join(dir, "SKILL.md")
	current, err := os.ReadFile(path)
	switch {
	case err == nil && bytes.Equal(current, Markdown):
		return Unchanged, nil
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return 0, err
	}
	status := Updated
	if err != nil {
		status = Created
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	return status, os.WriteFile(path, Markdown, 0o644)
}
