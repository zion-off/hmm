package config

import (
	"bytes"
	"errors"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// fileRecord mirrors config.toml. Pointers distinguish an omitted key,
// which inherits its default, from an explicit false or empty string.
type fileRecord struct {
	Cache     *cacheRecord     `toml:"cache"`
	Search    *searchRecord    `toml:"search"`
	Discovery *discoveryRecord `toml:"discovery"`
	Zsh       *zshRecord       `toml:"zsh"`
}

type cacheRecord struct {
	Enabled *bool `toml:"enabled"`
}

type searchRecord struct {
	Fuzzy *bool `toml:"fuzzy"`
}

type discoveryRecord struct {
	HelpProbe *string `toml:"help_probe"`
}

type zshRecord struct {
	PickKey    *string `toml:"pick_key"`
	ExplainKey *string `toml:"explain_key"`
}

// expectedType names the TOML type of a supported setting, for type
// mismatch diagnostics.
func expectedType(field string) (string, bool) {
	switch field {
	case "cache", "search", "discovery", "zsh":
		return "a table", true
	case "cache.enabled", "search.fuzzy":
		return "a boolean", true
	case "discovery.help_probe", "zsh.pick_key", "zsh.explain_key":
		return "a string", true
	}
	return "", false
}

// issue is a problem found in the settings text, before the file path
// and fallback are known.
type issue struct {
	line   int
	field  string
	reason string
}

// parse strictly decodes config.toml contents and applies defaults to
// omitted settings. On any problem it returns the fallback settings and
// the issue: the file is discarded as a unit.
func parse(data []byte) (Settings, *issue) {
	var rec fileRecord
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return Fallback(), decodeIssue(err)
	}
	s, iss := rec.settings()
	if iss != nil {
		return Fallback(), iss
	}
	return s, nil
}

// settings validates the record and overlays it on the defaults.
func (r fileRecord) settings() (Settings, *issue) {
	s := Defaults()
	if r.Cache != nil && r.Cache.Enabled != nil {
		s.Cache.Enabled = *r.Cache.Enabled
	}
	if r.Search != nil && r.Search.Fuzzy != nil {
		s.Search.Fuzzy = *r.Search.Fuzzy
	}
	if r.Discovery != nil && r.Discovery.HelpProbe != nil {
		p, err := parseHelpProbe(*r.Discovery.HelpProbe)
		if err != nil {
			return Settings{}, &issue{field: "discovery.help_probe", reason: err.Error()}
		}
		s.Discovery.HelpProbe = p
	}
	if r.Zsh != nil {
		if r.Zsh.PickKey != nil {
			k, err := parseKey(*r.Zsh.PickKey)
			if err != nil {
				return Settings{}, &issue{field: "zsh.pick_key", reason: err.Error()}
			}
			s.Zsh.PickKey = k
		}
		if r.Zsh.ExplainKey != nil {
			k, err := parseKey(*r.Zsh.ExplainKey)
			if err != nil {
				return Settings{}, &issue{field: "zsh.explain_key", reason: err.Error()}
			}
			s.Zsh.ExplainKey = k
		}
	}
	// Compare the sequences the effective keys bind, so a key that
	// repeats the other widget's default, or spells it differently, is
	// caught too.
	if s.Zsh.PickKey.SameSequence(s.Zsh.ExplainKey) {
		return Settings{}, &issue{field: "zsh", reason: "pick_key and explain_key are the same key"}
	}
	return s, nil
}

// parseHelpProbe reads discovery.help_probe.
func parseHelpProbe(text string) (HelpProbe, error) {
	switch text {
	case "auto":
		return HelpProbeAuto, nil
	case "ask":
		return HelpProbeAsk, nil
	case "off":
		return HelpProbeOff, nil
	}
	return HelpProbeOff, errors.New(`must be "auto", "ask" or "off"`)
}

// decodeIssue translates a go-toml error into an issue. It keeps the
// position and the setting name but never the offending value, and it
// replaces go-toml's Go type names with TOML terms.
func decodeIssue(err error) *issue {
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) && len(strict.Errors) > 0 {
		first := strict.Errors[0]
		row, _ := first.Position()
		return &issue{line: row, field: strings.Join(first.Key(), "."), reason: "unknown setting"}
	}
	var de *toml.DecodeError
	if !errors.As(err, &de) {
		return &issue{reason: "invalid TOML"}
	}
	row, _ := de.Position()
	msg := strings.TrimPrefix(de.Error(), "toml: ")
	if found, ok := mismatchedType(msg); ok {
		field, want := knownSetting(de.Key())
		reason := "wrong type, found " + found
		if want != "" {
			reason += ", expected " + want
		}
		return &issue{line: row, field: field, reason: reason}
	}
	// Syntax errors and duplicate declarations: go-toml's message already
	// names the key, relative to its table, without the value.
	return &issue{line: row, reason: msg}
}

// mismatchedType recognizes go-toml's type mismatch messages and returns
// the TOML type that was found.
func mismatchedType(msg string) (string, bool) {
	if rest, ok := strings.CutPrefix(msg, "cannot decode TOML "); ok {
		found, _, _ := strings.Cut(rest, " ")
		return "a TOML " + found, true
	}
	if strings.HasPrefix(msg, "cannot store an array table") {
		return "an array of tables", true
	}
	return "", false
}

// knownSetting returns the longest prefix of key that names a supported
// setting, with its expected type, or the whole key and "" if none does.
func knownSetting(key []string) (string, string) {
	for n := len(key); n > 0; n-- {
		field := strings.Join(key[:n], ".")
		if want, ok := expectedType(field); ok {
			return field, want
		}
	}
	return strings.Join(key, "."), ""
}
