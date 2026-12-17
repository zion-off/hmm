package config

// CacheSettings controls the parsed-manual and approved-help caches.
type CacheSettings struct {
	// Enabled false skips all cache reads, writes and directory creation.
	Enabled bool
}

// SearchSettings controls ranking.
type SearchSettings struct {
	// Fuzzy false disables only the fuzzy ranking tier.
	Fuzzy bool
}

// DiscoverySettings controls documentation discovery.
type DiscoverySettings struct {
	// OfferHelpProbe false suppresses the --help prompt in the standalone
	// CLI and the widget's picker. True only permits asking the user; it
	// never grants consent to run a target, and it never enables probes
	// in Explain or import.
	OfferHelpProbe bool
}

// ZshSettings holds the widget keys printed by hmm widget --bindings.
type ZshSettings struct {
	PickKey    Key
	ExplainKey Key
}

// Bindings returns the payload of hmm widget --bindings: the pick key,
// NUL, the explain key, NUL. An unbound key is an empty field.
func (z ZshSettings) Bindings() []byte {
	b := make([]byte, 0, len(z.PickKey.notation)+len(z.ExplainKey.notation)+2)
	b = append(b, z.PickKey.notation...)
	b = append(b, 0)
	b = append(b, z.ExplainKey.notation...)
	b = append(b, 0)
	return b
}

// Settings is the validated content of config.toml with defaults applied.
// The entry point holds it and passes each consumer only its own
// sub-settings.
type Settings struct {
	Cache     CacheSettings
	Search    SearchSettings
	Discovery DiscoverySettings
	Zsh       ZshSettings
}

// Default widget keys. They avoid stock Zsh keymaps, compinit and widely
// used plugins.
const (
	defaultPickKey    = "^Xo"
	defaultExplainKey = "^Xx"
)

// Defaults returns the settings used when config.toml is absent or
// discarded.
func Defaults() Settings {
	return Settings{
		Cache:     CacheSettings{Enabled: true},
		Search:    SearchSettings{Fuzzy: true},
		Discovery: DiscoverySettings{OfferHelpProbe: true},
		Zsh: ZshSettings{
			PickKey:    Key{defaultPickKey},
			ExplainKey: Key{defaultExplainKey},
		},
	}
}
