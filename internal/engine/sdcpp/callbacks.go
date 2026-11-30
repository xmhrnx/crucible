package sdcpp

/*
#include "bridge.h"
*/
import "C"

import (
	"image"
	"strings"
	"sync"
)

// hooks receive sd.cpp's callbacks. sd.cpp's log, step and preview
// callbacks are process-wide; the worker runs one operation at a time, so
// one set of hooks is enough.
type hooks struct {
	log     func(level int, msg string)
	stage   func(stage, detail, unit string, done, total int64)
	preview func(img *image.RGBA)
}

var (
	hooksMu sync.Mutex
	current hooks
)

func setHooks(h hooks) {
	hooksMu.Lock()
	current = h
	hooksMu.Unlock()
}

func getHooks() hooks {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	return current
}

//export goLog
func goLog(level C.int, text *C.char) {
	if h := getHooks(); h.log != nil {
		h.log(int(level), strings.TrimRight(C.GoString(text), "\n"))
	}
}

//export goProgress
func goProgress(stage, detail, unit *C.char, done, total C.longlong) {
	if h := getHooks(); h.stage != nil {
		h.stage(cstr(stage), cstr(detail), cstr(unit), int64(done), int64(total))
	}
}

//export goPreview
func goPreview(step C.int, frame *C.sd_tensor_t) {
	h := getHooks()
	if h.preview == nil || frame == nil {
		return
	}
	if img := tensorToRGBA(frame); img != nil {
		h.preview(img)
	}
}

func cstr(s *C.char) string {
	if s == nil {
		return ""
	}
	return C.GoString(s)
}
