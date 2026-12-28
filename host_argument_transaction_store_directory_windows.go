//go:build windows

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	transactionStoreStatusObjectNameNotFound = 0xC0000034
	transactionStoreStatusObjectPathNotFound = 0xC000003A
	transactionStoreStatusAccessDenied = 0xC0000022
	transactionStoreStatusNotSupported = 0xC00000BB
	transactionStoreStatusInvalidDeviceRequest = 0xC0000010
	transactionStoreStatusNotImplemented = 0xC0000002
	transactionStoreStatusPending = 0x00000103
	
	transactionStoreFileListDirectory = 0x0001
	transactionStoreFileAddFile        = 0x0002
	transactionStoreFileReadData       = 0x0001
	transactionStoreFileReadAttributes = 0x0080
	transactionStoreFileWriteData      = 0x0002
	transactionStoreFileWriteAttributes = 0x0100
	transactionStoreDelete             = 0x00010000
	transactionStoreSynchronize        = 0x00100000
	transactionStoreShareRead          = 0x00000001
	transactionStoreShareWrite         = 0x00000002
	transactionStoreShareDelete        = 0x00000004
	transactionStoreOpenExisting       = 3
	transactionStoreBackupSemantics    = 0x02000000
	transactionStoreOpenReparsePoint   = 0x00200000
	transactionStoreFileAttributeDir   = 0x00000010
	transactionStoreFileAttributeReparse = 0x00000400
	transactionStoreObjCaseInsensitive = 0x00000040
	transactionStoreFileOpen           = 1
	transactionStoreFileCreate         = 2
	transactionStoreFileLinkInformation = 11
	transactionStoreFileDispositionInformation = 13
	transactionStoreFileAttributeNormal = 0x00000080
	transactionStoreStatusObjectNameCollision = 0xC0000035
	transactionStoreFileNonDirectory   = 0x00000040
	transactionStoreFileSynchronous    = 0x00000020
)

type transactionStoreUnicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        *uint16
}

type transactionStoreObjectAttributes struct {
	Length                   uint32
	RootDirectory            uintptr
	ObjectName               *transactionStoreUnicodeString
	Attributes               uint32
	SecurityDescriptor       uintptr
	SecurityQualityOfService uintptr
}

type transactionStoreIOStatusBlock struct {
	Status      uintptr
	Information uintptr
}

type transactionStoreFileLinkInformationLayout struct {
	ReplaceIfExists byte
	_                [int(unsafe.Sizeof(uintptr(0)) - 1)]byte
	RootDirectory    uintptr
	FileNameLength   uint32
	FileName         [1]uint16
}

func windowsTransactionStoreFileLinkLayout() (rootOffset, lengthOffset, nameOffset, minimumSize int) {
	var layout transactionStoreFileLinkInformationLayout
	return int(unsafe.Offsetof(layout.RootDirectory)),
		int(unsafe.Offsetof(layout.FileNameLength)),
		int(unsafe.Offsetof(layout.FileName)),
		int(unsafe.Sizeof(layout))
}

// windowsTransactionStoreNTStatusError translates the stable NTSTATUS cases
// used by this store into Go sentinels while retaining the native status.
func windowsTransactionStoreNTStatusError(operation, name string, status uintptr) error {
	code := uint32(status)
	detail := fmt.Errorf("govba: %s %q failed with NTSTATUS 0x%08x", operation, name, code)
	var sentinel error
	switch code {
	case transactionStoreStatusObjectNameCollision:
		sentinel = os.ErrExist
	case transactionStoreStatusObjectNameNotFound, transactionStoreStatusObjectPathNotFound:
		sentinel = os.ErrNotExist
	case transactionStoreStatusAccessDenied:
		sentinel = os.ErrPermission
	case transactionStoreStatusNotSupported, transactionStoreStatusInvalidDeviceRequest, transactionStoreStatusNotImplemented:
		sentinel = errors.ErrUnsupported
	}
	if sentinel != nil {
		return errors.Join(sentinel, detail)
	}
	return detail
}

