package discovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"hmm/internal/domain"
)

// cacheSchemaVersion is the manual cache file format version, separate
// from settings and enhancement formats. Bump it for incompatible changes;
// entries with another version are rebuilt, never migrated.
const cacheSchemaVersion = 2

// fileIdentity fingerprints one file by resolved path, size and
// modification time.
type fileIdentity struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime_ns"`
}

// executableIdentity fingerprints the target executable. A manual is
// useful even when the target is not on PATH, so absence is a valid,
// distinct identity rather than a failure.
type executableIdentity struct {
	Found bool         `json:"found"`
	File  fileIdentity `json:"file"`
}

// manualIdentity is everything a cached parse depends on. Any change
// invalidates the entry.
type manualIdentity struct {
	Command       string             `json:"command"`
	Executable    executableIdentity `json:"executable"`
	Manual        fileIdentity       `json:"manual"`
	Locale        string             `json:"locale"`
	ParserVersion int                `json:"parser_version"`
}

// cacheRecord is the on-disk form of one parsed manual: normalized source
// data only, before any enhancement is applied.
type cacheRecord struct {
	Version  int            `json:"version"`
	Identity manualIdentity `json:"identity"`
	Document cachedDocument `json:"document"`
}

type cachedDocument struct {
	Label       string             `json:"label"`
	Text        string             `json:"text"`
	Purpose     string             `json:"purpose,omitempty"`
	Synopsis    string             `json:"synopsis,omitempty"`
	Subcommands []cachedSubcommand `json:"subcommands,omitempty"`
	Arguments   []cachedArgument   `json:"arguments,omitempty"`
	Options     []cachedOption     `json:"options"`
}

type cachedArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Excerpt     [2]int `json:"excerpt"`
}

type cachedSubcommand struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Inferred    bool   `json:"inferred,omitempty"`
	Section     [2]int `json:"section"`
	Synopsis    string `json:"synopsis,omitempty"`
}

type cachedOption struct {
	Scope       string           `json:"scope,omitempty"`
	Spellings   []cachedSpelling `json:"spellings"`
	Description string           `json:"description"`
	Excerpt     [2]int           `json:"excerpt"`
}

type cachedSpelling struct {
	Text     string   `json:"text"`
	Arity    string   `json:"arity"`
	Join     string   `json:"join"`
	ReadOnly string   `json:"read_only,omitempty"`
	Choices  []string `json:"choices,omitempty"`
}

// Wire spellings for the closed domain sets exist only at this boundary.

func encodeReadOnly(r domain.ReadOnlyReason) string {
	switch r {
	case domain.ReadOnlyConflict:
		return "conflict"
	case domain.ReadOnlyPlaceholder:
		return "placeholder"
	case domain.ReadOnlyMultiWord:
		return "multi_word"
	}
	return ""
}

func decodeReadOnly(s string) (domain.ReadOnlyReason, bool) {
	switch s {
	case "":
		return domain.NotReadOnly, true
	case "conflict":
		return domain.ReadOnlyConflict, true
	case "placeholder":
		return domain.ReadOnlyPlaceholder, true
	case "multi_word":
		return domain.ReadOnlyMultiWord, true
	}
	return domain.NotReadOnly, false
}

func encodeArity(a domain.Arity) string {
	switch a {
	case domain.ArityNone:
		return "none"
	case domain.ArityRequired:
		return "required"
	case domain.ArityOptional:
		return "optional"
	}
	return "unknown"
}

func decodeArity(s string) (domain.Arity, bool) {
	switch s {
	case "unknown":
		return domain.ArityUnknown, true
	case "none":
		return domain.ArityNone, true
	case "required":
		return domain.ArityRequired, true
	case "optional":
		return domain.ArityOptional, true
	}
	return domain.ArityUnknown, false
}

func encodeJoin(j domain.Join) string {
	switch j {
	case domain.JoinNone:
		return "none"
	case domain.JoinAttached:
		return "attached"
	case domain.JoinEquals:
		return "equals"
	case domain.JoinSeparate:
		return "separate"
	}
	return "none"
}

