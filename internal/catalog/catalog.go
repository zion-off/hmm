// Package catalog validates optional command enhancements, bundled and
// user YAML alike, and layers them onto a discovered document: bundled
// metadata first, then the user's. Enhancements add search terms, common
// choices, display examples, warnings, conflicts and value presets to
// options the document already declares. They never add options or
// change a spelling's syntax or read-only state. Examples are display
// text only.
package catalog

import (
	"embed"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"hmm/internal/domain"
)

// bundledFiles holds one <command>.yaml per curated command.
//
//go:embed data/*.yaml
var bundledFiles embed.FS

const (
	bundledDir = "data"
	// bundledSourcePath names bundled files in diagnostics by their
	// location in the source tree.
	bundledSourcePath = "internal/catalog/data"
	// maxFileSize bounds how much of an enhancement file is read.
	maxFileSize = 1 << 20
)

// Enhance returns a copy of doc with the bundled enhancements for
// doc.Command applied, then the user's file <command>.yaml from userDir
// when userDir is not empty. Only that one user file is read; a missing
// file is silent. A file that cannot be read or fails validation is
// discarded as a unit and reported by one Diagnostic. doc itself is never
// modified, so the result must not be written back to a manual cache.
func Enhance(doc domain.Document, userDir string) (domain.Document, []Diagnostic) {
	return enhance(doc, bundledFiles, userDir)
}

func enhance(doc domain.Document, bundled fs.FS, userDir string) (domain.Document, []Diagnostic) {
	name, ok := fileName(doc.Command)
	if !ok {
		// No file can be named after this command, so none exists.
		return merge(doc, nil)
	}
	var layers []layer
	var diags []Diagnostic
	bundledPath := bundledSourcePath + "/" + name
	if l, found, d := load(bundled, path.Join(bundledDir, name), bundledPath, OriginBundled, doc.Command); d != nil {
		diags = append(diags, *d)
	} else if found {
		layers = append(layers, l)
	}
	if userDir != "" {
		userPath := filepath.Join(userDir, name)
		if l, found, d := load(os.DirFS(userDir), name, userPath, OriginUser, doc.Command); d != nil {
			diags = append(diags, *d)
		} else if found {
			layers = append(layers, l)
		}
	}
	out, mergeDiags := merge(doc, layers)
	diags = append(diags, mergeDiags...)
	return out, withFallbacks(diags, layers)
}

// fileName maps a command to its enhancement file name. The entry point
// fileName applies the shared command-name rule and returns the file
// name a command's enhancement file must carry.
func fileName(command string) (string, bool) {
	if !domain.ValidCommandName(command) {
		return "", false
	}
	return command + ".yaml", true
}

// load reads and decodes one enhancement file. found is false when the
// file does not exist, which is not an error.
func load(fsys fs.FS, name, displayPath string, origin Origin, command string) (layer, bool, *Diagnostic) {
	data, err := readFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return layer{}, false, nil
	}
	if err != nil {
		d := Diagnostic{Origin: origin, Path: displayPath, Reason: readReason(err)}
		return layer{}, false, &d
	}
	l, ferr := decode(data, command)
	if ferr != nil {
		d := diagnosticFor(origin, displayPath, ferr)
		return layer{}, false, &d
	}
	l.origin, l.path = origin, displayPath
	return l, true, nil
}

var (
	errNotRegular = errors.New("not a regular file")
	errTooLarge   = errors.New("file is larger than 1 MiB")
)

// readFile reads a regular file of bounded size. It checks the file type
// before opening, because opening a FIFO for reading blocks until a
// writer appears, and refuses anything that is not a regular file.
func readFile(fsys fs.FS, name string) ([]byte, error) {
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, errTooLarge
	}
	return data, nil
}

// readReason describes a read failure without repeating the path, which
// the diagnostic already carries.
func readReason(err error) string {
	var pe *fs.PathError
	switch {
	case errors.Is(err, errNotRegular), errors.Is(err, errTooLarge):
		return "cannot read file: " + err.Error()
	case errors.As(err, &pe):
		return "cannot read file: " + pe.Err.Error()
	default:
		return "cannot read file"
	}
}

// withFallbacks records, for each discarded file, which other layer still
// applies. A layer is usable when it loaded and merge did not discard it.
func withFallbacks(diags []Diagnostic, layers []layer) []Diagnostic {
	usable := make(map[Origin]bool, len(layers))
	for _, l := range layers {
		usable[l.origin] = true
	}
	for _, d := range diags {
		usable[d.Origin] = false
	}
	for i := range diags {
		switch {
		case diags[i].Origin == OriginUser && usable[OriginBundled]:
			diags[i].Fallback = FallbackBundled
		case diags[i].Origin == OriginBundled && usable[OriginUser]:
			diags[i].Fallback = FallbackUser
		default:
			diags[i].Fallback = FallbackNone
		}
	}
	return diags
}
