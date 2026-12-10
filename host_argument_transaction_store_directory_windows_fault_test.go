//go:build windows

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsTransactionStorePublicationStageFailuresAreObservable(t *testing.T) {
	tests := []struct {
		name       string
		failStage  string
		wantSync   int
		wantLink   int
		wantLinked bool
	}{
		{name: "write", failStage: "write"},
		{name: "sync", failStage: "sync", wantSync: 1},
		{name: "link", failStage: "link", wantSync: 1, wantLink: 1},
		{name: "unlink-after-link", failStage: "unlink", wantSync: 1, wantLink: 1, wantLinked: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stage.tmp")
			temp, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			dir, err := os.Open(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()

			injected := errors.New("injected " + tt.failStage + " failure")
			var syncCalls, linkCalls, unlinkCalls int
			ops := windowsTransactionStorePublicationOps{
				write: func(file *os.File, data []byte) (int, error) {
					if tt.failStage == "write" {
						return 0, injected
					}
					return file.Write(data)
				},
				sync: func(file *os.File) error {
					syncCalls++
					if tt.failStage == "sync" {
						return injected
					}
					return file.Sync()
				},
				link: func(*os.File, *os.File, string) error {
					linkCalls++
					if tt.failStage == "link" {
						return injected
					}
					return nil
				},
				unlink: func(*os.File) error {
					unlinkCalls++
					if tt.failStage == "unlink" && unlinkCalls == 1 {
						return injected
					}
					return os.Remove(path)
				},
			}

			err = publishHostArgumentTransactionStoreEntry(temp, dir, "record", []byte("payload"), ops)
			if !errors.Is(err, injected) {
				t.Fatalf("publication error=%v, want injected %s error", err, tt.failStage)
			}
			if syncCalls != tt.wantSync || linkCalls != tt.wantLink {
				t.Fatalf("sync calls=%d link calls=%d, want %d and %d", syncCalls, linkCalls, tt.wantSync, tt.wantLink)
			}
			if tt.wantLinked && linkCalls != 1 {
				t.Fatal("target publication stage was not reached")
			}
			if tt.failStage == "unlink" && unlinkCalls != 2 {
				t.Fatalf("unlink calls=%d, want initial failure plus deferred cleanup retry", unlinkCalls)
			}
			if _, statErr := temp.Stat(); !errors.Is(statErr, os.ErrClosed) {
				t.Fatalf("staging handle stat error=%v, want closed handle", statErr)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("staging path stat error=%v, want staging entry removed by cleanup", statErr)
			}
		})
	}
}
