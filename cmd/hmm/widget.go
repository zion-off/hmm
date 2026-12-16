package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"hmm/internal/config"
	"hmm/internal/domain"
)

// widgetInput is the two-field buffer protocol shared by both widgets:
// the left and right halves of the ZLE buffer, each NUL-terminated on
// stdin.
type widgetInput struct {
	left  string
	right string
}

var (
	errWidgetEmpty     = errors.New("the widget input is empty")
	errWidgetDelimiter = errors.New("the widget input must end with a NUL delimiter")
	errWidgetFields    = errors.New("the widget input must hold exactly two fields")
	errWidgetUTF8      = errors.New("the widget input is not valid UTF-8")
)

// readWidgetInput reads exactly two NUL-terminated fields from r. It
// rejects empty input, a missing final delimiter, extra fields, and
// invalid UTF-8.
func readWidgetInput(r io.Reader) (widgetInput, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return widgetInput{}, fmt.Errorf("reading the widget input: %w", err)
	}
	if len(data) == 0 {
		return widgetInput{}, errWidgetEmpty
	}
	if data[len(data)-1] != 0 {
		return widgetInput{}, errWidgetDelimiter
	}
	fields := strings.Split(string(data[:len(data)-1]), "\x00")
	if len(fields) != 2 {
		return widgetInput{}, errWidgetFields
	}
	in := widgetInput{left: fields[0], right: fields[1]}
	if !utf8.ValidString(in.left) || !utf8.ValidString(in.right) {
		return widgetInput{}, errWidgetUTF8
	}
	return in, nil
}

// line joins the halves and places the cursor at the byte length of the
// left half, exactly where ZLE had it.
func (in widgetInput) line() domain.Line {
	return domain.Line{Text: in.left + in.right, Cursor: len(in.left)}
}

// openTTY opens the controlling terminal for interactive input and
// rendering while stdin and stdout carry the widget protocol.
func openTTY() (*os.File, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("no controlling terminal; hmm needs one for its interactive UI")
	}
	return tty, nil
}

// widgetBindings prints the configured widget keys, NUL-separated, for
// shell/hmm.zsh to bind.
func widgetBindings(stdout, stderr io.Writer) exitStatus {
	paths := config.ResolvePaths()
	settings, diag := config.Load(paths.Settings)
	if diag != nil {
		fmt.Fprintf(stderr, "hmm: warning: %s\n", diag)
	}
	if _, err := stdout.Write(settings.Zsh.Bindings()); err != nil {
		reportError(stderr, "cannot write the widget bindings")
		return exitError
	}
	return exitOK
}
