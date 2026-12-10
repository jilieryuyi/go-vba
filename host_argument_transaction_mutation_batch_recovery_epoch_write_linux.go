//go:build linux

package govba

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

func openVerifiedRecoveryRoot(root string, expected os.FileInfo) (*os.File, error) {
	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	info, err := dir.Stat()
	if err != nil {
		_ = dir.Close()
		return nil, err
	}
	if !info.IsDir() || expected == nil || !os.SameFile(expected, info) {
		_ = dir.Close()
		return nil, fmt.Errorf("govba: recovery root handle identity mismatch")
	}
	return dir, nil
}

// incrementRecoveryEpochAtRoot publishes the high-water mark using only
// directory-descriptor-relative operations. The temporary file, replacement,
// cleanup, and directory sync all remain anchored to one opened root inode.
func incrementRecoveryEpochAtRoot(root string, expected os.FileInfo, request HostArgumentTransactionOperationRequest, syncDirectory func(string) error) (uint64, error) {
	key := sha256RecoveryEpochKey(request)
	name := hex.EncodeToString(key[:]) + ".recovery-epoch"
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil {
		return 0, err
	}
	defer dir.Close()

	var current uint64
	data, err := readRecoveryEpochFromDirectoryFD(dir, name)
	if err == nil {
		if len(data) != 8 {
			return 0, fmt.Errorf("govba: corrupt recovery fencing epoch file %s", name)
		}
		current = binary.BigEndian.Uint64(data)
		if current == 0 {
			return 0, fmt.Errorf("govba: persisted recovery fencing epoch must be greater than zero")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("govba: read recovery fencing epoch: %w", err)
	}
	if current == ^uint64(0) {
		return 0, fmt.Errorf("govba: recovery fencing epoch exhausted for operation %q", request.OperationID)
	}
	next := current + 1
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, next)

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return 0, fmt.Errorf("govba: generate recovery epoch temp name: %w", err)
	}
	tmpName := ".recovery-epoch-" + hex.EncodeToString(key[:]) + "-" + hex.EncodeToString(random) + ".tmp"
	fd, err := syscall.Openat(int(dir.Fd()), tmpName, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return 0, fmt.Errorf("govba: create recovery fencing epoch temp file: %w", err)
	}
	tmp := os.NewFile(uintptr(fd), tmpName)
	published := false
	defer func() {
		_ = tmp.Close()
		if !published {
			_ = syscall.Unlinkat(int(dir.Fd()), tmpName)
		}
	}()
	if err := writeAll(tmp, encoded); err != nil {
		return 0, fmt.Errorf("govba: write recovery fencing epoch: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return 0, fmt.Errorf("govba: sync recovery fencing epoch: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, fmt.Errorf("govba: close recovery fencing epoch temp: %w", err)
	}
	if err := syscall.Renameat(int(dir.Fd()), tmpName, int(dir.Fd()), name); err != nil {
		return 0, fmt.Errorf("govba: publish recovery fencing epoch: %w", err)
	}
	published = true
	if syncDirectory != nil {
		if err := syncDirectory(root); err != nil {
			return 0, fmt.Errorf("govba: persist recovery fencing epoch directory entry: %w", err)
		}
	} else if err := dir.Sync(); err != nil {
		return 0, fmt.Errorf("govba: persist recovery fencing epoch directory entry: %w", err)
	}
	return next, nil
}

func readRecoveryEpochFromDirectoryFD(dir *os.File, name string) ([]byte, error) {
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil, fmt.Errorf("govba: recovery fencing epoch is not a regular file")
	}
	return io.ReadAll(io.LimitReader(file, 9))
}

func sha256RecoveryEpochKey(request HostArgumentTransactionOperationRequest) [32]byte {
	return sha256Bytes([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
}

func sha256Bytes(data []byte) [32]byte {
	return sha256.Sum256(data)
}
