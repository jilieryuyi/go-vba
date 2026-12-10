//go:build windows

package govba

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsTransactionStorePublicationCrashHelper(t *testing.T) {
	root := os.Getenv("GOVBA_TXN_PUBLISH_CRASH_ROOT")
	boundary := os.Getenv("GOVBA_TXN_PUBLISH_CRASH_BOUNDARY")
	if root == "" || boundary == "" {
		return
	}
	info, err := os.Stat(root)
	if err != nil {
		os.Exit(91)
	}
	err = publishHostArgumentTransactionStoreFileWithHook(root, info, "immutable.record", []byte("windows-crash-boundary-payload"), func(reached string) {
		if reached == boundary {
			os.Exit(92)
		}
	})
	if err != nil {
		os.Exit(93)
	}
	os.Exit(94)
}

func TestWindowsTransactionStorePublicationProcessCrashBoundaries(t *testing.T) {
	boundaries := []struct {
		name           string
		targetExpected bool
		tempExpected   bool
	}{
		{name: "after-temp-create", tempExpected: true},
		{name: "after-write", tempExpected: true},
		{name: "after-file-sync", tempExpected: true},
		{name: "after-target-link", targetExpected: true, tempExpected: true},
		{name: "after-staging-unlink", targetExpected: true},
	}

	for _, boundary := range boundaries {
		t.Run(boundary.name, func(t *testing.T) {
			root := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsTransactionStorePublicationCrashHelper$")
			cmd.Env = append(os.Environ(),
				"GOVBA_TXN_PUBLISH_CRASH_ROOT="+root,
				"GOVBA_TXN_PUBLISH_CRASH_BOUNDARY="+boundary.name,
			)
			runErr := cmd.Run()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 92 {
				t.Fatalf("child error=%v, want exit 92 at %s", runErr, boundary.name)
			}

			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			targetFound, tempFound := false, false
			for _, entry := range entries {
				switch {
				case entry.Name() == "immutable.record":
					targetFound = true
				case strings.HasPrefix(entry.Name(), ".govba-txn-") && strings.HasSuffix(entry.Name(), ".tmp"):
					tempFound = true
					// The child has exited, so its handle is closed. The test
					// harness removes only the uniquely named staging artifact.
					if err := os.Remove(filepath.Join(root, entry.Name())); err != nil {
						t.Fatal(err)
					}
				}
			}
			if targetFound != boundary.targetExpected || tempFound != boundary.tempExpected {
				t.Fatalf("after %s: target=%t temp=%t; want target=%t temp=%t",
					boundary.name, targetFound, tempFound, boundary.targetExpected, boundary.tempExpected)
			}
			if boundary.targetExpected {
				got, err := os.ReadFile(filepath.Join(root, "immutable.record"))
				if err != nil || string(got) != "windows-crash-boundary-payload" {
					t.Fatalf("target after %s=%q err=%v", boundary.name, got, err)
				}
			} else if _, err := os.Stat(filepath.Join(root, "immutable.record")); !os.IsNotExist(err) {
				t.Fatalf("target unexpectedly exists after %s: %v", boundary.name, err)
			}
			remaining, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			wantEntries := 0
			if boundary.targetExpected {
				wantEntries = 1
			}
			if len(remaining) != wantEntries {
				t.Fatalf("entries after recovery cleanup=%v, want %d", remaining, wantEntries)
			}
		})
	}
}
