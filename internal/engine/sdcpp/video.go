package sdcpp

/*
#include "stable-diffusion.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"unsafe"

	"crucible/internal/engine"
)

// encodeVideo streams the engine's original RGB frames. sd_result_get_video
// would allocate another contiguous copy of the entire clip.
func encodeVideo(res *C.sd_result_t, p engine.Params, withAudio bool, cb engine.Callbacks) error {
	count := int(C.sd_result_get_image_count(res))
	fps := int(C.sd_result_get_fps(res))
	if count != p.VideoFrames || fps < 1 {
		return fmt.Errorf("invalid video result: %d frames at %d fps, expected %d frames", count, fps, p.VideoFrames)
	}
	frames := make([]io.Reader, count)
	size := p.Width * p.Height * 3
	for i := range frames {
		t := C.sd_result_get_image(res, C.size_t(i))
		if t == nil || C.sd_tensor_type(t) != C.SD_TENSOR_U8 || C.sd_tensor_rank(t) != 3 ||
			C.sd_tensor_dim(t, 0) != 3 || int(C.sd_tensor_dim(t, 1)) != p.Width ||
			int(C.sd_tensor_dim(t, 2)) != p.Height || int(C.sd_tensor_byte_size(t)) != size {
			return fmt.Errorf("video frame %d is not RGB24 at %dx%d", i, p.Width, p.Height)
		}
		data := C.sd_tensor_data(t)
		if data == nil {
			return fmt.Errorf("video frame %d has no pixels", i)
		}
		frames[i] = bytes.NewReader(unsafe.Slice((*byte)(data), size))
	}
	var audio *engine.Soundtrack
	if withAudio {
		a := C.sd_result_get_audio(res)
		if a == nil || a.data == nil || a.sample_rate == 0 || fps != p.FPS {
			return errors.New("missing soundtrack or incorrect frame rate, check the MiniMax H3 audio VAE")
		}
		t := a.data
		n := int(C.sd_tensor_byte_size(t))
		if C.sd_tensor_type(t) != C.SD_TENSOR_F32 || C.sd_tensor_rank(t) != 2 || C.sd_tensor_dim(t, 0) != 2 ||
			n <= 0 || int(C.sd_tensor_dim(t, 1))*8 != n || C.sd_tensor_data(t) == nil {
			return errors.New("invalid stereo audio tensor")
		}
		audio = &engine.Soundtrack{Rate: int(a.sample_rate), PCM: bytes.NewReader(unsafe.Slice((*byte)(C.sd_tensor_data(t)), n))}
	}
	return cb.Video(fps, io.MultiReader(frames...), audio)
}
