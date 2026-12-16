package catalog

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"hmm/internal/domain"
)

// optional distinguishes an omitted field from one set to its zero value,
// so an omitted field inherits while an empty list clears.
type optional[T any] struct {
	value T
	set   bool
}

func some[T any](v T) optional[T] { return optional[T]{value: v, set: true} }

// entry is one validated enhancement record for a single flag spelling.
type entry struct {
	flag      string
	line      int
	common    optional[bool]
	keywords  optional[[]string]
	example   optional[string]
	warning   optional[string]
	conflicts []string
	presets   optional[[]domain.Preset]
}

// layer is one validated enhancement file.
type layer struct {
	origin   Origin
	path     string
	entries  []entry
	examples optional[[]string]
}

// fieldError locates a schema violation. Its reason is fixed text and
// never quotes file contents.
type fieldError struct {
	line   int
	field  string
	reason string
}

func failAt(n *yaml.Node, field, reason string) *fieldError {
	return &fieldError{line: n.Line, field: field, reason: reason}
}

// decode parses and validates one enhancement file for command. Bundled
// and user files share this decoder. It performs no I/O.
func decode(data []byte, command string) (layer, *fieldError) {
	root, ferr := parseDocument(data)
	if ferr != nil {
		return layer{}, ferr
	}
	return decodeFile(root, command)
}

// syntaxLine extracts the line number that go.yaml.in/yaml/v3 puts in
// syntax errors, which carry no structured position. The rest of the
// message is discarded so that no file content reaches a diagnostic.
var syntaxLine = regexp.MustCompile(`^yaml: line ([0-9]+):`)

func syntaxError(err error) *fieldError {
	line := 0
	if m := syntaxLine.FindStringSubmatch(err.Error()); m != nil {
		if n, convErr := strconv.Atoi(m[1]); convErr == nil {
			line = n
		}
	}
	return &fieldError{line: line, reason: "invalid YAML syntax"}
}

// parseDocument returns the single top-level node of data.
func parseDocument(data []byte) (*yaml.Node, *fieldError) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &fieldError{reason: "file is empty"}
		}
		return nil, syntaxError(err)
	}
	var extra yaml.Node
	switch err := dec.Decode(&extra); {
	case err == nil:
		return nil, &fieldError{line: extra.Line, reason: "file contains more than one YAML document"}
	case !errors.Is(err, io.EOF):
		return nil, syntaxError(err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return nil, &fieldError{reason: "file is empty"}
	}
	return doc.Content[0], nil
}

// mappingFields checks that n is a mapping whose keys are distinct known
// names, and returns the value node for each key present.
func mappingFields(n *yaml.Node, field string, known ...string) (map[string]*yaml.Node, *fieldError) {
	if err := expectKind(n, field, yaml.MappingNode, "must be a mapping"); err != nil {
		return nil, err
	}
	values := make(map[string]*yaml.Node, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || !slices.Contains(known, key.Value) {
			return nil, failAt(key, field, "unknown key")
		}
		if _, dup := values[key.Value]; dup {
			return nil, failAt(key, join(field, key.Value), "duplicate key")
		}
		values[key.Value] = val
	}
	return values, nil
}

func expectKind(n *yaml.Node, field string, kind yaml.Kind, reason string) *fieldError {
	if n.Kind == yaml.AliasNode {
		return failAt(n, field, "anchors and aliases are not supported")
	}
	if n.Kind != kind {
		return failAt(n, field, reason)
	}
	return nil
}

