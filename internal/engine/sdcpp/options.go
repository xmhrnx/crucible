package sdcpp

/*
#include <stdlib.h>
#include "stable-diffusion.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// opt wraps an sd_opt_t and collects the first setter error, so callers
// can set many keys and check once.
type opt struct {
	p   *C.sd_opt_t
	err error
}

func (o *opt) fail(key string, st C.sd_status_t) {
	if st != C.SD_STATUS_OK && o.err == nil {
		o.err = fmt.Errorf("%s: %s", key, lastError())
	}
}

func (o *opt) str(key, v string) {
	k, cv := C.CString(key), C.CString(v)
	defer C.free(unsafe.Pointer(k))
	defer C.free(unsafe.Pointer(cv))
	o.fail(key, C.sd_opt_set_string(o.p, k, cv))
}

func (o *opt) int(key string, v int64) {
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	o.fail(key, C.sd_opt_set_int(o.p, k, C.int64_t(v)))
}

func (o *opt) float(key string, v float64) {
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	o.fail(key, C.sd_opt_set_float(o.p, k, C.double(v)))
}

func (o *opt) bool(key string, v bool) {
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	o.fail(key, C.sd_opt_set_bool(o.p, k, C.bool(v)))
}

func (o *opt) floats(key string, v []float32) {
	if len(v) == 0 {
		return
	}
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	buf := (*C.float)(C.malloc(C.size_t(len(v)) * C.size_t(unsafe.Sizeof(C.float(0)))))
	defer C.free(unsafe.Pointer(buf))
	arr := unsafe.Slice(buf, len(v))
	for i, f := range v {
		arr[i] = C.float(f)
	}
	o.fail(key, C.sd_opt_set_floats(o.p, k, buf, C.size_t(len(v))))
}

func (o *opt) tensor(key string, t *C.sd_tensor_t) {
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	o.fail(key, C.sd_opt_set_tensor(o.p, k, t))
}

// tensors sets a tensor list; the option retains the tensors.
func (o *opt) tensors(key string, ts []*C.sd_tensor_t) {
	if len(ts) == 0 {
		return
	}
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	arr := (**C.sd_tensor_t)(C.malloc(C.size_t(len(ts)) * C.size_t(unsafe.Sizeof(uintptr(0)))))
	defer C.free(unsafe.Pointer(arr))
	copy(unsafe.Slice(arr, len(ts)), ts)
	o.fail(key, C.sd_opt_set_tensors(o.p, k, (**C.sd_tensor_t)(unsafe.Pointer(arr)), C.size_t(len(ts))))
}

// lora is one LoRA path with its strength.
type lora struct {
	path     string
	strength float32
}

func (o *opt) loras(key string, ls []lora) {
	if len(ls) == 0 {
		return
	}
	k := C.CString(key)
	defer C.free(unsafe.Pointer(k))
	arr := (*C.sd_lora_t)(C.malloc(C.size_t(len(ls)) * C.size_t(unsafe.Sizeof(C.sd_lora_t{}))))
	defer C.free(unsafe.Pointer(arr))
	items := unsafe.Slice(arr, len(ls))
	for i, l := range ls {
		p := C.CString(l.path)
		defer C.free(unsafe.Pointer(p))
		items[i] = C.sd_lora_t{is_high_noise: false, multiplier: C.float(l.strength), path: p}
	}
	o.fail(key, C.sd_opt_set_loras(o.p, k, arr, C.size_t(len(ls))))
}

func (o *opt) free() {
	if o.p != nil {
		C.sd_opt_free(o.p)
		o.p = nil
	}
}

func lastError() string {
	if s := C.sd_get_last_error(); s != nil {
		if msg := C.GoString(s); msg != "" {
			return msg
		}
	}
	return "unknown error"
}

func statusErr(what string, st C.sd_status_t) error {
	if st == C.SD_STATUS_OK {
		return nil
	}
	if st == C.SD_STATUS_CANCELLED {
		return errCancelled
	}
	return fmt.Errorf("%s: %s", what, lastError())
}

var errCancelled = errors.New("cancelled")
