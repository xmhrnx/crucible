package mobile

import (
	"os"
	"path/filepath"

	"crucible/examples"
)

func seed(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, name := range []string{"sd1.json", "sdxl.json"} {
		data, err := examples.Mobile.ReadFile("mobile/" + name)
		if err != nil {
			return err
		}
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if err := os.WriteFile(path, data, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}
