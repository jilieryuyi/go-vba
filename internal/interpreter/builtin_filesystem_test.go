package interpreter

import (
	"errors"
	"fmt"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"io/fs"
	"path"
	"strings"
	"testing"
	"time"
)

// Source: internal/interpreter/builtin_filesystem_contract_regression_test.go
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
	// MapError retains the HostError's underlying Cause rather than the
	// HostError wrapper itself.
	if mapped.Cause == nil || mapped.Cause.Error() != "directory is not empty" {
		t.Fatalf("mapped cause = %v, want original non-empty-directory cause", mapped.Cause)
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
	ctx.openFiles[1] = &vbaOpenFile{mode: VBAFileBinary, access: VBAFileReadWrite, stream: stream}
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

// Source: internal/interpreter/builtin_filesystem_copy_path_errors_test.go
func TestFileCopyDistinguishesMissingFileFromMissingPath(t *testing.T) {
	tests := []struct {
		name       string
		providerErr error
		wantNumber int
		wantDesc   string
		wantCause  error
	}{
		{
			name:        "source file missing",
			providerErr: fs.ErrNotExist,
			wantNumber:  53,
			wantDesc:    "File not found",
			wantCause:   fs.ErrNotExist,
		},
		{
			name:        "parent path missing",
			providerErr: ErrPathNotFound,
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
		{
			name:        "wrapped parent path missing",
			providerErr: errors.Join(errors.New("provider copy failed"), ErrPathNotFound),
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider := &filesystemMutationFailureProvider{
				testFileSystem: filesystemFixture(),
				copyErr:        test.providerErr,
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(provider)

			_, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("source.txt", "copy.txt")`))
			if err == nil {
				t.Fatal("FileCopy unexpectedly succeeded")
			}
			if !errors.Is(err, test.wantCause) {
				t.Fatalf("FileCopy error %v does not retain provider cause %v", err, test.wantCause)
			}

			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != test.wantNumber || mapped.Description != test.wantDesc {
				t.Fatalf("mapped error = %#v, want (%d, %q)", mapped, test.wantNumber, test.wantDesc)
			}
		})
	}
}

// Source: internal/interpreter/builtin_filesystem_kill_path_errors_test.go
func TestKillDelegatesMissingTargetClassificationToMutator(t *testing.T) {
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
		statErr:        fs.ErrNotExist,
		removeErr:      fs.ErrNotExist,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	_, err := ctx.Evaluate(parseExpressionForContext(`Kill("missing.txt")`))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Kill error %v does not retain fs.ErrNotExist", err)
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 53 || mapped.Description != "File not found" {
		t.Fatalf("Kill mapped error = %#v, want VBA 53 File not found", mapped)
	}
}

func TestKillPreservesProviderPathNotFoundClassification(t *testing.T) {
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
		statErr:        fs.ErrNotExist,
		removeErr:      ErrPathNotFound,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	_, err := ctx.Evaluate(parseExpressionForContext(`Kill("missing-parent/source.txt")`))
	if err == nil {
		t.Fatal("Kill unexpectedly succeeded")
	}
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("Kill error %v does not retain ErrPathNotFound", err)
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 76 || mapped.Description != "Path not found" {
		t.Fatalf("mapped error = %#v, want VBA 76 Path not found", mapped)
	}
}

// Source: internal/interpreter/builtin_filesystem_mutation_errors_test.go
type filesystemMutationFailureProvider struct {
	*testFileSystem
	statErr      error
	copyErr      error
	removeErr    error
	removeAllErr error
	makeDirErr   error
	removeDirErr error
	changeDirErr error
	setAttrErr   error
}

func (p *filesystemMutationFailureProvider) Stat(path string) (VBAFileInfo, error) {
	if p.statErr != nil {
		return VBAFileInfo{}, p.statErr
	}
	return p.testFileSystem.Stat(path)
}

func (p *filesystemMutationFailureProvider) CopyFile(string, string) error {
	return p.copyErr
}
func (p *filesystemMutationFailureProvider) RemoveFile(string) error {
	return p.removeErr
}
func (p *filesystemMutationFailureProvider) RemoveFiles(string) error {
	return p.removeAllErr
}
func (p *filesystemMutationFailureProvider) MakeDir(string) error {
	return p.makeDirErr
}
func (p *filesystemMutationFailureProvider) RemoveDir(string) error {
	return p.removeDirErr
}
func (p *filesystemMutationFailureProvider) ChangeDir(string) error {
	return p.changeDirErr
}
func (p *filesystemMutationFailureProvider) SetAttributes(string, int32) error {
	return p.setAttrErr
}

func TestFilesystemMutationBuiltinsPreserveProviderErrorClassification(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		provider   func() *filesystemMutationFailureProvider
		wantNumber int
		wantDesc   string
	}{
		{
			name: "FileCopy destination exists", expression: `FileCopy("source.txt", "copy.txt")`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), copyErr: fs.ErrExist}
			},
			wantNumber: 58, wantDesc: "File already exists",
		},
		{
			name: "Kill permission denied", expression: `Kill("source.txt")`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), removeErr: fs.ErrPermission}
			},
			wantNumber: 70, wantDesc: "Permission denied",
		},
		{
			name: "Kill wildcard no match", expression: `Kill("*.missing")`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), removeAllErr: fs.ErrNotExist}
			},
			wantNumber: 53, wantDesc: "File not found",
		},
		{
			name: "MkDir already exists", expression: `MkDir("newdir")`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), makeDirErr: fs.ErrExist}
			},
			wantNumber: 58, wantDesc: "File already exists",
		},
		{
			name: "RmDir permission denied", expression: `RmDir("folder")`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), removeDirErr: fs.ErrPermission}
			},
			wantNumber: 70, wantDesc: "Permission denied",
		},
		{
			name: "ChDir permission denied", expression: `ChDir("folder")`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), changeDirErr: fs.ErrPermission}
			},
			wantNumber: 70, wantDesc: "Permission denied",
		},
		{
			name: "SetAttr permission denied", expression: `SetAttr("source.txt", 1)`,
			provider: func() *filesystemMutationFailureProvider {
				return &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), setAttrErr: fs.ErrPermission}
			},
			wantNumber: 70, wantDesc: "Permission denied",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(test.provider())
			_, err := ctx.Evaluate(parseExpressionForContext(test.expression))
			if err == nil {
				t.Fatal("filesystem operation unexpectedly succeeded")
			}
			var wantCause error
			switch test.wantNumber {
			case 53:
				wantCause = fs.ErrNotExist
			case 58:
				wantCause = fs.ErrExist
			case 70:
				wantCause = fs.ErrPermission
			}
			if !errors.Is(err, wantCause) {
				t.Fatalf("operation error %v does not retain provider cause %v", err, wantCause)
			}
			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != test.wantNumber || mapped.Description != test.wantDesc {
				t.Fatalf("mapped error = %#v, want (%d, %q)", mapped, test.wantNumber, test.wantDesc)
			}
		})
	}
}

func filesystemFixture() *testFileSystem {
	return &testFileSystem{entries: map[string]VBAFileInfo{
		"source.txt": {Size: 12},
		"folder":     {IsDir: true, Attributes: vbDirectoryAttr},
	}}
}

func TestFilesystemMutationBuiltinsPreserveWrappedHostError(t *testing.T) {
	hostErr := fmt.Errorf("adapter wrapper: %w", fs.ErrPermission)
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
		removeErr:      hostErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)
	_, err := ctx.Evaluate(parseExpressionForContext(`Kill("source.txt")`))
	if err == nil {
		t.Fatal("Kill unexpectedly succeeded")
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 70 {
		t.Fatalf("mapped error = %#v, want VBA 70", mapped)
	}
	if !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatalf("mapped cause %v does not retain fs.ErrPermission", mapped.Cause)
	}
}

// Source: internal/interpreter/builtin_filesystem_open_file_guard_test.go
func TestFileCopyAndKillRejectOpenFiles(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		openPath   string
	}{
		{name: "FileCopy open source", expression: `FileCopy("source.txt", "copy.txt")`, openPath: "source.txt"},
		{name: "FileCopy open destination", expression: `FileCopy("source.txt", "copy.txt")`, openPath: "copy.txt"},
		{name: "Kill open file", expression: `Kill("source.txt")`, openPath: "source.txt"},
		{name: "SetAttr open file", expression: `SetAttr("source.txt", 1)`, openPath: "source.txt"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(&filesystemMutationFailureProvider{testFileSystem: filesystemFixture()})
			ctx.openFiles[1] = &vbaOpenFile{
				path: test.openPath, mode: VBAFileInput, access: VBAFileRead,
				stream: &memoryVBAStream{},
			}
			_, err := ctx.Evaluate(parseExpressionForContext(test.expression))
			if !errors.Is(err, ErrFileAlreadyOpen) {
				t.Fatalf("operation error = %v, want ErrFileAlreadyOpen", err)
			}
			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != 55 || mapped.Description != "File already open" {
				t.Fatalf("mapped error = %#v, want VBA 55 File already open", mapped)
			}
		})
	}
}

func TestFileCopyAndKillUseProviderPathIdentityForOpenFiles(t *testing.T) {
	provider := &caseInsensitivePathIdentityFileSystem{
		testFileSystem: filesystemFixture(),
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)
	ctx.openFiles[1] = &vbaOpenFile{
		path: `DOCS\SOURCE.TXT`, mode: VBAFileInput, access: VBAFileRead,
		stream: &memoryVBAStream{},
	}
	for _, expression := range []string{
		`FileCopy("docs/source.txt", "copy.txt")`,
		`Kill("docs/source.txt")`,
		`SetAttr("docs/source.txt", 1)`,
	} {
		_, err := ctx.Evaluate(parseExpressionForContext(expression))
		if !errors.Is(err, ErrFileAlreadyOpen) {
			t.Fatalf("%s error = %v, want ErrFileAlreadyOpen", expression, err)
		}
	}
}


func TestKillWildcardPreservesProviderOpenFileError(t *testing.T) {
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
		removeAllErr:   ErrFileAlreadyOpen,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)
	ctx.openFiles[1] = &vbaOpenFile{
		path: "source.txt", mode: VBAFileInput, access: VBAFileRead,
		stream: &memoryVBAStream{},
	}
	_, err := ctx.Evaluate(parseExpressionForContext(`Kill("*.txt")`))
	if !errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("wildcard Kill error = %v, want ErrFileAlreadyOpen", err)
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 55 {
		t.Fatalf("wildcard Kill mapped error = %#v, want VBA 55", mapped)
	}
}

// Source: internal/interpreter/builtin_filesystem_path_errors_test.go
func TestDirectoryOperationsMapMissingPathToVBA76(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		provider   *filesystemMutationFailureProvider
	}{
		{
			name:       "MkDir parent path missing",
			expression: `MkDir("missing-parent/new-folder")`,
			provider: &filesystemMutationFailureProvider{
				testFileSystem: filesystemFixture(),
				makeDirErr:     ErrPathNotFound,
			},
		},
		{
			name:       "RmDir target path missing",
			expression: `RmDir("missing-folder")`,
			provider:   &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), statErr: fs.ErrNotExist},
		},
		{
			name:       "ChDir target path missing",
			expression: `ChDir("missing-folder")`,
			provider:   &filesystemMutationFailureProvider{testFileSystem: filesystemFixture(), statErr: fs.ErrNotExist},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(test.provider)
			_, err := ctx.Evaluate(parseExpressionForContext(test.expression))
			if err == nil {
				t.Fatal("directory operation unexpectedly succeeded")
			}
			if !errors.Is(err, ErrPathNotFound) {
				t.Fatalf("operation error %v does not retain ErrPathNotFound", err)
			}
			if !errors.Is(err, fs.ErrNotExist) && test.name != "MkDir parent path missing" {
				t.Fatalf("missing directory error %v does not retain fs.ErrNotExist", err)
			}
			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != 76 || mapped.Description != "Path not found" {
				t.Fatalf("mapped error = %#v, want VBA 76 Path not found", mapped)
			}
		})
	}
}


type filesystemStatFailureProvider struct {
	*testFileSystem
	statErr error
}

func (p *filesystemStatFailureProvider) Stat(string) (VBAFileInfo, error) {
	return VBAFileInfo{}, p.statErr
}

func TestFilesystemMetadataBuiltinsMapStatFailuresToVBARuntimeErrors(t *testing.T) {
	tests := []struct {
		name        string
		expression  string
		providerErr error
		wantNumber  int
		wantDesc    string
	}{
		{name: "FileLen missing file", expression: "FileLen(\"missing.txt\")", providerErr: fs.ErrNotExist, wantNumber: 53, wantDesc: "File not found"},
		{name: "FileDateTime missing file", expression: "FileDateTime(\"missing.txt\")", providerErr: fs.ErrNotExist, wantNumber: 53, wantDesc: "File not found"},
		{name: "GetAttr missing file", expression: "GetAttr(\"missing.txt\")", providerErr: fs.ErrNotExist, wantNumber: 53, wantDesc: "File not found"},
		{name: "SetAttr missing file", expression: "SetAttr(\"missing.txt\", 1)", providerErr: fs.ErrNotExist, wantNumber: 53, wantDesc: "File not found"},
		{name: "FileLen missing path", expression: "FileLen(\"missing-parent/file.txt\")", providerErr: ErrPathNotFound, wantNumber: 76, wantDesc: "Path not found"},
		{name: "FileDateTime missing path", expression: "FileDateTime(\"missing-parent/file.txt\")", providerErr: ErrPathNotFound, wantNumber: 76, wantDesc: "Path not found"},
		{name: "GetAttr missing path", expression: "GetAttr(\"missing-parent/file.txt\")", providerErr: ErrPathNotFound, wantNumber: 76, wantDesc: "Path not found"},
		{name: "SetAttr missing path", expression: "SetAttr(\"missing-parent/file.txt\", 1)", providerErr: ErrPathNotFound, wantNumber: 76, wantDesc: "Path not found"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(&filesystemStatFailureProvider{
				testFileSystem: filesystemFixture(),
				statErr:        test.providerErr,
			})

			_, err := ctx.Evaluate(parseExpressionForContext(test.expression))
			if err == nil {
				t.Fatal("metadata builtin unexpectedly succeeded")
			}
			if !errors.Is(err, test.providerErr) {
				t.Fatalf("operation error %v does not retain provider error %v", err, test.providerErr)
			}
			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != test.wantNumber || mapped.Description != test.wantDesc {
				t.Fatalf("mapped error = %#v, want VBA %d %q", mapped, test.wantNumber, test.wantDesc)
			}
		})
	}
}

// Source: internal/interpreter/builtin_filesystem_rename_errors_test.go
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

// Source: internal/interpreter/builtin_filesystem_test.go
type testFileSystem struct {
	entries map[string]VBAFileInfo
	current string
	currentDrive string
	driveDirs map[string]string
}

func (fs *testFileSystem) Stat(path string) (VBAFileInfo, error) {
	info, ok := fs.entries[path]
	if !ok {
		return VBAFileInfo{}, errors.New("file not found")
	}
	return info, nil
}

func (fs *testFileSystem) CurrentDir() (string, error) { return fs.current, nil }

func (fs *testFileSystem) ChangeDrive(drive string) error {
	if fs.driveDirs == nil {
		return errors.New("drive not found")
	}
	directory, ok := fs.driveDirs[drive]
	if !ok {
		return errors.New("drive not found")
	}
	fs.currentDrive, fs.current = drive, directory
	return nil
}

func (fs *testFileSystem) CurrentDirForDrive(drive string) (string, error) {
	if fs.driveDirs == nil {
		return "", errors.New("drive not found")
	}
	directory, ok := fs.driveDirs[drive]
	if !ok {
		return "", errors.New("drive not found")
	}
	return directory, nil
}

func (fs *testFileSystem) SetAttributes(name string, attributes int32) error {
	info, ok := fs.entries[name]
	if !ok {
		return errors.New("file not found")
	}
	const mutableAttributes = int32(1 | 2 | 4 | 32)
	if attributes & ^mutableAttributes != 0 {
		return errors.New("unsupported attributes")
	}
	info.Attributes = (info.Attributes &^ mutableAttributes) | attributes
	fs.entries[name] = info
	return nil
}

func (fs *testFileSystem) CopyFile(source, destination string) error {
	info, ok := fs.entries[source]
	if !ok {
		return errors.New("source file not found")
	}
	if vbaFileInfoIsDir(info) {
		return errors.New("source is a directory")
	}
	if _, exists := fs.entries[destination]; exists {
		return errors.New("destination already exists")
	}
	fs.entries[destination] = info
	return nil
}

func (fs *testFileSystem) RemoveFile(path string) error {
	info, ok := fs.entries[path]
	if !ok {
		return errors.New("file not found")
	}
	if vbaFileInfoIsDir(info) {
		return errors.New("path is a directory")
	}
	delete(fs.entries, path)
	return nil
}

func (fs *testFileSystem) RenameFile(source, destination string) error {
	info, exists := fs.entries[source]
	if !exists {
		return errors.New("source path not found")
	}
	if _, exists := fs.entries[destination]; exists {
		return errors.New("destination already exists")
	}
	fs.entries[destination] = info
	delete(fs.entries, source)
	return nil
}

func (fs *testFileSystem) MakeDir(name string) error {
	if _, exists := fs.entries[name]; exists {
		return errors.New("path already exists")
	}
	fs.entries[name] = VBAFileInfo{IsDir: true, Attributes: vbDirectoryAttr}
	return nil
}

func (fs *testFileSystem) RemoveDir(name string) error {
	info, exists := fs.entries[name]
	if !exists {
		return errors.New("directory not found")
	}
	if !vbaFileInfoIsDir(info) {
		return errors.New("path is not a directory")
	}
	prefix := strings.TrimRight(name, "/\\") + "/"
	for child := range fs.entries {
		if strings.HasPrefix(child, prefix) {
			return errors.New("directory is not empty")
		}
	}
	delete(fs.entries, name)
	return nil
}

func (fs *testFileSystem) ChangeDir(name string) error {
	info, exists := fs.entries[name]
	if !exists || !vbaFileInfoIsDir(info) {
		return errors.New("directory not found")
	}
	fs.current = name
	return nil
}

func (fs *testFileSystem) RemoveFiles(pattern string) error {
	directory, mask := path.Split(strings.ReplaceAll(pattern, "\\", "/"))
	if directory == "" {
		directory = "."
	}
	if mask == "" {
		return errors.New("empty wildcard pattern")
	}
	matched := 0
	for name, info := range fs.entries {
		entryDirectory, entryName := path.Split(strings.ReplaceAll(name, "\\", "/"))
		if entryDirectory == "" {
			entryDirectory = "."
		}
		if entryDirectory != directory || vbaFileInfoIsDir(info) {
			continue
		}
		ok, err := path.Match(mask, entryName)
		if err != nil {
			return err
		}
		if ok {
			delete(fs.entries, name)
			matched++
		}
	}
	if matched == 0 {
		return errors.New("no files matched")
	}
	return nil
}

func (fs *testFileSystem) ReadDir(directory string) ([]VBAFileEntry, error) {
	if directory != "." && directory != "/workspace/project" {
		return nil, errors.New("directory not found")
	}
	return []VBAFileEntry{
		{Name: "alpha.txt", Attributes: vbArchiveAttr},
		{Name: "beta.TXT", Attributes: vbReadOnlyAttr},
		{Name: "README", Attributes: vbArchiveAttr},
		{Name: "hidden.txt", Attributes: vbHiddenAttr},
		{Name: "subdir", IsDir: true},
		{Name: "attribute-dir", Attributes: vbDirectoryAttr},
		{Name: "file1.txt", Attributes: vbArchiveAttr},
		{Name: "fileA.txt", Attributes: vbArchiveAttr},
		{Name: "afile.txt", Attributes: vbArchiveAttr},
		{Name: "bfile.txt", Attributes: vbArchiveAttr},
		{Name: "cfile.txt", Attributes: vbArchiveAttr},
	}, nil
}

func TestFilesystemBuiltinsUseInjectedCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	when := time.Date(2026, 12, 1, 9, 30, 0, 0, time.Local)
	ctx.SetFileSystem(&testFileSystem{
		entries: map[string]VBAFileInfo{
			"report.docx": {Size: 1234, ModifiedAt: when, Attributes: 1},
			"assets":      {ModifiedAt: when, IsDir: true},
		},
		current: "/workspace/project",
	})

	tests := []struct {
		expression string
		kind       runtime.Kind
		number     int64
		text       string
		date       time.Time
	}{
		{expression: "FileLen(\"report.docx\")", kind: runtime.LongKind, number: 1234},
		{expression: "GetAttr(\"report.docx\")", kind: runtime.IntegerKind, number: 1},
		{expression: "GetAttr(\"assets\")", kind: runtime.IntegerKind, number: 16},
		{expression: "CurDir()", kind: runtime.StringKind, text: "/workspace/project"},
		{expression: "CurDir(\"\")", kind: runtime.StringKind, text: "/workspace/project"},
		{expression: "FileDateTime(\"report.docx\")", kind: runtime.DateKind, date: when},
	}
	for _, test := range tests {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if value.Kind() != test.kind {
			t.Errorf("%s kind = %s, want %s", test.expression, value.Kind(), test.kind)
			continue
		}
		switch test.kind {
		case runtime.LongKind, runtime.IntegerKind:
			got, _ := value.Int64()
			if got != test.number {
				t.Errorf("%s = %d, want %d", test.expression, got, test.number)
			}
		case runtime.StringKind:
			got, _ := value.Text()
			if got != test.text {
				t.Errorf("%s = %q, want %q", test.expression, got, test.text)
			}
		case runtime.DateKind:
			got, _ := value.Time()
			if !got.Equal(test.date) {
				t.Errorf("%s = %v, want %v", test.expression, got, test.date)
			}
		}
	}
}

func TestChDriveAndCurDirDriveUseProviderCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{
		entries:      map[string]VBAFileInfo{"C:/work": {IsDir: true}, "D:/docs": {IsDir: true}},
		current:      "C:/work",
		currentDrive: "C",
		driveDirs:    map[string]string{"C": "C:/work", "D": "D:/docs"},
	}
	ctx.SetFileSystem(fs)

	if _, err := ctx.Evaluate(parseExpressionForContext(`ChDrive("d:")`)); err != nil {
		t.Fatalf("ChDrive: %v", err)
	}
	if fs.currentDrive != "D" || fs.current != "D:/docs" {
		t.Fatalf("drive/directory = %q/%q", fs.currentDrive, fs.current)
	}

	for expression, want := range map[string]string{
		`CurDir()`:    "D:/docs",
			`CurDir("c")`: "C:/work",
			`CurDir("D:")`: "D:/docs",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		got, _ := value.Text()
		if got != want {
			t.Errorf("%s = %q, want %q", expression, got, want)
		}
	}

	if _, err := ctx.Evaluate(parseExpressionForContext(`ChDrive("1")`)); err == nil {
		t.Fatal("invalid drive must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`ChDrive("Z")`)); err == nil {
		t.Fatal("unknown drive must propagate provider error")
	}
}

func TestFilesystemBuiltinsRequireCapabilityAndValidatePaths(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if _, err := ctx.Evaluate(parseExpressionForContext("FileLen(\"x\")")); err == nil {
		t.Fatal("FileLen without an injected filesystem must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("FileDateTime(\"x\")")); err == nil {
		t.Fatal("FileDateTime without an injected filesystem must fail")
	}

	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"folder": {IsDir: true},
		"large":  {Size: 1 << 31},
	}})
	if _, err := ctx.Evaluate(parseExpressionForContext("FileLen(\"folder\")")); err == nil {
		t.Fatal("FileLen on a directory must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("FileLen(\"large\")")); err == nil {
		t.Fatal("FileLen outside VBA Long range must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("GetAttr(\"missing\")")); err == nil {
		t.Fatal("GetAttr for a missing path must propagate provider error")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("FileDateTime(\"missing\")")); err == nil {
		t.Fatal("FileDateTime for a missing path must propagate provider error")
	}
}

func TestFilesystemMetadataDirectoryAttributeIsHonored(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{entries: map[string]VBAFileInfo{
		"attribute-dir": {Attributes: vbDirectoryAttr},
		"source.txt":    {Size: 4},
	}}
	ctx.SetFileSystem(fs)

	for _, expression := range []string{
		`FileLen("attribute-dir")`,
		`FileCopy("attribute-dir", "copy.txt")`,
		`Kill("attribute-dir")`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s must reject a directory represented only by vbDirectory", expression)
		}
	}
	if _, exists := fs.entries["attribute-dir"]; !exists {
		t.Fatal("Kill must not remove a directory represented only by vbDirectory")
	}
	if _, exists := fs.entries["copy.txt"]; exists {
		t.Fatal("FileCopy must not copy a directory represented only by vbDirectory")
	}
}

func TestKillWildcardDoesNotRemoveDirectoryAttributeEntries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{entries: map[string]VBAFileInfo{
		"plain.txt":     {Size: 4},
		"directory.txt": {Attributes: vbDirectoryAttr},
	}}
	ctx.SetFileSystem(fs)

	if _, err := ctx.Evaluate(parseExpressionForContext(`Kill("*.txt")`)); err != nil {
		t.Fatalf("Kill wildcard: %v", err)
	}
	if _, exists := fs.entries["directory.txt"]; !exists {
		t.Fatal("Kill wildcard must not remove an entry marked as a directory only by vbDirectory")
	}
	if _, exists := fs.entries["plain.txt"]; exists {
		t.Fatal("Kill wildcard should remove the matching ordinary file")
	}
}

func TestFilesystemMetadataDirectoryAttributeSupportsGetAttrRmDirAndChDir(t *testing.T) {
	t.Run("GetAttr", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
			"attribute-dir": {Attributes: vbDirectoryAttr},
		}})
		value, err := ctx.Evaluate(parseExpressionForContext(`GetAttr("attribute-dir")`))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := value.Int64()
		if got&int64(vbDirectoryAttr) == 0 {
			t.Fatalf("GetAttr = %d, directory bit is missing", got)
		}
	})

	t.Run("RmDir", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		fs := &testFileSystem{entries: map[string]VBAFileInfo{
			"attribute-dir": {Attributes: vbDirectoryAttr},
		}}
		ctx.SetFileSystem(fs)
		if _, err := ctx.Evaluate(parseExpressionForContext(`RmDir("attribute-dir")`)); err != nil {
			t.Fatalf("RmDir should accept a directory represented by vbDirectory: %v", err)
		}
		if _, exists := fs.entries["attribute-dir"]; exists {
			t.Fatal("RmDir did not remove the directory")
		}
	})

	t.Run("ChDir", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		fs := &testFileSystem{
			entries: map[string]VBAFileInfo{
				"attribute-dir": {Attributes: vbDirectoryAttr},
			},
			current: "/",
		}
		ctx.SetFileSystem(fs)
		if _, err := ctx.Evaluate(parseExpressionForContext(`ChDir("attribute-dir")`)); err != nil {
			t.Fatalf("ChDir should accept a directory represented by vbDirectory: %v", err)
		}
		if fs.current != "attribute-dir" {
			t.Fatalf("current directory = %q, want attribute-dir", fs.current)
		}
	})
}

func TestDirEnumerationPatternAttributesAndReset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&testFileSystem{})
	eval := func(expression string) string {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		got, err := value.Text()
		if err != nil {
			t.Fatalf("%s returned non-string: %v", expression, err)
		}
		return got
	}
	if got := eval(`Dir("*.txt")`); got != "alpha.txt" {
		t.Fatalf("first Dir = %q", got)
	}
	if got := eval("Dir()"); got != "file1.txt" {
		t.Fatalf("second Dir = %q, want first ordinary archive-marked file", got)
	}
	if got := eval("Dir()"); got != "fileA.txt" {
		t.Fatalf("third Dir = %q", got)
	}
	if got := eval(`Dir("hidden.txt", 2)`); got != "hidden.txt" {
		t.Fatalf("hidden Dir = %q", got)
	}
	if got := eval(`Dir("subdir", 16)`); got != "subdir" {
		t.Fatalf("directory Dir = %q", got)
	}
	if got := eval("Dir()"); got != "" {
		t.Fatalf("directory enumeration end = %q", got)
	}
	if got := eval(`Dir("*.TXT")`); got != "alpha.txt" {
		t.Fatalf("case-insensitive Dir = %q", got)
	}
	if got := eval(`Dir("")`); got != "" {
		t.Fatalf("empty pathname Dir = %q", got)
	}
}

func TestDirDirectoryAttributeIsHonoredWithoutIsDirFlag(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&testFileSystem{})
	value, err := ctx.Evaluate(parseExpressionForContext(`Dir("attribute-dir", 16)`))
	if err != nil {
		t.Fatalf("Dir with vbDirectory attribute: %v", err)
	}
	got, _ := value.Text()
	if got != "attribute-dir" {
		t.Fatalf("Dir returned %q, want attribute-dir", got)
	}
	value, err = ctx.Evaluate(parseExpressionForContext(`Dir("attribute-dir")`))
	if err != nil {
		t.Fatalf("Dir without vbDirectory: %v", err)
	}
	got, _ = value.Text()
	if got != "" {
		t.Fatalf("Dir without vbDirectory returned %q, want empty", got)
	}
}

func TestDirRequiresDirectoryCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&metadataOnlyFileSystem{})
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir("*")`)); err == nil {
		t.Fatal("Dir must reject providers without directory enumeration")
	}
}

type metadataOnlyFileSystem struct{}

func (*metadataOnlyFileSystem) Stat(string) (VBAFileInfo, error) { return VBAFileInfo{}, nil }
func (*metadataOnlyFileSystem) CurrentDir() (string, error)      { return ".", nil }


func TestFileCopyAndKillUseOptionalMutationCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{entries: map[string]VBAFileInfo{
		"source.txt": {Size: 42, Attributes: vbArchiveAttr},
		"folder":     {IsDir: true},
	}}
	ctx.SetFileSystem(fs)

	if _, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("source.txt", "copy.txt")`)); err != nil {
		t.Fatalf("FileCopy: %v", err)
	}
	if got := fs.entries["copy.txt"].Size; got != 42 {
		t.Fatalf("copied file size = %d, want 42", got)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Kill("copy.txt")`)); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	if _, exists := fs.entries["copy.txt"]; exists {
		t.Fatal("Kill did not remove the file")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Kill("folder")`)); err == nil {
		t.Fatal("Kill must reject directories")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("missing.txt", "copy.txt")`)); err == nil {
		t.Fatal("FileCopy must report a missing source")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("folder", "copy-folder")`)); err == nil {
		t.Fatal("FileCopy must reject a directory source")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("source.txt", "source.txt")`)); err == nil {
		t.Fatal("provider must reject copying onto an existing path")
	}
}

