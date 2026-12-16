package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"hmm/internal/domain"
)

// ManualSettings are the typed settings manual acquisition consumes.
type ManualSettings struct {
	// CacheDir is the absolute base directory for parsed manuals, such as
	// $XDG_CACHE_HOME/hmm. Empty or relative means no cache location is
	// available, and acquisition continues without caching.
	CacheDir string
	// CacheEnabled false skips every cache read, write and directory
	// creation and leaves existing files untouched.
	CacheEnabled bool
}

// manPages is what manual acquisition needs from the man utility.
type manPages interface {
	// locate returns the resolved path of the command's manual,
	// preferring section 1 then 8, or errNoManual.
	locate(ctx context.Context, command string) (string, error)
	// render formats the manual at path as plain text.
	render(ctx context.Context, path string) (capture, error)
}

// errNoManual reports that man found no manual for the command.
var errNoManual = errors.New("no manual entry")

// Manuals acquires local manuals and caches their parsed form. It never
// executes the target command and never probes.
type Manuals struct {
	pages manPages
	cache *manualCache // nil when caching is disabled or unavailable
}

// NewManuals wires manual acquisition to the system man utility and, when
// enabled and available, the filesystem cache.
func NewManuals(s ManualSettings) *Manuals {
	return newManuals(s, systemMan{run: runBounded, limits: defaultLimits(), lookPath: exec.LookPath, environ: os.Environ})
}

func newManuals(s ManualSettings, pages manPages) *Manuals {
	m := &Manuals{pages: pages}
	if s.CacheEnabled && filepath.IsAbs(s.CacheDir) {
		m.cache = &manualCache{dir: filepath.Join(s.CacheDir, "manuals")}
	}
	return m
}

// Acquire resolves the command's local manual and returns it normalized.
// A usable cache entry is returned without rendering the manual again.
// A missing or empty manual is a MissingSourceError. A rendering that
// times out, is truncated or fails with readable output is returned
// labeled and without options, and is not cached.
func (m *Manuals) Acquire(ctx context.Context, command string) (Acquisition, error) {
	if err := checkCommand(command); err != nil {
		return Acquisition{}, err
	}
	path, err := m.pages.locate(ctx, command)
	switch {
	case ctx.Err() != nil:
		return Acquisition{}, ctx.Err()
	case errors.Is(err, errNoManual):
		return Acquisition{}, &MissingSourceError{Command: command, Reason: ReasonNoManual}
	case err != nil:
		return Acquisition{}, &MissingSourceError{Command: command, Reason: ReasonLookupFailed, Err: err}
	}

	var warnings []Warning
	id, identified := m.identity(command, path)
	useCache := m.cache != nil && identified
	if useCache {
		doc, hit, w := m.cache.load(id)
		if w != nil {
			warnings = append(warnings, *w)
		}
		if hit {
			return Acquisition{Document: doc, Completeness: Complete, Warnings: warnings}, nil
		}
	}

	c, err := m.pages.render(ctx, path)
	if err != nil {
		if ctx.Err() != nil {
			return Acquisition{}, ctx.Err()
		}
		return Acquisition{}, &MissingSourceError{Command: command, Reason: ReasonLookupFailed, Err: err}
	}
	completeness := c.completeness()
	doc, ok := normalize(command, domain.SourceManual, manualLabel(command, path), c.stdout, completeness)
	if !ok {
		reason := ReasonEmptyManual
		if completeness != Complete {
			reason = ReasonLookupFailed
		}
		return Acquisition{}, &MissingSourceError{Command: command, Reason: reason}
	}
	if useCache && completeness == Complete {
		if w := m.cache.store(id, doc); w != nil {
			warnings = append(warnings, *w)
		}
	}
	return Acquisition{Document: doc, Completeness: completeness, Warnings: warnings}, nil
}

