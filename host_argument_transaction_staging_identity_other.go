//go:build !windows

package govba

import "os"

func sameHostArgumentTransactionStagingRootIdentity(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b)
}
