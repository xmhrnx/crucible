package worker

import "testing"

func TestCauseRe(t *testing.T) {
	for _, l := range []string{
		"/x/ggml-metal-device.m:1041: GGML_ASSERT([rsets->data count] == 0) failed",
		"libc++abi: terminating due to uncaught exception of type std::bad_alloc",
		"SIGABRT: abort",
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