// NT_SUCCESS treats both STATUS_SUCCESS and informational NTSTATUS values as
// success. The IO_STATUS_BLOCK can still report a completion error even when
// the syscall's immediate return status is successful.
func windowsTransactionStoreNativeCallError(operation, name string, returnStatus uintptr, iosb *transactionStoreIOStatusBlock) error {
	if uint32(returnStatus) == transactionStoreStatusPending ||
		(iosb != nil && uint32(iosb.Status) == transactionStoreStatusPending) {
		return fmt.Errorf("govba: %s %q unexpectedly returned STATUS_PENDING for a synchronous handle", operation, name)
	}
	var result error
	if int32(uint32(returnStatus)) < 0 {
		result = windowsTransactionStoreNTStatusError(operation+" return", name, returnStatus)
	}
	if iosb != nil && int32(uint32(iosb.Status)) < 0 {
		result = errors.Join(result, windowsTransactionStoreNTStatusError(operation+" completion", name, iosb.Status))
	}
	return result
}

var transactionStoreNTDLL = syscall.NewLazyDLL("ntdll.dll")
var transactionStoreNtCreateFile = transactionStoreNTDLL.NewProc("NtCreateFile")
var transactionStoreNtSetInformationFile = transactionStoreNTDLL.NewProc("NtSetInformationFile")

func closeWindowsTransactionStoreFileOnError(file *os.File, operation string, primary error) error {
	return closeWindowsTransactionStoreFileOnErrorWith(file, operation, primary, func(file *os.File) error {
		return file.Close()
	})
}

// The close callback makes cleanup-error aggregation deterministic to test;
// production callers always use os.File.Close through the wrapper above.
func closeWindowsTransactionStoreFileOnErrorWith(file *os.File, operation string, primary error, closeFile func(*os.File) error) error {
	if file == nil {
		return primary
	}
	if closeFile == nil {
		return errors.Join(primary, fmt.Errorf("govba: close Windows transaction store handle after %s: missing close operation", operation))
	}
	if closeErr := closeFile(file); closeErr != nil {
		return errors.Join(primary, fmt.Errorf("govba: close Windows transaction store handle after %s: %w", operation, closeErr))
	}
	return primary
}

// Windows may rapidly recycle a directory file ID after a rename/delete
// followed by creation at the same pathname. SameFile remains the primary
// identity check; comparing the captured creation timestamp prevents that
// recycled-ID case from authorizing operations against a replacement root.
func sameWindowsTransactionStoreDirectoryIdentity(expected, actual os.FileInfo) bool {
	if expected == nil {
		return true
	}
	if actual == nil || !os.SameFile(expected, actual) {
		return false
	}
	expectedData, expectedOK := expected.Sys().(*syscall.Win32FileAttributeData)
	actualData, actualOK := actual.Sys().(*syscall.Win32FileAttributeData)
	if !expectedOK || !actualOK {
		return false
	}
	return expectedData.CreationTime == actualData.CreationTime
}

// Windows can recycle a file ID after unlinking and recreating a marker at
// the same directory entry. Compare the creation timestamp as well as the
// volume/file identity before authorizing handle-relative removal.
func sameWindowsTransactionStoreFileIdentity(expected, actual os.FileInfo) bool {
	if expected == nil || actual == nil || !os.SameFile(expected, actual) {
		return false
	}
	expectedData, expectedOK := expected.Sys().(*syscall.Win32FileAttributeData)
	actualData, actualOK := actual.Sys().(*syscall.Win32FileAttributeData)
	if !expectedOK || !actualOK {
		return false
	}
	// Some Windows filesystems can recycle a file ID within the same
	// creation-time tick. The marker protocol never mutates a published marker,
	// so require its immutable size and last-write timestamp to match too.
	return expectedData.CreationTime == actualData.CreationTime &&
		expectedData.LastWriteTime == actualData.LastWriteTime &&
		expected.Size() == actual.Size()
}

