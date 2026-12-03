package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestKillPreservesProviderPathNotFoundClassification(t *testing.T) {
	provider := &filesystemMutationFailureProvider{
		testFileSystem: filesystemFixture(),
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
