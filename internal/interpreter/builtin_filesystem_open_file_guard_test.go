package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