func openHostArgumentTransactionStoreDirectoryPlatform(root string, expected os.FileInfo) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name,
		transactionStoreFileReadAttributes|transactionStoreSynchronize|transactionStoreFileListDirectory|transactionStoreFileAddFile,
		transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete,
		nil, transactionStoreOpenExisting,
		transactionStoreBackupSemantics|transactionStoreOpenReparsePoint, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open Windows transaction store directory handle: %w", err)
	}
	file := os.NewFile(uintptr(h), root)
	info, err := file.Stat()
	if err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(file, "stat directory", err)
	}
	if !info.IsDir() || !sameWindowsTransactionStoreDirectoryIdentity(expected, info) {
		err := fmt.Errorf("govba: Windows transaction store directory identity changed")
		return nil, closeWindowsTransactionStoreFileOnError(file, "validate directory identity", err)
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &native); err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(file, "read directory metadata", err)
	}
	if native.FileAttributes&transactionStoreFileAttributeReparse != 0 {
		err := fmt.Errorf("govba: Windows transaction store root is a reparse point")
		return nil, closeWindowsTransactionStoreFileOnError(file, "reject reparse point", err)
	}
	return file, nil
}

func openHostArgumentTransactionStoreEntryAt(dir *os.File, name string) (*os.File, error) {
	return openHostArgumentTransactionStoreEntryAtWithAccess(dir, name, transactionStoreFileReadData|transactionStoreFileReadAttributes|transactionStoreSynchronize)
}

// Recovery needs DELETE access on the opened child handle so cleanup remains
// relative to the verified directory and never re-resolves a path by name.
// READ_DATA is also required so callers can verify the pinned marker contents
// through this same handle before unlinking it.
func openHostArgumentTransactionStoreEntryForCleanupAt(dir *os.File, name string) (*os.File, error) {
	return openHostArgumentTransactionStoreEntryAtWithAccess(dir, name, transactionStoreDelete|transactionStoreFileReadData|transactionStoreFileReadAttributes|transactionStoreSynchronize)
}

func openHostArgumentTransactionStoreEntryAtWithAccess(dir *os.File, name string, desiredAccess uintptr) (*os.File, error) {
	wide, err := syscall.UTF16FromString(name)
	if err != nil { return nil, err }
	byteLength := (len(wide)-1)*2
	u := transactionStoreUnicodeString{Length:uint16(byteLength), MaximumLength:uint16(byteLength), Buffer:&wide[0]}
	oa := transactionStoreObjectAttributes{
		Length:uint32(unsafe.Sizeof(transactionStoreObjectAttributes{})),
		RootDirectory:dir.Fd(), ObjectName:&u, Attributes:transactionStoreObjCaseInsensitive,
	}
	var handle syscall.Handle
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtCreateFile.Call(
		uintptr(unsafe.Pointer(&handle)),
		desiredAccess,
		uintptr(unsafe.Pointer(&oa)), uintptr(unsafe.Pointer(&iosb)), 0,
		0x80, transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete,
		transactionStoreFileOpen,
		transactionStoreFileNonDirectory|transactionStoreFileSynchronous|transactionStoreOpenReparsePoint,
		0, 0,
	)
	runtime.KeepAlive(wide)
	runtime.KeepAlive(u)
	runtime.KeepAlive(oa)
	runtime.KeepAlive(&iosb)
	runtime.KeepAlive(&handle)
	if err := windowsTransactionStoreNativeCallError("NtCreateFile relative open", name, status, &iosb); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}

// Windows opens the child relative to the already-verified directory handle.
// FILE_OPEN_REPARSE_POINT prevents following a final-component reparse point;
// the handle metadata check rejects reparse points and non-regular files.
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) (data []byte, retErr error) {
	return readHostArgumentTransactionStoreFileLimited(root, expected, name, 0)
}

func readHostArgumentTransactionStoreFileLimited(root string, expected os.FileInfo, name string, maxBytes int64) (data []byte, retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows transaction store directory after read: %w", closeErr))
		}
	}()
	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows transaction store entry %q: %w", name, closeErr))
		}
	}()
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return nil, err
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return nil, fmt.Errorf("govba: Windows transaction store entry %q is not a regular file", name)
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: Windows transaction store entry %q is not regular", name)
	}
	if maxBytes > 0 { return readLimitedTransactionStoreFile(file, maxBytes) }
	return io.ReadAll(file)
}

