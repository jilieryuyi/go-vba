package interpreter

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type duplicateStageGuardTransaction struct {
	stageCalls int
}

func (tx *duplicateStageGuardTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (tx *duplicateStageGuardTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	tx.stageCalls++
	return nil
}
func (tx *duplicateStageGuardTransaction) Commit(context.Context) error   { return nil }
func (tx *duplicateStageGuardTransaction) Rollback(context.Context) error { return nil }
func (tx *duplicateStageGuardTransaction) Close() error                   { return nil }

func TestHostArgumentTransactionScopeStagesAliasedLocationOnlyOnce(t *testing.T) {
	tx := &duplicateStageGuardTransaction{}
	location := runtime.HostArgumentTransactionLocation{Identity: "shared-cell", Handle: "opaque"}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{
			0: location,
			1: location,
		},
	}

	if err := scope.stage(0, runtime.Long(10)); err != nil {
		t.Fatalf("first Stage: %v", err)
	}
	if err := scope.stage(1, runtime.Long(20)); err == nil {
		t.Fatal("second Stage through an alias unexpectedly succeeded")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("adapter Stage calls = %d, want exactly one", tx.stageCalls)
	}
	if err := scope.stage(2, runtime.Long(30)); err == nil {
		t.Fatal("Stage for an unmapped argument unexpectedly succeeded")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("adapter Stage calls after invalid argument = %d, want one", tx.stageCalls)
	}
}


type identitySnapshotCoordinator struct {
	identityCalls int
	beginCalls int
	operationCalls int
}

func (c *identitySnapshotCoordinator) Identity() string {
	c.identityCalls++
	if c.identityCalls > 1 {
		panic("Coordinator.Identity called more than once")
	}
	return "identity-snapshot-coordinator"
}

func (c *identitySnapshotCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.beginCalls++
	return &duplicateStageGuardTransaction{}, nil
}

func (c *identitySnapshotCoordinator) BeginOperation(_ context.Context, _ string, operation runtime.HostArgumentTransactionOperation, _ []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.operationCalls++
	if operation.Fingerprint == "" {
		return nil, errors.New("operation fingerprint is empty")
	}
	return &duplicateStageGuardTransaction{}, nil
}

type identitySnapshotReference struct {
	coordinator *identitySnapshotCoordinator
}

func (*identitySnapshotReference) Read() (runtime.Variant, error) { return runtime.Long(1), nil }
func (*identitySnapshotReference) Write(runtime.Variant) error { return nil }
func (r *identitySnapshotReference) ArgumentReferenceIdentity() string { return "cell-A1" }
func (r *identitySnapshotReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: "identity-snapshot-coordinator",
		DomainIdentity: "workbook",
		Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque-A1"},
	}, nil
}

