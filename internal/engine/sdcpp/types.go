package sdcpp

import (
	"image"
	"unsafe"
)

type imageRGBA = image.RGBA

func unsafePointer[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) } //nolint:gosec // G103: cgo handoff
