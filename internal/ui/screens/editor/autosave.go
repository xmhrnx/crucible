package editor

import (
	"errors"
	"fmt"
	"os"
	"time"

	"crucible/internal/manifest"
)

const saveDelay = 450 * time.Millisecond

// Only the UI goroutine reads drafts or writes files. Invalidate already
// posted callbacks too, since Stop can race with a timer expiring.
func (d *Draft) cancelSave() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.change++
}

func (d *Draft) changed() {
	d.cancelSave()
	d.saveErr = nil
	if d.onEdit != nil && d.Dirty() && d.ParseErr == nil {
		d.onEdit(d)
	}
}

func (sc *Screen) schedule(d *Draft) {
	change := d.change
	post := sc.post
	d.timer = time.AfterFunc(saveDelay, func() {
		post(func() {
			if change == d.change && sc.drafts[d.Path] == d {
				sc.s.Error(sc.save(d))
			}
		})
	})
}

func (sc *Screen) save(d *Draft) error {
	if d == nil || !d.Dirty() {
		return nil
	}
	d.cancelSave()
	if d.ParseErr != nil {
		return d.ParseErr
	}
	d.saveErr = d.Save()
	if d.saveErr == nil {
		sc.s.ManifestSaved(d.Path)
	}
	return d.saveErr
}

// Flush commits complete edits before navigation or shutdown. A temporary
// JSON syntax error must never replace the last readable file.
func (sc *Screen) Flush() error {
	var errs []error
	for _, d := range sc.drafts {
		if d.Dirty() && d.ParseErr == nil {
			if err := sc.save(d); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// Save preserves raw formatting and refuses to overwrite external edits,
// including files removed or renamed while a save was pending.
func (d *Draft) Save() error {
	if d.ParseErr != nil {
		return fmt.Errorf("fix the JSON first: %w", d.ParseErr)
	}
	raw, err := os.ReadFile(d.Path)
	if err != nil {
		return err
	}
	if string(raw) != d.Saved && string(raw) != d.JSON {
		return fmt.Errorf("%s changed on disk. Copy your edits before reverting to the disk version", d.Path)
	}
	if err := manifest.WriteAtomic(d.Path, []byte(d.JSON)); err != nil {
		return err
	}
	d.rememberSaved()
	return nil
}