// identity fingerprints everything a parsed manual depends on. It returns
// false when the identity cannot be established, which bypasses the cache.
func (m *Manuals) identity(command, manualPath string) (manualIdentity, bool) {
	manual, err := fingerprint(manualPath)
	if err != nil {
		return manualIdentity{}, false
	}
	exe := executableIdentity{}
	if path, err := exec.LookPath(command); err == nil {
		file, err := fingerprint(path)
		if err != nil {
			return manualIdentity{}, false
		}
		exe = executableIdentity{Found: true, File: file}
	} else if !errors.Is(err, exec.ErrNotFound) && !errors.Is(err, exec.ErrDot) {
		return manualIdentity{}, false
	}
	return manualIdentity{
		Command:       command,
		Executable:    exe,
		Manual:        manual,
		Locale:        locale(),
		ParserVersion: ParserVersion,
	}, true
}

// locale returns the effective message locale, which selects the manual.
func locale() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}

// fingerprint resolves symlinks and records path, size and mtime.
func fingerprint(path string) (fileIdentity, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fileIdentity{}, err
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return fileIdentity{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fileIdentity{}, err
	}
	if !info.Mode().IsRegular() {
		return fileIdentity{}, fmt.Errorf("%s is not a regular file", abs)
	}
	return fileIdentity{Path: abs, Size: info.Size(), ModTime: info.ModTime().UnixNano()}, nil
}

// manualLabel names a manual by command and section, such as grep(1),
// taken from the resolved file name.
func manualLabel(command, path string) string {
	base := filepath.Base(path)
	for _, ext := range []string{".gz", ".bz2", ".xz", ".lzma", ".zst", ".Z", ".lz"} {
		base = strings.TrimSuffix(base, ext)
	}
	if k := strings.LastIndexByte(base, '.'); k >= 0 && k+1 < len(base) {
		if section := base[k+1:]; section[0] >= '0' && section[0] <= '9' {
			return command + "(" + section + ")"
		}
	}
	return command + " manual"
}

// manWidth is the stable formatting width for rendered manuals.
const manWidth = "80"

// systemMan is the real manPages: the man utility run directly in its
// noninteractive local mode, with paging disabled and a fixed width.
type systemMan struct {
	run      runFunc
	limits   limits
	lookPath func(string) (string, error)
	environ  func() []string
}

func (s systemMan) locate(ctx context.Context, command string) (string, error) {
	c, err := s.man(ctx, "-w", "-S", "1:8", command)
	if err != nil {
		return "", err
	}
	switch {
	case c.timedOut:
		return "", errors.New("man -w timed out")
	case c.truncated:
		return "", errors.New("man -w output exceeded the size bound")
	case c.exitCode != 0:
		return "", errNoManual
	}
	for _, line := range strings.Split(string(c.stdout), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return filepath.Abs(line)
		}
	}
	return "", errNoManual
}

func (s systemMan) render(ctx context.Context, path string) (capture, error) {
	// An argument containing a slash names a local manual file.
	return s.man(ctx, path)
}

func (s systemMan) man(ctx context.Context, args ...string) (capture, error) {
	path, err := s.lookPath("man")
	if err != nil {
		return capture{}, err
	}
	return s.run(ctx, process{path: path, args: args, env: manEnv(s.environ())}, s.limits)
}

// manEnv keeps the caller's environment, including MANPATH and locale,
// but disables paging and user formatting overrides and fixes the width.
func manEnv(environ []string) []string {
	drop := map[string]bool{
		"MANPAGER": true, "PAGER": true, "MANWIDTH": true, "COLUMNS": true,
		"MANOPT": true, "MAN_KEEP_FORMATTING": true, "GROFF_SGR": true,
	}
	out := make([]string, 0, len(environ)+5)
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if !drop[name] {
			out = append(out, kv)
		}
	}
	return append(out, "MANPAGER=cat", "PAGER=cat", "MANWIDTH="+manWidth, "COLUMNS="+manWidth, "GROFF_NO_SGR=1")
}
