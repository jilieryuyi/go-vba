package interpreter

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type openFailureFileSystem struct {
	*testFileSystem
	openErr error
}

func (p *openFailureFileSystem) OpenFile(string, VBAFileMode, VBAFileAccess) (VBAFileStream, error) {
	return nil, p.openErr
}

func TestOpenPreservesMissingFileAndMissingPathClassification(t *testing.T) {
	tests := []struct {
		name       string
		providerErr error
		wantNumber int
		wantDesc   string
		wantCause  error
	}{
		{
			name:        "file missing",
			providerErr: fs.ErrNotExist,
			wantNumber:  53,
			wantDesc:    "File not found",
			wantCause:   fs.ErrNotExist,
		},
		{
			name:        "path missing",
			providerErr: ErrPathNotFound,
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
		{
			name:        "wrapped path missing",
			providerErr: fmt.Errorf("adapter open: %w", ErrPathNotFound),
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
		{
			name:        "joined path missing",
			providerErr: errors.Join(errors.New("open failed"), ErrPathNotFound),
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(&openFailureFileSystem{
				testFileSystem: filesystemFixture(),
				openErr:        test.providerErr,
			})

			err := ctx.OpenFileNumber(1, "missing/file.txt", VBAFileInput, VBAFileRead)
			if err == nil {
				t.Fatal("OpenFileNumber unexpectedly succeeded")
			}
			if !errors.Is(err, test.wantCause) {
				t.Fatalf("Open error %v does not retain provider cause %v", err, test.wantCause)
			}

			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != test.wantNumber || mapped.Description != test.wantDesc {
				t.Fatalf("mapped error = %#v, want (%d, %q)", mapped, test.wantNumber, test.wantDesc)
			}
			if ctx.openFiles[1] != nil {
				t.Fatal("failed Open left a file number registered")
			}
		})
	}
}
