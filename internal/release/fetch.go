package release

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// maxDownload bounds every file read from a release.
const maxDownload = 64 << 20

// maxRedirects bounds the redirects followed to find the latest release.
const maxRedirects = 10

// Source is where releases are published: a GitHub repository URL such
// as https://github.com/zion-off/hmm.
type Source struct {
	URL    string
	Client *http.Client
}

// Latest returns the newest release's version. GitHub answers
// releases/latest with a redirect to the release's tag page. Redirects
// before it, such as http to https or a renamed repository, are
// followed; the tag page itself is read from the redirect, not fetched.
func (s Source) Latest(ctx context.Context) (Version, error) {
	url := strings.TrimSuffix(s.URL, "/") + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Version{}, err
	}
	client := *s.Client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if strings.Contains(req.URL.Path, "/releases/tag/") {
			return http.ErrUseLastResponse
		}
		if len(via) >= maxRedirects {
			return fmt.Errorf("more than %d redirects", maxRedirects)
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return Version{}, fmt.Errorf("finding the latest release: %w", err)
	}
	defer resp.Body.Close()
	location := resp.Header.Get("Location")
	_, tag, found := strings.Cut(location, "/releases/tag/")
	if resp.StatusCode < 300 || resp.StatusCode >= 400 || !found {
		return Version{}, fmt.Errorf("finding the latest release: %s answered %s", url, resp.Status)
	}
	v, err := ParseVersion(tag)
	if err != nil {
		return Version{}, fmt.Errorf("the latest release: %w", err)
	}
	return v, nil
}

// ErrTooLarge reports a release file over the download limit.
var ErrTooLarge = errors.New("larger than the download limit")

// Fetch downloads one asset of a release.
func (s Source) Fetch(ctx context.Context, v Version, name string) ([]byte, error) {
	url := strings.TrimSuffix(s.URL, "/") + "/releases/download/" + v.Tag() + "/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", name, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", name, err)
	}
	if len(data) > maxDownload {
		return nil, fmt.Errorf("%s: %w", name, ErrTooLarge)
	}
	return data, nil
}
