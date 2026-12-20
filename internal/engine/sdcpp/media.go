package sdcpp

/*
#include <stdlib.h>
#include "stable-diffusion.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"crucible/internal/engine"
)

// The setters copy the media arrays. Keep the underlying tensors alive
// until generation finishes, just like the keyframes and image references.
func (g *generation) addMedia(ctx context.Context, p engine.Params) error {
	if len(p.RefVideos) > 0 {
		videos := make([]C.sd_video_t, len(p.RefVideos))
		for i, path := range p.RefVideos {
			info, err := probeVideo(ctx, path)
			if err != nil {
				return fmt.Errorf("reference video %d: %w", i+1, err)
			}
			pixels, err := decodeFrames(ctx, path, info, p.VideoFrames)
			if err != nil {
				return fmt.Errorf("reference video %d: %w", i+1, err)
			}
			count := len(pixels) / (info.width * info.height * 3)
			t, err := g.mediaTensor(C.SD_TENSOR_U8, pixels, 3, info.width, info.height, count)
			if err != nil {
				return err
			}
			videos[i].data = t
			videos[i].fps = engine.H3FPS
			if i < len(p.RefVideoAudio) || info.hasAudio {
				if i < len(p.RefVideoAudio) {
					path = p.RefVideoAudio[i]
				}
				videos[i].audio, err = g.audioTensor(ctx, path, count)
				if err != nil {
					return fmt.Errorf("soundtrack %d: %w", i+1, err)
				}
			}
		}
		k := C.CString("ref_videos")
		defer C.free(unsafe.Pointer(k))
		g.fail("ref_videos", C.sd_opt_set_videos(g.p, k, &videos[0], C.size_t(len(videos))))
		if g.err != nil {
			return g.err
		}
	}
	if len(p.RefAudios) > 0 {
		audios := make([]C.sd_audio_t, len(p.RefAudios))
		for i, path := range p.RefAudios {
			a, err := g.audioTensor(ctx, path, p.VideoFrames)
			if err != nil {
				return fmt.Errorf("audio reference %d: %w", i+1, err)
			}
			audios[i] = a
		}
		k := C.CString("ref_audios")
		defer C.free(unsafe.Pointer(k))
		g.fail("ref_audios", C.sd_opt_set_audios(g.p, k, &audios[0], C.size_t(len(audios))))
	}
	return g.err
}

func (g *generation) audioTensor(ctx context.Context, path string, frames int) (C.sd_audio_t, error) {
	pcm, err := decodeAudio(ctx, path, frames)
	if err != nil {
		return C.sd_audio_t{}, err
	}
	t, err := g.mediaTensor(C.SD_TENSOR_F32, pcm, 2, len(pcm)/8)
	return C.sd_audio_t{data: t, sample_rate: audioRate}, err
}

func (g *generation) mediaTensor(kind C.sd_tensor_type_t, data []byte, dims ...int) (*C.sd_tensor_t, error) {
	shape := make([]C.int64_t, len(dims))
	for i, n := range dims {
		shape[i] = C.int64_t(n)
	}
	t := C.sd_tensor_create(kind, C.size_t(len(shape)), &shape[0], unsafe.Pointer(&data[0]), C.size_t(len(data)))
	if t == nil {
		return nil, errors.New(lastError())
	}
	g.owned = append(g.owned, t)
	return t, nil
}
