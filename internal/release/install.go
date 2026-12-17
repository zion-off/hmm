package release

import (
	"fmt"
	"os"
	"path/filepath"
)

// Install replaces the executable at path with binary. It writes a
// temporary file beside path and renames it over path, so an
// interrupted install leaves the old executable whole.
func Install(path string, binary []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hmm.*")
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", filepath.Dir(path), err)
	}
	name := tmp.Name()
	defer os.Remove(name) // a no-op once the rename succeeds
	if _, err := tmp.Write(binary); err != nil {
		tmp.Close()
		return fmt.Errorf("writing the new hmm: %w", err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return fmt.Errorf("making the new hmm executable: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("writing the new hmm: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing the new hmm: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("replacing %s: %w", path, err)
	}
	return nil
}