func TestFileMutationBuiltinsRequireOptionalCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&metadataOnlyFileSystem{})
	if _, err := ctx.Evaluate(parseExpressionForContext(`FileCopy("a", "b")`)); err == nil {
		t.Fatal("FileCopy must reject providers without mutation capability")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Kill("a")`)); err == nil {
		t.Fatal("Kill must reject providers without mutation capability")
	}
}


func TestKillSupportsProviderManagedWildcards(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{entries: map[string]VBAFileInfo{
		"alpha.tmp": {Size: 1},
		"beta.tmp":  {Size: 2},
		"keep.txt":  {Size: 3},
		"folder":    {IsDir: true},
	}}
	ctx.SetFileSystem(fs)
	if _, err := ctx.Evaluate(parseExpressionForContext(`Kill("*.tmp")`)); err != nil {
		t.Fatalf("Kill wildcard: %v", err)
	}
	for _, name := range []string{"alpha.tmp", "beta.tmp"} {
		if _, exists := fs.entries[name]; exists {
			t.Errorf("wildcard Kill did not remove %q", name)
		}
	}
	if _, exists := fs.entries["keep.txt"]; !exists {
		t.Fatal("wildcard Kill removed a non-matching file")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Kill("*.missing")`)); err == nil {
		t.Fatal("Kill wildcard with no matches must report provider error")
	}
}


func TestDirectoryMutationBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{
		entries: map[string]VBAFileInfo{
			"workspace": {IsDir: true, Attributes: vbDirectoryAttr},
			"busy":      {IsDir: true, Attributes: vbDirectoryAttr},
			"busy/file.txt": {Size: 1},
		},
		current: ".",
	}
	ctx.SetFileSystem(fs)
	eval := func(expression string) (runtime.Variant, error) {
		t.Helper()
		return ctx.Evaluate(parseExpressionForContext(expression))
	}
	if _, err := eval(`MkDir("newdir")`); err != nil {
		t.Fatalf("MkDir: %v", err)
	}
	if info := fs.entries["newdir"]; !info.IsDir {
		t.Fatal("MkDir did not create a directory")
	}
	if _, err := eval(`RmDir("newdir")`); err != nil {
		t.Fatalf("RmDir: %v", err)
	}
	if _, exists := fs.entries["newdir"]; exists {
		t.Fatal("RmDir did not remove the directory")
	}
	if _, err := eval(`RmDir("busy")`); err == nil {
		t.Fatal("RmDir must propagate non-empty directory failure")
	}
	if _, err := eval(`RmDir("busy/file.txt")`); err == nil {
		t.Fatal("RmDir must reject a file path")
	}
	if _, err := eval(`ChDir("workspace")`); err != nil {
		t.Fatalf("ChDir: %v", err)
	}
	value, err := eval("CurDir()")
	if err != nil {
		t.Fatalf("CurDir after ChDir: %v", err)
	}
	if got, _ := value.Text(); got != "workspace" {
		t.Fatalf("CurDir after ChDir = %q, want workspace", got)
	}
	if _, err := eval(`ChDir("busy/file.txt")`); err == nil {
		t.Fatal("ChDir must reject a file path")
	}
}

func TestDirectoryMutationRequiresOptionalCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&metadataOnlyFileSystem{})
	for _, expression := range []string{`MkDir("x")`, `RmDir("x")`, `ChDir("x")`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s must reject providers without directory mutation capability", expression)
		}
	}
}


func TestDirFailedNewSearchClearsPreviousCursor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&testFileSystem{})
	first, err := ctx.Evaluate(parseExpressionForContext(`Dir("*.txt")`))
	if err != nil {
		t.Fatalf("initial Dir: %v", err)
	}
	if got, _ := first.Text(); got != "alpha.txt" {
		t.Fatalf("initial Dir = %q", got)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir("*.txt", 32)`)); err == nil {
		t.Fatal("invalid attribute mask must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Dir()")); err == nil {
		t.Fatal("Dir without a pathname after a failed search must fail")
	}
}


func TestDirStarDotStarIncludesExtensionlessFiles(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&testFileSystem{})
	value, err := ctx.Evaluate(parseExpressionForContext(`Dir("*.*")`))
	if err != nil {
		t.Fatalf("Dir star dot star: %v", err)
	}
	seen := map[string]bool{}
	name, _ := value.Text()
	for name != "" {
		seen[name] = true
		value, err = ctx.Evaluate(parseExpressionForContext("Dir()"))
		if err != nil {
			t.Fatalf("Dir continuation: %v", err)
		}
		name, _ = value.Text()
	}
	if !seen["README"] {
		t.Fatalf("Dir star-dot-star did not return extensionless README; matches: %#v", seen)
	}
}


// resolvingDirFileSystem models a provider whose path namespace is not the
// host OS path syntax (for example, a virtual Windows drive or UNC namespace).
type resolvingDirFileSystem struct {
	*testFileSystem
	resolvedPath string
	directory    string
	pattern      string
	resolveErr   error
	readDirPath  string
}

func (fs *resolvingDirFileSystem) ResolveDirPath(pathname string) (string, string, error) {
	fs.resolvedPath = pathname
	return fs.directory, fs.pattern, fs.resolveErr
}

func (fs *resolvingDirFileSystem) ReadDir(directory string) ([]VBAFileEntry, error) {
	fs.readDirPath = directory
	return fs.testFileSystem.ReadDir(directory)
}

func TestDirUsesProviderPathResolverForWindowsAndVirtualPaths(t *testing.T) {
	base := &testFileSystem{}
	fs := &resolvingDirFileSystem{
		testFileSystem: base,
		directory:      "/workspace/project",
		pattern:        "*.txt",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(fs)

	value, err := ctx.Evaluate(parseExpressionForContext(`Dir("Z:\reports\*.txt")`))
	if err != nil {
		t.Fatalf("Dir with provider path resolver: %v", err)
	}
	if got, _ := value.Text(); got != "alpha.txt" {
		t.Fatalf("Dir result = %q, want alpha.txt", got)
	}
	if fs.resolvedPath != `Z:\reports\*.txt` {
		t.Fatalf("resolver received %q, want original Windows path", fs.resolvedPath)
	}
	if fs.readDirPath != "/workspace/project" {
		t.Fatalf("ReadDir directory = %q, want provider-resolved namespace", fs.readDirPath)
	}
}

func TestDirProviderPathResolverErrorsAreReportedAndClearCursor(t *testing.T) {
	fs := &resolvingDirFileSystem{
		testFileSystem: &testFileSystem{},
		directory:      "/workspace/project",
		pattern:        "*.txt",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(fs)
	first, err := ctx.Evaluate(parseExpressionForContext(`Dir("*.txt")`))
	if err != nil {
		t.Fatalf("initial Dir: %v", err)
	}
	if got, _ := first.Text(); got != "alpha.txt" {
		t.Fatalf("initial Dir = %q", got)
	}

	fs.resolveErr = errors.New("drive is not mounted")
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir("Z:\missing\*.txt")`)); err == nil ||
		!strings.Contains(err.Error(), "drive is not mounted") {
		t.Fatalf("Dir resolver error = %v, want provider error", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Dir()")); err == nil {
		t.Fatal("Dir without a pathname after a resolver error must fail")
	}
}

