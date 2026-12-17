package release

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

// binaryName is the executable each release archive holds.
const binaryName = "hmm"

// maxBinary bounds the executable read out of an archive.
const maxBinary = 64 << 20

// ErrChecksum reports an archive whose SHA-256 is missing from the
// checksums or doesn't match them.
var ErrChecksum = errors.New("checksum")

// Verify checks archive against the line for name in checksums, the
// sha256sum format the release publishes: a hex digest, spaces, then the
// file name.
func Verify(archive, checksums []byte, name string) error {
	want := ""
	sc := bufio.NewScanner(bytes.NewReader(checksums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && fields[1] == name {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		return fmt.Errorf("%w: %s has no entry for %s", ErrChecksum, ChecksumsName, name)
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("%w: %s doesn't match %s", ErrChecksum, name, ChecksumsName)
	}
	return nil
}

// Binary returns the hmm executable from a release archive.
func Binary(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("reading the archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("the archive has no %s", binaryName)
		}
		if err != nil {
			return nil, fmt.Errorf("reading the archive: %w", err)
		}
		if h.Name != binaryName || h.Typeflag != tar.TypeReg {
			continue
		}
		if h.Size > maxBinary {
			return nil, fmt.Errorf("%s in the archive is larger than %d MiB", binaryName, maxBinary>>20)
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxBinary))
		if err != nil {
			return nil, fmt.Errorf("reading %s from the archive: %w", binaryName, err)
		}
		return data, nil
	}
}