func TestRecoverableHostTransactionFingerprintReusesPreflightCoordinatorIdentity(t *testing.T) {
	coordinator := &identitySnapshotCoordinator{}
	reference := &identitySnapshotReference{coordinator: coordinator}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	descriptors, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if err != nil {
		t.Fatalf("snapshot transaction descriptors: %v", err)
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("Coordinator.Identity calls after preflight = %d, want 1", coordinator.identityCalls)
	}

	operation := &runtime.HostArgumentTransactionOperation{
		OperationID: "operation-identity-snapshot",
		OperationKind: "vba-procedure-call",
		ModuleName: "module",
		ProcedureName: "procedure",
	}
	scope, err := beginHostArgumentTransaction(nil, context.Background(), descriptors, operation)
	if err != nil {
		t.Fatalf("begin recoverable transaction: %v", err)
	}
	if scope == nil {
		t.Fatal("transaction scope is nil")
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("Coordinator.Identity calls after fingerprint = %d, want cached preflight value (1)", coordinator.identityCalls)
	}
	if coordinator.operationCalls != 1 || coordinator.beginCalls != 0 {
		t.Fatalf("BeginOperation/Begin calls = %d/%d, want 1/0", coordinator.operationCalls, coordinator.beginCalls)
	}
	if operation.Fingerprint == "" {
		t.Fatal("operation fingerprint was not populated")
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
}


// Host transaction aliases must remain live when forwarded through multiple
// VBA procedure frames. The coordinator receives one storage location and
// publishes one final value, not an intermediate write per alias or frame.
func TestHostProcedureTransactionPreservesForwardedScalarAliasesAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostForwardedTransactionalAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("IncrementAliases left, right"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RelayAliases",
				Parameters: []*ast.Parameter{
					{Name: "source", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("ForwardAliases source, target"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(5)},
		versions: map[string]uint64{"cell-A1": 7},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostForwardedTransactionalAliases",
		"RelayAliases",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: reference},
			{Value: runtime.Empty(), Reference: reference},
		},
	)
	if err != nil {
		t.Fatalf("invoke forwarded transactional aliases: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want 12 after nested alias writes", got)
	}
	if got := coordinator.versions["cell-A1"]; got != 8 {
		t.Fatalf("Host version = %d, want exactly one publication (8)", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("transaction locations = %#v, want one canonical alias location", coordinator.lastLocations)
	}
}


// Distinct adapter wrappers may still represent the same Host storage
// location. Alias publication must be based on the stable location identity,
// not Go pointer identity of the wrapper objects.
func TestHostProcedureTransactionPreservesAliasesAcrossDistinctWrappers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDistinctWrapperAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "IncrementAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(5)},
		versions: map[string]uint64{"cell-A1": 7},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}
	firstReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: location,
	}
	secondReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: location,
	}
	if firstReference == secondReference {
		t.Fatal("test setup must use distinct wrapper objects")
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostDistinctWrapperAliases",
		"IncrementAliases",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: firstReference},
			{Value: runtime.Empty(), Reference: secondReference},
		},
	)
	if err != nil {
		t.Fatalf("invoke distinct-wrapper aliases: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 12 {
		t.Fatalf("Host value = %d, want 12 after aliased writes", got)
	}
	if got := coordinator.versions["cell-A1"]; got != 8 {
		t.Fatalf("Host version = %d, want exactly one publication (8)", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if len(coordinator.lastLocations) != 1 || coordinator.lastLocations[0] != "cell-A1" {
		t.Fatalf("transaction locations = %#v, want one canonical aliased location", coordinator.lastLocations)
	}
}

type countingLegacyAliasReference struct {
	identity string
	value *runtime.Variant
	readCalls int
	writeCalls int
}

func (r *countingLegacyAliasReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return r.value.Clone(), nil
}

func (r *countingLegacyAliasReference) Write(value runtime.Variant) error {
	r.writeCalls++
	*r.value = value.Clone()
	return nil
}

func (r *countingLegacyAliasReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// Distinct non-transactional wrappers with one stable storage identity must
// share one staged value and publish through exactly one canonical wrapper.
func TestHostProcedureLegacyAliasesAcrossDistinctWrappersReadAndWriteOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLegacyDistinctWrapperAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("IncrementAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	sharedValue := runtime.Long(5)
	first := &countingLegacyAliasReference{identity: "shared-cell", value: &sharedValue}
	second := &countingLegacyAliasReference{identity: "shared-cell", value: &sharedValue}
	_, updated, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostLegacyDistinctWrapperAliases", "IncrementAliases",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: first},
			{Value: runtime.Empty(), Reference: second},
		},
	)
	if err != nil {
		t.Fatalf("invoke legacy aliases: %v", err)
	}
	if got, _ := first.value.Int64(); got != 12 {
		t.Fatalf("canonical Host value = %d, want 12", got)
	}
	if got, _ := second.value.Int64(); got != 12 {
		t.Fatalf("aliased wrapper observes value = %d, want shared value 12", got)
	}
	if first.readCalls != 1 || second.readCalls != 0 {
		t.Fatalf("Read calls for canonical/alias wrappers = %d/%d, want 1/0", first.readCalls, second.readCalls)
	}
	if first.writeCalls != 1 || second.writeCalls != 0 {
		t.Fatalf("Write calls for canonical/alias wrappers = %d/%d, want 1/0", first.writeCalls, second.writeCalls)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	for i, argument := range updated {
		if got, convErr := argument.Value.Int64(); convErr != nil || got != 12 {
			t.Fatalf("updated argument %d = %v, %v; want shared value 12", i+1, got, convErr)
		}
	}
}

func TestPublishStagedAliasGroupSkipsWriterAlreadyLockedByAssignValue(t *testing.T) {
	writer := &variable{name: "writer", value: runtime.Long(1)}
	sibling := &variable{name: "sibling", value: runtime.Long(1)}
	writer.revisionCounter().Add(1) // assignValue advances the writer before callback publication.
	siblingRevision := sibling.revisionCounter().Load()

	// writeValue is invoked while assignValue owns this lock. Re-entering
	// publishStagedAliasSnapshot for the writer must not TryLock it again.
	writer.accessMu.Lock()
	err := publishStagedAliasGroup([]*variable{writer, sibling}, writer, runtime.Long(9))
	writer.accessMu.Unlock()
	if err != nil {
		t.Fatalf("publish staged alias group while writer lock is held: %v", err)
	}

	if got, convErr := sibling.value.Int64(); convErr != nil || got != 9 {
		t.Fatalf("sibling staged snapshot = %v (%v), want 9", sibling.value, convErr)
	}
	if got := sibling.revisionCounter().Load(); got != siblingRevision+1 {
		t.Fatalf("sibling revision = %d, want %d", got, siblingRevision+1)
	}
	if got := writer.revisionCounter().Load(); got != 1 {
		t.Fatalf("writer revision = %d, want 1 (already advanced by assignValue)", got)
	}
}

func TestPublishStagedAliasGroupDoesNotPartiallyUpdateWhenSiblingIsBusy(t *testing.T) {
	writer := &variable{name: "writer", value: runtime.Long(1)}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	writer.revisionCounter().Add(1) // assignValue already advanced the writer.
	firstRevision := first.revisionCounter().Load()
	secondRevision := second.revisionCounter().Load()

	writer.accessMu.Lock()
	second.accessMu.Lock()
	err := publishStagedAliasGroup([]*variable{writer, first, second}, writer, runtime.Long(9))
	if !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("publish with a busy sibling = %v, want ErrVariableBusy", err)
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first sibling changed before group admission: %d, want 1", got)
	}
	if got := first.revisionCounter().Load(); got != firstRevision {
		t.Fatalf("first sibling revision = %d, want unchanged %d", got, firstRevision)
	}
	second.accessMu.Unlock()
	writer.accessMu.Unlock()

	if err := publishStagedAliasGroup([]*variable{writer, first, second}, writer, runtime.Long(9)); err != nil {
		t.Fatalf("retry group publication: %v", err)
	}
	for name, cell := range map[string]*variable{"first": first, "second": second} {
		if got, _ := cell.value.Int64(); got != 9 {
			t.Errorf("%s sibling value = %d, want 9", name, got)
		}
	}
	if got := first.revisionCounter().Load(); got != firstRevision+1 {
		t.Errorf("first sibling revision = %d, want %d", got, firstRevision+1)
	}
	if got := second.revisionCounter().Load(); got != secondRevision+1 {
		t.Errorf("second sibling revision = %d, want %d", got, secondRevision+1)
	}
	if got := writer.revisionCounter().Load(); got != 1 {
		t.Errorf("writer revision = %d, want 1", got)
	}
}

func TestHostProcedureStageRestoresValueWhenAliasPublicationFails(t *testing.T) {
	writer := &variable{name: "writer", value: runtime.Long(1)}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	stage := &hostProcedureStage{
		value: runtime.Long(1),
		cells: []*variable{writer, first, second},
	}

	writer.accessMu.Lock()
	second.accessMu.Lock()
	err := stage.assignAndPublish(writer, runtime.Long(9))
	if !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("assign with busy sibling = %v, want ErrVariableBusy", err)
	}
	if got, _ := stage.snapshot().Int64(); got != 1 {
		t.Fatalf("staged value after failed publication = %d, want restored value 1", got)
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first alias after failed publication = %d, want unchanged 1", got)
	}
	second.accessMu.Unlock()
	writer.accessMu.Unlock()

	writer.accessMu.Lock()
	err = stage.assignAndPublish(writer, runtime.Long(9))
	writer.accessMu.Unlock()
	if err != nil {
		t.Fatalf("retry assignment after sibling becomes available: %v", err)
	}
	if got, _ := stage.snapshot().Int64(); got != 9 {
		t.Fatalf("staged value after successful publication = %d, want 9", got)
	}
	for name, cell := range map[string]*variable{"first": first, "second": second} {
		if got, _ := cell.value.Int64(); got != 9 {
			t.Errorf("%s alias = %d, want 9", name, got)
		}
	}
}