func TestDirSupportsOnlyAsteriskAndQuestionWildcards(t *testing.T) {
	tests := []struct {
		pattern string
		name    string
		want    bool
	}{
		{pattern: "*.txt", name: "report.txt", want: true},
		{pattern: "file?.txt", name: "file1.txt", want: true},
		{pattern: "file?.txt", name: "file10.txt", want: false},
		{pattern: "file#.txt", name: "file#.txt", want: true},
		{pattern: "file#.txt", name: "file1.txt", want: false},
		{pattern: "[a-c]file.txt", name: "[a-c]file.txt", want: true},
		{pattern: "[a-c]file.txt", name: "afile.txt", want: false},
		{pattern: "[abc", name: "[abc", want: true},
		{pattern: "REPORT.TXT", name: "report.txt", want: true},
	}
	for _, test := range tests {
		t.Run(test.pattern+"/"+test.name, func(t *testing.T) {
			got, err := matchVBADirPattern(test.pattern, test.name)
			if err != nil {
				t.Fatalf("matchVBADirPattern(%q, %q): %v", test.pattern, test.name, err)
			}
			if got != test.want {
				t.Fatalf("matchVBADirPattern(%q, %q) = %v, want %v", test.pattern, test.name, got, test.want)
			}
		})
	}
}

