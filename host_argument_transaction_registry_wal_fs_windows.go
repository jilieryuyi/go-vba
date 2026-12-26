//go:build windows

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// createHostArgumentTransactionWALWriterLeaseMarker creates the lease
// marker relative to a verified directory handle, so a pathname replacement
// cannot redirect O_EXCL publication into an attacker-controlled directory.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	if err := verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(path, expectedDirectory); err != nil {
		return nil, err
	}
	currentDirectory, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("govba: inspect Windows WAL writer lease parent: %w", err)
	}
	if !sameWindowsTransactionStoreDirectoryIdentity(expectedDirectory, currentDirectory) {
		return nil, fmt.Errorf("govba: Windows WAL writer lease directory identity changed before marker creation")
	}
	directory, err := openHostArgumentTransactionStoreDirectory(filepath.Dir(path), expectedDirectory)
	if err != nil { return nil, err }
	name := filepath.Base(path)
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(directory, "validate WAL writer lease entry name", err)
	}
	wide, err := syscall.UTF16FromString(name)
	if err != nil { return nil, closeWindowsTransactionStoreFileOnError(directory, "encode WAL writer lease entry name", err) }
	byteLength := (len(wide)-1)*2
	u := transactionStoreUnicodeString{Length:uint16(byteLength), MaximumLength:uint16(byteLength), Buffer:&wide[0]}
	oa := transactionStoreObjectAttributes{Length:uint32(unsafe.Sizeof(transactionStoreObjectAttributes{})), RootDirectory:directory.Fd(), ObjectName:&u, Attributes:transactionStoreObjCaseInsensitive}
	var handle syscall.Handle
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtCreateFile.Call(
		uintptr(unsafe.Pointer(&handle)),
		transactionStoreFileWriteData|transactionStoreFileReadAttributes|transactionStoreSynchronize,
		uintptr(unsafe.Pointer(&oa)), uintptr(unsafe.Pointer(&iosb)), 0,
		transactionStoreFileAttributeNormal,
		transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete,
		transactionStoreFileCreate,
		transactionStoreFileNonDirectory|transactionStoreFileSynchronous|transactionStoreOpenReparsePoint,
		0, 0,
	)
	runtime.KeepAlive(wide)
	runtime.KeepAlive(u)
	runtime.KeepAlive(oa)
	runtime.KeepAlive(&iosb)
	runtime.KeepAlive(&handle)
	if err := windowsTransactionStoreNativeCallError("NtCreateFile WAL writer lease marker", name, status, &iosb); err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(directory, "create WAL writer lease marker", err)
	}
	file := os.NewFile(uintptr(handle), path)
	if err := directory.Close(); err != nil {
		return nil, errors.Join(fmt.Errorf("govba: close pinned WAL writer lease directory after create: %w", err), file.Close())
	}
	return file, nil
}

// createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory publishes
// the marker relative to the already-pinned directory handle.
func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	info, err := directory.Stat()
	if err != nil { return nil, err }
	if !info.IsDir() || !sameWindowsTransactionStoreDirectoryIdentity(expectedDirectory, info) {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	// The directory handle pins the original file ID, preventing Windows
	// from recycling that ID after a rename. Verify that the pathname still
	// resolves to this pinned directory before creating the child; otherwise
	// a caller could safely create in the displaced directory while believing
	// it had acquired a lease in the current WAL directory.
	current, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("govba: inspect WAL writer lease path before relative creation: %w", err)
	}
	if !sameWindowsTransactionStoreDirectoryIdentity(info, current) {
		return nil, fmt.Errorf("govba: WAL writer lease directory path no longer identifies the pinned directory")
	}
	name := filepath.Base(path)
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil { return nil, err }
	wide, err := syscall.UTF16FromString(name)
	if err != nil { return nil, err }
	byteLength := (len(wide)-1)*2
	u := transactionStoreUnicodeString{Length:uint16(byteLength), MaximumLength:uint16(byteLength), Buffer:&wide[0]}
	oa := transactionStoreObjectAttributes{Length:uint32(unsafe.Sizeof(transactionStoreObjectAttributes{})), RootDirectory:directory.Fd(), ObjectName:&u, Attributes:transactionStoreObjCaseInsensitive}
	var handle syscall.Handle
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtCreateFile.Call(uintptr(unsafe.Pointer(&handle)), transactionStoreFileWriteData|transactionStoreFileReadAttributes|transactionStoreSynchronize, uintptr(unsafe.Pointer(&oa)), uintptr(unsafe.Pointer(&iosb)), 0, transactionStoreFileAttributeNormal, transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete, transactionStoreFileCreate, transactionStoreFileNonDirectory|transactionStoreFileSynchronous|transactionStoreOpenReparsePoint, 0, 0)
	runtime.KeepAlive(wide); runtime.KeepAlive(u); runtime.KeepAlive(oa); runtime.KeepAlive(&iosb); runtime.KeepAlive(&handle)
	if err := windowsTransactionStoreNativeCallError("NtCreateFile WAL writer lease marker", name, status, &iosb); err != nil { return nil, err }
	return os.NewFile(uintptr(handle), path), nil
}

