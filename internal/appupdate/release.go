// Package appupdate reads Crucible's published GitHub releases. These are
// installers, not the signed replacement binaries used by Giode's feed.
package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2/system/update"

	"crucible/internal/settings"
)

const (
	latestURL = "https://api.github.com/repos/xmhrnx/crucible/releases/latest"
	downloads = "https://github.com/xmhrnx/crucible/releases/download/"
)

type Release struct {
	Version string
	Files   []File
}

type File struct {
	Name        string
	Size        int64
	url, digest string
}

// Portable executables are copied into place after closing Crucible.
func (f File) Portable() bool { return f.Name == "Crucible.exe" }

type githubAsset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type githubRelease struct {
	Tag        string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

func get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Crucible-Updater")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests || resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return nil, errors.New("GitHub rate limit reached. Try again later.")
		}
		return nil, fmt.Errorf("GitHub returned %s", resp.Status)
	}
	return resp.Body, nil
}

// Check returns nil when the installed version is current.
func Check(ctx context.Context, version, build string) (*Release, error) {
	latest, err := fetchRelease(ctx, latestURL)
	if err != nil {
		return nil, err
	}
	return latest.selectFiles(version, build, update.Platform(), settings.Portable())
}

func fetchRelease(ctx context.Context, url string) (*githubRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	body, err := get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var latest githubRelease
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&latest); err != nil {
		return nil, fmt.Errorf("reading GitHub release: %w", err)
	}
	return &latest, nil
}

var stableTag = regexp.MustCompile(`^v?([0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9})(?:\.([0-9]{1,9}))?$`)

func (r githubRelease) selectFiles(current, build, platform string, portable bool) (*Release, error) {
	match := stableTag.FindStringSubmatch(r.Tag)
	if match == nil || r.Draft || r.Prerelease {
		return nil, errors.New("GitHub did not return a stable Crucible release")
	}
	version := match[1]
	// Giode separates the optional fourth part of a tag into AppBuild.
	// A normal three-part release never compares CI run numbers.
	nextBuild, _ := strconv.Atoi(match[2])
	installedBuild, _ := strconv.Atoi(build)
	newBuild := version == current && nextBuild > installedBuild
	if !newBuild && !update.Newer(version, current) {
		return nil, nil
	}

	v := regexp.QuoteMeta(version)
	var patterns []string
	switch platform {
	case "windows-amd64":
		if portable {
			patterns = []string{`Crucible\.exe`}
		} else {
			patterns = []string{`Crucible-` + v + `-amd64-setup\.exe`}
		}
	case "darwin-universal":
		patterns = []string{`Crucible-` + v + `-universal\.dmg`}
	case "linux-amd64":
		patterns = []string{`crucible_` + v + `-[0-9]+_amd64\.deb`, `crucible-` + v + `-[0-9]+\.x86_64\.rpm`}
	default:
		return nil, fmt.Errorf("Crucible %s has no installer for %s", version, platform)
	}
	release := &Release{Version: strings.TrimPrefix(r.Tag, "v")}
	for _, pattern := range patterns {
		name := regexp.MustCompile("^" + pattern + "$")
		for _, a := range r.Assets {
			if !name.MatchString(a.Name) {
				continue
			}
			sum, ok := strings.CutPrefix(a.Digest, "sha256:")
			raw, err := hex.DecodeString(sum)
			if !ok || err != nil || len(raw) != sha256.Size || a.Size <= 0 || a.Size > 1<<30 {
				return nil, fmt.Errorf("cannot verify the size and SHA-256 of %s", a.Name)
			}
			release.Files = append(release.Files, File{
				Name: a.Name, Size: a.Size, digest: strings.ToLower(sum),
				url: downloads + r.Tag + "/" + a.Name,
			})
			break
		}
	}
	if len(release.Files) == 0 {
		return nil, fmt.Errorf("Crucible %s has no download for %s yet. Try again later.", release.Version, platform)
	}
	return release, nil
}
