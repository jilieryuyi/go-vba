//go:build windows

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
	"runtime"
	"syscall"
	"unsafe"
)

const transactionStoreFileRenameInformation = 10

type transactionStoreFileRenameInformationLayout struct {
	ReplaceIfExists byte
	_                [int(unsafe.Sizeof(uintptr(0)) - 1)]byte
	RootDirectory    uintptr
	FileNameLength   uint32
	FileName         [1]uint16
}

// renameHostArgumentTransactionStoreEntryAt atomically replaces targetName
// with the already-opened source handle, resolving the destination relative
// to the verified directory handle rather than the configured root pathname.
func renameHostArgumentTransactionStoreEntryAt(source, dir *os.File, targetName string) error {
	wide, err := syscall.UTF16FromString(targetName)
	if err != nil {
		return err
	}
	nameBytes := (len(wide) - 1) * 2
	var layout transactionStoreFileRenameInformationLayout
	rootOffset := int(unsafe.Offsetof(layout.RootDirectory))
	lengthOffset := int(unsafe.Offsetof(layout.FileNameLength))
	nameOffset := int(unsafe.Offsetof(layout.FileName))
	size := nameOffset + nameBytes
	if size < int(unsafe.Sizeof(layout)) {
		size = int(unsafe.Sizeof(layout))
	}
	buffer := make([]byte, size)
	buffer[0] = 1 // ReplaceIfExists = TRUE; operation gate serializes writers.
	*(*uintptr)(unsafe.Pointer(&buffer[rootOffset])) = dir.Fd()
	*(*uint32)(unsafe.Pointer(&buffer[lengthOffset])) = uint32(nameBytes)
	for i := 0; i < len(wide)-1; i++ {
		buffer[nameOffset+i*2] = byte(wide[i])
		buffer[nameOffset+i*2+1] = byte(wide[i] >> 8)
	}
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtSetInformationFile.Call(
		source.Fd(),
		uintptr(unsafe.Pointer(&iosb)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		transactionStoreFileRenameInformation,
	)
	runtime.KeepAlive(buffer)
	runtime.KeepAlive(wide)
	runtime.KeepAlive(&iosb)
	runtime.KeepAlive(source)
	runtime.KeepAlive(dir)
	return windowsTransactionStoreNativeCallError("NtSetInformationFile relative rename", targetName, status, &iosb)
}

// incrementRecoveryEpochAtRoot is called while the per-operation recovery
// gate is held. The epoch temp and final names are both resolved relative to
// one verified root handle, and replacement is an atomic NT rename.
func incrementRecoveryEpochAtRoot(root string, expected os.FileInfo, request HostArgumentTransactionOperationRequest, syncDirectory func(string) error) (epoch uint64, retErr error) {
	if err := request.Validate(); err != nil {
		return 0, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return 0, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery epoch directory: %w", closeErr))
		}
	}()

	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	keyHex := hex.EncodeToString(key[:])
	finalName := keyHex + ".recovery-epoch"
	if err := validateHostArgumentTransactionStoreEntryName(finalName); err != nil {
		return 0, err
	}

	var current uint64
	data, err := readRecoveryEpochFromWindowsDirectory(dir, finalName)
	if err == nil {
		if len(data) != 8 {
			return 0, fmt.Errorf("govba: corrupt recovery fencing epoch file %s", finalName)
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
	tempName := ".recovery-epoch-" + keyHex + "-" + hex.EncodeToString(random) + ".tmp"
	tmp, err := createHostArgumentTransactionStoreEntryAt(dir, tempName)
	if err != nil {
		return 0, fmt.Errorf("govba: create recovery fencing epoch temp file: %w", err)
	}
	published := false
	defer func() {
		if !published {
			if unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(tmp); unlinkErr != nil && !errors.Is(unlinkErr, os.ErrNotExist) {
				retErr = errors.Join(retErr, fmt.Errorf("govba: remove unpublished recovery epoch temp: %w", unlinkErr))
			}
		}
		if closeErr := tmp.Close(); closeErr != nil && !errors.Is(closeErr, os.ErrClosed) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery epoch temp handle: %w", closeErr))
		}
	}()
	if err := writeAll(tmp, encoded); err != nil {
		return 0, fmt.Errorf("govba: write recovery fencing epoch: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return 0, fmt.Errorf("govba: sync recovery fencing epoch: %w", err)
	}
	if err := renameHostArgumentTransactionStoreEntryAt(tmp, dir, finalName); err != nil {
		return 0, fmt.Errorf("govba: publish recovery fencing epoch: %w", err)
	}
	published = true
	if syncDirectory != nil {
		if err := syncDirectory(root); err != nil {
			return 0, fmt.Errorf("govba: persist recovery fencing epoch directory entry: %w", err)
		}
	} else if err := dir.Sync(); err != nil {
		return 0, fmt.Errorf("govba: persist recovery fencing epoch directory entry through pinned root handle: %w", err)
	}
	return next, nil
}

func readRecoveryEpochFromWindowsDirectory(dir *os.File, name string) (data []byte, retErr error) {
	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery epoch file %q: %w", name, closeErr))
		}
	}()
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return nil, err
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return nil, fmt.Errorf("govba: recovery fencing epoch is not a regular non-reparse file")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery fencing epoch is not regular")
	}
	data, err := io.ReadAll(io.LimitReader(file, 9))
	if err != nil {
		return nil, err
	}
	return data, nil
}
