package discovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"hmm/internal/domain"
)

// probeCacheSchemaVersion is the remembered-help file format version,
// separate from the manual cache, settings and enhancement formats. Bump
// it for incompatible changes; entries with another version are asked
// for again, never migrated.
const probeCacheSchemaVersion = 1

// probeIdentity is everything remembered help depends on: the approved
// command and subcommand words, the executable that printed the help,
// the locale and the parser. Any change invalidates the entry, so an
// upgraded executable is asked about again. It never holds an edited
// line or a query.
type probeIdentity struct {
	Command       string       `json:"command"`
	Words         []string     `json:"words"`
	Executable    fileIdentity `json:"executable"`
	Locale        string       `json:"locale"`
	ParserVersion int          `json:"parser_version"`
}

func (id probeIdentity) equal(other probeIdentity) bool {
	return id.Command == other.Command &&
		slices.Equal(id.Words, other.Words) &&
		id.Executable == other.Executable &&
		id.Locale == other.Locale &&
		id.ParserVersion == other.ParserVersion
}

// probeRecord is the on-disk form of one approved probe's help:
// normalized source data only, before any enhancement is applied.
type probeRecord struct {
	Version  int            `json:"version"`
	Identity probeIdentity  `json:"identity"`
	Document cachedDocument `json:"document"`
}

// probeCache remembers approved help as private, atomically replaced JSON
// files under dir, one per command and subcommand words.
type probeCache struct {
	dir string
}

func (c *probeCache) path(id probeIdentity) string {
	// Words are simple names, so NUL can't occur in one and separates
	// them unambiguously.
	sum := sha256.Sum256([]byte(strings.Join(append([]string{id.Command}, id.Words...), "\x00")))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".json")
}

// load returns the remembered help for id. A missing, outdated or
// mismatched entry is a plain miss; an unreadable or corrupt entry is a
// miss with a warning.
func (c *probeCache) load(id probeIdentity) (domain.Document, bool, *Warning) {
	path := c.path(id)
	data, ok, w := readEntry(path)
	if !ok {
		return domain.Document{}, false, w
	}
	var rec probeRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return domain.Document{}, false, &Warning{Kind: WarningCacheUnreadable, Path: path, Err: err}
	}
	if rec.Version != probeCacheSchemaVersion || !rec.Identity.equal(id) {
		return domain.Document{}, false, nil
	}
	doc, err := rec.Document.decode(id.Command, domain.SourceProbe)
	if err != nil {
		return domain.Document{}, false, &Warning{Kind: WarningCacheUnreadable, Path: path, Err: err}
	}
	return doc, true, nil
}

// store writes doc for id, replacing any previous entry atomically.
func (c *probeCache) store(id probeIdentity, doc domain.Document) *Warning {
	data, err := json.Marshal(probeRecord{Version: probeCacheSchemaVersion, Identity: id, Document: encodeDocument(doc)})
	if err != nil {
		return &Warning{Kind: WarningCacheUnwritable, Path: c.dir, Err: err}
	}
	return writeEntry(c.dir, c.path(id), data)
}
