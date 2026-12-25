package mobile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"crucible/examples"
	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// replaced holds the SHA-256 of starters earlier versions wrote. A file that
// still matches one was never edited, so an update may replace it.
var replaced = map[string]bool{
	"408ce22b6d2067ac9255517757f64691ee77a48868cb5c1bb98f4575a5281481": true, // sd1.json
	"301bf9a124f12b0c9d737c69cf1b1b2fff17a5e5c35a112a8ab076d5d51d7b04": true, // sd1.json
	"91d9808ba0ef1a048f6230737c41563201c0f2715962808a72ffa45ade362a0f": true, // sdxl.json
}

// seed writes the bundled starters that are missing from dir and updates
// unedited ones from earlier versions.
func seed(dir, models string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	files, err := fs.ReadDir(examples.Mobile, "mobile")
	if err != nil {
		return err
	}
	for _, f := range files {
		data, err := starter(f.Name())
		if err != nil {
			return err
		}
		path := filepath.Join(dir, f.Name())
		old, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case !replaced[digest(old)]:
			continue
		default:
			if data, err = keepWeights(old, data, models); err != nil {
				return fmt.Errorf("updating %s: %w", f.Name(), err)
			}
		}
		if err := manifest.WriteAtomic(path, data); err != nil {
			return err
		}
	}
	return nil
}

func starter(name string) ([]byte, error) { return examples.Mobile.ReadFile("mobile/" + name) }

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// keepWeights points the updated starter at the old one's checkpoint if
// that is already on the device, finished or partly downloaded, rather than
// asking for gigabytes again.
func keepWeights(old, updated []byte, models string) ([]byte, error) {
	was, err := manifest.Parse(old)
	if err != nil {
		return nil, err
	}
	now, err := manifest.Parse(updated)
	if err != nil {
		return nil, err
	}
	before, after := was.Components.Model, now.Components.Model
	if before == nil || after == nil || before.Download.FileName() == after.Download.FileName() {
		return updated, nil
	}
	file := filepath.Join(models, "checkpoints", before.Download.FileName())
	if !exists(file) && !exists(file+".part") {
		return updated, nil
	}
	now.Components.Model = before
	if was.EngineOptions != nil {
		if now.EngineOptions == nil {
			now.EngineOptions = &engine.Options{}
		}
		now.EngineOptions.WeightType = was.EngineOptions.WeightType
	}
	now.Description = was.Description
	return manifest.Encode(now)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// tinyDecoder is the small image decoder the starter for arch uses.
func tinyDecoder(arch string) (*manifest.Component, error) {
	data, err := starter(arch + ".json")
	if err != nil {
		return nil, err
	}
	m, err := manifest.Parse(data)
	if err != nil {
		return nil, err
	}
	return m.Components.PreviewDecoder, nil
}
