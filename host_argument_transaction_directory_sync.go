package govba

// HostArgumentTransactionDirectorySyncMode distinguishes a platform that
// attempts directory-entry synchronization from one that only provides a
// best-effort fallback. It is a capability description, not a runtime result.
type HostArgumentTransactionDirectorySyncMode string

const (
	// HostArgumentTransactionDirectorySyncSupported means the build issues an
	// actual directory sync operation. A runtime sync error is still possible.
	HostArgumentTransactionDirectorySyncSupported HostArgumentTransactionDirectorySyncMode = "supported"
	// HostArgumentTransactionDirectorySyncUnsupported means the build cannot
	// issue a reliable directory sync through its selected implementation.
	HostArgumentTransactionDirectorySyncUnsupported HostArgumentTransactionDirectorySyncMode = "unsupported"
)

func hostArgumentTransactionDirectorySyncMode(supported bool) HostArgumentTransactionDirectorySyncMode {
	if supported {
		return HostArgumentTransactionDirectorySyncSupported
	}
	return HostArgumentTransactionDirectorySyncUnsupported
}