func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) (entries []os.DirEntry, retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows transaction store directory after listing: %w", closeErr))
		}
	}()
	return dir.ReadDir(-1)
}

// createHostArgumentTransactionStoreEntryAt creates an exclusive child file
// relative to the already verified directory handle.
func createHostArgumentTransactionStoreEntryAt(dir *os.File, name string) (*os.File, error) {
	wide, err := syscall.UTF16FromString(name)
	if err != nil { return nil, err }
	byteLength := (len(wide)-1)*2
	u := transactionStoreUnicodeString{Length:uint16(byteLength), MaximumLength:uint16(byteLength), Buffer:&wide[0]}
	oa := transactionStoreObjectAttributes{Length:uint32(unsafe.Sizeof(transactionStoreObjectAttributes{})), RootDirectory:dir.Fd(), ObjectName:&u, Attributes:transactionStoreObjCaseInsensitive}
	var handle syscall.Handle
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtCreateFile.Call(
		uintptr(unsafe.Pointer(&handle)),
		transactionStoreDelete|transactionStoreFileWriteData|transactionStoreFileReadAttributes|transactionStoreFileWriteAttributes|transactionStoreSynchronize,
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
	if err := windowsTransactionStoreNativeCallError("NtCreateFile relative create", name, status, &iosb); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}

// linkHostArgumentTransactionStoreEntryAt creates a hard link with the target
// resolved relative to the pinned directory handle. ReplaceIfExists is false.
func linkHostArgumentTransactionStoreEntryAt(file, dir *os.File, target string) error {
	wide, err := syscall.UTF16FromString(target)
	if err != nil { return err }
	nameBytes := (len(wide)-1)*2
	rootOffset, lengthOffset, nameOffset, minimumSize := windowsTransactionStoreFileLinkLayout()
	bufferSize := nameOffset + nameBytes
	if bufferSize < minimumSize {
		bufferSize = minimumSize
	}
	buffer := make([]byte, bufferSize)
	buffer[0] = 0 // ReplaceIfExists = FALSE
	*(*uintptr)(unsafe.Pointer(&buffer[rootOffset])) = dir.Fd()
	*(*uint32)(unsafe.Pointer(&buffer[lengthOffset])) = uint32(nameBytes)
	for i := 0; i < len(wide)-1; i++ { buffer[nameOffset+i*2] = byte(wide[i]); buffer[nameOffset+i*2+1] = byte(wide[i] >> 8) }
	var iosb transactionStoreIOStatusBlock
	status, _, _ := transactionStoreNtSetInformationFile.Call(file.Fd(), uintptr(unsafe.Pointer(&iosb)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), transactionStoreFileLinkInformation)
	runtime.KeepAlive(buffer)
	runtime.KeepAlive(wide)
	runtime.KeepAlive(&iosb)
	runtime.KeepAlive(file)
	runtime.KeepAlive(dir)
	return windowsTransactionStoreNativeCallError("NtSetInformationFile link", target, status, &iosb)
}

func unlinkHostArgumentTransactionStoreEntryAt(file *os.File) error {
	var iosb transactionStoreIOStatusBlock
	var disposition byte = 1
	status, _, _ := transactionStoreNtSetInformationFile.Call(file.Fd(), uintptr(unsafe.Pointer(&iosb)), uintptr(unsafe.Pointer(&disposition)), 1, transactionStoreFileDispositionInformation)
	runtime.KeepAlive(&disposition)
	runtime.KeepAlive(&iosb)
	runtime.KeepAlive(file)
	return windowsTransactionStoreNativeCallError("NtSetInformationFile delete", "", status, &iosb)
}


const windowsTransactionStoreTempPrefix = ".govba-txn-"
const windowsTransactionStoreTempSuffix = ".tmp"

// isWindowsTransactionStoreTempName accepts only names emitted by the
// publication protocol; broad prefix matching could delete user records.
func isWindowsTransactionStoreTempName(name string) bool {
	prefix := windowsTransactionStoreTempPrefix
	if strings.HasPrefix(name, ".govba-stage-") {
		prefix = ".govba-stage-"
	}
	if len(name) != len(prefix)+32+len(windowsTransactionStoreTempSuffix) ||
		!strings.HasPrefix(name, prefix) ||
		!strings.HasSuffix(name, windowsTransactionStoreTempSuffix) {
		return false
	}
	for _, c := range name[len(prefix):len(prefix)+32] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// recoverHostArgumentTransactionStagingTemps runs only when a staging store is
// opened, before it is handed to callers. It reclaims both transaction-publish
// and durable staging-store temp files left by a prior process.
func recoverHostArgumentTransactionStagingTemps(root string, expected os.FileInfo) error {
	hostArgumentTransactionStagingRecoveryGate.Lock()
	defer hostArgumentTransactionStagingRecoveryGate.Unlock()

	// The marker lease serializes recovery against writers in other processes.
	// A pre-existing marker is not assumed stale: without external proof that
	// its owner is gone, opening fails closed instead of deleting live temps.
	lease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		return fmt.Errorf("govba: acquire staging recovery lease: %w", err)
	}
	_, cleanupErr := cleanupHostArgumentTransactionStoreOrphanTemps(root, expected)
	releaseErr := lease.release()
	return errors.Join(cleanupErr, releaseErr)
}

// cleanupHostArgumentTransactionStoreOrphanTemps removes only protocol-owned
// staging names. Each entry is opened relative to the pinned directory with
// DELETE access and checked without following reparse points before unlink.
func cleanupHostArgumentTransactionStoreOrphanTemps(root string, expected os.FileInfo) (removed int, retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return 0, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows transaction directory after orphan cleanup: %w", closeErr))
		}
	}()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !isWindowsTransactionStoreTempName(name) {
			continue
		}
		file, openErr := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
		if errors.Is(openErr, os.ErrNotExist) {
			continue // Another recovery worker already removed this staging name.
		}
		if openErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: open orphan Windows transaction temp %q: %w", name, openErr))
			continue
		}
		var native syscall.ByHandleFileInformation
		if infoErr := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); infoErr != nil {
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "inspect orphan staging entry", infoErr))
			continue
		}
		if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "reject non-regular orphan staging entry", fmt.Errorf("govba: orphan transaction entry %q is not a regular file", name)))
			continue
		}
		unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(file)
		if unlinkErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: unlink orphan Windows transaction temp %q: %w", name, unlinkErr))
		} else {
			removed++
		}
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close orphan Windows transaction temp %q: %w", name, closeErr))
		}
	}
	return removed, retErr
}
// cleanupHostArgumentTransactionStoreEntry always closes the staging handle
// and preserves unlink/close failures for the caller.
func cleanupHostArgumentTransactionStoreEntry(file *os.File, unlink func(*os.File) error) error {
	return cleanupHostArgumentTransactionStoreEntryWithOps(file, unlink, func(file *os.File) error {
		return file.Close()
	})
}