// cleanupStaleWALSnapshotTempsAtDirectory enumerates through the pinned
// directory handle and deletes each verified temp through its opened file
// handle. Windows' transaction-store NtCreateFile helper resolves children
// relative to RootDirectory; FILE_OPEN_REPARSE_POINT prevents following a
// swapped final-component reparse point. The final disposition is applied to
// the opened object, not a pathname that may now name a replacement.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, nil)
}

// The callback is scoped to one cleanup invocation. It allows deterministic
// replacement testing between directory enumeration and child-handle opens.
func cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory *os.File, walPath string, walFile *os.File, afterEnumeration func() error) (retErr error) {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	if directory == nil {
		return fmt.Errorf("%w: WAL directory handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("govba: enumerate stale WAL snapshot temps through pinned Windows directory: %w", err)
	}
	// Capture entry identities before exposing the post-enumeration hook.
	// DirEntry.Info may otherwise resolve metadata lazily after a concurrent
	// rename has already installed a replacement under the same name.
	enumeratedInfos := make(map[string]os.FileInfo, len(entries))
	enumerationInfoErrors := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, walSnapshotTempPatternPrefix(walPath+".snapshot")) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			enumerationInfoErrors[name] = infoErr
			continue
		}
		enumeratedInfos[name] = info
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after Windows WAL snapshot-temp enumeration: %w", err)
		}
	}
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe stale WAL snapshot temp name %q: %w", name, err))
			continue
		}
		enumeratedInfo, infoErr := enumeratedInfos[name], enumerationInfoErrors[name]
		if infoErr != nil || enumeratedInfo == nil {
			if infoErr == nil {
				infoErr = fmt.Errorf("enumerated entry identity is unavailable")
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated stale WAL snapshot temp %q: %w", name, infoErr))
			continue
		}
		file, openErr := openHostArgumentTransactionStoreEntryForCleanupAt(directory, name)
		if errors.Is(openErr, os.ErrNotExist) {
			continue
		}
		if openErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: open stale WAL snapshot temp %q relative to pinned directory: %w", name, openErr))
			continue
		}
		var native syscall.ByHandleFileInformation
		infoErr = syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native)
		if infoErr == nil && (native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 || native.NumberOfLinks != 1) {
			infoErr = fmt.Errorf("govba: stale WAL snapshot temp %q is not a single-link regular non-reparse file", name)
		}
		var openedInfo os.FileInfo
		if infoErr == nil {
			openedInfo, infoErr = file.Stat()
		}
		if infoErr == nil && (!openedInfo.Mode().IsRegular() || !enumeratedInfo.Mode().IsRegular() || !os.SameFile(enumeratedInfo, openedInfo)) {
			infoErr = fmt.Errorf("%w: stale WAL snapshot temp %q changed after directory enumeration", ErrHostArgumentTransactionWALPathReplaced, name)
		}
		if infoErr != nil {
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "reject stale WAL snapshot temp", fmt.Errorf("govba: inspect stale WAL snapshot temp %q: %w", name, infoErr)))
			continue
		}
		unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(file)
		closeErr := file.Close()
		if unlinkErr != nil && !errors.Is(unlinkErr, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: delete stale WAL snapshot temp %q by handle: %w", name, unlinkErr))
		}
		if closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close stale WAL snapshot temp %q: %w", name, closeErr))
		}
	}
	retErr = errors.Join(retErr, verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil))
	return retErr
}

