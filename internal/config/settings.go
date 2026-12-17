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

// HelpProbe is when the standalone CLI and the widget's picker run a
// command's --help to read its options. Explain and import never run
// it, whatever the setting.
type HelpProbe uint8

const (
	// HelpProbeOff never runs --help. It is the zero value, so settings
	// that were never filled in run nothing.
	HelpProbeOff HelpProbe = iota
	// HelpProbeAsk runs --help only after the user approves it.
	HelpProbeAsk
	// HelpProbeAuto runs --help without asking.
	HelpProbeAuto
)

// DiscoverySettings controls documentation discovery.
type DiscoverySettings struct {
	HelpProbe HelpProbe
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

// Defaults returns the settings used when config.toml is absent.
func Defaults() Settings {
	return Settings{
		Cache:     CacheSettings{Enabled: true},
		Search:    SearchSettings{Fuzzy: true},
		Discovery: DiscoverySettings{HelpProbe: HelpProbeAuto},
		Zsh: ZshSettings{
			PickKey:    Key{defaultPickKey},
			ExplainKey: Key{defaultExplainKey},
		},
	}
}

// Fallback returns the settings used when config.toml exists but is
// discarded: the defaults, except that the help probe asks first, so a
// file that meant to turn the probe off never has it run unasked.
func Fallback() Settings {
	s := Defaults()
	s.Discovery.HelpProbe = HelpProbeAsk
	return s
}