// The close callback keeps cleanup error aggregation independently testable
// without relying on platform-specific repeated-close error values.
func cleanupHostArgumentTransactionStoreEntryWithOps(file *os.File, unlink func(*os.File) error, closeFile func(*os.File) error) error {
	if file == nil {
		return nil
	}
	var cleanupErr error
	if unlink == nil {
		cleanupErr = errors.Join(cleanupErr, errors.New("unlink staging entry: missing unlink operation"))
	} else if err := unlink(file); err != nil {
		cleanupErr = errors.Join(cleanupErr, fmt.Errorf("unlink staging entry: %w", err))
	}
	if closeFile == nil {
		cleanupErr = errors.Join(cleanupErr, errors.New("close staging handle: missing close operation"))
	} else if err := closeFile(file); err != nil {
		cleanupErr = errors.Join(cleanupErr, fmt.Errorf("close staging handle: %w", err))
	}
	return cleanupErr
}

type windowsTransactionStorePublicationOps struct {
	write  func(*os.File, []byte) (int, error)
	sync   func(*os.File) error
	link   func(*os.File, *os.File, string) error
	unlink func(*os.File) error
}

func nativeWindowsTransactionStorePublicationOps() windowsTransactionStorePublicationOps {
	return windowsTransactionStorePublicationOps{
		write:  func(file *os.File, data []byte) (int, error) { return file.Write(data) },
		sync:   func(file *os.File) error { return file.Sync() },
		link:   linkHostArgumentTransactionStoreEntryAt,
		unlink: unlinkHostArgumentTransactionStoreEntryAt,
	}
}

