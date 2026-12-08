package sdcpp

/*
#include <stdlib.h>
#include "stable-diffusion.h"
#include "bridge.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"crucible/internal/detector"
	"crucible/internal/engine"
	"crucible/internal/engine/dglprog"
)

// programMarker starts the debug log line in which sd.cpp prints the DGL
// program it is about to run for a generation request.
const programMarker = "Executing DGL program:\n"

// generateProgram runs a job whose passes the generation call can't
// express (stages, detailers, a separate LoRA text-encoder strength).
// sd.cpp renders the program for the request as usual; it is taken from
// the log and the run cancelled before any work, extended with the passes
// and run on the context's own DGL context, which shares the loaded models.
func (b *Backend) generateProgram(ctx context.Context, o *opt, p engine.Params, in hostInputs, cb engine.Callbacks) ([]*imageRGBA, error) {
	for i, d := range p.Detailers {
		if !d.Enabled {
			continue
		}
		file, converted, err := detector.Prepare(d.Detector)
		if err != nil {
			return nil, fmt.Errorf("detailer %d: %w", i+1, err)
		}
		if converted && cb.Log != nil {
			cb.Log(2, "converted "+d.Detector+" for stable-diffusion.cpp: "+file)
		}
		p.Detailers[i].Detector = file
	}
	src, err := b.captureProgram(o, cb)
	if err != nil {
		return nil, err
	}
	base, err := dglprog.Parse(src)
	if err != nil {
		return nil, err
	}
	seed, err := strconv.ParseInt(base.Var("seed"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("the generated program has no seed: %w", err)
	}
	count := max(p.BatchCount, 1)
	var out []*imageRGBA
	for i := range count {
		prog, _ := dglprog.Parse(src)
		if err := prog.SetVar("seed", strconv.FormatInt(seed+int64(i), 10)); err != nil {
			return nil, err
		}
		prog.ApplyClipStrengths(p.LoRAs)
		if len(p.Stages) > 0 {
			if err := prog.ApplyStages(p.Stages); err != nil {
				return nil, err
			}
		}
		if err := prog.ApplyDetailers(p.Detailers, p); err != nil {
			return nil, err
		}
		img, err := b.runProgram(ctx, prog, in)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// captureProgram starts the generation with batch_count 1 and stops it as
// soon as sd.cpp logs the program, before it runs.
func (b *Backend) captureProgram(o *opt, cb engine.Callbacks) (string, error) {
	o.int("batch_count", 1)
	if o.err != nil {
		return "", o.err
	}
	var mu sync.Mutex
	var src string
	prev := getHooks()
	h := prev
	h.log = func(level int, msg string) {
		if rest, ok := strings.CutPrefix(msg, programMarker); ok {
			if cut := strings.LastIndex(rest, " --- "); cut >= 0 {
				rest = rest[:cut]
			}
			mu.Lock()
			src = rest
			mu.Unlock()
			C.sd_cancel_generation(b.ctx, C.SD_CANCEL_ALL)
			return
		}
		if prev.log != nil {
			prev.log(level, msg)
		}
	}
	setHooks(h)
	defer setHooks(prev)
	C.sd_cancel_generation(b.ctx, C.SD_CANCEL_RESET)
	var res *C.sd_result_t
	st := C.sd_generate_image(b.ctx, o.p, &res)
	if res != nil {
		C.sd_result_free(res)
	}
	C.sd_cancel_generation(b.ctx, C.SD_CANCEL_RESET)
	mu.Lock()
	defer mu.Unlock()
	if src == "" {
		if err := statusErr("generate", st); err != nil && !errors.Is(err, errCancelled) {
			return "", err
		}
		return "", errors.New("stable-diffusion.cpp didn't report its generation program")
	}
	return src, nil
}

// runProgram runs a program on the context's DGL context and returns its
// image.
func (b *Backend) runProgram(ctx context.Context, prog *dglprog.Program, in hostInputs) (*imageRGBA, error) {
	dgl := C.sd_ctx_get_dgl_ctx(b.ctx)
	if dgl == nil {
		return nil, errors.New("stable-diffusion.cpp has no DGL context")
	}
	C.crucible_install_dgl_callbacks(dgl)
	names := prog.Inputs()
	var inputs *C.sd_dgl_tensor_input_t
	if len(names) > 0 {
		inputs = (*C.sd_dgl_tensor_input_t)(C.calloc(C.size_t(len(names)), C.size_t(unsafe.Sizeof(C.sd_dgl_tensor_input_t{}))))
		defer C.free(unsafe.Pointer(inputs))
	}
	arr := unsafe.Slice(inputs, len(names))
	for i, n := range names {
		t, err := in.tensor(n)
		if err != nil {
			return nil, err
		}
		cn := C.CString(n)
		defer C.free(unsafe.Pointer(cn))
		arr[i].name, arr[i].tensor = cn, t
	}
	src := C.CString(prog.String())
	defer C.free(unsafe.Pointer(src))
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			C.sd_dgl_ctx_cancel(dgl)
		case <-done:
		}
	}()
	var res *C.sd_dgl_result_t
	st := C.sd_dgl_run(dgl, src, inputs, C.size_t(len(names)), &res)
	if err := statusErr("run", st); err != nil {
		if errors.Is(err, errCancelled) || ctx.Err() != nil {
			return nil, engine.ErrCanceled
		}
		return nil, err
	}
	defer C.sd_dgl_result_free(res)
	field := C.CString("image")
	defer C.free(unsafe.Pointer(field))
	t := C.sd_dgl_value_tensor(C.sd_dgl_value_field(C.sd_dgl_result_root(res), field))
	if t == nil {
		return nil, errors.New("the program returned no image")
	}
	img := tensorToRGBA((*C.sd_tensor_t)(unsafe.Pointer(t)))
	if img == nil {
		return nil, errors.New("the program's image isn't 8-bit pixels")
	}
	return img, nil
}

// tensor is the host tensor bound to a program input name.
func (in hostInputs) tensor(name string) (*C.sd_tensor_t, error) {
	switch {
	case name == "input_image" && in.init != nil:
		return in.init, nil
	case name == "input_mask" && in.mask != nil:
		return in.mask, nil
	case strings.HasPrefix(name, "reference_"):
		if n, err := strconv.Atoi(strings.TrimPrefix(name, "reference_")); err == nil && n >= 0 && n < len(in.refs) {
			return in.refs[n], nil
		}
	}
	return nil, fmt.Errorf("the generated program needs an input %q this job doesn't have", name)
}
