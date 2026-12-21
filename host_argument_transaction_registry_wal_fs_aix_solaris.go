//go:build aix || solaris

package govba

import (
 "errors"
 "fmt"
 "os"
 "path/filepath"

 "golang.org/x/sys/unix"
)

func openHostArgumentTransactionWALDirectory(path string) (*os.File, error) {
 fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
 if err != nil { return nil, fmt.Errorf("govba: open pinned WAL directory: %w", err) }
 return os.NewFile(uintptr(fd), path), nil
}

func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
 if expectedDirectory == nil || !expectedDirectory.IsDir() { return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable") }
 directory, err := openHostArgumentTransactionWALDirectory(filepath.Dir(path))
 if err != nil { return nil, err }
 defer directory.Close()
 info, err := directory.Stat()
 if err != nil { return nil, err }
 if !os.SameFile(expectedDirectory, info) { return nil, fmt.Errorf("govba: WAL writer lease directory changed before marker creation") }
 return createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path, info, mode)
}

func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
 if directory == nil || expectedDirectory == nil { return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable") }
 info, err := directory.Stat()
 if err != nil { return nil, err }
 if !info.IsDir() || !os.SameFile(info, expectedDirectory) { return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity changed") }
 fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, uint32(mode.Perm()))
 if err != nil { return nil, fmt.Errorf("govba: create WAL writer lease marker relative to pinned directory: %w", err) }
 return os.NewFile(uintptr(fd), path), nil
}

func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) error {
 if directoryInfo == nil || markerInfo == nil { return fmt.Errorf("govba: WAL writer lease marker identity is unavailable") }
 directory, err := openHostArgumentTransactionWALDirectory(filepath.Dir(path))
 if err != nil { return err }
 defer directory.Close()
 return removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
}

func openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string) (*os.File, error) {
 if directory == nil { return nil, fmt.Errorf("govba: pinned WAL writer lease directory is unavailable") }
 if err := verifyHostArgumentTransactionWALWriterDirectory(&hostArgumentTransactionWALWriterLease{path:path, directory:directory, directoryInfo:func() os.FileInfo { info,_:=directory.Stat(); return info }()}); err != nil { return nil, err }
 fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
 if err != nil { return nil, err }
 file := os.NewFile(uintptr(fd), path)
 info, statErr := file.Stat()
 if statErr != nil || !info.Mode().IsRegular() {
  return nil, errors.Join(fmt.Errorf("govba: WAL writer lease marker is not a regular file"), statErr, file.Close())
 }
 if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil { return nil, errors.Join(err, file.Close()) }
 return file, nil
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
 return removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory,path,directoryInfo,markerInfo,nil)
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo, beforeQuarantine func() error) error {
 if directory == nil || directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
  return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
 }
 pinned, err := directory.Stat()
 if err != nil || !pinned.IsDir() || !os.SameFile(pinned,directoryInfo) { return fmt.Errorf("govba: pinned WAL writer lease directory identity changed") }
 fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
 if err != nil { return err }
 marker := os.NewFile(uintptr(fd), path)
 current, statErr := marker.Stat()
 if statErr != nil || !current.Mode().IsRegular() || !os.SameFile(markerInfo,current) {
  return errors.Join(fmt.Errorf("govba: WAL writer lease marker changed; refusing removal"), statErr, marker.Close())
 }
 if err := verifyHostArgumentTransactionWALSingleLink(marker); err != nil { return errors.Join(err, marker.Close()) }
 if err := marker.Close(); err != nil { return err }
 if beforeQuarantine != nil { return fmt.Errorf("govba: pre-quarantine test hook is unsupported without atomic quarantine on AIX/Solaris") }
 if err := unix.Unlinkat(int(directory.Fd()), filepath.Base(path), 0); err != nil { return fmt.Errorf("govba: unlink WAL writer lease marker relative to pinned directory: %w", err) }
 return nil
}
