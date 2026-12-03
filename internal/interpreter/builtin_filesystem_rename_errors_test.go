package interpreter

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type renameFailureFileSystem struct {
	*testFileSystem
	renameErr error
}

func (fs *renameFailureFileSystem) RenameFile(source, destination string) error {
	return fs.renameErr
}

func TestNameStatementMapsProviderErrorsEndToEnd(t *testing.T) {
	tests := []struct {
		name        string
		providerErr error
		wantNumber  int
		wantDesc    string
	}{
		{name: "source missing", providerErr: fmt.Errorf("source lookup: %w", fs.ErrNotExist), wantNumber: 53, wantDesc: "File not found"},
		{name: "destination exists", providerErr: fmt.Errorf("destination check: %w", fs.ErrExist), wantNumber: 58, wantDesc: "File already exists"},
		{name: "different drive", providerErr: fmt.Errorf("volume check: %w", ErrDifferentDrive), wantNumber: 74, wantDesc: "Can't rename with different drive"},
		{name: "path access", providerErr: fmt.Errorf("sandbox policy: %w", ErrPathFileAccess), wantNumber: 75, wantDesc: "Path/File access error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider := &renameFailureFileSystem{
				testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{"old.txt": {Size: 7}}},
				renameErr:      test.providerErr,
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(provider)

			err := executeFilesystemStatementForTest(t, ctx, `Name "old.txt" As "new.txt"`)
			if err == nil {
				t.Fatal("Name unexpectedly succeeded")
			}
			if !errors.Is(err, test.providerErr) {
				t.Fatalf("Name error %v does not retain provider error %v", err, test.providerErr)
			}
			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != test.wantNumber || mapped.Description != test.wantDesc {
				t.Fatalf("mapped error = %#v, want (%d, %q)", mapped, test.wantNumber, test.wantDesc)
			}
		})
	}
}

func TestNameStatementRequiresRenameCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(&metadataOnlyFileSystem{})
	err := executeFilesystemStatementForTest(t, ctx, `Name "old.txt" As "new.txt"`)
	if err == nil {
		t.Fatal("Name must fail when the provider does not implement FileSystemRenamer")
	}
	if errors.Is(err, ErrBadFileNumber) || errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("missing capability was misclassified as a VBA file-number/open error: %v", err)
	}
}

func TestNameStatementPreservesHostErrorMetadataFromProvider(t *testing.T) {
	hostErr := runtime.NewHostError(
		440,
		"Office storage rename was rejected",
		"Office.FileSystem.Rename",
		"office-help.chm",
		17,
		fs.ErrPermission,
	)
	provider := &renameFailureFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{"old.txt": {Size: 7}}},
		renameErr:      hostErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	err := executeFilesystemStatementForTest(t, ctx, `Name "old.txt" As "new.txt"`)
	mapped := MapExecutionError(err)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "Office storage rename was rejected" ||
		mapped.Source != "Office.FileSystem.Rename" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 17 {
		t.Fatalf("provider HostError metadata was not preserved: %#v", mapped)
	}
	if !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatalf("mapped cause %v does not retain fs.ErrPermission", mapped.Cause)
	}
}
