package interpreter

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
			provider:   &filesystemMutationFailureProvider{testFileSystem: filesystemFixture()},
		},
		{
			name:       "ChDir target path missing",
			expression: `ChDir("missing-folder")`,
			provider:   &filesystemMutationFailureProvider{testFileSystem: filesystemFixture()},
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
