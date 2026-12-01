//go:build !windows

package install

import "context"

func ensureVCRuntime(context.Context, *Progress) error { return nil }
