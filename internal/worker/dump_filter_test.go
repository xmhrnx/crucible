package worker

import (
	"strings"
	"testing"
)

func TestDumpFilter(t *testing.T) {
	in := `SIGSEGV: segmentation violation
PC=0x1 m=11 sigcode=2
signal arrived during cgo execution

goroutine 62 gp=0x1 m=11 [syscall]:
runtime.cgocall(0x1, 0x2)
	/usr/local/go/src/runtime/cgocall.go:167 +0x44
crucible/internal/engine/sdcpp.(*Backend).Generate(_, {_, _})
	/x/backend.go:306 +0x608

goroutine 1 gp=0x1 m=0 [syscall, locked to thread]:
syscall.syscalln(0x1, {0x2, 0x3, 0x3})
	/usr/local/go/src/runtime/sys_darwin.go:27 +0x20

goroutine 2 gp=0x1 m=nil [force gc (idle)]:
runtime.gopark(0x0?, 0x0?)
	/usr/local/go/src/runtime/proc.go:474 +0xb8
created by runtime.init.7 in goroutine 1
	/usr/local/go/src/runtime/proc.go:375 +0x24

r0      0x7f71c4000
lr      0x13c15aa6c
fault   0x5ecef009f3d7362f
ggml-metal-device.m:1041: GGML_ASSERT([rsets->data count] == 0) failed
panic during panic
SIGABRT: abort
goroutine 0 gp=0x1 m=11 [idle]:
runtime.exit(0x2)
goroutine 62 gp=0x1 m=11 [syscall]:
runtime.cgocall(0x1, 0x2)`
	var out []string
	f := &dumpFilter{}
	for l := range strings.SplitSeq(in, "\n") {
		out = append(out, f.feed(l)...)
	}
	got := strings.Join(out, "\n")
	for _, want := range []string{"SIGSEGV", "goroutine 62", "backend.go:306", "… 2 more goroutines omitted", "GGML_ASSERT", "SIGABRT", "goroutine 0"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, bad := range []string{"goroutine 1 gp", "force gc", "r0 ", "fault "} {
		if strings.Contains(got, bad) {
			t.Errorf("kept %q in:\n%s", bad, got)
		}
	}
}
