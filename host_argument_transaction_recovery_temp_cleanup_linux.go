//go:build linux

package govba

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) error {
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return err }
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil { return fmt.Errorf("govba: list recovery directory through root fd: %w", err) }
	for _, name := range names {
		matched := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") { matched = true; break }
		}
		if !matched { continue }
		fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			if err == syscall.ENOENT { continue }
			return fmt.Errorf("govba: inspect orphan recovery temp %s: %w", name, err)
		}
		var st syscall.Stat_t
		statErr := syscall.Fstat(fd, &st)
		_ = syscall.Close(fd)
		if statErr != nil { return fmt.Errorf("govba: stat orphan recovery temp %s: %w", name, statErr) }
		if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
			return fmt.Errorf("govba: refusing to remove non-regular recovery temp %s", name)
		}
		if err := syscall.Unlinkat(int(dir.Fd()), name); err != nil && err != syscall.ENOENT {
			return fmt.Errorf("govba: remove orphan recovery temp %s: %w", name, err)
		}
	}
	return nil
}
