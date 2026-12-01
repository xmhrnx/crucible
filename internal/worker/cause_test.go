package worker

import "testing"

func TestCauseRe(t *testing.T) {
	for _, l := range []string{
		"/x/ggml-metal-device.m:1041: GGML_ASSERT([rsets->data count] == 0) failed",
		"libc++abi: terminating due to uncaught exception of type std::bad_alloc",
		"SIGABRT: abort",
		"Exception 0xc0000005 0x0 0x0 0x7ff8097cb550",
	} {
		if !causeRe.MatchString(l) {
			t.Errorf("missed %q", l)
		}
	}
	for _, l := range []string{"goroutine 27 gp=0x1 m=11 [syscall]:", "r0      0x0", "\truntime.goexit({})"} {
		if causeRe.MatchString(l) {
			t.Errorf("matched %q", l)
		}
	}
}

func TestHint(t *testing.T) {
	line := `[stderr] D:\a\stable-diffusion.cpp\stable-diffusion.cpp\src\model/common/ggml_block.hpp:99: GGML_ASSERT(weight_storage->second.ne[0] == in_features / 2 && weight_storage->second.ne[1] == out_features) failed`
	if Hint([]string{line}) == "" {
		t.Fatal("no hint for a layer shape mismatch")
	}
	if Hint([]string{"GGML_ASSERT(x) failed"}) != "" {
		t.Fatal("hint for an unknown assert")
	}
}