// publishHostArgumentTransactionStoreEntry is the failure-injectable staging
// protocol. A failure after linking is intentionally returned as ambiguous:
// cleanup is attempted, but callers must reconcile the immutable target.
func publishHostArgumentTransactionStoreEntry(temp, dir *os.File, targetName string, data []byte, ops windowsTransactionStorePublicationOps) error {
	return publishHostArgumentTransactionStoreEntryWithHook(temp, dir, targetName, data, ops, nil)
}

// The per-call hook is used only by subprocess crash-boundary tests.
func publishHostArgumentTransactionStoreEntryWithHook(temp, dir *os.File, targetName string, data []byte, ops windowsTransactionStorePublicationOps, crashHook func(string)) (retErr error) {
	reached := func(boundary string) {
		if crashHook != nil {
			crashHook(boundary)
		}
	}
	defer func() {
		if temp == nil {
			return
		}
		if cleanupErr := cleanupHostArgumentTransactionStoreEntry(temp, ops.unlink); cleanupErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: cleanup Windows transaction staging entry: %w", cleanupErr))
		}
		temp = nil
	}()

	if n, err := ops.write(temp, data); err != nil {
		return fmt.Errorf("govba: write Windows transaction temp: %w", err)
	} else if n != len(data) {
		return io.ErrShortWrite
	}
	reached("after-write")
	if err := ops.sync(temp); err != nil {
		return fmt.Errorf("govba: sync Windows transaction temp: %w", err)
	}
	reached("after-file-sync")
	if err := ops.link(temp, dir, targetName); err != nil {
		return err
	}
	reached("after-target-link")
	if err := ops.unlink(temp); err != nil {
		return fmt.Errorf("govba: remove Windows published transaction temp: %w", err)
	}
	reached("after-staging-unlink")
	// The staging name is gone. Do not attempt a second unlink if Close fails.
	if err := temp.Close(); err != nil {
		temp = nil
		return fmt.Errorf("govba: close Windows transaction staging handle: %w", err)
	}
	temp = nil
	return nil
}

// Publication creates, flushes, links, and deletes the staging entry using
// handles rooted at the already-open directory. The destination is never
// replaced; a collision is reported as os.ErrExist.
func publishHostArgumentTransactionStoreFile(root string, expected os.FileInfo, targetName string, data []byte) error {
	return publishHostArgumentTransactionStoreFileWithHook(root, expected, targetName, data, nil)
}

// publishHostArgumentTransactionStoreFileWithHook supplies deterministic
// subprocess crash boundaries without introducing process-global test hooks.
func publishHostArgumentTransactionStoreFileWithHook(root string, expected os.FileInfo, targetName string, data []byte, crashHook func(string)) (retErr error) {
	reached := func(boundary string) {
		if crashHook != nil {
			crashHook(boundary)
		}
	}
	if err := validateHostArgumentTransactionStoreEntryName(targetName); err != nil {
		return err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows transaction store directory: %w", closeErr))
		}
	}()

	var tempName string
	var temp *os.File
	for attempt := 0; attempt < 16; attempt++ {
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return fmt.Errorf("govba: generate Windows transaction temp name: %w", err)
		}
		tempName = ".govba-txn-" + hex.EncodeToString(token[:]) + ".tmp"
		temp, err = createHostArgumentTransactionStoreEntryAt(dir, tempName)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		reached("after-temp-create")
		break
	}
	if temp == nil {
		return fmt.Errorf("govba: unable to allocate unique Windows transaction temp entry")
	}
	return publishHostArgumentTransactionStoreEntryWithHook(temp, dir, targetName, data, nativeWindowsTransactionStorePublicationOps(), crashHook)
}

func syncHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) (retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows transaction store directory after sync: %w", closeErr))
		}
	}()
	// Match the repository-wide !unix durability contract: Windows does not
	// claim directory-entry flush support through Go's portable file API.
	return syncWALSnapshotDirectory(root)
}
