package govba_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

// conformanceStore models the minimum storage contract an external Host
// adapter must provide: one snapshot for the declared location set and an
// all-or-nothing publication of staged values.
type conformanceStore struct {
	mu            sync.Mutex
	values        map[string]govba.Value
	versions      map[string]uint64
	arrayValues   map[string]govba.Value
	arrayMetadata map[string]govba.HostArrayArgumentMetadata
	beginCalls    int
	commitAttempts int
	commitCalls   int
	rollbackCalls int
	closeCalls    int
	commitErr     error
	stageErr      error
	stagePanic    any
	readPanic     any
	readArrayPanic any
	stageArrayPanic any
	stageArrayErr error
	rollbackErr   error
	rollbackPanic any
	closeErr      error
	closePanic    any
	commitPanic   any
	beginErr      error
	cancelReadArray context.CancelFunc
	cancelStageArray context.CancelFunc
}

type conformanceCoordinator struct {
	store *conformanceStore
}

func (c *conformanceCoordinator) Identity() string { return "external-conformance-store" }

func (c *conformanceCoordinator) Begin(_ context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	if domain != "document-1" {
		return nil, fmt.Errorf("unexpected transaction domain %q", domain)
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	c.store.beginCalls++

	allowed := make(map[string]bool, len(locations))
	values := make(map[string]govba.Value, len(locations))
	versions := make(map[string]uint64, len(locations))
	arrayValues := make(map[string]govba.Value, len(locations))
	arrayMetadata := make(map[string]govba.HostArrayArgumentMetadata, len(locations))
	for _, location := range locations {
		id := location.Identity()
		if id == "" || location.Handle() == nil {
			return nil, fmt.Errorf("invalid declared location %q", id)
		}
		allowed[id] = true
		values[id] = c.store.values[id]
		versions[id] = c.store.versions[id]
		if value, ok := c.store.arrayValues[id]; ok { arrayValues[id] = value.Clone() }
		if metadata, ok := c.store.arrayMetadata[id]; ok { arrayMetadata[id] = metadata.Clone() }
	}
	tx := &conformanceTransaction{
		store: c.store, allowed: allowed, snapshot: values,
		arraySnapshot: arrayValues, metadataSnapshot: arrayMetadata,
		versions: versions, staged: make(map[string]govba.Value),
		stagedArrays: make(map[string]govba.Value), stagedMetadata: make(map[string]govba.HostArrayArgumentMetadata),
		stagedShape: make(map[string]uint8),
	}
	if c.store.beginErr != nil {
		return tx, c.store.beginErr
	}
	return tx, nil
}

type conformanceTransaction struct {
	store    *conformanceStore
	allowed  map[string]bool
	snapshot map[string]govba.Value
	arraySnapshot map[string]govba.Value
	metadataSnapshot map[string]govba.HostArrayArgumentMetadata
	versions map[string]uint64
	staged   map[string]govba.Value
	stagedArrays map[string]govba.Value
	stagedMetadata map[string]govba.HostArrayArgumentMetadata
	stagedShape map[string]uint8
	closed   bool
}

func (tx *conformanceTransaction) Read(_ context.Context, location govba.HostArgumentLocation) (govba.Value, error) {
	if tx.closed || !tx.allowed[location.Identity()] {
		return govba.Value{}, fmt.Errorf("read outside active transaction scope")
	}
	if tx.store.readPanic != nil { panic(tx.store.readPanic) }
	if value, ok := tx.staged[location.Identity()]; ok {
		return value, nil
	}
	return tx.snapshot[location.Identity()], nil
}

func (tx *conformanceTransaction) Stage(_ context.Context, location govba.HostArgumentLocation, value govba.Value) error {
	if tx.closed || !tx.allowed[location.Identity()] {
		return fmt.Errorf("stage outside active transaction scope")
	}
	id := location.Identity()
	if tx.stagedShape[id] == 2 {
		return fmt.Errorf("%w: location %q already staged as an array", govba.ErrInvalidHostArgumentTransaction, id)
	}
	if tx.store.stageErr != nil {
		return tx.store.stageErr
	}
	if tx.store.stagePanic != nil { panic(tx.store.stagePanic) }
	tx.staged[id] = value.Clone()
	tx.stagedShape[id] = 1
	return nil
}

func (tx *conformanceTransaction) Commit(_ context.Context) error {
	if tx.closed {
		return fmt.Errorf("transaction is closed")
	}
	tx.store.mu.Lock()
	defer tx.store.mu.Unlock()
	tx.store.commitAttempts++

	for id := range tx.allowed {
		if tx.store.versions[id] != tx.versions[id] {
			tx.closed = true
			return fmt.Errorf("%w: location %q", govba.ErrHostArgumentTransactionConflict, id)
		}
	}
	if tx.store.commitErr != nil {
		tx.store.commitCalls++
		tx.closed = true
		return tx.store.commitErr
	}
	for id, value := range tx.staged {
		tx.store.values[id] = value
		tx.store.versions[id]++
	}
	for id, value := range tx.stagedArrays {
		tx.store.arrayValues[id] = value.Clone()
		tx.store.arrayMetadata[id] = tx.stagedMetadata[id].Clone()
		if _, scalarWrite := tx.staged[id]; !scalarWrite { tx.store.versions[id]++ }
	}
	tx.store.commitCalls++
	tx.closed = true
	if tx.store.commitPanic != nil {
		panic(tx.store.commitPanic)
	}
	return nil
}

func (tx *conformanceTransaction) discardStaged() {
	tx.staged = make(map[string]govba.Value)
	tx.stagedArrays = make(map[string]govba.Value)
	tx.stagedMetadata = make(map[string]govba.HostArrayArgumentMetadata)
	tx.stagedShape = make(map[string]uint8)
}

func (tx *conformanceTransaction) Rollback(context.Context) error {
	tx.store.mu.Lock()
	defer tx.store.mu.Unlock()
	tx.store.rollbackCalls++
	tx.discardStaged()
	tx.closed = true
	if tx.store.rollbackPanic != nil { panic(tx.store.rollbackPanic) }
	return tx.store.rollbackErr
}

func (tx *conformanceTransaction) Close() error {
	tx.store.mu.Lock()
	defer tx.store.mu.Unlock()
	tx.store.closeCalls++
	tx.discardStaged()
	tx.closed = true
	if tx.store.closePanic != nil { panic(tx.store.closePanic) }
	return tx.store.closeErr
}


func (tx *conformanceTransaction) ReadArray(ctx context.Context, location govba.HostArgumentLocation) (govba.Value, govba.HostArrayArgumentMetadata, error) {
	if tx.closed || !tx.allowed[location.Identity()] {
		return govba.Value{}, govba.HostArrayArgumentMetadata{}, fmt.Errorf("array read outside active transaction scope")
	}
	if tx.store.readArrayPanic != nil { panic(tx.store.readArrayPanic) }
	if tx.store.cancelReadArray != nil { tx.store.cancelReadArray(); return govba.Value{}, govba.HostArrayArgumentMetadata{}, ctx.Err() }
	if err := ctx.Err(); err != nil { return govba.Value{}, govba.HostArrayArgumentMetadata{}, err }
	if value, ok := tx.stagedArrays[location.Identity()]; ok {
		return value.Clone(), tx.stagedMetadata[location.Identity()].Clone(), nil
	}
	return tx.arraySnapshot[location.Identity()].Clone(), tx.metadataSnapshot[location.Identity()].Clone(), nil
}

func (tx *conformanceTransaction) StageArray(ctx context.Context, location govba.HostArgumentLocation, value govba.Value, metadata govba.HostArrayArgumentMetadata) error {
	if tx.closed || !tx.allowed[location.Identity()] {
		return fmt.Errorf("array stage outside active transaction scope")
	}
	id := location.Identity()
	if tx.stagedShape[id] == 1 {
		return fmt.Errorf("%w: location %q already staged as a scalar", govba.ErrInvalidHostArgumentTransaction, id)
	}
	if tx.store.stageArrayPanic != nil { panic(tx.store.stageArrayPanic) }
	if tx.store.stageArrayErr != nil { return tx.store.stageArrayErr }
	if tx.store.cancelStageArray != nil { tx.store.cancelStageArray(); return ctx.Err() }
	if err := ctx.Err(); err != nil { return err }
	tx.stagedArrays[id] = value.Clone()
	tx.stagedMetadata[id] = metadata.Clone()
	tx.stagedShape[id] = 2
	return nil
}

type conformanceArrayReference struct {
	*conformanceReference
	metadata govba.HostArrayArgumentMetadata
}

func (r *conformanceArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

type conformanceReference struct {
	coordinator *conformanceCoordinator
	domain      string
	location    govba.HostArgumentLocation
}

func (r *conformanceReference) Read() (govba.Value, error) {
	r.coordinator.store.mu.Lock()
	defer r.coordinator.store.mu.Unlock()
	return r.coordinator.store.values[r.location.Identity()], nil
}

func (r *conformanceReference) Write(value govba.Value) error {
	r.coordinator.store.mu.Lock()
	defer r.coordinator.store.mu.Unlock()
	r.coordinator.store.values[r.location.Identity()] = value
	r.coordinator.store.versions[r.location.Identity()]++
	return nil
}

func (r *conformanceReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalHostAdapterSessionByRefInvocationUsesOneAtomicMultiLocationTransaction(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{
			"doc:cell:A1": govba.Long(10),
			"doc:cell:B1": govba.Long(20),
		},
		versions: map[string]uint64{
			"doc:cell:A1": 1,
			"doc:cell:B1": 1,
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	locationA, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	locationB, err := govba.NewHostArgumentLocation("doc:cell:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	refA := &conformanceReference{coordinator: coordinator, domain: "document-1", location: locationA}
	refB := &conformanceReference{coordinator: coordinator, domain: "document-1", location: locationB}

	session := govba.NewSession()
	source := `Public Sub UpdatePair(ByRef leftValue As Long, ByRef rightValue As Long)
    leftValue = leftValue + 100
    rightValue = rightValue + 200
End Sub`
	if err := session.RegisterModule("ExternalAtomicity", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ExternalAtomicity", "UpdatePair", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: refA},
		{Value: govba.Empty(), Reference: refB},
	})
	if err != nil {
		t.Fatalf("invoke procedure: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	left, _ := store.values["doc:cell:A1"].Int64()
	right, _ := store.values["doc:cell:B1"].Int64()
	if left != 110 || right != 220 {
		t.Fatalf("committed values = %d/%d, want 110/220", left, right)
	}
	if store.versions["doc:cell:A1"] != 2 || store.versions["doc:cell:B1"] != 2 {
		t.Fatalf("written versions = %#v, want both locations incremented once", store.versions)
	}
	if store.beginCalls != 1 {
		t.Fatalf("Session transaction Begin calls = %d, want exactly 1 for the complete two-location invocation", store.beginCalls)
	}
}

func TestExternalHostAdapterConformanceRejectsStaleMultiLocationCommitWithoutPartialWrite(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{
			"doc:cell:A1": govba.Long(10),
			"doc:cell:B1": govba.Long(20),
		},
		versions: map[string]uint64{
			"doc:cell:A1": 1,
			"doc:cell:B1": 1,
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	locationA, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	locationB, err := govba.NewHostArgumentLocation("doc:cell:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }

	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{locationA, locationB})
	if err != nil { t.Fatalf("begin: %v", err) }
	if err := tx.Stage(context.Background(), locationA, govba.Long(110)); err != nil { t.Fatalf("stage A1: %v", err) }
	if err := tx.Stage(context.Background(), locationB, govba.Long(220)); err != nil { t.Fatalf("stage B1: %v", err) }

	// Simulate an independent Host writer changing the second location in
	// deterministic identity order. The earlier A1 stage must not leak.
	store.mu.Lock()
	store.values["doc:cell:B1"] = govba.Long(999)
	store.versions["doc:cell:B1"]++
	store.mu.Unlock()

	if err := tx.Commit(context.Background()); err == nil {
		t.Fatal("stale multi-location Commit succeeded; want transaction conflict")
	}
	if err := tx.Close(); err != nil { t.Fatalf("close: %v", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	left, _ := store.values["doc:cell:A1"].Int64()
	right, _ := store.values["doc:cell:B1"].Int64()
	if left != 10 || right != 999 {
		t.Fatalf("values after rejected commit = %d/%d, want untouched A1=10 and competing B1=999", left, right)
	}
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:cell:B1"] != 2 {
		t.Fatalf("versions after rejected commit = %#v, want A1=1 and B1=2", store.versions)
	}
	if store.commitAttempts != 1 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = CommitAttempts:%d PublishedCommits:%d Rollback:%d Close:%d, want 1/0/0/1", store.commitAttempts, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterConformanceReadYourWritesAndAtomicCommit(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{
			"doc:cell:A1": govba.Long(10),
			"doc:cell:B1": govba.Long(20),
		},
		versions: map[string]uint64{
			"doc:cell:A1": 1,
			"doc:cell:B1": 1,
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	locationA, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	locationB, err := govba.NewHostArgumentLocation("doc:cell:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }

	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{locationA, locationB})
	if err != nil { t.Fatalf("begin: %v", err) }
	if err := tx.Stage(context.Background(), locationA, govba.Long(110)); err != nil { t.Fatalf("stage A1: %v", err) }
	readBack, err := tx.Read(context.Background(), locationA)
	if err != nil { t.Fatalf("read staged A1: %v", err) }
	readBackValue, _ := readBack.Int64()
	if readBackValue != 110 {
		t.Fatalf("read-your-writes returned %d, want 110", readBackValue)
	}
	if err := tx.Stage(context.Background(), locationB, govba.Long(220)); err != nil { t.Fatalf("stage B1: %v", err) }
	if err := tx.Commit(context.Background()); err != nil { t.Fatalf("commit: %v", err) }
	if err := tx.Close(); err != nil { t.Fatalf("close: %v", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	left, _ := store.values["doc:cell:A1"].Int64()
	right, _ := store.values["doc:cell:B1"].Int64()
	if left != 110 || right != 220 {
		t.Fatalf("committed values = %d/%d, want 110/220", left, right)
	}
	if store.versions["doc:cell:A1"] != 2 || store.versions["doc:cell:B1"] != 2 {
		t.Fatalf("committed versions = %#v, want both locations incremented once", store.versions)
	}
	if store.beginCalls != 1 {
		t.Fatalf("Begin calls = %d, want 1", store.beginCalls)
	}
}

func TestExternalHostAdapterSessionRollsBackWhenVBAExecutionFails(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{
			"doc:cell:A1": govba.Long(10),
			"doc:cell:B1": govba.Long(20),
		},
		versions: map[string]uint64{
			"doc:cell:A1": 1,
			"doc:cell:B1": 1,
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	locationA, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	locationB, err := govba.NewHostArgumentLocation("doc:cell:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	refA := &conformanceReference{coordinator: coordinator, domain: "document-1", location: locationA}
	refB := &conformanceReference{coordinator: coordinator, domain: "document-1", location: locationB}

	session := govba.NewSession()
	source := `Public Sub FailAfterLocalChanges(ByRef leftValue As Long, ByRef rightValue As Long)
    leftValue = 110
    Err.Raise 5
    rightValue = 220
End Sub`
	if err := session.RegisterModule("ExternalRollback", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ExternalRollback", "FailAfterLocalChanges", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: refA},
		{Value: govba.Empty(), Reference: refB},
	})
	if err == nil {
		t.Fatal("invocation succeeded; want VBA runtime error")
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	left, _ := store.values["doc:cell:A1"].Int64()
	right, _ := store.values["doc:cell:B1"].Int64()
	if left != 10 || right != 20 {
		t.Fatalf("Host values after failed invocation = %d/%d, want original 10/20", left, right)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("transaction lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionCommitErrorIsTerminalAndPreserved(t *testing.T) {
	commitFailure := errors.New("injected commit failure")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		commitErr: commitFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CommitFailure", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "CommitFailure", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, commitFailure) {
		t.Fatalf("invocation error = %v, want wrapped commit failure", err)
	}
	if errors.Is(err, govba.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("definitive Commit failure was incorrectly classified as unknown: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after failed Commit = value %d, versions %#v; want unchanged 10/version 1", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionCloseErrorDoesNotUndoCommittedWrites(t *testing.T) {
	closeFailure := errors.New("injected close failure")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		closeErr: closeFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CloseFailure", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "CloseFailure", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, closeFailure) {
		t.Fatalf("invocation error = %v, want wrapped close failure", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 99 || store.versions["doc:cell:A1"] != 2 {
		t.Fatalf("Host state after Close error = value %d, versions %#v; want committed 99/version 2", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionCommitPanicReportsUnknownOutcomeWithoutRollback(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		commitPanic: "injected panic after publication",
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CommitPanic", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "CommitPanic", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "outcome is unknown") {
		t.Fatalf("invocation error = %v, want unknown commit outcome diagnostic", err)
	}
	if !errors.Is(err, govba.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invocation error %v does not expose ErrHostArgumentCommitOutcomeUnknown", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 99 || store.versions["doc:cell:A1"] != 2 {
		t.Fatalf("Host state after Commit panic = value %d, versions %#v; fixture panics after publication", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionClosesPartialTransactionWhenBeginFails(t *testing.T) {
	beginFailure := errors.New("external adapter partial initialization failure")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		beginErr: beginFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("BeginFailure", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "BeginFailure", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginFailure) { t.Fatalf("invocation error = %v, want original Begin error", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after failed Begin = value %d, versions %#v; want unchanged", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionCommitsScalarAndArrayValueMetadataAtomically(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{1}, govba.Long(20)); err != nil { t.Fatal(err) }

	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &conformanceReference{coordinator: coordinator, domain: "document-1", location: scalarLocation}
	arrayRef := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: arrayLocation},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}

	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = scalar + 5
    ReDim Preserve values(0 To 2)
    values(2) = 77
End Sub`
	if err := session.RegisterModule("MixedExternalTransaction", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "MixedExternalTransaction", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef},
		{Value: govba.Empty(), Reference: arrayRef},
	})
	if err != nil { t.Fatalf("invoke mixed scalar/array transaction: %v", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	gotArray := store.arrayValues["doc:array:B1"]
	gotBounds, boundsErr := gotArray.ArrayBounds()
	if scalar != 10 { t.Fatalf("scalar value = %d, want 10", scalar) }
	if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (govba.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("array bounds = %#v, %v", gotBounds, boundsErr)
	}
	element, err := gotArray.ArrayAt([]int64{2})
	if err != nil { t.Fatal(err) }
	if value, _ := element.Int64(); value != 77 { t.Fatalf("array(2) = %v, want 77", element) }
	metadata := store.arrayMetadata["doc:array:B1"]
	if len(metadata.Bounds) != 1 || metadata.Bounds[0] != (govba.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("committed array metadata bounds = %#v", metadata.Bounds)
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
	if store.versions["doc:cell:A1"] != 2 || store.versions["doc:array:B1"] != 2 {
		t.Fatalf("versions = %#v, want both scalar and array versions incremented once", store.versions)
	}
}

func TestExternalHostAdapterSessionArrayCommitFailureDoesNotPublishStagedArray(t *testing.T) {
	commitFailure := errors.New("injected array commit failure")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{1}, govba.Long(20)); err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{},
		versions: map[string]uint64{"doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
		commitErr: commitFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: location},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub MutateArray(ByRef values() As Long)
    values(0) = 111
    ReDim Preserve values(0 To 2)
    values(2) = 222
End Sub`
	if err := session.RegisterModule("ArrayCommitFailure", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ArrayCommitFailure", "MutateArray", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, commitFailure) { t.Fatalf("invocation error = %v, want injected Commit failure", err) }
	if errors.Is(err, govba.ErrHostArgumentCommitOutcomeUnknown) { t.Fatalf("definitive Commit failure reported unknown outcome: %v", err) }
	store.mu.Lock()
	defer store.mu.Unlock()
	committed := store.arrayValues["doc:array:B1"]
	gotBounds, boundsErr := committed.ArrayBounds()
	first, firstErr := committed.ArrayAt([]int64{0})
	second, secondErr := committed.ArrayAt([]int64{1})
	firstValue, _ := first.Int64()
	secondValue, _ := second.Int64()
	if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("Host bounds after failed Commit = %#v, %v; want original 0..1", gotBounds, boundsErr)
	}
	if firstErr != nil || secondErr != nil || firstValue != 10 || secondValue != 20 {
		t.Fatalf("Host elements after failed Commit = (%d, %d), errors (%v, %v); want original (10, 20)", firstValue, secondValue, firstErr, secondErr)
	}
	metadata := store.arrayMetadata["doc:array:B1"]
	if len(metadata.Bounds) != 1 || metadata.Bounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("Host metadata after failed Commit = %#v; want original bounds", metadata.Bounds)
	}
	if store.beginCalls != 1 || store.commitAttempts != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d CommitAttempts:%d Commit:%d Rollback:%d Close:%d; want 1/1/1/0/1", store.beginCalls, store.commitAttempts, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionRollsBackInterpreterArrayMutationBeforeStage(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{1}, govba.Long(20)); err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{},
		versions: map[string]uint64{"doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: location},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub MutateThenFail(ByRef values() As Long)
	    values(0) = 111
	    ReDim Preserve values(0 To 2)
	    values(2) = 222
	    Err.Raise 5
	End Sub`
	if err := session.RegisterModule("ArrayInterpreterRollback", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ArrayInterpreterRollback", "MutateThenFail", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err == nil { t.Fatal("invocation succeeded; want VBA runtime error") }
	store.mu.Lock()
	defer store.mu.Unlock()
	committed := store.arrayValues["doc:array:B1"]
	gotBounds, boundsErr := committed.ArrayBounds()
	first, firstErr := committed.ArrayAt([]int64{0})
	second, secondErr := committed.ArrayAt([]int64{1})
	firstValue, _ := first.Int64()
	secondValue, _ := second.Int64()
	if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("Host array bounds after interpreter failure = %#v, %v; want original 0..1", gotBounds, boundsErr)
	}
	if firstErr != nil || secondErr != nil || firstValue != 10 || secondValue != 20 {
		t.Fatalf("Host array after interpreter failure = (%d, %d), errors (%v, %v); want original (10, 20)", firstValue, secondValue, firstErr, secondErr)
	}
	metadata := store.arrayMetadata["doc:array:B1"]
	if len(metadata.Bounds) != 1 || metadata.Bounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("Host array metadata after interpreter failure = %#v; want original bounds", metadata.Bounds)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d; want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterRejectsMixedScalarArrayConflictWithoutPartialCommit(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{1}, govba.Long(20)); err != nil { t.Fatal(err) }

	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }

	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{scalarLocation, arrayLocation})
	if err != nil { t.Fatalf("begin: %v", err) }
	if err := tx.Stage(context.Background(), scalarLocation, govba.Long(50)); err != nil { t.Fatalf("stage scalar: %v", err) }
	changedBounds := []govba.ArrayBound{{Lower: -1, Upper: 2}}
	changedArray, err := govba.ArrayWithBounds(changedBounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := changedArray.SetArrayAt([]int64{2}, govba.Long(77)); err != nil { t.Fatal(err) }
	changedMetadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: changedBounds}
	if arrayTx, ok := tx.(interface {
		StageArray(context.Context, govba.HostArgumentLocation, govba.Value, govba.HostArrayArgumentMetadata) error
	}); ok {
		if err := arrayTx.StageArray(context.Background(), arrayLocation, changedArray, changedMetadata); err != nil {
			t.Fatalf("stage array: %v", err)
		}
	} else {
		t.Fatal("external transaction lost HostArgumentArrayTransaction capability")
	}

	// A competing Host writer changes only the array after the transaction snapshot.
	// The scalar stage must not leak when the combined commit detects this conflict.
	store.mu.Lock()
	competingArray := arrayValue.Clone()
	if err := competingArray.SetArrayAt([]int64{1}, govba.Long(999)); err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	store.arrayValues["doc:array:B1"] = competingArray
	store.arrayMetadata["doc:array:B1"] = govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0), Bounds: bounds,
	}
	store.versions["doc:array:B1"]++
	store.mu.Unlock()

	if err := tx.Commit(context.Background()); err == nil {
		t.Fatal("mixed scalar/array Commit succeeded after array snapshot changed")
	}
	if err := tx.Close(); err != nil { t.Fatalf("close: %v", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	arrayNow := store.arrayValues["doc:array:B1"]
	element, err := arrayNow.ArrayAt([]int64{1})
	if err != nil { t.Fatal(err) }
	elementValue, _ := element.Int64()
	gotBounds, boundsErr := arrayNow.ArrayBounds()
	if scalar != 5 { t.Fatalf("scalar after rejected mixed commit = %d, want original 5", scalar) }
	if elementValue != 999 { t.Fatalf("competing array element = %d, want 999", elementValue) }
	if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("array bounds after rejected mixed commit = %#v, %v", gotBounds, boundsErr)
	}
	if metadata := store.arrayMetadata["doc:array:B1"]; len(metadata.Bounds) != 1 || metadata.Bounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("array metadata after rejected mixed commit = %#v", metadata.Bounds)
	}
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 2 {
		t.Fatalf("versions after rejected mixed commit = %#v, want scalar 1 and array 2", store.versions)
	}
	if store.commitAttempts != 1 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = CommitAttempts:%d PublishedCommits:%d Rollback:%d Close:%d, want 1/0/0/1 after mixed scalar/array conflict",
			store.commitAttempts, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

type conformanceIdentityReference struct { *conformanceReference }

func (r *conformanceIdentityReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func TestExternalHostAdapterSessionDeduplicatesAliasedByRefLocation(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	base := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}
	alias := &conformanceIdentityReference{conformanceReference: base}

	session := govba.NewSession()
	source := `Public Sub IncrementAliases(ByRef firstValue As Long, ByRef secondValue As Long)
    firstValue = firstValue + 1
    secondValue = secondValue + 1
End Sub`
	if err := session.RegisterModule("ExternalAlias", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ExternalAlias", "IncrementAliases", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: alias},
		{Value: govba.Empty(), Reference: alias},
	})
	if err != nil { t.Fatalf("invoke aliased ByRef procedure: %v", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 12 { t.Fatalf("aliased location value = %d, want 12", value) }
	if store.versions["doc:cell:A1"] != 2 {
		t.Fatalf("aliased location version = %d, want one increment", store.versions["doc:cell:A1"])
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


// contextProbeKey is deliberately private to this test: adapters may attach
// request-scoped tracing, authorization, and cancellation metadata to Context.
type contextProbeKey struct{}

type contextProbeCoordinator struct {
	base *conformanceCoordinator
	want any
}

func (c *contextProbeCoordinator) Identity() string { return c.base.Identity() }

func (c *contextProbeCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	if ctx.Value(contextProbeKey{}) != c.want {
		return nil, fmt.Errorf("Begin did not receive invocation context")
	}
	tx, err := c.base.Begin(ctx, domain, locations)
	if err != nil {
		return tx, err
	}
	return &contextProbeTransaction{HostArgumentTransaction: tx, want: c.want}, nil
}

type contextProbeTransaction struct {
	govba.HostArgumentTransaction
	want any
}

func (tx *contextProbeTransaction) check(ctx context.Context, operation string) error {
	if ctx.Value(contextProbeKey{}) != tx.want {
		return fmt.Errorf("%s did not receive invocation context", operation)
	}
	return nil
}

func (tx *contextProbeTransaction) Read(ctx context.Context, location govba.HostArgumentLocation) (govba.Value, error) {
	if err := tx.check(ctx, "Read"); err != nil { return govba.Value{}, err }
	return tx.HostArgumentTransaction.Read(ctx, location)
}

func (tx *contextProbeTransaction) Stage(ctx context.Context, location govba.HostArgumentLocation, value govba.Value) error {
	if err := tx.check(ctx, "Stage"); err != nil { return err }
	return tx.HostArgumentTransaction.Stage(ctx, location, value)
}

func (tx *contextProbeTransaction) Commit(ctx context.Context) error {
	if err := tx.check(ctx, "Commit"); err != nil { return err }
	return tx.HostArgumentTransaction.Commit(ctx)
}

func (tx *contextProbeTransaction) Rollback(ctx context.Context) error {
	if err := tx.check(ctx, "Rollback"); err != nil { return err }
	return tx.HostArgumentTransaction.Rollback(ctx)
}

type contextProbeReference struct {
	*conformanceReference
	coordinator govba.HostArgumentTransactionCoordinator
}

func (r *contextProbeReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalHostAdapterSessionPropagatesInvocationContextAcrossTransaction(t *testing.T) {
	const requestID = "request-2026-12-05-transaction"
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
	}
	base := &conformanceCoordinator{store: store}
	coordinator := &contextProbeCoordinator{base: base, want: requestID}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &contextProbeReference{
		conformanceReference: &conformanceReference{coordinator: base, domain: "document-1", location: location},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub Increment(ByRef value As Long)
    value = value + 7
End Sub`
	if err := session.RegisterModule("ContextPropagation", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	ctx := context.WithValue(context.Background(), contextProbeKey{}, requestID)
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "ContextPropagation", "Increment", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke with request context: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 17 {
		t.Fatalf("committed value = %d, want 17", value)
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


// cancelDuringStageCoordinator deterministically cancels the invocation at
// the last pre-Commit boundary. This exercises cleanup after VBA has executed
// and the Host value has been read, but before any staged value is published.
type cancelDuringStageCoordinator struct {
	base *conformanceCoordinator
	cancel context.CancelFunc
}

func (c *cancelDuringStageCoordinator) Identity() string { return c.base.Identity() }

func (c *cancelDuringStageCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	tx, err := c.base.Begin(ctx, domain, locations)
	if err != nil { return tx, err }
	return &cancelDuringStageTransaction{
		HostArgumentTransaction: tx,
		cancel: c.cancel,
	}, nil
}

type cancelDuringStageTransaction struct {
	govba.HostArgumentTransaction
	cancel context.CancelFunc
}

func (tx *cancelDuringStageTransaction) Stage(ctx context.Context, location govba.HostArgumentLocation, value govba.Value) error {
	if err := tx.HostArgumentTransaction.Stage(ctx, location, value); err != nil { return err }
	tx.cancel()
	return ctx.Err()
}

func (tx *cancelDuringStageTransaction) Rollback(ctx context.Context) error {
	if ctx.Err() != nil {
		return fmt.Errorf("Rollback received canceled invocation context: %w", ctx.Err())
	}
	return tx.HostArgumentTransaction.Rollback(ctx)
}

type cancelDuringStageReference struct {
	*conformanceReference
	coordinator govba.HostArgumentTransactionCoordinator
}

func (r *cancelDuringStageReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalHostAdapterSessionCancellationBeforeCommitRollsBackAndCloses(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
	}
	base := &conformanceCoordinator{store: store}
	ctx, cancel := context.WithCancel(context.Background())
	coordinator := &cancelDuringStageCoordinator{base: base, cancel: cancel}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &cancelDuringStageReference{
		conformanceReference: &conformanceReference{coordinator: base, domain: "document-1", location: location},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CancelBeforeCommit", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "CancelBeforeCommit", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invocation error = %v, want context.Canceled", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after canceled invocation = value %d, versions %#v; want unchanged 10/version 1", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


// cancelAfterSuccessfulStageCoordinator cancels only after the final Stage
// has been accepted. This isolates the boundary between successful staging
// and the first terminal Commit attempt.
type cancelAfterSuccessfulStageCoordinator struct {
	base *conformanceCoordinator
	cancel context.CancelFunc
	commitAttempts int
}

func (c *cancelAfterSuccessfulStageCoordinator) Identity() string { return c.base.Identity() }

func (c *cancelAfterSuccessfulStageCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	tx, err := c.base.Begin(ctx, domain, locations)
	if err != nil { return tx, err }
	return &cancelAfterSuccessfulStageTransaction{
		HostArgumentTransaction: tx,
		owner: c,
	}, nil
}

type cancelAfterSuccessfulStageTransaction struct {
	govba.HostArgumentTransaction
	owner *cancelAfterSuccessfulStageCoordinator
}

func (tx *cancelAfterSuccessfulStageTransaction) Stage(ctx context.Context, location govba.HostArgumentLocation, value govba.Value) error {
	if err := tx.HostArgumentTransaction.Stage(ctx, location, value); err != nil { return err }
	tx.owner.cancel()
	return nil
}

func (tx *cancelAfterSuccessfulStageTransaction) Commit(ctx context.Context) error {
	tx.owner.commitAttempts++
	return tx.HostArgumentTransaction.Commit(ctx)
}

func TestExternalHostAdapterSessionCancellationAfterSuccessfulStageBeforeCommitRollsBack(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
	}
	base := &conformanceCoordinator{store: store}
	ctx, cancel := context.WithCancel(context.Background())
	coordinator := &cancelAfterSuccessfulStageCoordinator{base: base, cancel: cancel}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &cancelDuringStageReference{
		conformanceReference: &conformanceReference{coordinator: base, domain: "document-1", location: location},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CancelAfterStage", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "CancelAfterStage", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invocation error = %v, want context.Canceled", err)
	}
	if coordinator.commitAttempts != 0 {
		t.Fatalf("Commit attempts = %d, want 0 after cancellation between Stage and Commit", coordinator.commitAttempts)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after cancellation = value %d, versions %#v; want unchanged 10/version 1", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


// cancelDuringCommitCoordinator cancels the caller context from inside the
// terminal Commit callback. The adapter reports the cancellation without
// publishing; the runtime must treat Commit as attempted and must not issue a
// second terminal operation (Rollback) or retry Commit.
type cancelDuringCommitCoordinator struct {
	base *conformanceCoordinator
	cancel context.CancelFunc
	commitAttempts int
	rollbackAttempts int
}

func (c *cancelDuringCommitCoordinator) Identity() string { return c.base.Identity() }

func (c *cancelDuringCommitCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	tx, err := c.base.Begin(ctx, domain, locations)
	if err != nil { return tx, err }
	return &cancelDuringCommitTransaction{HostArgumentTransaction: tx, owner: c}, nil
}

type cancelDuringCommitTransaction struct {
	govba.HostArgumentTransaction
	owner *cancelDuringCommitCoordinator
}

func (tx *cancelDuringCommitTransaction) Commit(ctx context.Context) error {
	tx.owner.commitAttempts++
	tx.owner.cancel()
	return ctx.Err()
}

func (tx *cancelDuringCommitTransaction) Rollback(ctx context.Context) error {
	tx.owner.rollbackAttempts++
	return tx.HostArgumentTransaction.Rollback(ctx)
}

type cancelDuringCommitReference struct {
	*conformanceReference
	coordinator govba.HostArgumentTransactionCoordinator
}

func (r *cancelDuringCommitReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalHostAdapterSessionCancellationDuringCommitDoesNotRollbackOrRetry(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
	}
	base := &conformanceCoordinator{store: store}
	ctx, cancel := context.WithCancel(context.Background())
	coordinator := &cancelDuringCommitCoordinator{base: base, cancel: cancel}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &cancelDuringCommitReference{
		conformanceReference: &conformanceReference{coordinator: base, domain: "document-1", location: location},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CancelDuringCommit", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "CancelDuringCommit", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("invocation error = %v, want context.Canceled", err)
	}
	if coordinator.commitAttempts != 1 || coordinator.rollbackAttempts != 0 {
		t.Fatalf("terminal callbacks = Commit:%d Rollback:%d, want 1/0",
			coordinator.commitAttempts, coordinator.rollbackAttempts)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after canceled Commit = value %d, versions %#v; want unchanged 10/version 1", value, store.versions)
	}
	if store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("underlying lifecycle = Commit:%d Rollback:%d Close:%d, want 0/0/1",
			store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterSessionAggregatesStageRollbackAndCloseErrors(t *testing.T) {
	stageFailure := errors.New("injected Stage failure")
	rollbackFailure := errors.New("injected Rollback failure")
	closeFailure := errors.New("injected Close failure")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		stageErr: stageFailure,
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CleanupErrorAggregation", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "CleanupErrorAggregation", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	for name, want := range map[string]error{
		"Stage": stageFailure,
		"Rollback": rollbackFailure,
		"Close": closeFailure,
	} {
		if !errors.Is(err, want) {
			t.Errorf("invocation error %v does not preserve %s error %v", err, name, want)
		}
	}
	if err == nil { t.Fatal("invocation unexpectedly succeeded") }

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after Stage/cleanup failures = value %d, versions %#v; want unchanged 10/version 1", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterSessionContainsReadRollbackAndClosePanics(t *testing.T) {
	readPanic := errors.New("injected Read panic")
	rollbackPanic := errors.New("injected Rollback panic")
	closePanic := errors.New("injected Close panic")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		readPanic: readPanic,
		rollbackPanic: rollbackPanic,
		closePanic: closePanic,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("AdapterPanicContainment", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "AdapterPanicContainment", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err == nil { t.Fatal("invocation unexpectedly succeeded") }
	for _, want := range []string{"Read panicked", "Rollback panicked", "Close panicked"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("invocation error %q does not contain %q", err, want)
		}
	}
	if !errors.Is(err, readPanic) {
		t.Errorf("invocation error %v does not preserve panic error identity %v", err, readPanic)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after adapter panics = value %d, versions %#v; want unchanged", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterSessionConvertsStagePanicAndRollsBack(t *testing.T) {
	stagePanic := errors.New("injected Stage panic")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		stagePanic: stagePanic,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("StagePanic", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "StagePanic", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err == nil || !strings.Contains(err.Error(), "Stage panicked") {
		t.Fatalf("invocation error = %v, want Stage panic diagnostic", err)
	}
	if !errors.Is(err, stagePanic) {
		t.Errorf("invocation error %v does not preserve Stage panic identity %v", err, stagePanic)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state after Stage panic = value %d, versions %#v; want unchanged", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterSessionContainsReadArrayPanic(t *testing.T) {
	arrayPanic := errors.New("injected ReadArray panic")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		readArrayPanic: arrayPanic,
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &conformanceReference{coordinator: coordinator, domain: "document-1", location: scalarLocation}
	arrayRef := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: arrayLocation},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    values(0) = 88
End Sub`
	if err := session.RegisterModule("ReadArrayPanic", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ReadArrayPanic", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef}, {Value: govba.Empty(), Reference: arrayRef},
	})
	if err == nil || !strings.Contains(err.Error(), "ReadArray panicked") { t.Fatalf("invocation error = %v, want ReadArray panic", err) }
	if !errors.Is(err, arrayPanic) { t.Errorf("invocation error %v does not preserve ReadArray panic identity", err) }
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	if scalar != 5 || store.versions["doc:cell:A1"] != 1 { t.Fatalf("scalar changed after ReadArray panic: %d, versions %#v", scalar, store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionContainsStageArrayPanic(t *testing.T) {
	arrayPanic := errors.New("injected StageArray panic")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{1}, govba.Long(20)); err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		stageArrayPanic: arrayPanic,
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &conformanceReference{coordinator: coordinator, domain: "document-1", location: scalarLocation}
	arrayRef := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: arrayLocation},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    ReDim Preserve values(0 To 2)
    values(2) = 88
End Sub`
	if err := session.RegisterModule("StageArrayPanic", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "StageArrayPanic", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef}, {Value: govba.Empty(), Reference: arrayRef},
	})
	if err == nil || !strings.Contains(err.Error(), "StageArray panicked") { t.Fatalf("invocation error = %v, want StageArray panic", err) }
	if !errors.Is(err, arrayPanic) { t.Errorf("invocation error %v does not preserve StageArray panic identity", err) }
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	currentArray := store.arrayValues["doc:array:B1"]
	currentBounds, boundsErr := currentArray.ArrayBounds()
	element, elementErr := currentArray.ArrayAt([]int64{1})
	elementValue := int64(-1)
	if elementErr == nil { elementValue, _ = element.Int64() }
	if scalar != 5 || store.versions["doc:cell:A1"] != 1 { t.Fatalf("scalar changed after StageArray panic: %d, versions %#v", scalar, store.versions) }
	if boundsErr != nil || len(currentBounds) != 1 || currentBounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) || elementErr != nil || elementValue != 20 {
		t.Fatalf("array state changed after StageArray panic: bounds=%#v (%v), element=%d (%v)", currentBounds, boundsErr, elementValue, elementErr)
	}
	if metadata := store.arrayMetadata["doc:array:B1"]; len(metadata.Bounds) != 1 || metadata.Bounds[0] != (govba.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("array metadata changed after StageArray panic: %#v", metadata.Bounds)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionClosesPartialBeginHandleAfterClosePanic(t *testing.T) {
	beginFailure := errors.New("injected Begin failure")
	closePanic := errors.New("injected partial Begin Close panic")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		beginErr: beginFailure,
		closePanic: closePanic,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}
	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("PartialBeginClosePanic", source); err != nil { t.Fatalf("register module: %v", err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PartialBeginClosePanic", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginFailure) { t.Errorf("invocation error %v does not preserve Begin error", err) }
	if !errors.Is(err, closePanic) { t.Errorf("invocation error %v does not preserve partial Close panic", err) }
	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 { t.Fatalf("Host state changed after partial Begin failure: %d, versions %#v", value, store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/0/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterSessionPreservesPartialBeginAndCloseErrors(t *testing.T) {
	beginFailure := errors.New("injected Begin initialization failure")
	closeFailure := errors.New("injected partial transaction Close failure")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		beginErr: beginFailure,
		closeErr: closeFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &conformanceReference{coordinator: coordinator, domain: "document-1", location: location}
	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("PartialBeginCloseError", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PartialBeginCloseError", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if !errors.Is(err, beginFailure) { t.Errorf("invocation error %v does not preserve Begin error", err) }
	if !errors.Is(err, closeFailure) { t.Errorf("invocation error %v does not preserve partial Close error", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Fatalf("Host state changed after partial Begin failure: value=%d versions=%#v", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterArrayTransactionClonesValuesAndMetadataAtBoundaries(t *testing.T) {
	initialBounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	initial, err := govba.ArrayWithBounds(initialBounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{1}, govba.Long(20)); err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{},
		versions: map[string]uint64{"doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": initial},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: initialBounds},
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{location})
	if err != nil { t.Fatalf("begin: %v", err) }
	arrayTx, ok := tx.(govba.HostArgumentArrayTransaction)
	if !ok { t.Fatal("transaction does not implement array capability") }

	// Mutating a ReadArray result must not mutate the transaction snapshot.
	readValue, readMetadata, err := arrayTx.ReadArray(context.Background(), location)
	if err != nil { t.Fatalf("read array: %v", err) }
	if err := readValue.SetArrayAt([]int64{0}, govba.Long(111)); err != nil { t.Fatal(err) }
	readMetadata.Bounds[0].Upper = 99
	again, againMetadata, err := arrayTx.ReadArray(context.Background(), location)
	if err != nil { t.Fatalf("read array again: %v", err) }
	element, err := again.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if value, _ := element.Int64(); value != 10 { t.Fatalf("snapshot element after mutating read result = %v, want 10", element) }
	if len(againMetadata.Bounds) != 1 || againMetadata.Bounds[0].Upper != 1 {
		t.Fatalf("snapshot metadata after mutating read result = %#v, want upper bound 1", againMetadata.Bounds)
	}

	stagedBounds := []govba.ArrayBound{{Lower: -1, Upper: 2}}
	stagedValue, err := govba.ArrayWithBounds(stagedBounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := stagedValue.SetArrayAt([]int64{2}, govba.Long(77)); err != nil { t.Fatal(err) }
	stagedMetadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: stagedBounds}
	if err := arrayTx.StageArray(context.Background(), location, stagedValue, stagedMetadata); err != nil {
		t.Fatalf("stage array: %v", err)
	}
	// Mutate caller-owned inputs after StageArray; the staged overlay must be isolated.
	if err := stagedValue.SetArrayAt([]int64{2}, govba.Long(888)); err != nil { t.Fatal(err) }
	stagedBounds[0].Upper = 100
	stagedMetadata.Bounds[0].Upper = 200
	if err := tx.Commit(context.Background()); err != nil { t.Fatalf("commit: %v", err) }
	if err := tx.Close(); err != nil { t.Fatalf("close: %v", err) }

	store.mu.Lock()
	defer store.mu.Unlock()
	committed := store.arrayValues["doc:array:B1"]
	bounds, err := committed.ArrayBounds()
	if err != nil { t.Fatal(err) }
	got, err := committed.ArrayAt([]int64{2})
	if err != nil { t.Fatal(err) }
	if value, _ := got.Int64(); value != 77 { t.Fatalf("committed array(2) = %v, want 77", got) }
	if len(bounds) != 1 || bounds[0] != (govba.ArrayBound{Lower: -1, Upper: 2}) {
		t.Fatalf("committed bounds = %#v, want original staged bounds", bounds)
	}
	metadata := store.arrayMetadata["doc:array:B1"]
	if len(metadata.Bounds) != 1 || metadata.Bounds[0] != (govba.ArrayBound{Lower: -1, Upper: 2}) {
		t.Fatalf("committed metadata = %#v, want original staged metadata", metadata.Bounds)
	}
	if store.versions["doc:array:B1"] != 2 { t.Fatalf("array version = %d, want 2", store.versions["doc:array:B1"]) }
}


func TestExternalHostAdapterSessionCancellationDuringReadArrayRollsBack(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		cancelReadArray: cancel,
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &conformanceReference{coordinator: coordinator, domain: "document-1", location: scalarLocation}
	arrayRef := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: arrayLocation},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    values(0) = 88
End Sub`
	if err := session.RegisterModule("CancelReadArray", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "CancelReadArray", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef}, {Value: govba.Empty(), Reference: arrayRef},
	})
	if !errors.Is(err, context.Canceled) { t.Fatalf("invocation error = %v, want context.Canceled", err) }
	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 5 || store.versions["doc:cell:A1"] != 1 { t.Fatalf("scalar published after ReadArray cancellation: value=%d versions=%#v", value, store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalHostAdapterSessionCancellationDuringStageArrayRollsBack(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		cancelStageArray: cancel,
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &conformanceReference{coordinator: coordinator, domain: "document-1", location: scalarLocation}
	arrayRef := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: arrayLocation},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    values(0) = 88
End Sub`
	if err := session.RegisterModule("CancelStageArray", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "CancelStageArray", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef}, {Value: govba.Empty(), Reference: arrayRef},
	})
	if !errors.Is(err, context.Canceled) { t.Fatalf("invocation error = %v, want context.Canceled", err) }
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	array := store.arrayValues["doc:array:B1"]
	element, elementErr := array.ArrayAt([]int64{0})
	arrayElement := int64(-1)
	if elementErr == nil { arrayElement, _ = element.Int64() }
	if scalar != 5 || arrayElement != 10 || store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 1 {
		t.Fatalf("Host state published after StageArray cancellation: scalar=%d array=%d versions=%#v", scalar, arrayElement, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostAdapterSessionAggregatesMixedScalarArrayStageAndCleanupErrors(t *testing.T) {
	stageFailure := errors.New("injected array stage failure")
	rollbackFailure := errors.New("injected mixed rollback failure")
	closeFailure := errors.New("injected mixed close failure")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		stageArrayErr: stageFailure,
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	coordinator := &conformanceCoordinator{store: store}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &conformanceReference{coordinator: coordinator, domain: "document-1", location: scalarLocation}
	arrayRef := &conformanceArrayReference{
		conformanceReference: &conformanceReference{coordinator: coordinator, domain: "document-1", location: arrayLocation},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    values(0) = 88
End Sub`
	if err := session.RegisterModule("MixedStageFailures", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "MixedStageFailures", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef}, {Value: govba.Empty(), Reference: arrayRef},
	})
	for _, expected := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(err, expected) { t.Errorf("invocation error %v does not preserve %v", err, expected) }
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	currentArray := store.arrayValues["doc:array:B1"]
	element, elementErr := currentArray.ArrayAt([]int64{0})
	arrayElement := int64(-1)
	if elementErr == nil { arrayElement, _ = element.Int64() }
	if scalar != 5 || arrayElement != 10 || store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 1 {
		t.Fatalf("Host state partially published: scalar=%d array=%d versions=%#v", scalar, arrayElement, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type descriptorHandleReference struct {
	*conformanceReference
	descriptorCoordinator govba.HostArgumentTransactionCoordinator
	handle any
}

func (r *descriptorHandleReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	location, err := govba.NewHostArgumentLocation(r.location.Identity(), r.handle)
	return r.descriptorCoordinator, r.domain, location, err
}

type capturingDescriptorCoordinator struct {
	*conformanceCoordinator
	begun []govba.HostArgumentLocation
}

func (c *capturingDescriptorCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	c.begun = append([]govba.HostArgumentLocation(nil), locations...)
	return c.conformanceCoordinator.Begin(ctx, domain, locations)
}

func TestExternalHostAdapterAliasedDescriptorsUseFirstArgumentOpaqueHandle(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		name := "first-argument-handle"
		if reverse {
			name = "reversed-first-argument-handle"
		}
		t.Run(name, func(t *testing.T) {
			store := &conformanceStore{
				values: map[string]govba.Value{"doc:cell:ALIAS": govba.Long(30)},
				versions: map[string]uint64{"doc:cell:ALIAS": 4},
			}
			coordinator := &capturingDescriptorCoordinator{conformanceCoordinator: &conformanceCoordinator{store: store}}
			baseLocation, err := govba.NewHostArgumentLocation("doc:cell:ALIAS", "base")
			if err != nil {
				t.Fatal(err)
			}
			firstHandle, secondHandle := any("opaque-first"), any("opaque-second")
			if reverse {
				firstHandle, secondHandle = secondHandle, firstHandle
			}
			first := &descriptorHandleReference{
				conformanceReference: &conformanceReference{coordinator: coordinator.conformanceCoordinator, domain: "document-1", location: baseLocation},
				descriptorCoordinator: coordinator,
				handle: firstHandle,
			}
			second := &descriptorHandleReference{
				conformanceReference: &conformanceReference{coordinator: coordinator.conformanceCoordinator, domain: "document-1", location: baseLocation},
				descriptorCoordinator: coordinator,
				handle: secondHandle,
			}
			session := govba.NewSession()
			source := `Public Sub UpdateAlias(ByRef leftValue As Long, ByRef rightValue As Long)
    leftValue = leftValue + 2
    rightValue = rightValue + 3
End Sub`
			if err := session.RegisterModule("DescriptorAlias", source); err != nil {
				t.Fatal(err)
			}
			_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "DescriptorAlias", "UpdateAlias", []govba.HostProcedureArgument{
				{Value: govba.Empty(), Reference: first},
				{Value: govba.Empty(), Reference: second},
			})
			if err != nil {
				t.Fatalf("invoke aliased arguments: %v", err)
			}
			if len(coordinator.begun) != 1 {
				t.Fatalf("Begin locations = %d, want one deduplicated location", len(coordinator.begun))
			}
			if coordinator.begun[0].Identity() != "doc:cell:ALIAS" || coordinator.begun[0].Handle() != firstHandle {
				t.Fatalf("canonical Begin location = (%q, %#v), want first argument handle %#v",
					coordinator.begun[0].Identity(), coordinator.begun[0].Handle(), firstHandle)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			value, _ := store.values["doc:cell:ALIAS"].Int64()
			if value != 35 || store.versions["doc:cell:ALIAS"] != 5 {
				t.Fatalf("Host value/version = %d/%d, want 35/5", value, store.versions["doc:cell:ALIAS"])
			}
			if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
				t.Fatalf("transaction lifecycle = %d/%d/%d/%d, want 1/1/0/1",
					store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
			}
		})
	}
}


func TestExternalHostAdapterSessionCancellationPreservesRollbackAndCloseErrors(t *testing.T) {
	rollbackFailure := errors.New("injected rollback failure after cancellation")
	closeFailure := errors.New("injected close failure after cancellation")
	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(10)},
		versions: map[string]uint64{"doc:cell:A1": 1},
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	base := &conformanceCoordinator{store: store}
	ctx, cancel := context.WithCancel(context.Background())
	coordinator := &cancelAfterSuccessfulStageCoordinator{base: base, cancel: cancel}
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	reference := &cancelDuringStageReference{
		conformanceReference: &conformanceReference{coordinator: base, domain: "document-1", location: location},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeValue(ByRef value As Long)
    value = 99
End Sub`
	if err := session.RegisterModule("CancelCleanupErrors", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "CancelCleanupErrors", "ChangeValue", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	for name, want := range map[string]error{
		"cancellation": context.Canceled,
		"Rollback": rollbackFailure,
		"Close": closeFailure,
	} {
		if !errors.Is(err, want) {
			t.Errorf("invocation error %v does not preserve %s error %v", err, name, want)
		}
	}
	if err == nil { t.Fatal("invocation unexpectedly succeeded") }
	if coordinator.commitAttempts != 0 {
		t.Errorf("Commit attempts = %d, want 0", coordinator.commitAttempts)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	value, _ := store.values["doc:cell:A1"].Int64()
	if value != 10 || store.versions["doc:cell:A1"] != 1 {
		t.Errorf("Host state = value %d, versions %#v; want unchanged 10/version 1", value, store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Errorf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalHostTransactionConflictOnOneLocationPublishesNone(t *testing.T) {
	store := &conformanceStore{
		values: map[string]govba.Value{
			"doc:cell:A1": govba.Long(10),
			"doc:cell:B1": govba.Long(20),
		},
		versions: map[string]uint64{
			"doc:cell:A1": 1,
			"doc:cell:B1": 1,
		},
	}
	coordinator := &conformanceCoordinator{store: store}
	first, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	second, err := govba.NewHostArgumentLocation("doc:cell:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{first, second})
	if err != nil { t.Fatalf("Begin: %v", err) }
	if err := tx.Stage(context.Background(), first, govba.Long(100)); err != nil { t.Fatalf("Stage A1: %v", err) }
	if err := tx.Stage(context.Background(), second, govba.Long(200)); err != nil { t.Fatalf("Stage B1: %v", err) }

	// Simulate an external writer changing only B1 after the transaction's
	// snapshot. The commit must detect the stale member before publishing A1.
	store.mu.Lock()
	store.versions["doc:cell:B1"]++
	store.mu.Unlock()

	commitErr := tx.Commit(context.Background())
	if !errors.Is(commitErr, govba.ErrHostArgumentTransactionConflict) {
		t.Fatalf("Commit error = %v, want errors.Is(ErrHostArgumentTransactionConflict)", commitErr)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after conflict: %v", err)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	a1, _ := store.values["doc:cell:A1"].Int64()
	b1, _ := store.values["doc:cell:B1"].Int64()
	if a1 != 10 || b1 != 20 {
		t.Fatalf("published values after partial-set conflict = A1:%d B1:%d, want original 10/20", a1, b1)
	}
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:cell:B1"] != 2 {
		t.Fatalf("versions after conflict = %#v, want A1:1 B1:2 (only external B1 change)", store.versions)
	}
	if store.commitAttempts != 1 || store.commitCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("commit attempts/successes/closes = %d/%d/%d, want 1/0/1", store.commitAttempts, store.commitCalls, store.closeCalls)
	}
}


func TestExternalConformanceTransactionRejectsMixedScalarArrayStages(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	metadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds}
	for _, tc := range []struct { name string; arrayFirst bool }{
		{name: "array then scalar", arrayFirst: true},
		{name: "scalar then array", arrayFirst: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &conformanceStore{values: map[string]govba.Value{}, versions: map[string]uint64{}, arrayValues: map[string]govba.Value{}, arrayMetadata: map[string]govba.HostArrayArgumentMetadata{}}
			coordinator := &conformanceCoordinator{store: store}
			location, err := govba.NewHostArgumentLocation("doc:shape:A1", "opaque-A1")
			if err != nil { t.Fatal(err) }
			transaction, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{location})
			if err != nil { t.Fatal(err) }
			arrayTx := transaction.(govba.HostArgumentArrayTransaction)
			if tc.arrayFirst {
				if err := arrayTx.StageArray(context.Background(), location, arrayValue, metadata); err != nil { t.Fatalf("initial StageArray: %v", err) }
				if err := transaction.Stage(context.Background(), location, govba.Long(9)); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) { t.Fatalf("scalar-after-array error = %v", err) }
			} else {
				if err := transaction.Stage(context.Background(), location, govba.Long(9)); err != nil { t.Fatalf("initial Stage: %v", err) }
				if err := arrayTx.StageArray(context.Background(), location, arrayValue, metadata); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) { t.Fatalf("array-after-scalar error = %v", err) }
			}
			if err := transaction.Rollback(context.Background()); err != nil { t.Fatalf("Rollback: %v", err) }
			if err := transaction.Close(); err != nil { t.Fatalf("Close: %v", err) }
		})
	}
}

func TestExternalConformanceRollbackDiscardsScalarArrayAndMetadataStages(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	metadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds}
	store := &conformanceStore{values: map[string]govba.Value{}, versions: map[string]uint64{}, arrayValues: map[string]govba.Value{}, arrayMetadata: map[string]govba.HostArrayArgumentMetadata{}}
	coordinator := &conformanceCoordinator{store: store}
	locationScalar, err := govba.NewHostArgumentLocation("doc:rollback:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	locationArray, err := govba.NewHostArgumentLocation("doc:rollback:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	transaction, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{locationScalar, locationArray})
	if err != nil { t.Fatal(err) }
	if err := transaction.Stage(context.Background(), locationScalar, govba.Long(7)); err != nil { t.Fatal(err) }
	if err := transaction.(govba.HostArgumentArrayTransaction).StageArray(context.Background(), locationArray, arrayValue, metadata); err != nil { t.Fatal(err) }
	if err := transaction.Rollback(context.Background()); err != nil { t.Fatal(err) }
	staged := transaction.(*conformanceTransaction)
	if len(staged.staged) != 0 || len(staged.stagedArrays) != 0 || len(staged.stagedMetadata) != 0 || len(staged.stagedShape) != 0 {
		t.Fatalf("Rollback retained staged state: scalar=%d arrays=%d metadata=%d shapes=%d", len(staged.staged), len(staged.stagedArrays), len(staged.stagedMetadata), len(staged.stagedShape))
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.values) != 0 || len(store.arrayValues) != 0 || len(store.arrayMetadata) != 0 {
		t.Fatalf("Rollback published staged state: scalar=%d arrays=%d metadata=%d", len(store.values), len(store.arrayValues), len(store.arrayMetadata))
	}
}


func TestExternalConformanceCloseDiscardsUncommittedStaging(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	metadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds}
	store := &conformanceStore{
		values: map[string]govba.Value{}, versions: map[string]uint64{},
		arrayValues: map[string]govba.Value{}, arrayMetadata: map[string]govba.HostArrayArgumentMetadata{},
	}
	coordinator := &conformanceCoordinator{store: store}
	locationScalar, err := govba.NewHostArgumentLocation("doc:close:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	locationArray, err := govba.NewHostArgumentLocation("doc:close:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	transaction, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{locationScalar, locationArray})
	if err != nil { t.Fatal(err) }
	if err := transaction.Stage(context.Background(), locationScalar, govba.Long(7)); err != nil { t.Fatal(err) }
	if err := transaction.(govba.HostArgumentArrayTransaction).StageArray(context.Background(), locationArray, arrayValue, metadata); err != nil { t.Fatal(err) }
	if err := transaction.Close(); err != nil { t.Fatal(err) }
	staged := transaction.(*conformanceTransaction)
	if len(staged.staged) != 0 || len(staged.stagedArrays) != 0 || len(staged.stagedMetadata) != 0 || len(staged.stagedShape) != 0 {
		t.Fatalf("Close retained uncommitted state: scalar=%d arrays=%d metadata=%d shapes=%d", len(staged.staged), len(staged.stagedArrays), len(staged.stagedMetadata), len(staged.stagedShape))
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.values) != 0 || len(store.arrayValues) != 0 || len(store.arrayMetadata) != 0 {
		t.Fatalf("Close published staged state: scalar=%d arrays=%d metadata=%d", len(store.values), len(store.arrayValues), len(store.arrayMetadata))
	}
}
