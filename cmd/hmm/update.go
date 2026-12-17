package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"hmm/internal/release"
)

// defaultRepo is where hmm's releases are published. HMM_REPO_URL
// overrides it, as it does for install.sh.
const defaultRepo = "https://github.com/zion-off/hmm"

// updateTimeout bounds each request of the update, a download included.
const updateTimeout = 2 * time.Minute

// runUpdate handles hmm update: it replaces the running executable with
// the latest release's build for this platform.
func runUpdate(args []string, stdout, stderr io.Writer) exitStatus {
	if len(args) > 0 {
		reportError(stderr, "unexpected arguments after update")
		return exitError
	}
	path, err := runningExecutable()
	if err != nil {
		reportError(stderr, err.Error())
		return exitError
	}
	repo := os.Getenv("HMM_REPO_URL")
	if repo == "" {
		repo = defaultRepo
	}
	ctx, stop := signalContext()
	defer stop()
	u := updater{
		source:  release.Source{URL: repo, Client: &http.Client{Timeout: updateTimeout}},
		current: version,
		path:    path,
		goos:    runtime.GOOS,
		goarch:  runtime.GOARCH,
	}
	return u.run(ctx, stdout, stderr)
}

// runningExecutable is the file hmm was started from, with symlinks
// resolved, so the update replaces the binary itself and not a link to
// it.
func runningExecutable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot find the running hmm: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("cannot find the running hmm: %w", err)
	}
	return resolved, nil
}

// updater replaces one installed hmm with the latest release.
type updater struct {
	source  release.Source
	current string // the running version, dev for a build from source
	path    string // the executable to replace
	goos    string
	goarch  string
}

func (u updater) run(ctx context.Context, stdout, stderr io.Writer) exitStatus {
	current, err := release.ParseVersion(u.current)
	if err != nil {
		reportError(stderr, "this hmm was built from source; update it with git and go build instead")
		return exitError
	}
	platform, ok := release.PlatformFor(u.goos, u.goarch)
	if !ok {
		reportError(stderr, fmt.Sprintf("there is no hmm release for %s %s", u.goos, u.goarch))
		return exitError
	}
	latest, err := u.source.Latest(ctx)
	if err != nil {
		return u.fail(ctx, stderr, err)
	}
	switch current.Compare(latest) {
	case 0:
		return u.say(stdout, stderr, fmt.Sprintf("hmm %s is the latest release", current))
	case 1:
		return u.say(stdout, stderr, fmt.Sprintf("hmm %s is newer than the latest release, %s; nothing to do", current, latest))
	}
	name := release.ArchiveName(latest, platform)
	archive, err := u.source.Fetch(ctx, latest, name)
	if err != nil {
		return u.fail(ctx, stderr, err)
	}
	checksums, err := u.source.Fetch(ctx, latest, release.ChecksumsName)
	if err != nil {
		return u.fail(ctx, stderr, err)
	}
	if err := release.Verify(archive, checksums, name); err != nil {
		return u.fail(ctx, stderr, fmt.Errorf("%w; nothing was installed", err))
	}
	binary, err := release.Binary(archive)
	if err != nil {
		return u.fail(ctx, stderr, err)
	}
	if err := release.Install(u.path, binary); err != nil {
		return u.fail(ctx, stderr, err)
	}
	return u.say(stdout, stderr, fmt.Sprintf("updated %s from %s to %s; open a new shell to load the new widgets", u.path, current, latest))
}

// fail reports err, or a cancel when the user interrupted the update.
func (u updater) fail(ctx context.Context, stderr io.Writer, err error) exitStatus {
	if errors.Is(ctx.Err(), context.Canceled) {
		return exitCancel
	}
	reportError(stderr, err.Error())
	return exitError
}

func (u updater) say(stdout, stderr io.Writer, message string) exitStatus {
	if _, err := fmt.Fprintf(stdout, "hmm: %s\n", message); err != nil {
		reportError(stderr, "cannot print the result")
		return exitError
	}
	return exitOK
}
