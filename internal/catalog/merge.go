package catalog

import (
	"slices"

	"hmm/internal/domain"
)

// spellingIndex resolves exact documented spellings of root-scope options
// to their position in a document. Catalog entries carry no subcommand
// scope, so they only ever match root options.
type spellingIndex map[string]int

// ambiguous marks a spelling declared by more than one root option; such
// a spelling matches nothing.
const ambiguous = -1

func indexSpellings(options []domain.Option) spellingIndex {
	idx := make(spellingIndex)
	for i, opt := range options {
		if opt.ID.Scope != "" {
			continue
		}
		for _, s := range opt.Spellings {
			if prev, ok := idx[s.Text]; ok && prev != i {
				idx[s.Text] = ambiguous
				continue
			}
			idx[s.Text] = i
		}
	}
	return idx
}

func (idx spellingIndex) resolve(spelling string) (int, bool) {
	i, ok := idx[spelling]
	return i, ok && i != ambiguous
}

// resolved pairs a matched entry with the option it applies to.
type resolved struct {
	option int
	entry  entry
}

// merge returns a copy of doc whose enhancements come from layers, applied
// in order (bundled, then user). It never mutates doc, so a cached
// snapshot stays unenhanced. Enhancement fields already on doc are
// replaced: everything is derived from layers. A layer that maps two
// entries to the same option is discarded with a diagnostic.
func merge(doc domain.Document, layers []layer) (domain.Document, []Diagnostic) {
	out := doc
	out.Examples = nil
	out.Options = slices.Clone(doc.Options)
	for i := range out.Options {
		out.Options[i].Enhancement = domain.Enhancement{}
	}
	idx := indexSpellings(out.Options)
	partners := make(map[int][]int)
	var diags []Diagnostic
	for _, l := range layers {
		matches, ferr := resolveLayer(l, idx)
		if ferr != nil {
			diags = append(diags, diagnosticFor(l.origin, l.path, ferr))
			continue
		}
		for _, m := range matches {
			apply(&out.Options[m.option].Enhancement, m.entry)
			for _, c := range m.entry.conflicts {
				if j, ok := idx.resolve(c); ok && j != m.option {
					partners[m.option] = append(partners[m.option], j)
					partners[j] = append(partners[j], m.option)
				}
			}
		}
		if l.examples.set {
			out.Examples = slices.Clone(l.examples.value)
		}
	}
	// Record each conflict by the other option's identity spelling, in
	// document order, so the result is deterministic and alias-free.
	for i, js := range partners {
		slices.Sort(js)
		e := &out.Options[i].Enhancement
		for _, j := range slices.Compact(js) {
			e.Conflicts = append(e.Conflicts, out.Options[j].ID.Spelling)
		}
	}
	return out, diags
}

// resolveLayer matches a layer's entries to options, skipping entries for
// spellings the document does not declare.
func resolveLayer(l layer, idx spellingIndex) ([]resolved, *fieldError) {
	var matches []resolved
	claimed := make(map[int]bool)
	for k, e := range l.entries {
		i, ok := idx.resolve(e.flag)
		if !ok {
			continue
		}
		if claimed[i] {
			return nil, &fieldError{line: e.line, field: index("enhancements", k) + ".flag", reason: "names the same documented option as an earlier entry"}
		}
		claimed[i] = true
		matches = append(matches, resolved{option: i, entry: e})
	}
	return matches, nil
}

// apply layers one entry onto an option's enhancement. Set fields replace
// earlier values, including whole lists; omitted fields inherit. Warnings
// only accumulate. Conflicts are unioned separately by merge.
func apply(dst *domain.Enhancement, e entry) {
	if e.common.set {
		dst.Common = e.common.value
	}
	if e.keywords.set {
		dst.Keywords = slices.Clone(e.keywords.value)
	}
	if e.example.set {
		dst.Example = e.example.value
	}
	if e.presets.set {
		dst.Presets = slices.Clone(e.presets.value)
	}
	if e.warning.set && !slices.Contains(dst.Warnings, e.warning.value) {
		dst.Warnings = append(dst.Warnings, e.warning.value)
	}
}
