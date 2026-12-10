//go:build !unix

package govba

// syncWALSnapshotDirectory is intentionally best-effort on platforms where Go's
// portable file API does not expose a reliable directory fsync operation. The
// snapshot file itself is still synced before rename, but directory-entry
// durability is NOT guaranteed. Callers must not interpret nil as proof that
// the rename or unlink is power-loss durable on these platforms.
func syncWALSnapshotDirectory(string) error { return nil }

// walSnapshotDirectorySyncSupported reports whether this build performs an
// actual directory fsync after publishing or removing durable state.
func walSnapshotDirectorySyncSupported() bool { return false }
