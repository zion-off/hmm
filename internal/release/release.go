// Package release finds, verifies and installs hmm's published builds.
// It is the only code in hmm that uses the network, and only when the
// user runs hmm update.
package release

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Platform is an operating system and CPU pair hmm publishes a build for.
type Platform struct {
	OS   string
	Arch string
}

// published lists the platforms .github/workflows/release.yml builds;
// a test keeps the two in step.
var published = [...]Platform{
	{OS: "darwin", Arch: "amd64"},
	{OS: "darwin", Arch: "arm64"},
	{OS: "linux", Arch: "amd64"},
	{OS: "linux", Arch: "arm64"},
}

// PlatformFor returns the platform for a Go GOOS and GOARCH, and false
// when no build is published for it.
func PlatformFor(goos, goarch string) (Platform, bool) {
	p := Platform{OS: goos, Arch: goarch}
	for _, q := range published {
		if p == q {
			return p, true
		}
	}
	return Platform{}, false
}

// Version is a release version such as 0.3.0.
type Version struct {
	major, minor, patch int
}

// ErrNotARelease reports a version string that isn't a release number,
// such as the dev version of a build from source.
var ErrNotARelease = errors.New("not a release version")

// ParseVersion reads a version such as 0.3.0, with or without the v of
// its tag.
func ParseVersion(text string) (Version, error) {
	parts := strings.Split(strings.TrimPrefix(text, "v"), ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("%q: %w", text, ErrNotARelease)
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || p != strconv.Itoa(v) {
			return Version{}, fmt.Errorf("%q: %w", text, ErrNotARelease)
		}
		n[i] = v
	}
	return Version{major: n[0], minor: n[1], patch: n[2]}, nil
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
}

// Tag is the release's git tag, such as v0.3.0.
func (v Version) Tag() string {
	return "v" + v.String()
}

// Compare returns -1, 0 or 1 as v is older than, the same as, or newer
// than o.
func (v Version) Compare(o Version) int {
	for _, d := range [3]int{v.major - o.major, v.minor - o.minor, v.patch - o.patch} {
		switch {
		case d < 0:
			return -1
		case d > 0:
			return 1
		}
	}
	return 0
}

// ArchiveName is the release asset holding the build for one platform,
// such as hmm_0.3.0_darwin_arm64.tar.gz.
func ArchiveName(v Version, p Platform) string {
	return fmt.Sprintf("hmm_%s_%s_%s.tar.gz", v, p.OS, p.Arch)
}

// ChecksumsName is the release asset listing each archive's SHA-256.
const ChecksumsName = "checksums.txt"
