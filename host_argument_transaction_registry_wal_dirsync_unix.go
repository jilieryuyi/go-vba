//go:build unix

package govba

import (
	"fmt"
	"os"
	"runtime"
)

// syncWALSnapshotDirectory persists the rename that publishes a checkpoint.
// Syncing the temporary file alone does not guarantee that the directory
// entry survives a sudden power loss.
//
// AIX does not support syncing the read-only directory handle used by this
// package: its documented fsync behavior is limited to regular files and the
// attempted directory sync returns EBADF/EINVAL. Keep the operation a no-op
// there and report the missing durability capability separately.
func syncWALSnapshotDirectory(path string) error {
	if runtime.GOOS == "aix" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("govba: open WAL snapshot directory: %w", err)
	}
	syncErr := dir.Sync()
	closeErr := dir.Close()
	if syncErr != nil {
		return fmt.Errorf("govba: sync WAL snapshot directory: %w", syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("govba: close WAL snapshot directory: %w", closeErr)
	}
	return nil
}

// walSnapshotDirectorySyncSupported reports whether this build performs an
// actual directory fsync after publishing or removing durable state.
func walSnapshotDirectorySyncSupported() bool { return runtime.GOOS != "aix" }
