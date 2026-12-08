//go:build !windows

package firewall

import (
	"context"
	"errors"
)

// Supported reports whether this platform's firewall can be checked.
const Supported = false

// Check is not available on this platform.
func Check(context.Context) (Status, error) {
	return Status{}, errors.ErrUnsupported
}

// Allow is not available on this platform.
func Allow(context.Context) error {
	return errors.ErrUnsupported
}
