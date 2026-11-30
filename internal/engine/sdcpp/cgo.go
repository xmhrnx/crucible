// Package sdcpp runs models with stable-diffusion.cpp through cgo. It is
// the only package that uses cgo or knows sd.cpp types. Build the static
// library first: scripts/build-sdcpp.sh [cpu|metal|cuda|vulkan]. The script
// also writes zz_backend_gen.go with the GPU backend's link flags.
package sdcpp

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/stable-diffusion.cpp/include
#cgo LDFLAGS: -L${SRCDIR}/../../../third_party/build/lib -lsdcpp -lm
#cgo linux LDFLAGS: -lstdc++ -fopenmp -lpthread -ldl
#cgo windows LDFLAGS: -static -lstdc++ -fopenmp -lpthread
#cgo darwin LDFLAGS: -lc++ -framework Accelerate -framework Foundation -framework Metal -framework MetalKit
*/
import "C"

// builtBackend is the backend the static library was built for, set by the
// generated zz_backend_gen.go; empty when that file predates it.
var builtBackend string
