//go:build aix || solaris

package govba

import "os"

// AIX and Solaris expose openat/unlinkat in x/sys/unix v0.28.0 but do not
// expose Linkat there. Keep the established no-replace hard-link publication
// fallback on these targets until a supported descriptor-relative link API is
// available. Unlike the BSD/macOS implementation, this path-based fallback
// does not claim protection against replacement of the configured root
// pathname during publication.
func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) error {
	return publishRecoveryLeaseMarkerAtRootWithOps(root, expected, tempName, finalName, data, nil, nil)
}
