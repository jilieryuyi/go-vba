//go:build linux

package govba

import "os"

// syncHostArgumentTransactionRecoveryLeaseDirectory persists directory-entry
// changes through a descriptor opened and identity-checked against the store's
// captured root. Once opened, rename/replacement of the configured pathname
// cannot redirect the sync to a different directory.
func syncHostArgumentTransactionRecoveryLeaseDirectory(root string, expected os.FileInfo) error {
	return syncHostArgumentTransactionStoreDirectory(root, expected)
}
