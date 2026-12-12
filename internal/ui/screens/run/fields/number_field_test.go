package fields

import "testing"

func TestVideoFrameSlider(t *testing.T) {
	f := numberField{min: 5, max: 161, step: 4}
	for frames := 5.; frames <= 161; frames += 4 {
		if got := f.sliderValue(f.frac(frames)); got != frames {
			t.Errorf("slider for %g frames returned %g", frames, got)
		}
	}
}