type hostStageReferenceOwner struct {
	mu sync.Mutex
	active int
	retains int
	releases int
	failNextRelease bool
	failReleases int
}

type hostStageReferenceLease struct {
	owner *hostStageReferenceOwner
	mu sync.Mutex
	closed bool
}

func (o *hostStageReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.RetainObjectReferenceFor(nil)
}

func (o *hostStageReferenceOwner) RetainObjectReferenceFor(*runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	o.mu.Lock()
	o.active++
	o.retains++
	o.mu.Unlock()
	return &hostStageReferenceLease{owner: o}, nil
}

func (l *hostStageReferenceLease) Close() error {
	if l == nil || l.owner == nil { return nil }
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed { return nil }
	l.owner.mu.Lock()
	defer l.owner.mu.Unlock()
	if l.owner.failNextRelease || l.owner.failReleases > 0 {
		l.owner.failNextRelease = false
		if l.owner.failReleases > 0 {
			l.owner.failReleases--
		}
		return errors.New("injected Host stage Release failure")
	}
	l.owner.active--
	l.owner.releases++
	l.closed = true
	return nil
}

func TestHostProcedureStageOwnsNestedObjectReferencesUntilCleanup(t *testing.T) {
	object := &hostStageReferenceOwner{}
	first := runtime.UserDefinedValue("Holder", map[string]runtime.Variant{"Items": runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})})
	writer := &variable{name: "writer"}
	stage := &hostProcedureStage{cells: []*variable{writer}}

	if err := stage.initializeOwned(&EvaluationContext{}, first); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); closed || outstanding != 2 {
		t.Fatalf("owner after initial snapshots = (closed=%v, outstanding=%d), want (false, 2)", closed, outstanding)
	}

	secondObject := &hostStageReferenceOwner{}
	second := runtime.UserDefinedValue("Holder", map[string]runtime.Variant{"Items": runtime.Array([]runtime.Variant{runtime.ObjectValue(secondObject)})})
	if err := stage.assignAndPublish(writer, second); err != nil {
		t.Fatalf("replace staged array: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); closed || outstanding != 3 {
		t.Fatalf("owner after replacement = (closed=%v, outstanding=%d), want (false, 3)", closed, outstanding)
	}

	if err := stage.closeOwned(&EvaluationContext{}); err != nil {
		t.Fatalf("close stage-owned references: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after cleanup = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	for name, object := range map[string]*hostStageReferenceOwner{"original": object, "replacement": secondObject} {
		object.mu.Lock()
		active, releases := object.active, object.releases
		object.mu.Unlock()
		wantReleases := 2
		if name == "replacement" { wantReleases = 1 }
		if active != 0 || releases != wantReleases {
			t.Errorf("%s object leases = (active=%d, releases=%d), want (0, %d)", name, active, releases, wantReleases)
		}
	}
}

func TestHostProcedureStageRetainsFailedObjectReleaseForContextRetry(t *testing.T) {
	object := &hostStageReferenceOwner{failNextRelease: true}
	value := runtime.UserDefinedValue("Holder", map[string]runtime.Variant{"Items": runtime.Array([]runtime.Variant{runtime.ObjectValue(object)})})
	context := &EvaluationContext{}
	stage := &hostProcedureStage{}
	if err := stage.initializeOwned(context, value); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}
	if err := stage.closeOwned(context); err == nil {
		t.Fatal("close stage ownership succeeded, want injected release failure")
	}
	if len(context.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host cleanup count = %d, want 1", len(context.pendingHostLeaseCleanup))
	}
	if _, outstanding := stage.owner.Status(); outstanding != 1 {
		t.Fatalf("owner outstanding after partial cleanup = %d, want 1", outstanding)
	}
	if err := context.pendingHostLeaseCleanup[0].cleanup(); err != nil {
		t.Fatalf("retry pending Host stage cleanup: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after retry = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
}

func TestHostProcedureStageReleasesCandidateWhenAliasPublicationFails(t *testing.T) {
	originalObject := &hostStageReferenceOwner{}
	candidateObject := &hostStageReferenceOwner{}
	original := runtime.ObjectValue(originalObject)
	writer := &variable{name: "writer"}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	stage := &hostProcedureStage{cells: []*variable{writer, first, second}}
	if err := stage.initializeOwned(&EvaluationContext{}, original); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}

	second.accessMu.Lock()
	err := stage.assignAndPublish(writer, runtime.ObjectValue(candidateObject))
	second.accessMu.Unlock()
	if !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("assign with busy sibling = %v, want ErrVariableBusy", err)
	}
	if _, outstanding := stage.owner.Status(); outstanding != 2 {
		t.Fatalf("owner outstanding after rejected candidate = %d, want 2", outstanding)
	}
	candidateObject.mu.Lock()
	candidateActive, candidateReleases := candidateObject.active, candidateObject.releases
	candidateObject.mu.Unlock()
	if candidateActive != 0 || candidateReleases != 1 {
		t.Fatalf("rejected candidate leases = (active=%d, releases=%d), want (0, 1)", candidateActive, candidateReleases)
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first alias after failed publication = %d, want 1", got)
	}
	if err := stage.closeOwned(&EvaluationContext{}); err != nil {
		t.Fatalf("close stage-owned references: %v", err)
	}
	originalObject.mu.Lock()
	originalActive, originalReleases := originalObject.active, originalObject.releases
	originalObject.mu.Unlock()
	if originalActive != 0 || originalReleases != 2 {
		t.Fatalf("original stage leases = (active=%d, releases=%d), want (0, 2)", originalActive, originalReleases)
	}
}


