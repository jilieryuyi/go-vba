package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestVariablePublishStagedAliasSnapshotAdvancesOnlyChangedAliasRevision(t *testing.T) {
	writer := &variable{name: "writer"}
	alias := &variable{name: "alias"}
	staged := runtime.Empty()

	// The initiating cell's assignValue path has already advanced its
	// revision. Publishing its snapshot must not count the same write twice.
	writer.revisionCounter().Add(1)
	writer.publishStagedAliasSnapshot(staged, false)
	alias.publishStagedAliasSnapshot(staged, true)

	if got := writer.revisionCounter().Load(); got != 1 {
		t.Fatalf("initiating cell revision = %d, want 1", got)
	}
	if got := alias.revisionCounter().Load(); got != 1 {
		t.Fatalf("alias cell revision = %d, want 1", got)
	}
	if got := writer.value.Kind(); got != runtime.EmptyKind {
		t.Fatalf("initiating cell snapshot kind = %s, want Empty", got)
	}
	if got := alias.value.Kind(); got != runtime.EmptyKind {
		t.Fatalf("alias cell snapshot kind = %s, want Empty", got)
	}
}
