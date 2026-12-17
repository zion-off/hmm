package main

import (
	"io"
	"testing"

	"hmm/internal/config"
)

// TestProbeOfferRemembersOnlyWhileTheCacheCanStore: the prompt promises
// a remembered approval only when the prober can store one, which is
// its decision: caching on but no resolvable cache directory stores
// nothing, and a usable directory does.
func TestProbeOfferRemembersOnlyWhileTheCacheCanStore(t *testing.T) {
	settings := config.Defaults()
	cases := []struct {
		name string
		home string
		xdg  bool
		want bool
	}{
		{"no cache directory", "relative-home", false, false},
		{"usable directory", "", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.home != "" {
				t.Setenv("HOME", c.home)
			}
			if c.xdg {
				t.Setenv("XDG_CACHE_HOME", t.TempDir())
			} else {
				t.Setenv("XDG_CACHE_HOME", "")
			}
			offer := probeOffer("true", nil, settings, config.ResolvePaths(), io.Discard)
			if offer == nil {
				t.Fatal("no probe offer for a command on PATH")
			}
			if offer.Remembered != c.want {
				t.Fatalf("Remembered = %v, want %v", offer.Remembered, c.want)
			}
		})
	}
}
