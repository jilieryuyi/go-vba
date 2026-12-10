//go:build windows

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	transactionStoreFileReadData       = 0x0001
	transactionStoreFileReadAttributes = 0x0080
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

var transactionStoreNTDLL = syscall.NewLazyDLL("ntdll.dll")
var transactionStoreNtCreateFile = transactionStoreNTDLL.NewProc("NtCreateFile")

func openHostArgumentTransactionStoreDirectoryPlatform(root string, expected os.FileInfo) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(root)
	if err != nil { return nil, err }
	h, err := syscall.CreateFile(name,
		transactionStoreFileReadAttributes|transactionStoreSynchronize|1,
		transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete,
		nil, transactionStoreOpenExisting,
		transactionStoreBackupSemantics|transactionStoreOpenReparsePoint, 0)
	if err != nil { return nil, fmt.Errorf("govba: open Windows transaction store directory handle: %w", err) }
	file := os.NewFile(uintptr(h), root)
	info, err := file.Stat()
	if err != nil { _ = file.Close(); return nil, err }
	if !info.IsDir() || (expected != nil && !os.SameFile(expected, info)) {
		_ = file.Close()
		return nil, fmt.Errorf("govba: Windows transaction store directory identity changed")
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &native); err != nil { _ = file.Close(); return nil, err }
	if native.FileAttributes&transactionStoreFileAttributeReparse != 0 {
		_ = file.Close()
		return nil, fmt.Errorf("govba: Windows transaction store root is a reparse point")
	}
	return file, nil
}

func openHostArgumentTransactionStoreEntryAt(dir *os.File, name string) (*os.File, error) {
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
		transactionStoreFileReadData|transactionStoreFileReadAttributes|transactionStoreSynchronize,
		uintptr(unsafe.Pointer(&oa)), uintptr(unsafe.Pointer(&iosb)), 0,
		0x80, transactionStoreShareRead|transactionStoreShareWrite|transactionStoreShareDelete,
		transactionStoreFileOpen,
		transactionStoreFileNonDirectory|transactionStoreFileSynchronous|transactionStoreOpenReparsePoint,
		0, 0,
	)
	if status != 0 { return nil, fmt.Errorf("govba: NtCreateFile relative open %q failed with NTSTATUS 0x%08x", name, uint32(status)) }
	return os.NewFile(uintptr(handle), name), nil
}

// Windows opens the child relative to the already-verified directory handle.
// FILE_OPEN_REPARSE_POINT prevents following a final-component reparse point;
// the handle metadata check rejects reparse points and non-regular files.
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) ([]byte, error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil { return nil, err }
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil { return nil, err }
	defer file.Close()
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil { return nil, err }
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return nil, fmt.Errorf("govba: Windows transaction store entry %q is not a regular file", name)
	}
	info, err := file.Stat()
	if err != nil { return nil, err }
	if !info.Mode().IsRegular() { return nil, fmt.Errorf("govba: Windows transaction store entry %q is not regular", name) }
	return io.ReadAll(file)
}

func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) ([]os.DirEntry, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	return dir.ReadDir(-1)
}

// Windows publication and directory flushing remain on the conservative
// compatibility path until native handle-relative link publication and a
// supported directory-flush contract are implemented.
func publishHostArgumentTransactionStoreFile(root string, expected os.FileInfo, targetName string, data []byte) error {
	if err := validateHostArgumentTransactionStoreEntryName(targetName); err != nil { return err }
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return err }
	_ = dir.Close()
	temp, err := os.CreateTemp(root, ".govba-txn-*.tmp")
	if err != nil { return err }
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0600); err != nil { _ = temp.Close(); return err }
	if n, err := temp.Write(data); err != nil { _ = temp.Close(); return err } else if n != len(data) { _ = temp.Close(); return io.ErrShortWrite }
	if err := temp.Sync(); err != nil { _ = temp.Close(); return err }
	if err := temp.Close(); err != nil { return err }
	return os.Link(tempName, filepath.Join(root, targetName))
}

func syncHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) error {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return err }
	_ = dir.Close()
	// Match the repository-wide !unix durability contract: Windows does not
	// claim directory-entry flush support through Go's portable file API.
	return syncWALSnapshotDirectory(root)
}
