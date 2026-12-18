//go:build android || ios

package sdcpp

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo android,arm64 LDFLAGS: -L${SRCDIR}/../../../third_party/build/android-arm64
#cgo android,amd64 LDFLAGS: -L${SRCDIR}/../../../third_party/build/android-amd64
#cgo android LDFLAGS: -lcrucible_sd -lc++_static -lc++abi -lm -llog -ldl
#cgo ios,arm64 LDFLAGS: -L${SRCDIR}/../../../third_party/build/apple-arm64
#cgo ios,amd64 LDFLAGS: -L${SRCDIR}/../../../third_party/build/apple-amd64
#cgo ios LDFLAGS: -lcrucible_sd -lc++ -framework Foundation -framework Metal -framework MetalKit -framework Accelerate
*/
import "C"

// Desktop development builds may have a generated init that sets these.
var builtBackend, libDir string

// The native engine is already linked into the application.
func open() error { return nil }
