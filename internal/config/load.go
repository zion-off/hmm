package config

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// Load reads and decodes the settings file once. A missing file, or an
// unavailable location, silently yields the defaults. An unreadable or
// invalid file, or anything other than a regular file, is discarded as a
// unit: Load returns the defaults and a Diagnostic for the entry point to
// print. Load never creates anything.
func Load(file SettingsFile) (Settings, *Diagnostic) {
	path, ok := file.Path()
	if !ok {
		return Defaults(), nil
	}
	data, err := readSettings(path)
	if err != nil {
		// ENOTDIR means a parent of the path is a file, so the settings
		// file cannot exist.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return Defaults(), nil
		}
		return Fallback(), &Diagnostic{Path: path, Reason: readReason(err), Fallback: fallbackDefaults}
	}
	s, iss := parse(data)
	if iss != nil {
		return Fallback(), &Diagnostic{
			Path:     path,
			Line:     iss.line,
			Field:    iss.field,
			Reason:   iss.reason,
			Fallback: fallbackDefaults,
		}
	}
	return s, nil
}

var errNotRegular = errors.New("not a regular file")

// readSettings reads the settings file. It checks the file type before
// opening, because opening a FIFO for reading blocks until a writer
// appears, and refuses anything that is not a regular file.
func readSettings(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	return os.ReadFile(path)
}

// readReason describes a read failure without repeating the path.
func readReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return "cannot read: " + pe.Err.Error()
	}
	return "cannot read: " + err.Error()
}
