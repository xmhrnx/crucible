package engine

import (
	"errors"
	"fmt"
)

// Defaults for short clips.
const (
	DefaultVideoFrames = 33
	DefaultFPS         = 16
)

// ValidateVideo checks the temporal and spatial strides before allocating frames.
func (p Params) ValidateVideo(c Capability) error {
	stride := c.MultipleOf
	switch {
	case p.VideoFrames < 5 || p.VideoFrames > 161 || (p.VideoFrames-1)%4 != 0:
		return errors.New("video needs 4n + 1 frames between 5 and 161")
	case p.FPS < 1 || p.FPS > 60:
		return errors.New("video fps must be between 1 and 60")
	case p.Width < 32 || p.Height < 32 || p.Width > 4096 || p.Height > 4096 || stride <= 0 || p.Width%stride != 0 || p.Height%stride != 0:
		return fmt.Errorf("%s video dimensions must be multiples of %d between 32 and 4096", c.Label, stride)
	case p.BatchCount > 1 || p.NeedsProgram() || p.Hires != nil:
		return errors.New("video jobs produce one clip and do not support image passes or separate LoRA clip strengths")
	}
	return nil
}
