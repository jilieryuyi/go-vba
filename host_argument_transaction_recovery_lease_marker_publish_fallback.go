//go:build !linux && !windows

package govba

import (
	"os"
)

func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) error {
	return publishRecoveryLeaseMarkerAtRootWithOps(root, expected, tempName, finalName, data, nil, nil)
}
