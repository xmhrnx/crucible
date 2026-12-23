package discovery

/*
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
char *crucibleBrowse(void);
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"unsafe"
)

// iOS requires Bonjour APIs for local service discovery without the
// restricted raw multicast entitlement.
func Browse(ctx context.Context, found func(Server)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	data := C.crucibleBrowse()
	if data == nil {
		return errors.New("Bonjour discovery unavailable")
	}
	defer C.free(unsafe.Pointer(data))
	var entries []struct {
		Name, IP, Scheme string
		Port             int
	}
	if err := json.Unmarshal([]byte(C.GoString(data)), &entries); err != nil {
		return err
	}
	for _, e := range entries {
		if s, ok := server(e.Name, net.ParseIP(e.IP), e.Port, e.Scheme); ok && ctx.Err() == nil {
			found(s)
		}
	}
	return nil
}