// removeHostArgumentTransactionWALLeaseMarker deletes the verified marker
// through a handle opened relative to the expected directory handle. Unlike
// os.Remove(path), the final disposition applies to the opened file object,
// not to a possibly replaced directory entry at the original pathname.
func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) (result error) {
	if directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	name := filepath.Base(path)
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return fmt.Errorf("govba: invalid WAL writer lease marker name: %w", err)
	}
	directory, err := openHostArgumentTransactionStoreDirectory(filepath.Dir(path), directoryInfo)
	if err != nil {
		return fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	defer func() {
		if err := directory.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("govba: close pinned WAL writer lease directory handle: %w", err))
		}
	}()

	marker, err := openHostArgumentTransactionStoreEntryForCleanupAt(directory, name)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(marker.Fd()), &native); err != nil {
		result = fmt.Errorf("govba: inspect WAL writer lease marker handle: %w", err)
	} else if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		result = fmt.Errorf("govba: WAL writer lease marker is not a regular non-reparse file")
	} else if native.NumberOfLinks != 1 {
		result = fmt.Errorf("govba: WAL writer lease marker must have exactly one hard link; refusing removal")
	} else if openedInfo, err := marker.Stat(); err != nil {
		result = fmt.Errorf("govba: inspect opened WAL writer lease marker: %w", err)
	} else if !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) {
		result = fmt.Errorf("govba: WAL writer lease marker changed; refusing handle deletion")
	} else if err := unlinkHostArgumentTransactionStoreEntryAt(marker); err != nil {
		result = fmt.Errorf("govba: delete WAL writer lease marker by handle: %w", err)
	}
	if err := marker.Close(); err != nil {
		result = errors.Join(result, fmt.Errorf("govba: close WAL writer lease marker handle: %w", err))
	}
	return result
}

// Windows exposes the hard-link count through the opened file handle. Reject
// aliases before treating a WAL or snapshot path as an exclusive journal name.
func verifyHostArgumentTransactionWALSingleLink(file *os.File) error {
	if file == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return fmt.Errorf("govba: inspect WAL file link count: %w", err)
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 || native.NumberOfLinks != 1 {
		return fmt.Errorf("%w: WAL file must be a single-link regular non-reparse file", ErrHostArgumentTransactionWALPathReplaced)
	}
	return nil
}

func openHostArgumentTransactionWALFiles(path string) (*os.File, *os.File, error) {
	directory, err := openHostArgumentTransactionStoreDirectory(filepath.Dir(path), nil)
	if err != nil {
		return nil, nil, err
	}
	name := filepath.Base(path)
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, nil, closeWindowsTransactionStoreFileOnError(directory, "validate WAL entry name", err)
	}
	wide, err := syscall.UTF16FromString(name)
	if err != nil {
		return nil, nil, closeWindowsTransactionStoreFileOnError(directory, "encode WAL entry name", err)
	}
	byteLength := (len(wide) - 1) * 2
	u := transactionStoreUnicodeString{Length: uint16(byteLength), MaximumLength: uint16(byteLength), Buffer: &wide[0]}
	oa := transactionStoreObjectAttributes{
		Length: uint32(unsafe.Sizeof(transactionStoreObjectAttributes{})),
		RootDirectory: directory.Fd(),
		ObjectName: &u,
		Attributes: transactionStoreObjCaseInsensitive,
	}
	var handle syscall.Handle
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtCreateFile.Call(
		uintptr(unsafe.Pointer(&handle)),
		transactionStoreFileReadData|transactionStoreFileWriteData|
			transactionStoreFileReadAttributes|transactionStoreSynchronize,
		uintptr(unsafe.Pointer(&oa)), uintptr(unsafe.Pointer(&iosb)), 0,
		transactionStoreFileAttributeNormal,
		transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete,
		3, // FILE_OPEN_IF: open the existing WAL or create it relative to the pinned directory.
		transactionStoreFileNonDirectory|transactionStoreFileSynchronous|transactionStoreOpenReparsePoint,
		0, 0,
	)
	runtime.KeepAlive(wide)
	runtime.KeepAlive(u)
	runtime.KeepAlive(oa)
	runtime.KeepAlive(&iosb)
	runtime.KeepAlive(&handle)
	if err := windowsTransactionStoreNativeCallError("NtCreateFile WAL open-or-create", name, status, &iosb); err != nil {
		return nil, nil, closeWindowsTransactionStoreFileOnError(directory, "open WAL entry", err)
	}
	file := os.NewFile(uintptr(handle), path)
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		return nil, nil, errors.Join(
			closeWindowsTransactionStoreFileOnError(file, "reject WAL entry", err),
			closeWindowsTransactionStoreFileOnError(directory, "close WAL directory after rejection", nil))
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		if err == nil {
			err = fmt.Errorf("govba: WAL entry is not a regular file")
		}
		return nil, nil, errors.Join(err,
			closeWindowsTransactionStoreFileOnError(file, "reject WAL entry", nil),
			closeWindowsTransactionStoreFileOnError(directory, "close WAL directory after rejection", nil))
	}
	return directory, file, nil
}