func decodeJoin(s string) (domain.Join, bool) {
	switch s {
	case "none":
		return domain.JoinNone, true
	case "separate":
		return domain.JoinSeparate, true
	case "attached":
		return domain.JoinAttached, true
	case "equals":
		return domain.JoinEquals, true
	}
	return domain.JoinNone, false
}

// manualCache stores parsed manuals as private, atomically replaced JSON
// files, one per command, under dir.
type manualCache struct {
	dir string
}

func (c *manualCache) path(command string) string {
	sum := sha256.Sum256([]byte(command))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".json")
}

// load returns the cached document for id. A missing, outdated or
// mismatched entry is a plain miss; an unreadable or corrupt entry is a
// miss with a warning.
func (c *manualCache) load(id manualIdentity) (domain.Document, bool, *Warning) {
	path := c.path(id.Command)
	data, ok, w := readEntry(path)
	if !ok {
		return domain.Document{}, false, w
	}
	var rec cacheRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return domain.Document{}, false, &Warning{Kind: WarningCacheUnreadable, Path: path, Err: err}
	}
	if rec.Version != cacheSchemaVersion || rec.Identity != id {
		return domain.Document{}, false, nil
	}
	doc, err := rec.Document.decode(id.Command, domain.SourceManual)
	if err != nil {
		return domain.Document{}, false, &Warning{Kind: WarningCacheUnreadable, Path: path, Err: err}
	}
	return doc, true, nil
}

// store writes doc for id, replacing any previous entry atomically.
func (c *manualCache) store(id manualIdentity, doc domain.Document) *Warning {
	data, err := json.Marshal(cacheRecord{Version: cacheSchemaVersion, Identity: id, Document: encodeDocument(doc)})
	if err != nil {
		return &Warning{Kind: WarningCacheUnwritable, Path: c.dir, Err: err}
	}
	return writeEntry(c.dir, c.path(id.Command), data)
}

// readEntry reads one cache file. A missing entry is a plain miss; an
// unreadable one is a miss with a warning.
func readEntry(path string) ([]byte, bool, *Warning) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		// No entry, or no usable cache directory; a failed store reports
		// unavailable storage once.
		return nil, false, nil
	}
	if err != nil {
		return nil, false, &Warning{Kind: WarningCacheUnreadable, Path: path, Err: err}
	}
	return data, true, nil
}

// writeEntry creates the private cache directory dir when needed and
// replaces path with data atomically.
func writeEntry(dir, path string, data []byte) *Warning {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return &Warning{Kind: WarningCacheUnwritable, Path: dir, Err: err}
	}
	if err := writeAtomic(dir, path, data); err != nil {
		return &Warning{Kind: WarningCacheUnwritable, Path: path, Err: err}
	}
	return nil
}

