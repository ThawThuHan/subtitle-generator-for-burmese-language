// Package update asks GitHub whether a newer release of the app is out. The request is a
// plain question for the repository's newest release: it carries nothing about the user or
// their videos.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
)

// Repo is the GitHub repository the app is released from.
const Repo = "ThawThuHan/subtitle-generator-for-burmese-language"

// LatestURL answers "what is the newest release?" GitHub leaves out drafts and pre-releases.
const LatestURL = "https://api.github.com/repos/" + Repo + "/releases/latest"

// ReleasesPage lists every release, with the downloads.
const ReleasesPage = "https://github.com/" + Repo + "/releases"

// Release is the newest release.
type Release struct {
	Version string // such as "0.6.0", without the "v"
	Page    string // its page on GitHub, where the downloads are
}

// Latest asks GitHub, at endpoint (normally LatestURL), for the newest release.
func Latest(ctx context.Context, client *http.Client, endpoint string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ThawBurmeseSub-update-check") // GitHub requires one
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return Release{}, fmt.Errorf("reading GitHub's answer: %w", err)
	}
	v, ok := parse(r.Tag)
	if !ok {
		return Release{}, fmt.Errorf("the newest release, %q, has no version number", r.Tag)
	}
	// The page is built here rather than taken from the answer, so only a page of this
	// repository is ever opened.
	return Release{
		Version: fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]),
		Page:    ReleasesPage + "/tag/" + url.PathEscape(r.Tag),
	}, nil
}

// Newer reports whether version latest is newer than current. Anything that isn't a version
// number, such as "dev", is never newer or older.
func Newer(latest, current string) bool {
	l, ok := parse(latest)
	c, ok2 := parse(current)
	return ok && ok2 && slices.Compare(l[:], c[:]) > 0
}

var versionRE = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

// parse reads the numbers of a version such as "v0.6.0" or "0.6.0"; a suffix such as
// "-beta.1" is ignored.
func parse(v string) ([3]int, bool) {
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}