func verifyHostArgumentTransactionWALAtDirectory(directory *os.File, walPath string, walFile *os.File, knownInfo os.FileInfo) (retErr error) {
	if directory == nil {
		return fmt.Errorf("%w: WAL directory handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	pinnedDirectoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL directory: %w", err)
	}
	currentDirectoryInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !currentDirectoryInfo.IsDir() || !os.SameFile(pinnedDirectoryInfo, currentDirectoryInfo) {
		return fmt.Errorf("%w: WAL parent directory was replaced", ErrHostArgumentTransactionWALPathReplaced)
	}
	if walFile == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	if knownInfo == nil {
		knownInfo, err = walFile.Stat()
		if err != nil {
			return fmt.Errorf("govba: inspect open WAL: %w", err)
		}
	}
	if err := verifyHostArgumentTransactionWALSingleLink(walFile); err != nil {
		return err
	}
	entry, err := openHostArgumentTransactionStoreEntryAt(directory, filepath.Base(walPath))
	if err != nil {
		return fmt.Errorf("%w: reopen WAL relative to pinned directory: %v", ErrHostArgumentTransactionWALPathReplaced, err)
	}
	defer func() { retErr = errors.Join(retErr, entry.Close()) }()
	entryInfo, err := entry.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect WAL directory entry: %w", err)
	}
	if !entryInfo.Mode().IsRegular() {
		return ErrHostArgumentTransactionWALPathReplaced
	}
	if err := verifyHostArgumentTransactionWALSingleLink(entry); err != nil {
		return err
	}
	if !os.SameFile(knownInfo, entryInfo) {
		return ErrHostArgumentTransactionWALPathReplaced
	}
	return nil
}


func readHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (data []byte, retErr error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil {
		return nil, err
	}
 	defer func() { retErr = errors.Join(retErr, file.Close()) }()
	return io.ReadAll(file)
}

func statHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (info os.FileInfo, retErr error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil {
		return nil, err
	}
	defer func() { retErr = errors.Join(retErr, file.Close()) }()
	return file.Stat()
}

func openHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (*os.File, error) {
	if directory == nil {
		return nil, fmt.Errorf("govba: WAL snapshot directory handle is unavailable")
	}
	name := filepath.Base(walPath) + ".snapshot"
	file, err := openHostArgumentTransactionStoreEntryAt(directory, name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("govba: WAL snapshot is not a regular file")
	}
	if err == nil {
		err = verifyHostArgumentTransactionWALSingleLink(file)
	}
	if err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(file, "reject WAL snapshot", err)
	}
	return file, nil
}



// openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory opens the
// marker relative to the retained directory handle without following reparse points.
func openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string) (*os.File, error) {
	if directory == nil {
		return nil, fmt.Errorf("govba: WAL writer lease directory handle is unavailable")
	}
	return openHostArgumentTransactionStoreEntryAtWithAccess(directory, filepath.Base(path), transactionStoreDelete|transactionStoreFileReadData|transactionStoreFileReadAttributes|transactionStoreSynchronize)
}

// removeHostArgumentTransactionWALLeaseMarkerAtDirectory deletes the verified
// marker object through a handle opened relative to the retained directory.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, directoryInfo) {
		return fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	marker, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path)
	if err != nil {
		return err
	}
	var native syscall.ByHandleFileInformation
	infoErr := syscall.GetFileInformationByHandle(syscall.Handle(marker.Fd()), &native)
	openedInfo, statErr := marker.Stat()
	if infoErr == nil && (native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 || native.NumberOfLinks != 1) {
		infoErr = fmt.Errorf("govba: WAL writer lease marker is not a single-link regular non-reparse file")
	}
	if infoErr == nil && (statErr != nil || !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo)) {
		infoErr = fmt.Errorf("govba: WAL writer lease marker changed; refusing handle deletion")
	}
	if infoErr == nil {
		infoErr = unlinkHostArgumentTransactionStoreEntryAt(marker)
	}
	return errors.Join(infoErr, marker.Close())
}


// removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook is a
// compile-time counterpart for the Darwin-only deterministic regression. The
// non-Darwin test path skips before invoking this helper.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
	directory *os.File, path string, directoryInfo, markerInfo os.FileInfo,
	beforeQuarantine func() error,
) error {
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
}
