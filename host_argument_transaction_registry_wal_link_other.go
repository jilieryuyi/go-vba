//go:build !linux && !windows && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package govba

import "os"

// Platforms without a portable link-count API retain path identity checks.
func verifyHostArgumentTransactionWALSingleLink(_ *os.File) error { return nil }
