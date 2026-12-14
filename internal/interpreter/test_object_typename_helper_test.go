package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// objectTypeName reports the VBA type name exposed by an object produced by the
// interpreter. Tests assert on this name after rejected assignments, so a
// failure here is reported as a test-helper error rather than a panic.
func objectTypeName(t testing.TB, object runtime.Object) string {
	t.Helper()
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("object %T does not expose a VBA type name", object)
	}
	return provider.VBATypeName()
}
