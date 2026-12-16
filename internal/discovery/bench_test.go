package discovery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// BenchmarkManualAcquire measures cold (empty cache) and warm (cache hit)
// acquisition of the real local grep manual. It runs live on Linux and
// elsewhere only with HMM_LIVE_MAN=1, matching TestLiveSystemMan. It is a
// measurement for the performance targets, not an assertion: plain
// `go test` runs never execute it.
func BenchmarkManualAcquire(b *testing.B) {
	if runtime.GOOS != "linux" && os.Getenv("HMM_LIVE_MAN") != "1" {
		b.Skip("live man benchmark runs on Linux or with HMM_LIVE_MAN=1")
	}
	if _, err := exec.LookPath("man"); err != nil {
		b.Skip("man utility not installed")
	}
	for _, warm := range []bool{false, true} {
		name := "cold"
		if warm {
			name = "warm"
		}
		b.Run(name, func(b *testing.B) {
			cache := b.TempDir()
			m := NewManuals(ManualSettings{CacheDir: filepath.Join(cache, "hmm"), CacheEnabled: true})
			if warm {
				if _, err := m.Acquire(context.Background(), "grep"); err != nil {
					b.Fatal(err)
				}
			} else if _, err := m.Acquire(context.Background(), "grep"); err != nil && !errors.Is(err, ErrNoSource) {
				b.Fatal(err)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if !warm {
					// a fresh cache location per iteration keeps the run cold
					m = NewManuals(ManualSettings{CacheDir: filepath.Join(b.TempDir(), "hmm"), CacheEnabled: true})
				}
				if _, err := m.Acquire(context.Background(), "grep"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
