package editor

import "github.com/xmhrnx/giode/v2"

// Keep the expanded state attached to its input across structural edits.
func (d *Draft) moveInput(from, slot int) {
	if giode.MoveItem(d.M.Inputs, from, slot) != from {
		giode.MoveItem(d.openInputs(), from, slot)
		d.Structural()
	}
}

func (d *Draft) moveLoRA(from, slot int) {
	if giode.MoveItem(d.M.Components.LoRAs, from, slot) != from {
		d.Structural()
	}
}

func (d *Draft) movePreset(from, slot int) {
	if giode.MoveItem(d.M.Presets, from, slot) != from {
		d.Structural()
	}
}
