//go:build linux

package govba

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) (retErr error) {
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery directory after temp cleanup: %w", closeErr))
		}
	}()

	names, err := dir.Readdirnames(-1)
	if err != nil {
		return fmt.Errorf("govba: list recovery directory through root fd: %w", err)
	}
	for _, name := range names {
		matched := false
		for _, prefix := range prefixes {
			if prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe recovery temp name: %w", err))
			continue
		}

		fd, openErr := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if openErr != nil {
			if errors.Is(openErr, syscall.ENOENT) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect orphan recovery temp %s: %w", name, openErr))
			continue
		}

		var st syscall.Stat_t
		statErr := syscall.Fstat(fd, &st)
		closeErr := syscall.Close(fd)
		if statErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: stat orphan recovery temp %s: %w", name, statErr))
		}
		if closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close orphan recovery temp %s: %w", name, closeErr))
		}
		if statErr != nil || closeErr != nil {
			continue
		}
		if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
			retErr = errors.Join(retErr, fmt.Errorf("govba: refusing to remove non-regular recovery temp %s", name))
			continue
		}
		if err := syscall.Unlinkat(int(dir.Fd()), name); err != nil && !errors.Is(err, syscall.ENOENT) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: remove orphan recovery temp %s: %w", name, err))
		}
	}
	return retErr
}
