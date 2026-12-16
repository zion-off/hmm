package search

// synonyms returns the shared intent synonym group containing the whole,
// case-folded word w, or nil. These groups are command-independent;
// command-specific search terms belong in curated keywords.
func synonyms(w string) []string {
	switch w {
	case "exclude", "invert", "without":
		return []string{"exclude", "invert", "without"}
	case "recursive", "recurse":
		return []string{"recursive", "recurse"}
	case "modified", "modification":
		return []string{"modified", "modification"}
	}
	return nil
}
