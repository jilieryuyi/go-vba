package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestVariablePublishStagedAliasSnapshotAdvancesEachChangedAliasRevision(t *testing.T) {
	writer := &variable{name: "writer"}
	alias := &variable{name: "alias"}

	values := []runtime.Variant{runtime.Long(10), runtime.Long(20), runtime.Long(35)}
	for index, staged := range values {
		// The initiating cell's assignValue path has already advanced its
		// revision. Publishing its snapshot must not count the same write twice.
		writer.revisionCounter().Add(1)
		writer.publishStagedAliasSnapshot(staged, false)
		alias.publishStagedAliasSnapshot(staged, true)

		wantRevision := uint64(index + 1)
		if got := writer.revisionCounter().Load(); got != wantRevision {
			t.Fatalf("initiating cell revision after update %d = %d, want %d", index+1, got, wantRevision)
		}
		if got := alias.revisionCounter().Load(); got != wantRevision {
			t.Fatalf("alias cell revision after update %d = %d, want %d", index+1, got, wantRevision)
		}
		for _, cell := range []*variable{writer, alias} {
			got, err := cell.currentValue()
			if err != nil {
				t.Fatalf("read staged snapshot after update %d: %v", index+1, err)
			}
			gotValue, err := got.Int64()
			if err != nil {
				t.Fatalf("convert staged snapshot after update %d: %v", index+1, err)
			}
			wantValue, _ := staged.Int64()
			if gotValue != wantValue {
				t.Fatalf("cell %s snapshot after update %d = %d, want %d", cell.name, index+1, gotValue, wantValue)
			}
		}
	}
}
