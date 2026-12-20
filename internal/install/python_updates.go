package install

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var stableVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

type wheel struct {
	Filename string
	Yanked   bool
}
type project struct {
	Info struct {
		Name, Version string
		Requires      []string `json:"requires_dist"`
	}
	URLs     []wheel
	Releases map[string][]wheel
}

func (u *Update) checkPython(ctx context.Context) error {
	name, base := "torch", torchVersion
	if u.engine == "mlx" {
		name, base = "mflux", mfluxVersion
	}
	_, current, ok := strings.Cut(u.Installed, "PyTorch ")
	if u.engine == "mlx" {
		current, ok = strings.CutPrefix(u.Installed, "mflux ")
	}
	if !ok || !stableVersion.MatchString(current) {
		return errors.New("unrecognized installed Python engine version")
	}
	if versionLess(current, base) || (u.engine == "torch" && current == base && u.Installed != TorchVersion) {
		u.pythonVersion, u.Version = base, base
	}
	var pkg project
	if err := metadata(ctx, "https://pypi.org/pypi/"+name+"/json", &pkg); err != nil {
		return err
	}
	v := pkg.Info.Version
	if !strings.EqualFold(pkg.Info.Name, name) || !stableVersion.MatchString(v) {
		return errors.New("invalid release metadata from PyPI")
	}
	if versionLess(v, base) || versionLess(v, current) {
		return nil
	}
	if u.engine == "torch" {
		if v == current {
			return nil
		}
		if !strings.HasPrefix(v, "2.") || !torchWheel(pkg.URLs, runtime.GOOS, runtime.GOARCH) {
			u.Note = "PyTorch " + v + " has no supported build for this configuration."
			return nil
		}
		u.pythonVersion, u.Version = v, "PyTorch "+v
		return nil
	}
	var mlx project
	if err := metadata(ctx, "https://pypi.org/pypi/mlx/json", &mlx); err != nil {
		return err
	}
	if mlx.Info.Name != "mlx" || !stableVersion.MatchString(mlx.Info.Version) {
		return errors.New("invalid MLX release metadata")
	}
	return u.selectMLX(current, packageVersion(u.dir, "mlx"), pkg, mlx)
}

func torchWheel(files []wheel, osName, arch string) bool {
	suffix := map[string]string{"linux/amd64": "_x86_64.whl", "linux/arm64": "_aarch64.whl", "windows/amd64": "win_amd64.whl", "darwin/arm64": "_arm64.whl"}[osName+"/"+arch]
	for _, w := range files {
		if suffix != "" && !w.Yanked && strings.Contains(w.Filename, "-cp312-cp312-") && strings.HasSuffix(w.Filename, suffix) {
			return true
		}
	}
	return false
}

// Read dist-info without starting a Python interpreter in a background check.
func packageVersion(dir, name string) string {
	parts := []string{dir, "venv", "lib", "python*", "site-packages"}
	if runtime.GOOS == "windows" {
		parts = []string{dir, "venv", "Lib", "site-packages"}
	}
	files, _ := filepath.Glob(filepath.Join(append(parts, name+"-*.dist-info")...))
	if len(files) != 1 {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(files[0]), name+"-"), ".dist-info")
}

// mflux controls which MLX builds work. Only accept the bounded Darwin
// requirement used by supported mflux releases, then let uv verify the
// entire dependency graph before the worker test.
var mlxRange = regexp.MustCompile(`^mlx<([0-9.]+),>=([0-9.]+); sys_platform == "darwin"$`)

func (u *Update) selectMLX(current, installedMLX string, mflux, mlx project) error {
	v := mflux.Info.Version
	if !strings.HasPrefix(v, "0.") {
		u.Note = "mflux " + v + " needs a newer worker."
		return nil
	}
	valid := false
	for _, f := range mflux.URLs {
		if !f.Yanked && f.Filename == "mflux-"+v+"-py3-none-any.whl" {
			valid = true
		}
	}
	if !valid {
		return errors.New("no stable mflux wheel")
	}
	var high, low string
	for _, req := range mflux.Info.Requires {
		if m := mlxRange.FindStringSubmatch(req); m != nil {
			high, low = m[1], m[2]
		}
	}
	if !stableVersion.MatchString(high) || !stableVersion.MatchString(low) {
		return errors.New("unknown mflux compatibility range")
	}
	best := ""
	for version, files := range mlx.Releases {
		if !stableVersion.MatchString(version) || versionLess(version, low) || !versionLess(version, high) || !versionLess(best, version) {
			continue
		}
		for _, f := range files {
			if !f.Yanked && strings.Contains(f.Filename, "-cp312-cp312-macosx_") && strings.HasSuffix(f.Filename, "_arm64.whl") {
				best = version
				break
			}
		}
	}
	if best == "" {
		return errors.New("no matching Apple Silicon MLX release")
	}
	if versionLess(best, mlx.Info.Version) {
		u.Note = fmt.Sprintf("mflux %s requires MLX below %s.", v, high)
	}
	if stableVersion.MatchString(installedMLX) && versionLess(best, installedMLX) {
		return nil
	}
	if versionLess(current, v) || stableVersion.MatchString(installedMLX) && versionLess(installedMLX, best) {
		u.pythonVersion, u.mlx = v, best
		u.Version = "mflux " + v + " · MLX " + best
	}
	return nil
}
