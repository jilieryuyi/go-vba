//go:build freebsd

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"syscall"

	"golang.org/x/sys/unix"
)

func TestFreeBSDWALLeaseRenameat2VersionGate(t *testing.T) {
	tests := []struct {
		osrel uint32
		want  bool
	}{
		{osrel: 1500999, want: false},
		{osrel: 1501000, want: true},
		{osrel: 1599999, want: true},
		{osrel: 1600000, want: true},
	}
	for _, test := range tests {
		if got := freeBSDSupportsWALLeaseRenameat2(test.osrel); got != test.want {
			t.Errorf("freeBSDSupportsWALLeaseRenameat2(%d) = %v, want %v", test.osrel, got, test.want)
		}
	}
}

func TestFreeBSDWALLeaseRemovalRestoresReplacementAfterQuarantine(t *testing.T) {
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		t.Fatalf("read FreeBSD kernel release: %v", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		t.Skipf("renameat2 is unavailable before FreeBSD 15.1 (kern.osreldate=%d)", osrel)
	}

	directoryPath := t.TempDir()
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	path := filepath.Join(directoryPath, "writer.lease")
	displacedPath := path + ".displaced"
	const original = "original lease marker"
	const replacement = "replacement must not be removed"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, path, directoryInfo, markerInfo, func() error {
			if err := os.Rename(path, displacedPath); err != nil {
				return err
			}
			return os.WriteFile(path, []byte(replacement), 0600)
		},
	)
	if err == nil {
		t.Fatal("replacement marker was accepted and removed")
	}

	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != original {
		t.Fatalf("original marker changed: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALLeaseRemovalRefusesUnsupportedFilesystem(t *testing.T) {
	directoryPath := t.TempDir()
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	path := filepath.Join(directoryPath, "writer.lease")
	const marker = "original lease marker"
	if err := os.WriteFile(path, []byte(marker), 0600); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = removeFreeBSDWALWriterLeaseMarkerAtDirectoryWithRename(
		directory, filepath.Base(path), path, markerInfo, nil,
		func(int, string, string) error { return syscall.EOPNOTSUPP },
	)
	if !errors.Is(err, syscall.EOPNOTSUPP) {
		t.Fatalf("cleanup error = %v, want EOPNOTSUPP", err)
	}
	currentInfo, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(markerInfo, currentInfo) {
		t.Fatalf("unsupported filesystem changed marker identity: info=%v err=%v", currentInfo, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != marker {
		t.Fatalf("unsupported filesystem changed marker data: data=%q err=%v", got, readErr)
	}
	if !os.SameFile(directoryInfo, mustStatDirectory(t, directory)) {
		t.Fatal("pinned directory identity changed")
	}
}

func mustStatDirectory(t *testing.T, directory *os.File) os.FileInfo {
	t.Helper()
	info, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return info
}
