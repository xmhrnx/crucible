package worker

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

// CacheExecutable materializes the signed worker embedded in a macOS app.
// Each build has its own path so an update cannot replace another version's
// executable. Verify cached bytes before reuse and never write in place.
func CacheExecutable(dir string, image []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	sum := sha256.Sum256(image)
	path := filepath.Join(dir, fmt.Sprintf("sdcpp-%x", sum))
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() &&
		info.Mode().Perm() == 0o700 && info.Size() == int64(len(image)) {
		if data, err := os.ReadFile(path); err == nil && bytes.Equal(data, image) {
			return path, nil
		}
	}
	f, err := os.CreateTemp(dir, ".worker-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(image)
	if err == nil {
		err = f.Chmod(0o700)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return path, os.Rename(f.Name(), path)
}
