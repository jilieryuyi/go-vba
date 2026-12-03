package interpreter

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestOpenStatementPropagatesProviderClassificationToErrNumber(t *testing.T) {
	tests := []struct {
		name        string
		providerErr error
		wantNumber  int64
	}{
		{name: "missing file", providerErr: fs.ErrNotExist, wantNumber: 53},
		{name: "missing parent path", providerErr: ErrPathNotFound, wantNumber: 76},
		{name: "wrapped missing parent path", providerErr: fmt.Errorf("host adapter: %w", ErrPathNotFound), wantNumber: 76},
		{name: "joined missing parent path", providerErr: errors.Join(errors.New("open failed"), ErrPathNotFound), wantNumber: 76},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(&openFailureFileSystem{
				testFileSystem: filesystemFixture(),
				openErr:        test.providerErr,
			})

			if err := executeFileSourceResultForTest(ctx, `On Error Resume Next
Open "missing/item.txt" For Input As #61`); err != nil {
				t.Fatalf("execute Open statement: %v", err)
			}

			value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil {
				t.Fatalf("convert Err.Number: %v", err)
			}
			if got != test.wantNumber {
				t.Fatalf("Err.Number = %d, want %d", got, test.wantNumber)
			}
			if ctx.openFiles[61] != nil {
				t.Fatal("failed Open statement left a file number registered")
			}
		})
	}
}

func TestFileCopyPreservesMissingDestinationPathClassification(t *testing.T) {
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
		copyErr:        ErrPathNotFound,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	_, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("source.txt", "missing-parent/copy.txt")`))
	if err == nil {
		t.Fatal("FileCopy unexpectedly succeeded")
	}
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("FileCopy error %v does not retain ErrPathNotFound", err)
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 76 || mapped.Description != "Path not found" {
		t.Fatalf("mapped error = %#v, want VBA 76 Path not found", mapped)
	}
}

func TestRmDirPreservesProviderSpecificNonEmptyDirectoryError(t *testing.T) {
	hostErr := runtime.NewHostError(
		75,
		"Path/File access error",
		"Test.FileSystem.RemoveDir",
		"",
		0,
		errors.New("directory is not empty"),
	)
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
		removeDirErr:   hostErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	_, err := ctx.Evaluate(parseExpressionForContext(`RmDir("folder")`))
	if err == nil {
		t.Fatal("RmDir unexpectedly succeeded")
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 75 || mapped.Description != "Path/File access error" ||
		mapped.Source != "Test.FileSystem.RemoveDir" {
		t.Fatalf("mapped error = %#v, want provider-specified VBA 75 metadata", mapped)
	}
	if !errors.Is(mapped.Cause, hostErr) && !errors.Is(mapped.Cause, errors.Unwrap(hostErr)) {
		// MapError retains the HostError's underlying Cause rather than the
		// HostError wrapper itself.
		if !errors.Is(mapped.Cause, errors.New("directory is not empty")) {
			if mapped.Cause == nil || mapped.Cause.Error() != "directory is not empty" {
				t.Fatalf("mapped cause = %v, want original non-empty-directory cause", mapped.Cause)
			}
		}
	}
}

type rangeLockFailureStream struct {
	VBAFileStream
	lockErr       error
	unlockErr     error
	unlockAllErr  error
	lockCalls     int
	unlockCalls   int
	unlockAllCalls int
}

func (s *rangeLockFailureStream) LockFileRange(int64, int64) error {
	s.lockCalls++
	return s.lockErr
}

func (s *rangeLockFailureStream) UnlockFileRange(int64, int64) error {
	s.unlockCalls++
	return s.unlockErr
}

func (s *rangeLockFailureStream) UnlockAllFileRanges() error {
	s.unlockAllCalls++
	return s.unlockAllErr
}

func TestLockUnlockProviderFailuresDoNotCorruptLocalLockState(t *testing.T) {
	stream := &rangeLockFailureStream{lockErr: errors.New("provider lock failed")}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.openFiles[1] = &vbaOpenFile{mode: VBAFileBinary, stream: stream}
	start, end := int64(2), int64(5)

	if err := ctx.LockFileNumber(1, &start, &end); err == nil {
		t.Fatal("Lock should preserve provider failure")
	}
	if len(ctx.openFiles[1].locked) != 0 {
		t.Fatalf("failed Lock changed local state: %#v", ctx.openFiles[1].locked)
	}

	stream.lockErr = nil
	if err := ctx.LockFileNumber(1, &start, &end); err != nil {
		t.Fatalf("Lock after provider recovery: %v", err)
	}
	if len(ctx.openFiles[1].locked) != 1 {
		t.Fatalf("successful Lock state = %#v, want one range", ctx.openFiles[1].locked)
	}

	stream.unlockErr = errors.New("provider unlock failed")
	if err := ctx.UnlockFileNumber(1, &start, &end); err == nil {
		t.Fatal("Unlock should preserve provider failure")
	}
	if len(ctx.openFiles[1].locked) != 1 {
		t.Fatalf("failed Unlock lost local lock state: %#v", ctx.openFiles[1].locked)
	}

	stream.unlockErr = nil
	if err := ctx.UnlockFileNumber(1, &start, &end); err != nil {
		t.Fatalf("Unlock after provider recovery: %v", err)
	}
	if len(ctx.openFiles[1].locked) != 0 {
		t.Fatalf("successful Unlock left local state: %#v", ctx.openFiles[1].locked)
	}

	if err := ctx.LockFileNumber(1, nil, nil); err != nil {
		t.Fatalf("whole-file Lock: %v", err)
	}
	stream.unlockAllErr = errors.New("provider unlock-all failed")
	if err := ctx.UnlockFileNumber(1, nil, nil); err == nil {
		t.Fatal("Unlock all should preserve provider failure")
	}
	if len(ctx.openFiles[1].locked) != 1 {
		t.Fatalf("failed Unlock all lost local lock state: %#v", ctx.openFiles[1].locked)
	}

	stream.unlockAllErr = nil
	if err := ctx.UnlockFileNumber(1, nil, nil); err != nil {
		t.Fatalf("Unlock all after provider recovery: %v", err)
	}
	if len(ctx.openFiles[1].locked) != 0 {
		t.Fatalf("successful Unlock all left local state: %#v", ctx.openFiles[1].locked)
	}
}
