package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"golang.org/x/mod/semver"

	"github.com/aluedtke7/cloudCommander/internal/releasenotes"
)

// History reads the notes of published versions from the GitHub API.
type History struct {
	// URL lists the releases, for example
	// https://api.github.com/repos/owner/name/releases.
	URL string
}

type release struct {
	Tag        string `json:"tag_name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Between returns the changes after version from up to and including version to,
// newest first.
func (h History) Between(ctx context.Context, from, to string) (releasenotes.Notes, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.URL+"?per_page=100", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list releases: %s", resp.Status)
	}
	var releases []release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("list releases: %w", err)
	}
	slices.SortFunc(releases, func(a, b release) int { return semver.Compare(b.Tag, a.Tag) })
	notes := releasenotes.Notes{}
	for _, r := range releases {
		if r.Draft || r.Prerelease || semver.Compare(r.Tag, "v"+from) <= 0 || semver.Compare(r.Tag, "v"+to) > 0 {
			continue
		}
		notes.Add(releasenotes.Parse(r.Body))
	}
	return notes, nil
}