// A candidate rejected by alias publication is still owned by the stage until
// its native Release succeeds. Repeated cleanup failures must move that exact
// obligation to EvaluationContext retry without releasing the original value.
func TestHostProcedureStageRetainsRejectedCandidateUntilReleaseRetry(t *testing.T) {
	originalObject := &hostStageReferenceOwner{}
	candidateObject := &hostStageReferenceOwner{failReleases: 2}
	original := runtime.ObjectValue(originalObject)
	writer := &variable{name: "writer"}
	first := &variable{name: "first", value: runtime.Long(1)}
	second := &variable{name: "second", value: runtime.Long(1)}
	context := &EvaluationContext{}
	stage := &hostProcedureStage{cells: []*variable{writer, first, second}}
	if err := stage.initializeOwned(context, original); err != nil {
		t.Fatalf("initialize stage ownership: %v", err)
	}

	second.accessMu.Lock()
	err := stage.assignAndPublish(writer, runtime.ObjectValue(candidateObject))
	second.accessMu.Unlock()
	if !errors.Is(err, ErrVariableBusy) || !strings.Contains(err.Error(), "Host ByRef candidate cleanup") {
		t.Fatalf("rejected candidate error = %v, want alias publication and cleanup failures", err)
	}
	if _, outstanding := stage.owner.Status(); outstanding != 3 {
		t.Fatalf("owner outstanding after failed candidate release = %d, want original snapshots plus retained candidate (3)", outstanding)
	}
	candidateObject.mu.Lock()
	candidateActive, candidateReleases := candidateObject.active, candidateObject.releases
	candidateObject.mu.Unlock()
	if candidateActive != 1 || candidateReleases != 0 {
		t.Fatalf("candidate leases after failed release = (active=%d, releases=%d), want (1, 0)", candidateActive, candidateReleases)
	}
	if got, _ := stage.snapshot().Object(); got != originalObject {
		t.Fatal("failed alias publication replaced the canonical staged object")
	}

	if err := stage.closeOwned(context); err == nil {
		t.Fatal("stage cleanup succeeded, want second injected candidate Release failure")
	}
	if len(context.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want one retained candidate cleanup", len(context.pendingHostLeaseCleanup))
	}
	if _, outstanding := stage.owner.Status(); outstanding != 1 {
		t.Fatalf("owner outstanding after partial cleanup = %d, want only candidate lease (1)", outstanding)
	}
	originalObject.mu.Lock()
	originalActive, originalReleases := originalObject.active, originalObject.releases
	originalObject.mu.Unlock()
	if originalActive != 0 || originalReleases != 2 {
		t.Fatalf("original snapshot leases after cleanup = (active=%d, releases=%d), want (0, 2)", originalActive, originalReleases)
	}

	if err := context.pendingHostLeaseCleanup[0].cleanup(); err != nil {
		t.Fatalf("retry rejected candidate cleanup: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after retry = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	candidateObject.mu.Lock()
	candidateActive, candidateReleases = candidateObject.active, candidateObject.releases
	candidateObject.mu.Unlock()
	if candidateActive != 0 || candidateReleases != 1 {
		t.Fatalf("candidate leases after retry = (active=%d, releases=%d), want (0, 1)", candidateActive, candidateReleases)
	}
}


// Successful replacements retire the previous staged snapshots. A failed
// Release in that retired queue must survive teardown and be retried without
// re-releasing snapshots that were already closed in the same cleanup pass.
func TestHostProcedureStageRetriesFailedRetiredValueCleanupAfterSuccessfulReplacements(t *testing.T) {
	originalObject := &hostStageReferenceOwner{}
	firstReplacementObject := &hostStageReferenceOwner{failNextRelease: true}
	secondReplacementObject := &hostStageReferenceOwner{}
	context := &EvaluationContext{}
	writer := &variable{name: "writer"}
	stage := &hostProcedureStage{cells: []*variable{writer}}
	if err := stage.initializeOwned(context, runtime.ObjectValue(originalObject)); err != nil {
		t.Fatalf("initialize original stage: %v", err)
	}

	if err := stage.assignAndPublish(writer, runtime.ObjectValue(firstReplacementObject)); err != nil {
		t.Fatalf("first successful replacement: %v", err)
	}
	if err := stage.assignAndPublish(writer, runtime.ObjectValue(secondReplacementObject)); err != nil {
		t.Fatalf("second successful replacement: %v", err)
	}
	if got, _ := stage.snapshot().Object(); got != secondReplacementObject {
		t.Fatal("latest successful replacement is not the canonical staged value")
	}
	if _, outstanding := stage.owner.Status(); outstanding != 4 {
		t.Fatalf("owner outstanding before teardown = %d, want 4 (two original snapshots and two replacement generations)", outstanding)
	}

	if err := stage.closeOwned(context); err == nil {
		t.Fatal("stage cleanup succeeded, want retired-value Release failure")
	}
	if len(context.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending cleanup callbacks = %d, want one retry callback", len(context.pendingHostLeaseCleanup))
	}
	if _, outstanding := stage.owner.Status(); outstanding != 1 {
		t.Fatalf("owner outstanding after partial teardown = %d, want only failed retired lease (1)", outstanding)
	}

	for name, expected := range map[string]struct {
		object *hostStageReferenceOwner
		releases int
	}{
		"original": {object: originalObject, releases: 2},
		"second replacement": {object: secondReplacementObject, releases: 1},
	} {
		expected.object.mu.Lock()
		active, releases := expected.object.active, expected.object.releases
		expected.object.mu.Unlock()
		if active != 0 || releases != expected.releases {
			t.Errorf("%s leases after partial teardown = (active=%d, releases=%d), want (0, %d)", name, active, releases, expected.releases)
		}
	}
	firstReplacementObject.mu.Lock()
	firstActive, firstReleases := firstReplacementObject.active, firstReplacementObject.releases
	firstReplacementObject.mu.Unlock()
	if firstActive != 1 || firstReleases != 0 {
		t.Fatalf("failed retired value leases = (active=%d, releases=%d), want (1, 0)", firstActive, firstReleases)
	}

	if err := context.pendingHostLeaseCleanup[0].cleanup(); err != nil {
		t.Fatalf("retry retired-value cleanup: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after retry = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	firstReplacementObject.mu.Lock()
	firstActive, firstReleases = firstReplacementObject.active, firstReplacementObject.releases
	firstReplacementObject.mu.Unlock()
	if firstActive != 0 || firstReleases != 1 {
		t.Fatalf("retired value leases after retry = (active=%d, releases=%d), want (0, 1)", firstActive, firstReleases)
	}
}


// Transactional Read/ReadArray adapters transfer an owned snapshot to the
// interpreter. Stage initialization must retain its own original/current
// copies and keep the transferred source alive only until stage teardown.
func TestHostProcedureStageClosesTransferredOwnedReadSnapshot(t *testing.T) {
	object := &hostStageReferenceOwner{}
	source, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(object))
	if err != nil {
		t.Fatalf("create transferred owned snapshot: %v", err)
	}
	context := &EvaluationContext{}
	stage := &hostProcedureStage{}
	if err := stage.initializeOwned(context, source); err != nil {
		t.Fatalf("initialize stage from transferred snapshot: %v", err)
	}
	object.mu.Lock()
	active, releases := object.active, object.releases
	object.mu.Unlock()
	if active != 3 || releases != 0 {
		t.Fatalf("leases after stage initialization = (active=%d, releases=%d), want (3, 0): source plus original/current stage copies", active, releases)
	}
	if err := stage.closeOwned(context); err != nil {
		t.Fatalf("close stage and transferred source snapshot: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("stage owner after close = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	object.mu.Lock()
	active, releases = object.active, object.releases
	object.mu.Unlock()
	if active != 0 || releases != 3 {
		t.Fatalf("leases after stage close = (active=%d, releases=%d), want (0, 3)", active, releases)
	}
}
