//go:build !linux

package govba

import "os"

// Non-Linux platforms retain the portable atomic replacement implementation.
// It syncs the temporary file and, where supported, the containing directory;
// it does not claim Linux openat/renameat race resistance.
func writeAtomicWALSnapshotRelativeToWAL(_ *os.File, _ string, _ *os.File, snapshotPath string, data []byte) error {
	return writeAtomicWALSnapshot(snapshotPath, data)
}