func join(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

func index(field string, i int) string { return field + "[" + strconv.Itoa(i) + "]" }

func decodeFile(n *yaml.Node, command string) (layer, *fieldError) {
	fields, err := mappingFields(n, "", "command", "enhancements", "examples")
	if err != nil {
		return layer{}, err
	}
	cmdNode, ok := fields["command"]
	if !ok {
		return layer{}, failAt(n, "command", "required")
	}
	name, err := nonEmptyText(cmdNode, "command")
	if err != nil {
		return layer{}, err
	}
	if name != command {
		return layer{}, failAt(cmdNode, "command", "does not match the file name")
	}
	var l layer
	entriesNode, ok := fields["enhancements"]
	if !ok {
		return layer{}, failAt(n, "enhancements", "required")
	}
	if l.entries, err = decodeEntries(entriesNode); err != nil {
		return layer{}, err
	}
	if exNode, ok := fields["examples"]; ok {
		examples, err := textList(exNode, "examples", nonEmptyText)
		if err != nil {
			return layer{}, err
		}
		l.examples = some(examples)
	}
	return l, nil
}

func decodeEntries(n *yaml.Node) ([]entry, *fieldError) {
	if err := expectKind(n, "enhancements", yaml.SequenceNode, "must be a list"); err != nil {
		return nil, err
	}
	entries := make([]entry, 0, len(n.Content))
	seen := make(map[string]bool, len(n.Content))
	for i, item := range n.Content {
		e, err := decodeEntry(item, index("enhancements", i))
		if err != nil {
			return nil, err
		}
		if seen[e.flag] {
			return nil, &fieldError{line: e.line, field: index("enhancements", i) + ".flag", reason: "duplicates an earlier entry for the same flag"}
		}
		seen[e.flag] = true
		entries = append(entries, e)
	}
	return entries, nil
}

func decodeEntry(n *yaml.Node, field string) (entry, *fieldError) {
	fields, err := mappingFields(n, field, "flag", "common", "keywords", "example", "warning", "conflicts", "presets")
	if err != nil {
		return entry{}, err
	}
	flagNode, ok := fields["flag"]
	if !ok {
		return entry{}, failAt(n, join(field, "flag"), "required")
	}
	e := entry{line: flagNode.Line}
	if e.flag, err = spelling(flagNode, join(field, "flag")); err != nil {
		return entry{}, err
	}
	if v, ok := fields["common"]; ok {
		b, err := boolean(v, join(field, "common"))
		if err != nil {
			return entry{}, err
		}
		e.common = some(b)
	}
	if v, ok := fields["keywords"]; ok {
		kw, err := textList(v, join(field, "keywords"), nonEmptyText)
		if err != nil {
			return entry{}, err
		}
		e.keywords = some(kw)
	}
	if v, ok := fields["example"]; ok {
		// An empty example is allowed: in a user file it clears the
		// bundled example.
		ex, err := text(v, join(field, "example"))
		if err != nil {
			return entry{}, err
		}
		e.example = some(ex)
	}
	if v, ok := fields["warning"]; ok {
		w, err := nonEmptyText(v, join(field, "warning"))
		if err != nil {
			return entry{}, err
		}
		e.warning = some(w)
	}
	if v, ok := fields["conflicts"]; ok {
		cf := join(field, "conflicts")
		if e.conflicts, err = textList(v, cf, spelling); err != nil {
			return entry{}, err
		}
		for i, c := range e.conflicts {
			if c == e.flag {
				return entry{}, failAt(v.Content[i], index(cf, i), "an entry cannot conflict with its own flag")
			}
		}
	}
	if v, ok := fields["presets"]; ok {
		p, err := presets(v, join(field, "presets"))
		if err != nil {
			return entry{}, err
		}
		e.presets = some(p)
	}
	return e, nil
}

func presets(n *yaml.Node, field string) ([]domain.Preset, *fieldError) {
	if err := expectKind(n, field, yaml.SequenceNode, "must be a list"); err != nil {
		return nil, err
	}
	out := make([]domain.Preset, 0, len(n.Content))
	seen := make(map[string]bool, len(n.Content))
	for i, item := range n.Content {
		pf := index(field, i)
		fields, err := mappingFields(item, pf, "value", "label")
		if err != nil {
			return nil, err
		}
		value, err := requiredText(item, fields, pf, "value")
		if err != nil {
			return nil, err
		}
		label, err := requiredText(item, fields, pf, "label")
		if err != nil {
			return nil, err
		}
		p := domain.Preset{Value: value, Label: label}
		if seen[p.Value] {
			return nil, failAt(fields["value"], join(pf, "value"), "duplicates an earlier preset value")
		}
		seen[p.Value] = true
		out = append(out, p)
	}
	return out, nil
}

func requiredText(parent *yaml.Node, fields map[string]*yaml.Node, field, key string) (string, *fieldError) {
	v, ok := fields[key]
	if !ok {
		return "", failAt(parent, join(field, key), "required")
	}
	return nonEmptyText(v, join(field, key))
}

// textList decodes a list whose items are validated by item. An empty
// list is valid and distinct from an omitted one.
func textList(n *yaml.Node, field string, item func(*yaml.Node, string) (string, *fieldError)) ([]string, *fieldError) {
	if err := expectKind(n, field, yaml.SequenceNode, "must be a list"); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(n.Content))
	for i, c := range n.Content {
		s, err := item(c, index(field, i))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func boolean(n *yaml.Node, field string) (bool, *fieldError) {
	if err := expectKind(n, field, yaml.ScalarNode, "must be true or false"); err != nil {
		return false, err
	}
	if n.Tag != "!!bool" {
		return false, failAt(n, field, "must be true or false")
	}
	var b bool
	if err := n.Decode(&b); err != nil {
		return false, failAt(n, field, "must be true or false")
	}
	return b, nil
}

// text accepts a single-line string scalar. Quoted numbers are strings;
// unquoted numbers, booleans and nulls are not coerced.
func text(n *yaml.Node, field string) (string, *fieldError) {
	if err := expectKind(n, field, yaml.ScalarNode, "must be a string"); err != nil {
		return "", err
	}
	if n.Tag != "!!str" {
		return "", failAt(n, field, "must be a string")
	}
	if strings.IndexFunc(n.Value, unicode.IsControl) >= 0 {
		return "", failAt(n, field, "must not contain control characters or line breaks")
	}
	return n.Value, nil
}

func nonEmptyText(n *yaml.Node, field string) (string, *fieldError) {
	s, err := text(n, field)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(s) == "" {
		return "", failAt(n, field, "must not be empty")
	}
	return s, nil
}

// spelling accepts one flag spelling: nonempty text without whitespace.
func spelling(n *yaml.Node, field string) (string, *fieldError) {
	s, err := nonEmptyText(n, field)
	if err != nil {
		return "", err
	}
	if strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return "", failAt(n, field, "must be a single flag spelling without spaces")
	}
	return s, nil
}
