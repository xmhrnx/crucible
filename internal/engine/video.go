package engine

import (
	"errors"
	"fmt"
	"io"
)

// Soundtrack is interleaved stereo float32 PCM, valid for the duration
// of the video callback, like the RGB frame stream.
type Soundtrack struct {
	Rate int
	PCM  io.Reader
}

// Defaults for short clips.
const (
	DefaultVideoFrames = 33
	DefaultFPS         = 16
)

// ValidateVideo checks the temporal and spatial strides before allocating frames.
func (p Params) ValidateVideo(c Capability) error {
	stride := c.MultipleOf
	switch {
	case c.Audio && p.FlowShift < 0:
		return errors.New("MiniMax H3 requires a positive flow shift")
	case c.Audio && (p.VideoFrames < 5 || p.VideoFrames > 158 || (p.VideoFrames-5)%17 != 0 || p.FPS != H3FPS):
		return errors.New("MiniMax H3 needs 17n + 5 frames (5–158) at 24 fps")
	case !c.Audio && (p.VideoFrames < 5 || p.VideoFrames > 161 || (p.VideoFrames-1)%4 != 0):
		return errors.New("video needs 4n + 1 frames between 5 and 161")
	case p.FPS < 1 || p.FPS > 60:
		return errors.New("video fps must be between 1 and 60")
	case p.Width < 32 || p.Height < 32 || p.Width > 4096 || p.Height > 4096 || stride <= 0 || p.Width%stride != 0 || p.Height%stride != 0:
		return fmt.Errorf("%s video dimensions must be multiples of %d between 32 and 4096", c.Label, stride)
	case p.BatchCount > 1 || p.NeedsProgram() || p.Hires != nil:
		return errors.New("video jobs produce one clip and do not support image passes or separate LoRA clip strengths")
	}
	if p.EndImage != "" && (p.InitImage == "" || !c.HasBind("end_image")) {
		return errors.New("a last frame requires a first frame and a keyframe model")
	}
	if len(p.RefVideoAudio) > len(p.RefVideos) {
		return errors.New("add a reference video for each replacement soundtrack")
	}
	if len(p.RefImages)+len(p.RefVideos)+len(p.RefAudios) > 0 && !c.HasBind("ref_videos") {
		return errors.New("media references require MiniMax H3 Ref2VA")
	}
	if p.InitImage != "" && !c.HasBind("init_image") {
		return errors.New("this model does not take keyframes")
	}
	return nil
}
