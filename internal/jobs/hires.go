package jobs

import (
	"fmt"
	"strings"

	"crucible/internal/engine"
)

// setHires sets one highres-pass bind.
func setHires(p *engine.Params, name string, v any, f float64, isNum bool) error {
	if p.Hires == nil {
		p.Hires = &engine.Hires{}
	}
	h := p.Hires
	if name != "hires" && name != "hires_upscaler" && name != "hires_sigmas" && !isNum {
		return fmt.Errorf("expected a number, got %v", v)
	}
	switch name {
	case "hires":
		on, ok := v.(bool)
		if !ok {
			return fmt.Errorf("expected true or false, got %v", v)
		}
		h.Enabled = on
	case "hires_upscaler":
		h.Upscaler = fmt.Sprint(v)
	case "hires_scale":
		h.Scale = f
	case "hires_steps":
		h.Steps = int(f)
	case "hires_strength":
		h.Strength = f
	case "hires_sigmas":
		sig, err := engine.ParseSigmas(sigmaText(v))
		h.Sigmas = sig
		return err
	}
	return nil
}

// sigmaText reads a schedule given as text or, in fixed values, as a JSON
// array of numbers.
func sigmaText(v any) string {
	if v == nil {
		return ""
	}
	list, ok := v.([]any)
	if !ok {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	parts := make([]string, len(list))
	for i, x := range list {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, ",")
}
