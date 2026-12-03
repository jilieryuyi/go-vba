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
