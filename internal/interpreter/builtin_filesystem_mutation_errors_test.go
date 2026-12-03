package interpreter

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type filesystemMutationFailureProvider struct {
	*testFileSystem
	copyErr      error
	removeErr    error
	removeAllErr error
	makeDirErr   error
	removeDirErr error
	changeDirErr error
	setAttrErr   error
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