func TestSetAttrUsesOptionalProviderAndValidatesVBAAttributeMask(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{entries: map[string]VBAFileInfo{
		"report.txt": {Size: 12, Attributes: vbArchiveAttr},
		"folder": {IsDir: true, Attributes: vbDirectoryAttr},
	}}
	ctx.SetFileSystem(fs)

	if _, err := ctx.Evaluate(parseExpressionForContext(`SetAttr("report.txt", 3)`)); err != nil {
		t.Fatalf("SetAttr: %v", err)
	}
	if got := fs.entries["report.txt"].Attributes; got != vbReadOnlyAttr|vbHiddenAttr {
		t.Fatalf("attributes after SetAttr = %d, want ReadOnly|Hidden (%d)", got, vbReadOnlyAttr|vbHiddenAttr)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`SetAttr("report.txt", 32)`)); err != nil {
		t.Fatalf("SetAttr archive: %v", err)
	}
	if got := fs.entries["report.txt"].Attributes; got != vbArchiveAttr {
		t.Fatalf("attributes after archive SetAttr = %d, want %d", got, vbArchiveAttr)
	}
	for _, expression := range []string{
		`SetAttr("report.txt", 16)`,
		`SetAttr("report.txt", -1)`,
		`SetAttr("missing.txt", 1)`,
		`SetAttr("", 1)`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s must fail", expression)
		}
	}
}

func TestSetAttrRequiresOptionalProviderCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&metadataOnlyFileSystem{})
	if _, err := ctx.Evaluate(parseExpressionForContext(`SetAttr("report.txt", 1)`)); err == nil {
		t.Fatal("SetAttr must reject providers without attribute mutation capability")
	}
}



