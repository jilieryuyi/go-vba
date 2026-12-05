package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

// The coordinator deliberately returns a partially initialized transaction
// together with Begin's error. The public adapter must preserve the handle so
// the invocation layer can close it exactly once without rollback or use.
func TestExternalSessionClosesPartialHostTransactionWhenBeginFails(t *testing.T) {
	beginErr := errors.New("host snapshot initialization failed")
	closeErr := errors.New("partial transaction close failed")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(7)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		beginErr: beginErr,
		closeErr: closeErr,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil {
		t.Fatal(err)
	}
	reference := &conformanceReference{
		coordinator: coordinator,
		domain: "document-1",
		location: location,
	}

	session := govba.NewSession()
	source := `Public Sub Increment(ByRef value As Long)
    value = value + 1
End Sub`
	if err := session.RegisterModule("BeginFailure", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		"BeginFailure",
		"Increment",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, beginErr) {
		t.Fatalf("invocation error = %v, want Begin error %v", err, beginErr)
	}
	if !errors.Is(err, closeErr) {
		t.Fatalf("invocation error = %v, want partial Close error %v to remain discoverable", err, closeErr)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if store.beginCalls != 1 {
		t.Fatalf("Begin calls = %d, want 1", store.beginCalls)
	}
	if store.closeCalls != 1 {
		t.Fatalf("partial transaction Close calls = %d, want exactly 1", store.closeCalls)
	}
	if store.rollbackCalls != 0 {
		t.Fatalf("Rollback calls = %d, want 0 for unsuccessful Begin", store.rollbackCalls)
	}
	if store.commitCalls != 0 {
		t.Fatalf("Commit calls = %d, want 0 for unsuccessful Begin", store.commitCalls)
	}
	got, valueErr := store.values["doc:cell:A1"].Int64()
	if valueErr != nil || got != 7 {
		t.Fatalf("Host value after failed Begin = %d, err = %v; want unchanged value 7", got, valueErr)
	}
}
