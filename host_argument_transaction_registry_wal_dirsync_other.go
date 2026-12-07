//go:build !unix

package govba

// syncWALSnapshotDirectory is a no-op on platforms where Go's portable file
// API does not expose a reliable directory fsync operation. The snapshot file
// itself is still synced before rename. Stronger directory-entry durability on
// these platforms requires a platform-native implementation.
func syncWALSnapshotDirectory(string) error { return nil }