// writeAtomic writes data to a private temporary file in dir and renames
// it over path, so readers see either the old or the new entry.
func writeAtomic(dir, path string, data []byte) (err error) {
	tmp, err := os.CreateTemp(dir, ".entry-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func encodeDocument(doc domain.Document) cachedDocument {
	out := cachedDocument{
		Label:       doc.Label,
		Text:        doc.Text,
		Purpose:     doc.Purpose,
		Synopsis:    doc.Synopsis,
		Subcommands: make([]cachedSubcommand, 0, len(doc.Subcommands)),
		Options:     make([]cachedOption, 0, len(doc.Options)),
	}
	for _, a := range doc.Arguments {
		out.Arguments = append(out.Arguments, cachedArgument{
			Name: a.Name, Description: a.Description, Excerpt: [2]int{a.Excerpt.Start, a.Excerpt.End},
		})
	}
	for _, s := range doc.Subcommands {
		out.Subcommands = append(out.Subcommands, cachedSubcommand{
			Name: s.Name, Description: s.Description, Inferred: s.Inferred,
			Section: [2]int{s.Section.Start, s.Section.End}, Synopsis: s.Synopsis,
		})
	}
	for _, o := range doc.Options {
		co := cachedOption{
			Scope:       o.ID.Scope,
			Description: o.Description,
			Excerpt:     [2]int{o.Excerpt.Start, o.Excerpt.End},
		}
		for _, s := range o.Spellings {
			co.Spellings = append(co.Spellings, cachedSpelling{
				Text:     s.Text,
				Arity:    encodeArity(s.Arity),
				Join:     encodeJoin(s.Join),
				ReadOnly: encodeReadOnly(s.ReadOnly),
				Choices:  s.Choices,
			})
		}
		out.Options = append(out.Options, co)
	}
	return out
}

// decode validates a cached document from the given kind of source and
// rebuilds the domain value. The option identity is derived, never
// stored, so it cannot disagree with the first spelling.
func (cd cachedDocument) decode(command string, source domain.SourceKind) (domain.Document, error) {
	var subcommands []domain.Subcommand
	for _, cs := range cd.Subcommands {
		if !domain.ValidCommandName(cs.Name) {
			return domain.Document{}, fmt.Errorf("subcommand %q is not a simple name", cs.Name)
		}
		start, end := cs.Section[0], cs.Section[1]
		if start < 0 || end < start || end > len(cd.Text) {
			return domain.Document{}, fmt.Errorf("subcommand %q has invalid section bounds", cs.Name)
		}
		subcommands = append(subcommands, domain.Subcommand{
			Name: cs.Name, Description: cs.Description, Inferred: cs.Inferred,
			Section: domain.Span{Start: start, End: end}, Synopsis: cs.Synopsis,
		})
	}
	doc := domain.Document{
		Command:     command,
		Source:      source,
		Label:       cd.Label,
		Text:        cd.Text,
		Purpose:     cd.Purpose,
		Synopsis:    cd.Synopsis,
		Subcommands: subcommands,
	}
	for i, a := range cd.Arguments {
		start, end := a.Excerpt[0], a.Excerpt[1]
		if a.Name == "" || domain.ArgumentName(a.Name) != a.Name || a.Description == "" ||
			start < 0 || end <= start || end > len(cd.Text) || !strings.HasPrefix(cd.Text[start:end], a.Name) {
			return domain.Document{}, fmt.Errorf("invalid argument %d", i)
		}
		doc.Arguments = append(doc.Arguments, domain.Argument{
			Name: a.Name, Description: a.Description, Excerpt: domain.Span{Start: start, End: end},
		})
	}
	for i, co := range cd.Options {
		if len(co.Spellings) == 0 {
			return domain.Document{}, fmt.Errorf("option %d has no spellings", i)
		}
		start, end := co.Excerpt[0], co.Excerpt[1]
		if start < 0 || start > end || end > len(cd.Text) {
			return domain.Document{}, fmt.Errorf("option %d excerpt is outside the text", i)
		}
		opt := domain.Option{
			ID:          domain.OptionID{Scope: co.Scope, Spelling: co.Spellings[0].Text},
			Description: co.Description,
			Excerpt:     domain.Span{Start: start, End: end},
		}
		for _, cs := range co.Spellings {
			arity, ok := decodeArity(cs.Arity)
			if !ok {
				return domain.Document{}, fmt.Errorf("option %d has unknown arity %q", i, cs.Arity)
			}
			join, ok := decodeJoin(cs.Join)
			if !ok {
				return domain.Document{}, fmt.Errorf("option %d has unknown join %q", i, cs.Join)
			}
			if cs.Text == "" {
				return domain.Document{}, fmt.Errorf("option %d has an empty spelling", i)
			}
			readOnly, ok := decodeReadOnly(cs.ReadOnly)
			if !ok {
				return domain.Document{}, fmt.Errorf("option %d has unknown read-only reason %q", i, cs.ReadOnly)
			}
			s := domain.Spelling{Text: cs.Text, Arity: arity, Join: join, ReadOnly: readOnly, Choices: cs.Choices}
			if !s.Consistent() {
				return domain.Document{}, fmt.Errorf("option %d spelling %q has arity %q with join %q", i, cs.Text, cs.Arity, cs.Join)
			}
			opt.Spellings = append(opt.Spellings, s)
		}
		doc.Options = append(doc.Options, opt)
	}
	return doc, nil
}
