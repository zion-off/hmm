// Package config resolves hmm's XDG locations and decodes the optional
// settings file into typed, validated settings with defaults.
//
// It never creates files or directories and never prints. A problem with
// the settings file comes back as a Diagnostic for the entry point to
// report, together with default settings. Other packages receive the
// resolved locations and their own typed settings from the entry point;
// they never resolve XDG bases themselves.
package config

import (
	"os"
	"path/filepath"
)

// appDir is hmm's directory name under each XDG base.
const appDir = "hmm"

// SettingsFile is the location of config.toml. It is unavailable when
// neither an absolute XDG_CONFIG_HOME nor a home directory exists.
type SettingsFile struct{ path string }

// Path returns the absolute path and whether the location is available.
func (f SettingsFile) Path() (string, bool) { return f.path, f.path != "" }

// EnhancementsDir is the directory holding user enhancement files named
// <command>.yaml. It is unavailable when neither an absolute
// XDG_CONFIG_HOME nor a home directory exists.
type EnhancementsDir struct{ path string }

// Path returns the absolute path and whether the location is available.
func (d EnhancementsDir) Path() (string, bool) { return d.path, d.path != "" }

// CacheDir is the base directory for parsed manuals. It is unavailable
// when neither an absolute XDG_CACHE_HOME nor a home directory exists.
type CacheDir struct{ path string }

// Path returns the absolute path and whether the location is available.
func (d CacheDir) Path() (string, bool) { return d.path, d.path != "" }

// Paths holds every location hmm reads or writes outside the manuals it
// discovers. Each location is resolved independently.
type Paths struct {
	Settings     SettingsFile
	Enhancements EnhancementsDir
	Cache        CacheDir
}

// ResolvePaths resolves hmm's locations from the process environment the
// same way on Linux and macOS:
//
//	settings      $XDG_CONFIG_HOME/hmm/config.toml  (~/.config/hmm/config.toml)
//	enhancements  $XDG_CONFIG_HOME/hmm/enhancements (~/.config/hmm/enhancements)
//	cache         $XDG_CACHE_HOME/hmm               (~/.cache/hmm)
//
// Empty or relative XDG values count as unset. The home directory comes
// from $HOME and must be absolute; without one, only the locations that
// need it are unavailable. Nothing ever resolves against the working
// directory, and nothing is created.
func ResolvePaths() Paths {
	home := homeDir()
	var p Paths
	if base := xdgBase("XDG_CONFIG_HOME", home, ".config"); base != "" {
		p.Settings = SettingsFile{filepath.Join(base, appDir, "config.toml")}
		p.Enhancements = EnhancementsDir{filepath.Join(base, appDir, "enhancements")}
	}
	if base := xdgBase("XDG_CACHE_HOME", home, ".cache"); base != "" {
		p.Cache = CacheDir{filepath.Join(base, appDir)}
	}
	return p
}

// homeDir returns the absolute home directory, or "" when none is
// available. A relative $HOME would resolve against the working
// directory, so it counts as unavailable.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return home
}

// xdgBase returns the absolute value of variable, or home/fallback when
// the variable is empty or relative, or "" when neither is available.
func xdgBase(variable, home, fallback string) string {
	if v := os.Getenv(variable); filepath.IsAbs(v) {
		return v
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, fallback)
}