func TestDirReadOnlyAndVolumeAttributeFiltering(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fs := &testFileSystem{}
	reader := &dirAttributeTestFileSystem{
		testFileSystem: fs,
		entries: []VBAFileEntry{
			{Name: "normal.txt", Attributes: vbArchiveAttr},
			{Name: "readonly.txt", Attributes: vbReadOnlyAttr | vbArchiveAttr},
			{Name: "hidden.txt", Attributes: vbHiddenAttr},
			{Name: "system.txt", Attributes: vbSystemAttr},
			{Name: "volume", Attributes: vbVolumeAttr},
		},
	}
	ctx.SetFileSystem(reader)
	eval := func(expression string) string {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		got, err := value.Text()
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		return got
	}
	if got := eval(`Dir("*.txt")`); got != "normal.txt" {
		t.Fatalf("default Dir = %q, want normal.txt", got)
	}
	if got := eval(`Dir("*.txt", 1)`); got != "normal.txt" {
		t.Fatalf("vbReadOnly Dir first = %q, want normal.txt", got)
	}
	if got := eval("Dir()"); got != "readonly.txt" {
		t.Fatalf("vbReadOnly Dir second = %q, want readonly.txt", got)
	}
	if got := eval(`Dir("*.txt", 2)`); got != "normal.txt" {
		t.Fatalf("vbHidden Dir first = %q, want normal.txt", got)
	}
	if got := eval("Dir()"); got != "hidden.txt" {
		t.Fatalf("vbHidden Dir second = %q, want hidden.txt", got)
	}
	if got := eval(`Dir("*", 8)`); got != "volume" {
		t.Fatalf("vbVolume Dir = %q, want volume", got)
	}
	if got := eval("Dir()"); got != "" {
		t.Fatalf("vbVolume must not return ordinary files, got %q", got)
	}
	if got := eval(`Dir("*", 9)`); got != "normal.txt" {
		t.Fatalf("vbVolume combined with vbReadOnly should ignore volume; first = %q", got)
	}
	if got := eval("Dir()"); got != "readonly.txt" {
		t.Fatalf("vbVolume combined with vbReadOnly second = %q, want readonly.txt", got)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir("*", 32)`)); err == nil {
		t.Fatal("vbArchive is not a valid VBA Dir attribute")
	}
}

type dirAttributeTestFileSystem struct {
	*testFileSystem
	entries []VBAFileEntry
}

func (fs *dirAttributeTestFileSystem) ReadDir(string) ([]VBAFileEntry, error) {
	return fs.entries, nil
}


func executeFilesystemStatementForTest(t *testing.T, ctx *EvaluationContext, source string) error {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		return fmt.Errorf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		return fmt.Errorf("parser diagnostics: %+v", parseDiagnostics)
	}
	return ctx.Execute(statements)
}

func TestNameStatementRenamesThroughProvider(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	provider := &testFileSystem{entries: map[string]VBAFileInfo{
		"old-name.txt": {Size: 42, Attributes: vbArchiveAttr},
	}}
	ctx.SetFileSystem(provider)
	if err := executeFilesystemStatementForTest(t, ctx, `Name "old-name.txt" As "new-name.txt"`); err != nil {
		t.Fatal(err)
	}
	if _, exists := provider.entries["old-name.txt"]; exists {
		t.Fatal("old path still exists after Name")
	}
	if info, exists := provider.entries["new-name.txt"]; !exists || info.Size != 42 {
		t.Fatalf("renamed metadata = %#v, exists=%v", info, exists)
	}
}

func TestNameStatementRejectsOpenSourceAndExistingDestination(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	provider := &testFileSystem{entries: map[string]VBAFileInfo{
		"open.txt": {Size: 1},
		"target.txt": {Size: 2},
	}}
	ctx.SetFileSystem(provider)
	ctx.openFiles = map[int]*vbaOpenFile{
		1: {path: "open.txt", mode: VBAFileInput, access: VBAFileRead, stream: &memoryVBAStream{}},
	}
	if err := executeFilesystemStatementForTest(t, ctx, `Name "open.txt" As "renamed.txt"`); !errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("renaming an open file error = %v, want ErrFileAlreadyOpen", err)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
	if err := executeFilesystemStatementForTest(t, ctx, `Name "open.txt" As "target.txt"`); err == nil {
		t.Fatal("renaming over an existing destination should fail")
	}
}


func TestNameStatementRejectsWildcardPathnamesAsBadFileName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"old.txt": {Size: 1},
	}})
	for _, source := range []string{
		`Name "*.txt" As "new.txt"`,
		`Name "old.txt" As "new?.txt"`,
		`Name "" As "new.txt"`,
	} {
		if err := executeFilesystemStatementForTest(t, ctx, source); !errors.Is(err, ErrBadFileNumber) {
			t.Errorf("%s error = %v, want ErrBadFileNumber", source, err)
		} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 52 {
			t.Errorf("%s mapped error = %#v, want VBA 52", source, mapped)
		}
	}
}


type caseInsensitivePathIdentityFileSystem struct {
	*testFileSystem
}

func (fs *caseInsensitivePathIdentityFileSystem) SameFilePath(first, second string) bool {
	normalize := func(value string) string {
		value = strings.ReplaceAll(value, `\`, "/")
		return path.Clean(value)
	}
	return strings.EqualFold(normalize(first), normalize(second))
}

func TestNameStatementUsesProviderPathIdentityForOpenFileGuard(t *testing.T) {
	provider := &caseInsensitivePathIdentityFileSystem{testFileSystem: &testFileSystem{
		entries: map[string]VBAFileInfo{
			"docs/open.txt": {Size: 12},
		},
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)
	ctx.openFiles[1] = &vbaOpenFile{
		path:   `DOCS\OPEN.TXT`,
		mode:   VBAFileInput,
		access: VBAFileRead,
		stream: &memoryVBAStream{},
	}

	err := executeFilesystemStatementForTest(t, ctx, `Name "docs/open.txt" As "docs/renamed.txt"`)
	if !errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("Name with provider-equivalent open path error = %v, want ErrFileAlreadyOpen", err)
	}
	if _, exists := provider.entries["docs/renamed.txt"]; exists {
		t.Fatal("provider-equivalent open file was renamed")
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}


func TestFileDateTimeRejectsEmptyPathBeforeFilesystemLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// An empty key makes the fake provider return valid metadata if Stat is
	// called. FileDateTime must reject the missing pathname itself instead.
	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"": {ModifiedAt: time.Date(2026, 12, 19, 10, 11, 12, 0, time.UTC)},
	}})
	if _, err := ctx.Evaluate(parseExpressionForContext(`FileDateTime("")`)); err == nil {
		t.Fatal("FileDateTime with an empty pathname must fail")
	}
}


func TestFileLenRejectsEmptyPathBeforeFilesystemLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// A deliberately permissive provider entry proves the built-in validates
	// the required pathname instead of treating the empty string as a file.
	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"": {Size: 17},
	}})
	if _, err := ctx.Evaluate(parseExpressionForContext(`FileLen("")`)); err == nil {
		t.Fatal("FileLen with an empty pathname must fail")
	}
}


func TestGetAttrRejectsEmptyPathBeforeFilesystemLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// A provider entry for the empty key must not turn an invalid pathname
	// into a successful attribute lookup.
	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"": {Attributes: vbReadOnlyAttr},
	}})
	if _, err := ctx.Evaluate(parseExpressionForContext(`GetAttr("")`)); err == nil {
		t.Fatal("GetAttr with an empty pathname must fail")
	}
}


func TestDirEmptyPathResetsEnumerationCursor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"alpha.txt": {Size: 1},
		"beta.txt":  {Size: 2},
	}})

	eval := func(expression string) string {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		got, err := value.Text()
		if err != nil {
			t.Fatalf("%s result is not a string: %v", expression, err)
		}
		return got
	}

	first := eval(`Dir("*.txt")`)
	if first == "" {
		t.Fatal("Dir wildcard search unexpectedly returned no first entry")
	}
	if got := eval(`Dir("")`); got != "" {
		t.Fatalf(`Dir("") = %q, want empty string`, got)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir()`)); err == nil {
		t.Fatal("Dir without a pathname after Dir(\"\") must fail")
	}
}


