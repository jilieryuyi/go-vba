//go:build darwin || freebsd || openbsd || netbsd || dragonfly || aix || solaris

package govba

import (
	"errors"
	"os"
)

// cleanupStaleWALSnapshotTempsAtDirectory supplies the conservative portable
// cleanup path on Unix targets that do not yet have a verified per-entry
// identity-bound unlink implementation. The parent directory and WAL path are
// checked before and after pathname cleanup, but the individual os.Remove
// operations retain a same-directory replacement window.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	cleanupErr := cleanupStaleWALSnapshotTemps(walPath + ".snapshot")
	verifyErr := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil)
	return errors.Join(cleanupErr, verifyErr)
}
