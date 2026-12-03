package interpreter

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