func TestDirRequiresPathnameBeforeStartingOrResumingEnumeration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&dirAttributeTestFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{
			"alpha.txt": {Size: 1},
		}},
		// testFileSystem.ReadDir intentionally returns a shared multi-entry
		// fixture. Override it here so this cursor-exhaustion test has exactly
		// one matching entry and does not depend on unrelated fixture files.
		entries: []VBAFileEntry{{Name: "alpha.txt", Attributes: vbArchiveAttr}},
	})

	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir()`)); err == nil {
		t.Fatal("Dir without an initial pathname must fail")
	}
	eval := func(expression string) string {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		got, err := value.Text()
		if err != nil {
			t.Fatalf("%s result is not a string: %v", expression, err)
		}
		return got
	}
	if got := eval(`Dir("*.txt")`); got != "alpha.txt" {
		t.Fatalf("first Dir = %q, want alpha.txt", got)
	}
	if got := eval(`Dir()`); got != "" {
		t.Fatalf("Dir at end of enumeration = %q, want empty string", got)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir()`)); err == nil {
		t.Fatal("Dir after enumeration exhaustion must require a new pathname")
	}
	if got := eval(`Dir("*.txt")`); got != "alpha.txt" {
		t.Fatalf("Dir after restarting enumeration = %q, want alpha.txt", got)
	}
}


func TestDirMacintoshAliasAttributeRequiresProviderAndFiltersAliases(t *testing.T) {
	entries := []VBAFileEntry{
		{Name: "ordinary.txt"},
		{Name: "shortcut", Attributes: vbAliasAttr},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&dirAttributeTestFileSystem{
		testFileSystem: &testFileSystem{},
		entries:        entries,
	})
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir("*", 64)`)); err == nil {
		t.Fatal("vbAlias must require a provider with Macintosh attribute support")
	}
	provider := &macDirTestFileSystem{
		dirAttributeTestFileSystem: &dirAttributeTestFileSystem{
			testFileSystem: &testFileSystem{},
			entries:        entries,
		},
	}
	ctx.SetFileSystem(provider)
	value, err := ctx.Evaluate(parseExpressionForContext(`Dir("*", 64)`))
	if err != nil {
		t.Fatalf("Dir with vbAlias: %v", err)
	}
	if got, _ := value.Text(); got != "shortcut" {
		t.Fatalf("Dir with vbAlias = %q, want shortcut", got)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("Dir()"))
	if err != nil {
		t.Fatalf("continue Dir with vbAlias: %v", err)
	}
	if got, _ := value.Text(); got != "" {
		t.Fatalf("second Dir with vbAlias = %q, want no ordinary entries", got)
	}
}

func TestDirMacIDUsesProviderCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&dirAttributeTestFileSystem{testFileSystem: &testFileSystem{}})
	if _, err := ctx.Evaluate(parseExpressionForContext(`Dir("SomePath", &H54455854)`)); err == nil {
		t.Fatal("MacID must fail when provider does not support Macintosh file-type lookup")
	}
	macID := int32(0x54455854)
	provider := &macDirTestFileSystem{
		dirAttributeTestFileSystem: &dirAttributeTestFileSystem{testFileSystem: &testFileSystem{}},
		macID: macID,
		entries: []VBAFileEntry{{Name: "readme.txt"}},
	}
	ctx.SetFileSystem(provider)
	value, err := ctx.Evaluate(parseExpressionForContext(`Dir("SomePath", &H54455854)`))
	if err != nil {
		t.Fatalf("Dir with MacID: %v", err)
	}
	if got, _ := value.Text(); got != "readme.txt" {
		t.Fatalf("Dir with MacID = %q, want readme.txt", got)
	}
	if provider.pathname != "SomePath" || provider.requested != macID {
		t.Fatalf("MacID provider received pathname=%q value=%#x", provider.pathname, provider.requested)
	}
}

type macDirTestFileSystem struct {
	*dirAttributeTestFileSystem
	macID int32
	entries []VBAFileEntry
	pathname string
	requested int32
}

func (fs *macDirTestFileSystem) ReadDirByMacID(pathname string, macID int32) ([]VBAFileEntry, error) {
	fs.pathname = pathname
	fs.requested = macID
	if macID != fs.macID {
		return nil, fmt.Errorf("unexpected MacID %#x", macID)
	}
	return fs.entries, nil
}

func TestGetAttrReturnsVBAIntegerAndCombinesDirectoryAttribute(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"readonly.txt": {Attributes: vbReadOnlyAttr | vbHiddenAttr},
		"folder":       {IsDir: true},
	}})
	value, err := ctx.Evaluate(parseExpressionForContext("GetAttr(\"readonly.txt\")"))
	if err != nil { t.Fatal(err) }
	if value.Kind() != runtime.IntegerKind { t.Fatalf("GetAttr kind = %v, want Integer", value.Kind()) }
	got, err := value.Int64()
	if err != nil || got != int64(vbReadOnlyAttr|vbHiddenAttr) { t.Fatalf("GetAttr attributes = %d, err=%v", got, err) }
	directory, err := ctx.Evaluate(parseExpressionForContext("GetAttr(\"folder\")"))
	if err != nil { t.Fatal(err) }
	got, err = directory.Int64()
	if err != nil || got != int64(vbDirectoryAttr) { t.Fatalf("GetAttr directory attributes = %d, err=%v, want %d", got, err, vbDirectoryAttr) }
}

func TestSetAttrRejectsOpenFile(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &testFileSystem{entries: map[string]VBAFileInfo{"open.txt": {Attributes: vbArchiveAttr}}}
	ctx.SetFileSystem(provider)
	ctx.openFiles[1] = &vbaOpenFile{path: "open.txt", mode: VBAFileInput, access: VBAFileRead, stream: &memoryVBAStream{}}
	if _, err := ctx.Evaluate(parseExpressionForContext("SetAttr(\"open.txt\", 1)")); !errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("SetAttr on open file error = %v, want ErrFileAlreadyOpen", err)
	}
	if got := provider.entries["open.txt"].Attributes; got != vbArchiveAttr { t.Fatalf("SetAttr changed open file attributes to %d", got) }
	if err := ctx.CloseAllFiles(); err != nil { t.Fatal(err) }
}

func TestSetAttrAllowsMacAliasBitForProviderValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &testFileSystem{entries: map[string]VBAFileInfo{"alias": {}}}
	ctx.SetFileSystem(provider)
	if _, err := ctx.Evaluate(parseExpressionForContext("SetAttr(\"alias\", 64)")); err == nil {
		t.Fatal("test provider should reject unsupported Macintosh alias attributes")
	}
}