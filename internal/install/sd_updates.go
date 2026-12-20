package install

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"crucible/internal/enginedir"
)

const (
	sdAPI = "https://api.github.com/repos/leejet/stable-diffusion.cpp/releases/"
	// Last verified release with the original header. Check
	// it too when latest no longer matches the header compiled into the app.
	sdFallback  = "master-1170-5544c54"
	sdHeaderSHA = "15e3b42fa37c9e952e987552d834d040e161ed6eeb03fee2e516e1ca05c52d55"
)

var sdTagRE = regexp.MustCompile(`^master-([1-9][0-9]{0,8})-([0-9a-f]{7,12})$`)
var digestRE = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

type sdRelease struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct{ Name, Digest string }
}

func buildNumber(tag string) int {
	match := sdTagRE.FindStringSubmatch(tag)
	if match == nil {
		return 0
	}
	n, _ := strconv.Atoi(match[1])
	return n
}

func (u *Update) checkSD(ctx context.Context) error {
	if runtime.GOOS == "linux" {
		if v := glibcVersion(); v != "" && versionLess(v, "2.43") {
			u.Note = "The Linux update needs glibc 2.43. This system has " + v + "."
			return nil
		}
	}
	u.backend = enginedir.ReadInfo(u.dir, "backend")
	tag := enginedir.ReadInfo(u.dir, "tag")
	if tag == "" {
		// Older versions stored master-<build>-<commit>-<backend>.
		tag, _, _ = strings.Cut(filepath.Base(u.dir), "-"+u.backend)
	}
	current := buildNumber(tag)
	if current == 0 || !strings.HasSuffix(tag, "-"+u.Installed) {
		return errors.New("unrecognized installed sd.cpp build")
	}
	if current < buildNumber(SDCppTag) {
		if assets := sdcppAssets[runtime.GOOS+"/"+u.backend]; len(assets) > 0 {
			u.Version, u.tag, u.assets = SDCppCommit, SDCppTag, assets
		}
	}
	var r sdRelease
	if err := metadata(ctx, sdAPI+"latest", &r); err != nil {
		return err
	}
	if buildNumber(r.Tag) == 0 || r.Draft || r.Prerelease {
		return errors.New("unexpected sd.cpp release metadata")
	}
	if buildNumber(r.Tag) <= max(current, buildNumber(SDCppTag)) {
		return nil
	}
	ok, err := u.considerSD(ctx, r)
	if err != nil || ok {
		return err
	}
	u.Note = "Upstream " + r.Tag + " needs a different interface or platform build."
	if buildNumber(sdFallback) <= max(current, buildNumber(SDCppTag)) || buildNumber(sdFallback) >= buildNumber(r.Tag) {
		return nil
	}
	var older sdRelease
	if err := metadata(ctx, sdAPI+"tags/"+sdFallback, &older); err != nil {
		return err
	}
	if older.Tag != sdFallback {
		return errors.New("unexpected sd.cpp fallback release")
	}
	_, err = u.considerSD(ctx, older)
	return err
}

func (u *Update) considerSD(ctx context.Context, r sdRelease) (bool, error) {
	assets := r.matchAssets(runtime.GOOS + "/" + u.backend)
	if len(assets) == 0 {
		return false, nil
	}
	header, err := fetch(ctx, "https://raw.githubusercontent.com/leejet/stable-diffusion.cpp/"+r.Tag+"/include/stable-diffusion.h", 256<<10)
	if err != nil {
		return false, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(header)) != sdHeaderSHA {
		return false, nil
	}
	u.Version, u.tag, u.assets = sdTagRE.FindStringSubmatch(r.Tag)[2], r.Tag, assets
	return true, nil
}

// Require a complete set (including CUDA runtime), a digest for each
// file, and the same OS, architecture, distribution and accelerator.
func (r sdRelease) matchAssets(platform string) []asset {
	m := sdTagRE.FindStringSubmatch(r.Tag)
	if m == nil || r.Draft || r.Prerelease {
		return nil
	}
	var out []asset
	for _, pinned := range sdcppAssets[platform] {
		name := strings.Replace(pinned.name, SDCppCommit, m[2], 1)
		var digest string
		for _, a := range r.Assets {
			if a.Name != name {
				continue
			}
			if digest != "" || !digestRE.MatchString(a.Digest) {
				return nil
			}
			digest = strings.TrimPrefix(a.Digest, "sha256:")
		}
		if digest == "" {
			return nil
		}
		out = append(out, asset{name, digest})
	}
	return out
}
