//go:build !android && !ios

// Package sdcpp runs models with stable-diffusion.cpp through cgo. It is
// the only package that uses cgo or knows sd.cpp types.
//
// The library isn't linked in: sdload.c opens it at run time, so the app
// can use the project's prebuilt releases (scripts/get-sdcpp) or a build
// from source (scripts/build-sdcpp). Those scripts write zz_backend_gen.go,
// which records where the library is.
package sdcpp

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo linux LDFLAGS: -ldl
#include <stdlib.h>
#include "sdload.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"crucible/internal/enginedir"
)

// builtBackend is the backend the library was built for and libDir where
// the setup script put it; both are set by the generated zz_backend_gen.go.
var builtBackend, libDir string

var (
	openOnce sync.Once
	openErr  error
)

// open loads the library once per process.
func open() error {
	openOnce.Do(func() {
		dir, err := LibraryDir()
		if err != nil {
			openErr = err
			return
		}
		if dir != "" {
			if b := enginedir.ReadInfo(dir, "backend"); b != "" {
				builtBackend = b
			}
		}
		cdir := C.CString(dir)
		defer C.free(unsafe.Pointer(cdir))
		var buf [1024]C.char
		if C.crucible_sd_open(cdir, &buf[0], C.int(len(buf))) == 0 {
			openErr = errors.New(C.GoString(&buf[0]))
		}
	})
	return openErr
}

// LibraryDir finds the stable-diffusion.cpp library without loading it.
func LibraryDir() (string, error) {
	dirs := libSearchDirs()
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, libFile())); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("%w: the app installs it (Settings → Engines); looked in %v", ErrNotInstalled, dirs)
}

// ErrNotInstalled reports a missing library.
var ErrNotInstalled = errors.New("stable-diffusion.cpp isn't installed")

func libFile() string {
	switch runtime.GOOS {
	case "windows":
		return "stable-diffusion.dll"
	case "darwin":
		return "libstable-diffusion.dylib"
	}
	return "libstable-diffusion.so"
}

// libSearchDirs lists where the library may be, in order: the
// CRUCIBLE_SDCPP_DIR override, an sdcpp folder shipped next to the
// executable (or in a macOS bundle's Resources), the release the app
// installed, and the folder the setup script filled.
func libSearchDirs() []string {
	var dirs []string
	if d := os.Getenv("CRUCIBLE_SDCPP_DIR"); d != "" {
		dirs = append(dirs, d)
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(dir, "sdcpp"), filepath.Join(dir, "..", "Resources", "sdcpp"))
	}
	if d := enginedir.SDCpp(); d != "" {
		dirs = append(dirs, d)
	}
	if libDir != "" {
		dirs = append(dirs, libDir)
	}
	return dirs
}
