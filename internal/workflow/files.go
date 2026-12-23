package workflow

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"crucible/internal/jobs"
)

var validID = regexp.MustCompile("^[a-zA-Z0-9_-]{8,64}$")

func List(dir string) ([]Document, error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var docs []Document
	var issues []error
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || !validID.MatchString(id) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		var doc Document
		if err == nil {
			err = json.Unmarshal(data, &doc)
		}
		if err != nil || doc.ID != id || doc.Name == "" {
			issues = append(issues, fmt.Errorf("could not load workflow %s", file.Name()))
			continue
		}
		docs = append(docs, doc)
	}
	slices.SortFunc(docs, func(a, b Document) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return docs, errors.Join(issues...)
}

// Save commits the document after its inputs. File names are opaque IDs,
// and prompts and local paths are private to the current user.
func Save(dir string, d Document) error {
	if !validID.MatchString(d.ID) || strings.TrimSpace(d.Name) == "" {
		return errors.New("enter a workflow name")
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".workflow-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, d.ID+".json"))
}

func Delete(dir, id string) error {
	if !validID.MatchString(id) {
		return errors.New("invalid workflow ID")
	}
	if err := os.Remove(filepath.Join(dir, id+".json")); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(dir, id))
}

// Keep files picked on mobile and pasted images across session cleanup.
// Regular files stay in place. Work only on the snapshot, off the UI thread.
func PinInputs(dir, id, temp string, values jobs.Values, masks []string) error {
	if !validID.MatchString(id) {
		return errors.New("invalid workflow ID")
	}
	if temp == "" {
		return nil
	}
	pinned := map[string]string{}
	pin := func(path string) (string, error) {
		if saved, ok := pinned[path]; ok {
			return saved, nil
		}
		rel, err := filepath.Rel(temp, path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return path, nil
		}
		folder := filepath.Join(dir, id, rand.Text())
		if err = os.MkdirAll(folder, 0700); err != nil {
			return "", err
		}
		to := filepath.Join(folder, filepath.Base(path))
		pinned[path] = to
		if os.Link(path, to) == nil {
			return to, nil
		}
		src, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer src.Close()
		out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, src)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		return to, err
	}
	for key, val := range values {
		switch v := val.(type) {
		case string:
			if slices.Contains(masks, key) {
				p, err := pin(v)
				if err != nil {
					return err
				}
				values[key] = p
			}
		case jobs.ImageValue:
			for i, old := range v.Paths {
				p, err := pin(old)
				if err != nil {
					return err
				}
				if override, ok := v.PerImage[old]; ok && p != old {
					delete(v.PerImage, old)
					v.PerImage[p] = override
				}
				v.Paths[i] = p
			}
		case []jobs.LoRAValue:
			for i, l := range v {
				p, err := pin(l.Path)
				if err != nil {
					return err
				}
				v[i].Path = p
			}
		}
	}
	return nil
}
