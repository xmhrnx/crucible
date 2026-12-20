package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"crucible/internal/enginedir"
)

// Update is the exact release checked for a particular installation. The
// update button never re-resolves "latest" at download time.
type Update struct {
	Installed          string
	Detail             string
	External           bool
	Version            string
	Note               string
	engine, dir        string
	tag, backend       string
	assets             []asset
	pythonVersion, mlx string
}

func CheckUpdate(ctx context.Context, engine string) (Update, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dir := enginedir.Active(engine)
	u := Update{engine: engine, dir: dir, Installed: versionAt(engine, dir)}
	if os.Getenv("CRUCIBLE_"+strings.ToUpper(engine)+"_DIR") != "" {
		u.External = true
		u.Note = "Using a custom engine folder. Manage updates there."
		return u, nil
	}
	if u.Installed == "" {
		return u, nil
	}
	var err error
	switch engine {
	case "sdcpp":
		u.Detail = enginedir.ReadInfo(dir, "backend")
		err = u.checkSD(ctx)
	case "torch", "mlx":
		if engine == "mlx" {
			if v := packageVersion(dir, "mlx"); stableVersion.MatchString(v) {
				u.Detail = "MLX " + v
			}
		}
		err = u.checkPython(ctx)
	default:
		err = errors.New("unknown engine")
	}
	return u, err
}

func (u Update) Apply(ctx context.Context, p *Progress) error {
	if u.Version == "" || u.dir != enginedir.Active(u.engine) || u.Installed != versionAt(u.engine, u.dir) {
		return errors.New("engine changed, check for updates again")
	}
	switch u.engine {
	case "sdcpp":
		return installSDRelease(ctx, u.tag, u.backend, u.assets, p)
	case "torch":
		return installTorch(ctx, u.pythonVersion, u.dir, p)
	case "mlx":
		return installMLX(ctx, u.pythonVersion, u.mlx, p)
	}
	return errors.New("unknown engine")
}

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Crucible-Engine-Updater")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %s", req.URL.Host, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("release metadata exceeds size limit")
	}
	return data, err
}

func metadata(ctx context.Context, url string, v any) error {
	data, err := fetch(ctx, url, 4<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
