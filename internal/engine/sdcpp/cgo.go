// Package sdcpp runs models with stable-diffusion.cpp through cgo. It is
// the only package that uses cgo or knows sd.cpp types. Build the static
// library first: scripts/build-sdcpp.sh [cpu|metal|cuda|vulkan].
package sdcpp

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/stable-diffusion.cpp/include
#cgo LDFLAGS: -L${SRCDIR}/../../../third_party/build/lib -lsdcpp -lm
#cgo linux LDFLAGS: -lstdc++ -fopenmp -lpthread -ldl
#cgo windows LDFLAGS: -static -lstdc++ -fopenmp -lpthread
#cgo darwin LDFLAGS: -lc++ -framework Accelerate -framework Foundation -framework Metal -framework MetalKit
#cgo vulkan,!windows LDFLAGS: -lvulkan
#cgo vulkan,windows LDFLAGS: -lvulkan-1
#cgo cuda LDFLAGS: -lcudart -lcublas -lcublasLt -lcuda
*/
import "C"
