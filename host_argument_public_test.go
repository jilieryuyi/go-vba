package govba_test

import (
	"context"
	"errors"
	"fmt"
	govba "github.com/jilieryuyi/go-vba"
	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Source: host_argument_public_adapter_begin_failure_test.go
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

// Source: host_argument_public_adapter_integration_test.go
// This test intentionally lives in package govba_test: it verifies the
// documented public Host ByRef surface without importing internal packages.
type publicAliasStore struct {
	value       govba.Value
	beginCount  int
	readCount   int
	stageCount  int
	commitCount int
	rollbackCount int
	rollbackErr error
	closeErrors []error
	closePanics []error
	closeCount int
	stageErr error
	commitErr error
	publishBeforeCommitError bool
	lastStaged govba.Value
	locations   []govba.HostArgumentLocation
}

type publicAliasCoordinator struct {
	store *publicAliasStore
	operation govba.HostArgumentTransactionOperation
	operationBeginCount int
}

func (c *publicAliasCoordinator) Identity() string { return "public-alias-coordinator" }
func (c *publicAliasCoordinator) ResolveHostArgumentTransaction(_ context.Context, _ string, operationID govba.HostArgumentTransactionOperationID, fingerprint string) (govba.HostArgumentTransactionResolution, error) {
	return govba.HostArgumentTransactionResolution{
		State: govba.HostArgumentTransactionResolutionUnknown,
		OperationID: operationID,
		Fingerprint: fingerprint,
	}, nil
}


func (c *publicAliasCoordinator) BeginOperation(ctx context.Context, domain string, operation govba.HostArgumentTransactionOperation, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	c.operationBeginCount++
	operation.Metadata = append([]byte(nil), operation.Metadata...)
	c.operation = operation
	return c.Begin(ctx, domain, locations)
}

func (c *publicAliasCoordinator) Begin(_ context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	if domain != "document-1" {
		return nil, errors.New("unexpected transaction domain")
	}
	c.store.beginCount++
	c.store.locations = append([]govba.HostArgumentLocation(nil), locations...)
	return &publicAliasTransaction{store: c.store, staged: c.store.value.Clone()}, nil
}

type publicAliasTransaction struct {
	store  *publicAliasStore
	staged govba.Value
	closed bool
}

func (tx *publicAliasTransaction) Read(context.Context, govba.HostArgumentLocation) (govba.Value, error) {
	tx.store.readCount++
	return tx.staged.Clone(), nil
}
func (tx *publicAliasTransaction) Stage(_ context.Context, _ govba.HostArgumentLocation, value govba.Value) error {
	tx.store.stageCount++
	tx.staged = value.Clone()
	tx.store.lastStaged = value.Clone()
	return tx.store.stageErr
}
func (tx *publicAliasTransaction) Commit(context.Context) error {
	tx.store.commitCount++
	if tx.store.commitErr == nil || tx.store.publishBeforeCommitError {
		tx.store.value = tx.staged.Clone()
	}
	return tx.store.commitErr
}
func (tx *publicAliasTransaction) Rollback(context.Context) error {
	tx.store.rollbackCount++
	return tx.store.rollbackErr
}
func (tx *publicAliasTransaction) Close() error {
	tx.store.closeCount++
	if len(tx.store.closeErrors) > 0 {
		err := tx.store.closeErrors[0]
		tx.store.closeErrors = tx.store.closeErrors[1:]
		if err != nil {
			return err
		}
	}
	if len(tx.store.closePanics) > 0 {
		panicValue := tx.store.closePanics[0]
		tx.store.closePanics = tx.store.closePanics[1:]
		if panicValue != nil {
			panic(panicValue)
		}
	}
	if tx.closed {
		return errors.New("transaction closed twice")
	}
	tx.closed = true
	return nil
}

type publicAliasReference struct {
	coordinator govba.HostArgumentTransactionCoordinator
	location    govba.HostArgumentLocation
}

func (*publicAliasReference) Read() (govba.Value, error) { return govba.Empty(), nil }
func (*publicAliasReference) Write(govba.Value) error    { return nil }
func (r *publicAliasReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, "document-1", r.location, nil
}

func TestExternalSessionHostByRefAdapterCommitsAliasedLocationsOnce(t *testing.T) {
	store := &publicAliasStore{value: govba.Long(1)}
	coordinator := &publicAliasCoordinator{store: store}
	firstLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "first-handle")
	if err != nil { t.Fatal(err) }
	aliasLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "alias-handle")
	if err != nil { t.Fatal(err) }

	session := govba.NewSession()
	source := `Public Sub UpdateAlias(ByRef first As Long, ByRef second As Long)
    first = first + 10
    second = second + 20
End Sub`
	if err := session.RegisterModule("PublicAdapter", source); err != nil { t.Fatal(err) }

	first := &publicAliasReference{coordinator: coordinator, location: firstLocation}
	alias := &publicAliasReference{coordinator: coordinator, location: aliasLocation}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PublicAdapter", "UpdateAlias", []govba.HostProcedureArgument{
		{Reference: first, Value: govba.Empty()},
		{Reference: alias, Value: govba.Empty()},
	})
	if err != nil { t.Fatalf("invoke through public adapter: %v", err) }

	got, err := store.value.Int64()
	if err != nil || got != 31 {
		t.Fatalf("committed aliased value = %d, err = %v; want 31", got, err)
	}
	if store.beginCount != 1 || store.commitCount != 1 {
		t.Fatalf("transaction begin/commit = %d/%d; want 1/1", store.beginCount, store.commitCount)
	}
	if len(store.locations) != 1 || store.locations[0].Handle() != "first-handle" {
		t.Fatalf("canonical transaction locations = %#v; want first alias handle only", store.locations)
	}
	if store.stageCount == 0 {
		t.Fatal("VBA updates were not staged")
	}
}

func TestExternalSessionRecoverableInvocationPassesStableOperationEnvelope(t *testing.T) {
	store := &publicAliasStore{value: govba.Long(8)}
	coordinator := &publicAliasCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("sheet1!B4", "opaque-B4")
	if err != nil { t.Fatal(err) }
	session := govba.NewSession()
	if err := session.RegisterModule("RecoverablePublic", `Public Sub AddOne(ByRef value As Long)
    value = value + 1
End Sub`); err != nil { t.Fatal(err) }
	reference := &publicAliasReference{coordinator: coordinator, location: location}
	metadata := []byte("request=payment-812;version=3")
	_, _, err = session.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(
		context.Background(), "payment-op-812", metadata, "RecoverablePublic", "AddOne",
		[]govba.HostProcedureArgument{{Reference: reference, Value: govba.Empty()}},
	)
	if err != nil { t.Fatalf("recoverable invocation: %v", err) }
	if coordinator.operationBeginCount != 1 || store.beginCount != 1 {
		t.Fatalf("operation Begin / regular Begin = %d/%d, want 1/1", coordinator.operationBeginCount, store.beginCount)
	}
	operation := coordinator.operation
	if operation.OperationID.String() != "payment-op-812" {
		t.Fatalf("operation ID = %q", operation.OperationID)
	}
	if operation.OperationKind != "vba-procedure-call" || operation.ModuleName != "recoverablepublic" || operation.ProcedureName != "addone" {
		t.Fatalf("operation identity = %+v", operation)
	}
	if len(operation.Fingerprint) != 64 {
		t.Fatalf("fingerprint = %q, want 64 hex characters", operation.Fingerprint)
	}
	expectedFingerprint, err := govba.ComputeHostArgumentInvocationFingerprint(
		coordinator.Identity(), "document-1", "RecoverablePublic", "AddOne",
		[]govba.HostArgumentLocation{location}, metadata,
	)
	if err != nil { t.Fatalf("compute public invocation fingerprint: %v", err) }
	if operation.Fingerprint != expectedFingerprint {
		t.Fatalf("adapter fingerprint = %q, public recovery fingerprint = %q", operation.Fingerprint, expectedFingerprint)
	}
	if string(operation.Metadata) != string(metadata) {
		t.Fatalf("metadata = %q, want %q", operation.Metadata, metadata)
	}
	metadata[0] = 'X'
	if operation.Metadata[0] == 'X' {
		t.Fatal("adapter metadata aliases caller memory")
	}
}


type legacyOnlyPublicCoordinator struct{ store *publicAliasStore }

func (*legacyOnlyPublicCoordinator) Identity() string { return "legacy-only-coordinator" }
func (c *legacyOnlyPublicCoordinator) Begin(_ context.Context, _ string, _ []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	c.store.beginCount++
	return &publicAliasTransaction{store: c.store, staged: c.store.value.Clone()}, nil
}

func TestRecoverableInvocationRejectsLegacyCoordinatorWithoutFallback(t *testing.T) {
	store := &publicAliasStore{value: govba.Long(3)}
	coordinator := &legacyOnlyPublicCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("sheet1!C2", "opaque-C2")
	if err != nil { t.Fatal(err) }
	session := govba.NewSession()
	if err := session.RegisterModule("LegacyOnly", `Public Sub Increment(ByRef value As Long)
    value = value + 1
End Sub`); err != nil { t.Fatal(err) }
	reference := &publicAliasReference{coordinator: coordinator, location: location}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsOperationContext(
		context.Background(), "legacy-op-1", "LegacyOnly", "Increment",
		[]govba.HostProcedureArgument{{Reference: reference, Value: govba.Empty()}},
	)
	if !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
		t.Fatalf("recoverable invocation error = %v, want unsupported recoverable coordinator", err)
	}
	if store.beginCount != 0 {
		t.Fatalf("legacy Begin fallback calls = %d, want 0", store.beginCount)
	}
}



type publicObjectVariantReference struct {
	value govba.Value
	writes int
}

func (r *publicObjectVariantReference) Read() (govba.Value, error) {
	return r.value.Clone(), nil
}

func (r *publicObjectVariantReference) Write(value govba.Value) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestExternalSessionByRefWritesBackNestedObjectBearingVariant(t *testing.T) {
	session := govba.NewSession()
	if err := session.RegisterClassModule("NestedObject", `Public Property Get Name() As String
    Name = "nested"
End Property`); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	object, err := session.NewObject("NestedObject")
	if err != nil {
		t.Fatalf("create nested Host object: %v", err)
	}
	objectValue := govba.Object(object)
	inner := govba.UserDefinedValue("InnerRecord", map[string]govba.Value{
		"Reference": objectValue,
	})
	outer := govba.UserDefinedValue("OuterRecord", map[string]govba.Value{
		"Nested": inner,
		"Counter": govba.Long(4),
	})
	reference := &publicObjectVariantReference{value: outer}

	if err := session.RegisterModule("ObjectVariantByRef", `Public Sub UpdateRecord(ByRef record As Variant)
    record.Counter = record.Counter + 3
End Sub`); err != nil {
		t.Fatalf("register ByRef procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"ObjectVariantByRef",
		"UpdateRecord",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public ByRef procedure: %v", err)
	}
	if reference.writes != 1 {
		t.Fatalf("Host ByRef Write calls = %d, want 1", reference.writes)
	}
	counter, err := reference.value.Field("Counter")
	if err != nil {
		t.Fatalf("read written Counter: %v", err)
	}
	if got, err := counter.Int64(); err != nil || got != 7 {
		t.Fatalf("written Counter = %d, err=%v; want 7", got, err)
	}
	nested, err := reference.value.Field("Nested")
	if err != nil {
		t.Fatalf("read written Nested UDT: %v", err)
	}
	writtenObject, err := nested.Field("Reference")
	if err != nil {
		t.Fatalf("read written nested object: %v", err)
	}
	same, err := writtenObject.Is(objectValue)
	if err != nil || !same {
		t.Fatalf("nested object identity preserved = %t, err=%v; want true", same, err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


func TestExternalSessionObjectVariantStageFailureRollsBackWithoutPublishing(t *testing.T) {
	stageFailure := errors.New("injected object Variant Stage failure")
	session := govba.NewSession()
	if err := session.RegisterClassModule("TransactionalNestedObject", `Public Sub Ping()
End Sub`); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	object, err := session.NewObject("TransactionalNestedObject")
	if err != nil {
		t.Fatalf("create nested object: %v", err)
	}
	objectValue := govba.Object(object)
	inner := govba.UserDefinedValue("InnerRecord", map[string]govba.Value{"Reference": objectValue})
	initial := govba.UserDefinedValue("OuterRecord", map[string]govba.Value{
		"Nested": inner,
		"Counter": govba.Long(4),
	})
	store := &publicAliasStore{value: initial, stageErr: stageFailure}
	coordinator := &publicAliasCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("sheet1!D8", "opaque-D8")
	if err != nil {
		t.Fatal(err)
	}
	reference := &publicAliasReference{coordinator: coordinator, location: location}
	if err := session.RegisterModule("TransactionalObjectVariant", `Public Sub UpdateRecord(ByRef record As Variant)
    record.Counter = record.Counter + 3
End Sub`); err != nil {
		t.Fatalf("register procedure: %v", err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(), "TransactionalObjectVariant", "UpdateRecord",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, stageFailure) {
		t.Fatalf("invocation error = %v, want Stage failure", err)
	}
	if store.beginCount != 1 || store.readCount != 1 || store.stageCount != 1 ||
		store.commitCount != 0 || store.rollbackCount != 1 {
		t.Fatalf("transaction counts Begin/Read/Stage/Commit/Rollback = %d/%d/%d/%d/%d; want 1/1/1/0/1",
			store.beginCount, store.readCount, store.stageCount, store.commitCount, store.rollbackCount)
	}
	currentCounter, err := store.value.Field("Counter")
	if err != nil {
		t.Fatalf("read persisted Counter after rollback: %v", err)
	}
	if got, err := currentCounter.Int64(); err != nil || got != 4 {
		t.Fatalf("persisted Counter after rollback = %d, err=%v; want original 4", got, err)
	}
	stagedCounter, err := store.lastStaged.Field("Counter")
	if err != nil {
		t.Fatalf("read attempted staged Counter: %v", err)
	}
	if got, err := stagedCounter.Int64(); err != nil || got != 7 {
		t.Fatalf("attempted staged Counter = %d, err=%v; want 7", got, err)
	}
	stagedNested, err := store.lastStaged.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	stagedObject, err := stagedNested.Field("Reference")
	if err != nil {
		t.Fatal(err)
	}
	same, err := stagedObject.Is(objectValue)
	if err != nil || !same {
		t.Fatalf("staged object identity preserved = %t, err=%v; want true", same, err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


func TestExternalSessionObjectVariantDefinitiveCommitFailureDoesNotPublish(t *testing.T) {
	commitFailure := errors.New("Host rejected commit before publication")
	session := govba.NewSession()
	if err := session.RegisterClassModule("DefinitiveCommitObject", `Public Sub Ping()
End Sub`); err != nil {
		t.Fatal(err)
	}
	object, err := session.NewObject("DefinitiveCommitObject")
	if err != nil {
		t.Fatal(err)
	}
	objectValue := govba.Object(object)
	initial := govba.UserDefinedValue("OuterRecord", map[string]govba.Value{
		"Nested": govba.UserDefinedValue("InnerRecord", map[string]govba.Value{"Reference": objectValue}),
		"Counter": govba.Long(10),
	})
	store := &publicAliasStore{value: initial, commitErr: commitFailure}
	coordinator := &publicAliasCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("sheet1!E9", "opaque-E9")
	if err != nil {
		t.Fatal(err)
	}
	reference := &publicAliasReference{coordinator: coordinator, location: location}
	if err := session.RegisterModule("DefinitiveCommit", `Public Sub UpdateRecord(ByRef record As Variant)
    record.Counter = record.Counter + 5
End Sub`); err != nil {
		t.Fatal(err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(), "DefinitiveCommit", "UpdateRecord",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, commitFailure) {
		t.Fatalf("invocation error = %v, want definitive Commit failure", err)
	}
	if errors.Is(err, govba.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("definitive Commit failure was misclassified as unknown: %v", err)
	}
	if store.beginCount != 1 || store.readCount != 1 || store.stageCount != 1 ||
		store.commitCount != 1 || store.rollbackCount != 0 {
		t.Fatalf("transaction calls Begin/Read/Stage/Commit/Rollback = %d/%d/%d/%d/%d; want 1/1/1/1/0",
			store.beginCount, store.readCount, store.stageCount, store.commitCount, store.rollbackCount)
	}
	counter, err := store.value.Field("Counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := counter.Int64(); err != nil || got != 10 {
		t.Fatalf("persisted Counter after definitive Commit failure = %d, err=%v; want 10", got, err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}

func TestExternalSessionObjectVariantUnknownCommitPreservesPublishedObjectGraph(t *testing.T) {
	commitCause := errors.New("transport lost after publication request")
	unknownCommit := errors.Join(govba.ErrHostArgumentCommitOutcomeUnknown, commitCause)
	session := govba.NewSession()
	if err := session.RegisterClassModule("UnknownCommitObject", `Public Sub Ping()
End Sub`); err != nil {
		t.Fatal(err)
	}
	object, err := session.NewObject("UnknownCommitObject")
	if err != nil {
		t.Fatal(err)
	}
	objectValue := govba.Object(object)
	initial := govba.UserDefinedValue("OuterRecord", map[string]govba.Value{
		"Nested": govba.UserDefinedValue("InnerRecord", map[string]govba.Value{"Reference": objectValue}),
		"Counter": govba.Long(10),
	})
	store := &publicAliasStore{
		value: initial,
		commitErr: unknownCommit,
		publishBeforeCommitError: true,
	}
	coordinator := &publicAliasCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("sheet1!F10", "opaque-F10")
	if err != nil {
		t.Fatal(err)
	}
	reference := &publicAliasReference{coordinator: coordinator, location: location}
	if err := session.RegisterModule("UnknownCommit", `Public Sub UpdateRecord(ByRef record As Variant)
    record.Counter = record.Counter + 5
End Sub`); err != nil {
		t.Fatal(err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(), "UnknownCommit", "UpdateRecord",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, govba.ErrHostArgumentCommitOutcomeUnknown) || !errors.Is(err, commitCause) {
		t.Fatalf("invocation error = %v, want unknown Commit outcome and original cause", err)
	}
	if store.beginCount != 1 || store.readCount != 1 || store.stageCount != 1 ||
		store.commitCount != 1 || store.rollbackCount != 0 {
		t.Fatalf("transaction calls Begin/Read/Stage/Commit/Rollback = %d/%d/%d/%d/%d; want 1/1/1/1/0",
			store.beginCount, store.readCount, store.stageCount, store.commitCount, store.rollbackCount)
	}
	counter, err := store.value.Field("Counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := counter.Int64(); err != nil || got != 15 {
		t.Fatalf("published Counter at unknown outcome = %d, err=%v; want 15", got, err)
	}
	nested, err := store.value.Field("Nested")
	if err != nil {
		t.Fatal(err)
	}
	writtenObject, err := nested.Field("Reference")
	if err != nil {
		t.Fatal(err)
	}
	same, err := writtenObject.Is(objectValue)
	if err != nil || !same {
		t.Fatalf("published nested object identity = %t, err=%v; want true", same, err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}

func TestExternalSessionObjectVariantRollbackFailureRetainsCloseRetry(t *testing.T) {
	stageFailure := errors.New("injected object Variant Stage failure")
	rollbackFailure := errors.New("Host could not discard private staged object graph")
	closeFailure := errors.New("Host transaction Close temporarily failed")
	sessionCloseFailure := errors.New("Session cleanup retry temporarily failed")
	session := govba.NewSession()
	if err := session.RegisterClassModule("RollbackRetryObject", `Public Sub Ping()
End Sub`); err != nil {
		t.Fatalf("register class: %v", err)
	}
	object, err := session.NewObject("RollbackRetryObject")
	if err != nil { t.Fatal(err) }
	objectValue := govba.Object(object)
	initial := govba.UserDefinedValue("OuterRecord", map[string]govba.Value{
		"Nested": govba.UserDefinedValue("InnerRecord", map[string]govba.Value{"Reference": objectValue}),
		"Counter": govba.Long(20),
	})
	store := &publicAliasStore{
		value: initial,
		stageErr: stageFailure,
		rollbackErr: rollbackFailure,
		closeErrors: []error{closeFailure, nil, nil},
		closePanics: []error{sessionCloseFailure, nil},
	}
	coordinator := &publicAliasCoordinator{store: store}
	location, err := govba.NewHostArgumentLocation("sheet1!G11", "opaque-G11")
	if err != nil { t.Fatal(err) }
	reference := &publicAliasReference{coordinator: coordinator, location: location}
	if err := session.RegisterModule("RollbackRetry", `Public Sub UpdateRecord(ByRef record As Variant)
    record.Counter = record.Counter + 9
End Sub`); err != nil {
		t.Fatalf("register procedure: %v", err)
	}

	_, _, invokeErr := session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(), "RollbackRetry", "UpdateRecord",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	for _, cause := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(invokeErr, cause) {
			t.Fatalf("invocation error %v does not preserve cause %v", invokeErr, cause)
		}
	}
	if store.beginCount != 1 || store.readCount != 1 || store.stageCount != 1 ||
		store.commitCount != 0 || store.rollbackCount != 1 || store.closeCount != 1 {
		t.Fatalf("calls Begin/Read/Stage/Commit/Rollback/Close = %d/%d/%d/%d/%d/%d; want 1/1/1/0/1/1",
			store.beginCount, store.readCount, store.stageCount, store.commitCount, store.rollbackCount, store.closeCount)
	}
	stagedCounter, err := store.lastStaged.Field("Counter")
	if err != nil { t.Fatal(err) }
	if got, err := stagedCounter.Int64(); err != nil || got != 29 {
		t.Fatalf("private staged Counter = %d, err=%v; want 29 retained for adapter cleanup", got, err)
	}
	stagedNested, err := store.lastStaged.Field("Nested")
	if err != nil { t.Fatal(err) }
	stagedObject, err := stagedNested.Field("Reference")
	if err != nil { t.Fatal(err) }
	same, err := stagedObject.Is(objectValue)
	if err != nil || !same {
		t.Fatalf("retained staged object identity = %t, err=%v; want true", same, err)
	}
	if err := session.Close(); !errors.Is(err, sessionCloseFailure) {
		t.Fatalf("first Session.Close error = %v; want retained cleanup failure", err)
	}
	if store.rollbackCount != 1 || store.commitCount != 0 || store.closeCount != 2 {
		t.Fatalf("after first Session.Close retry Commit/Rollback/Close = %d/%d/%d; want 0/1/2", store.commitCount, store.rollbackCount, store.closeCount)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("second Session.Close should retry the same pending transaction Close: %v", err)
	}
	if store.rollbackCount != 1 || store.commitCount != 0 || store.closeCount != 3 {
		t.Fatalf("after second Session.Close retry Commit/Rollback/Close = %d/%d/%d; want 0/1/3", store.commitCount, store.rollbackCount, store.closeCount)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("Session.Close after successful cleanup should be idempotent: %v", err)
	}
	if store.closeCount != 3 {
		t.Fatalf("idempotent Session.Close called transaction Close again: %d, want 3", store.closeCount)
	}
	if len(store.closeErrors) != 0 { t.Fatalf("unconsumed Close failures: %d", len(store.closeErrors)) }
	if len(store.closePanics) != 0 { t.Fatalf("unconsumed Close panics: %d", len(store.closePanics)) }
}


func TestExternalSessionHostByValParameterCellUsesLetCoercion(t *testing.T) {
	session := govba.NewSession()
	source := `Public observed As Long

Public Sub AssignHostByVal(ByVal value As Long)
    value = 2.5
    observed = value
End Sub

Public Function ReadObserved() As Long
    ReadObserved = observed
End Function`
	if err := session.RegisterModule("HostByValCoercion", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if _, _, err := session.InvokePublicProcedureWithHostArguments(
		"HostByValCoercion",
		"AssignHostByVal",
		[]govba.HostProcedureArgument{{Value: govba.Long(1)}},
	); err != nil {
		t.Fatalf("invoke public Host ByVal procedure: %v", err)
	}
	value, _, err := session.InvokePublicProcedureWithHostArguments(
		"HostByValCoercion", "ReadObserved", nil,
	)
	if err != nil {
		t.Fatalf("read observed value: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("Host ByVal parameter assignment result = %d, err = %v; want 2", got, valueErr)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}

// Source: host_argument_public_adapter_lease_cleanup_test.go
type publicLeaseReference struct {
	identity  string
	value     govba.Value
	events    *[]string
	acquireErr error
	releaseErr error
	held      int
	writes    int
}

func (r *publicLeaseReference) Read() (govba.Value, error) {
	*r.events = append(*r.events, "read:"+r.identity)
	return r.value.Clone(), nil
}

func (r *publicLeaseReference) Write(value govba.Value) error {
	if r.held != 1 {
		return errors.New("Host write occurred without its Lease held")
	}
	*r.events = append(*r.events, "write:"+r.identity)
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *publicLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *publicLeaseReference) AcquireArgumentLease() (func() error, error) {
	*r.events = append(*r.events, "acquire:"+r.identity)
	if r.acquireErr != nil {
		return nil, r.acquireErr
	}
	r.held++
	return func() error {
		*r.events = append(*r.events, "release:"+r.identity)
		r.held--
		return r.releaseErr
	}, nil
}

func TestExternalSessionReleasesEarlierLeasesWhenLaterByRefAcquisitionFails(t *testing.T) {
	acquireFailure := errors.New("second Host location lease unavailable")
	releaseFailure := errors.New("first Host location lease release failed")
	events := []string{}
	first := &publicLeaseReference{
		identity: "a-location", value: govba.Long(10), events: &events,
		releaseErr: releaseFailure,
	}
	second := &publicLeaseReference{
		identity: "z-location", value: govba.Long(20), events: &events,
		acquireErr: acquireFailure,
	}

	session := govba.NewSession()
	source := `Public Sub ChangePair(ByRef firstValue As Long, ByRef secondValue As Long)
    firstValue = firstValue + 1
    secondValue = secondValue + 1
End Sub`
	if err := session.RegisterModule("PublicLeaseCleanup", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, err := session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		"PublicLeaseCleanup",
		"ChangePair",
		[]govba.HostProcedureArgument{
			{Value: govba.Empty(), Reference: first},
			{Value: govba.Empty(), Reference: second},
		},
	)
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("invocation error = %v, want acquisition failure", err)
	}
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("invocation error = %v, want earlier lease release failure too", err)
	}
	var acquireErr *govba.HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentLeaseAcquireError", err)
	}
	if !errors.Is(acquireErr.CleanupError, releaseFailure) {
		t.Fatalf("cleanup error = %v, want %v", acquireErr.CleanupError, releaseFailure)
	}

	wantEvents := []string{
		"acquire:a-location",
		"acquire:z-location",
		"release:a-location",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("Host callback order = %#v, want %#v", events, wantEvents)
	}
	if first.held != 0 || second.held != 0 {
		t.Fatalf("remaining lease counts = %d/%d, want 0/0", first.held, second.held)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("Host writes after acquisition failure = %d/%d, want 0/0", first.writes, second.writes)
	}
	valueA, _ := first.value.Int64()
	valueB, _ := second.value.Int64()
	if valueA != 10 || valueB != 20 {
		t.Fatalf("Host values after acquisition failure = %d/%d, want 10/20", valueA, valueB)
	}
}

func TestExternalSessionHoldsMultipleLeasesThroughWritebackAndReleasesInReverseOrder(t *testing.T) {
	events := []string{}
	first := &publicLeaseReference{identity: "z-location", value: govba.Long(1), events: &events}
	second := &publicLeaseReference{identity: "a-location", value: govba.Long(2), events: &events}
	session := govba.NewSession()
	source := "Public Sub ChangePair(ByRef firstValue As Long, ByRef secondValue As Long)\n" +
		"    firstValue = firstValue + 10\n" +
		"    secondValue = secondValue + 20\n" +
		"End Sub"
	if err := session.RegisterModule("PublicLeaseSuccess", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err := session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PublicLeaseSuccess", "ChangePair", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: first},
		{Value: govba.Empty(), Reference: second},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	want := []string{
		"acquire:a-location", "acquire:z-location",
		"read:z-location", "read:a-location",
		"write:z-location", "write:a-location",
		"release:z-location", "release:a-location",
	}
	if !reflect.DeepEqual(events, want) { t.Fatalf("Host callback order = %#v, want %#v", events, want) }
	if first.held != 0 || second.held != 0 { t.Fatalf("remaining leases = %d/%d, want 0/0", first.held, second.held) }
	valueA, _ := first.value.Int64()
	valueB, _ := second.value.Int64()
	if valueA != 11 || valueB != 22 { t.Fatalf("Host values = %d/%d, want 11/22", valueA, valueB) }
	if first.writes != 1 || second.writes != 1 { t.Fatalf("Host writes = %d/%d, want 1/1", first.writes, second.writes) }
}

// Source: host_argument_transaction_callback_order_test.go
// orderedCoordinator/orderedTransaction record the adapter boundary without
// changing the conformance store's atomicity behavior.
type orderedCoordinator struct {
	inner  *conformanceCoordinator
	events *[]string
}

func (c *orderedCoordinator) Identity() string { return c.inner.Identity() }

func (c *orderedCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	*c.events = append(*c.events, "Begin")
	tx, err := c.inner.Begin(ctx, domain, locations)
	if err != nil {
		return tx, err
	}
	return &orderedTransaction{inner: tx, events: c.events}, nil
}

type orderedTransaction struct {
	inner  govba.HostArgumentTransaction
	events *[]string
}

func (tx *orderedTransaction) Read(ctx context.Context, location govba.HostArgumentLocation) (govba.Value, error) {
	*tx.events = append(*tx.events, "Read:"+location.Identity())
	return tx.inner.Read(ctx, location)
}

func (tx *orderedTransaction) Stage(ctx context.Context, location govba.HostArgumentLocation, value govba.Value) error {
	*tx.events = append(*tx.events, "Stage:"+location.Identity())
	return tx.inner.Stage(ctx, location, value)
}

func (tx *orderedTransaction) ReadArray(ctx context.Context, location govba.HostArgumentLocation) (govba.Value, govba.HostArrayArgumentMetadata, error) {
	*tx.events = append(*tx.events, "ReadArray:"+location.Identity())
	arrayTx := tx.inner.(govba.HostArgumentArrayTransaction)
	return arrayTx.ReadArray(ctx, location)
}

func (tx *orderedTransaction) StageArray(ctx context.Context, location govba.HostArgumentLocation, value govba.Value, metadata govba.HostArrayArgumentMetadata) error {
	*tx.events = append(*tx.events, "StageArray:"+location.Identity())
	arrayTx := tx.inner.(govba.HostArgumentArrayTransaction)
	return arrayTx.StageArray(ctx, location, value, metadata)
}

func (tx *orderedTransaction) Commit(ctx context.Context) error {
	*tx.events = append(*tx.events, "Commit")
	return tx.inner.Commit(ctx)
}

func (tx *orderedTransaction) Rollback(ctx context.Context) error {
	*tx.events = append(*tx.events, "Rollback")
	return tx.inner.Rollback(ctx)
}

func (tx *orderedTransaction) Close() error {
	*tx.events = append(*tx.events, "Close")
	return tx.inner.Close()
}

type orderedReference struct {
	*conformanceReference
	coordinator *orderedCoordinator
}

func (r *orderedReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

type orderedArrayReference struct {
	*conformanceArrayReference
	coordinator *orderedCoordinator
}

func (r *orderedArrayReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalSessionMixedScalarArrayCallbacksFollowArgumentOrderAndCleanup(t *testing.T) {
	stageFailure := errors.New("array stage rejected")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil {
		t.Fatal(err)
	}

	store := &conformanceStore{
		values:        map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions:      map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues:   map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		stageArrayErr: stageFailure,
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}

	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil {
		t.Fatal(err)
	}
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil {
		t.Fatal(err)
	}
	scalarRef := &orderedReference{
		conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: scalarLocation},
		coordinator: coordinator,
	}
	arrayRef := &orderedArrayReference{
		conformanceArrayReference: &conformanceArrayReference{
			conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: arrayLocation},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    values(0) = 88
End Sub`
	if err := session.RegisterModule("MixedCallbackOrder", source); err != nil {
		t.Fatal(err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "MixedCallbackOrder", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef},
		{Value: govba.Empty(), Reference: arrayRef},
	})
	if !errors.Is(err, stageFailure) {
		t.Fatalf("invocation error = %v, want array Stage failure", err)
	}

	wantEvents := []string{
		"Begin",
		"Read:doc:cell:A1",
		"ReadArray:doc:array:B1",
		"Stage:doc:cell:A1",
		"StageArray:doc:array:B1",
		"Rollback",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	array, _ := store.arrayValues["doc:array:B1"].ArrayAt([]int64{0})
	arrayElement, _ := array.Int64()
	if scalar != 5 || arrayElement != 10 {
		t.Fatalf("partial Host publication: scalar=%d array[0]=%d, want 5 and 10", scalar, arrayElement)
	}
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 1 {
		t.Fatalf("Host versions changed after failed mixed staging: %#v", store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalSessionMixedArrayScalarCallbacksFollowReverseArgumentOrder(t *testing.T) {
	stageFailure := errors.New("scalar stage rejected")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }

	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		stageErr: stageFailure,
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &orderedReference{
		conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: scalarLocation},
		coordinator: coordinator,
	}
	arrayRef := &orderedArrayReference{
		conformanceArrayReference: &conformanceArrayReference{
			conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: arrayLocation},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef values() As Long, ByRef scalar As Long)
    values(0) = 88
    scalar = 99
End Sub`
	if err := session.RegisterModule("ReverseMixedCallbackOrder", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ReverseMixedCallbackOrder", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: arrayRef},
		{Value: govba.Empty(), Reference: scalarRef},
	})
	if !errors.Is(err, stageFailure) { t.Fatalf("invocation error = %v, want scalar Stage failure", err) }

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:B1",
		"Read:doc:cell:A1",
		"StageArray:doc:array:B1",
		"Stage:doc:cell:A1",
		"Rollback",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	element, err := store.arrayValues["doc:array:B1"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	arrayElement, _ := element.Int64()
	if scalar != 5 || arrayElement != 10 { t.Fatalf("partial Host publication: scalar=%d array[0]=%d, want 5 and 10", scalar, arrayElement) }
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 1 { t.Fatalf("Host versions changed after failed mixed staging: %#v", store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalSessionMixedArrayScalarSuccessfulCommitPreservesCallbackOrder(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }

	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
	scalarRef := &orderedReference{
		conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: scalarLocation},
		coordinator: coordinator,
	}
	arrayRef := &orderedArrayReference{
		conformanceArrayReference: &conformanceArrayReference{
			conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: arrayLocation},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef values() As Long, ByRef scalar As Long)
    values(0) = 88
    scalar = 99
End Sub`
	if err := session.RegisterModule("SuccessfulMixedCallbackOrder", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "SuccessfulMixedCallbackOrder", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: arrayRef},
		{Value: govba.Empty(), Reference: scalarRef},
	})
	if err != nil { t.Fatalf("invoke mixed scalar/array transaction: %v", err) }

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:B1",
		"Read:doc:cell:A1",
		"StageArray:doc:array:B1",
		"Stage:doc:cell:A1",
		"Commit",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	element, err := store.arrayValues["doc:array:B1"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	arrayElement, _ := element.Int64()
	if scalar != 99 || arrayElement != 88 { t.Fatalf("committed values: scalar=%d array[0]=%d, want 99 and 88", scalar, arrayElement) }
	if store.versions["doc:cell:A1"] != 2 || store.versions["doc:array:B1"] != 2 { t.Fatalf("committed versions = %#v, want both locations at version 2", store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type orderedIdentityArrayReference struct {
	*orderedArrayReference
}

func (r *orderedIdentityArrayReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func (r *orderedIdentityArrayReference) ArrayStorageIdentity() string {
	return r.location.Identity()
}

func TestExternalSessionDeduplicatesAliasedArrayByRefLocation(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil {
		t.Fatal(err)
	}

	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:A1": 1},
		arrayValues: map[string]govba.Value{"doc:array:A1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:A1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:A1", "opaque-array-A1")
	if err != nil {
		t.Fatal(err)
	}
	base := &conformanceArrayReference{
		conformanceReference: &conformanceReference{
			coordinator: coordinator.inner,
			domain: "document-1",
			location: location,
		},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	alias := &orderedIdentityArrayReference{
		orderedArrayReference: &orderedArrayReference{
			conformanceArrayReference: base,
			coordinator: coordinator,
		},
	}

	session := govba.NewSession()
	source := `Public Sub IncrementArrayAliases(ByRef firstValues() As Long, ByRef secondValues() As Long)
    firstValues(0) = firstValues(0) + 1
    secondValues(0) = secondValues(0) + 1
End Sub`
	if err := session.RegisterModule("ExternalArrayAlias", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ExternalArrayAlias", "IncrementArrayAliases", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: alias},
		{Value: govba.Empty(), Reference: alias},
	})
	if err != nil {
		t.Fatalf("invoke aliased array procedure: %v", err)
	}

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:A1",
		"StageArray:doc:array:A1",
		"Commit",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:A1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 12 {
		t.Fatalf("aliased array element = %d, want 12", value)
	}
	if store.versions["doc:array:A1"] != 2 {
		t.Fatalf("aliased array version = %d, want one increment", store.versions["doc:array:A1"])
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalSessionDeduplicatesDistinctArrayWrappersWithSameIdentity(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(20)); err != nil {
		t.Fatal(err)
	}

	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:C1": 4},
		arrayValues: map[string]govba.Value{"doc:array:C1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:C1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:C1", "opaque-array-C1")
	if err != nil {
		t.Fatal(err)
	}
	makeReference := func() *orderedIdentityArrayReference {
		base := &conformanceArrayReference{
			conformanceReference: &conformanceReference{
				coordinator: coordinator.inner,
				domain: "document-1",
				location: location,
			},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		}
		return &orderedIdentityArrayReference{
			orderedArrayReference: &orderedArrayReference{
				conformanceArrayReference: base,
				coordinator: coordinator,
			},
		}
	}
	firstWrapper := makeReference()
	secondWrapper := makeReference()
	if firstWrapper == secondWrapper {
		t.Fatal("test setup reused the same wrapper object")
	}

	session := govba.NewSession()
	source := `Public Sub UpdateArrayWrappers(ByRef firstValues() As Long, ByRef secondValues() As Long)
    firstValues(0) = firstValues(0) + 3
    secondValues(0) = secondValues(0) + 4
End Sub`
	if err := session.RegisterModule("DistinctArrayWrappers", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "DistinctArrayWrappers", "UpdateArrayWrappers", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: firstWrapper},
		{Value: govba.Empty(), Reference: secondWrapper},
	})
	if err != nil {
		t.Fatalf("invoke distinct aliased wrappers: %v", err)
	}

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:C1",
		"StageArray:doc:array:C1",
		"Commit",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:C1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 27 {
		t.Fatalf("aliased array element = %d, want 27", value)
	}
	if store.versions["doc:array:C1"] != 5 {
		t.Fatalf("aliased array version = %d, want 5", store.versions["doc:array:C1"])
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type invalidArrayStorageIdentityReference struct {
	*orderedArrayReference
	storageIdentity string
}

func (r *invalidArrayStorageIdentityReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func (r *invalidArrayStorageIdentityReference) ArrayStorageIdentity() string {
	return r.storageIdentity
}

func TestExternalSessionRejectsInvalidArrayStorageIdentityBeforeTransaction(t *testing.T) {
	for _, testCase := range []struct {
		name             string
		storageIdentity  string
	}{
		{name: "empty"},
		{name: "mismatch", storageIdentity: "doc:array:OTHER"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
			arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
			if err != nil {
				t.Fatal(err)
			}
			if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(31)); err != nil {
				t.Fatal(err)
			}
			store := &conformanceStore{
				versions: map[string]uint64{"doc:array:D1": 7},
				arrayValues: map[string]govba.Value{"doc:array:D1": arrayValue},
				arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
					"doc:array:D1": {ElementDefault: govba.Long(0), Bounds: bounds},
				},
			}
			events := make([]string, 0, 4)
			coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
			location, err := govba.NewHostArgumentLocation("doc:array:D1", "opaque-array-D1")
			if err != nil {
				t.Fatal(err)
			}
			base := &conformanceArrayReference{
				conformanceReference: &conformanceReference{
					coordinator: coordinator.inner,
					domain: "document-1",
					location: location,
				},
				metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
			}
			reference := &invalidArrayStorageIdentityReference{
				orderedArrayReference: &orderedArrayReference{
					conformanceArrayReference: base,
					coordinator: coordinator,
				},
				storageIdentity: testCase.storageIdentity,
			}

			session := govba.NewSession()
			source := `Public Sub TouchArray(ByRef values() As Long)
    values(0) = 99
End Sub`
			if err := session.RegisterModule("InvalidArrayIdentity", source); err != nil {
				t.Fatalf("register module: %v", err)
			}
			_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "InvalidArrayIdentity", "TouchArray", []govba.HostProcedureArgument{
				{Value: govba.Empty(), Reference: reference},
			})
			if err == nil {
				t.Fatal("invocation succeeded with invalid array storage identity")
			}
			if len(events) != 0 {
				t.Fatalf("adapter callbacks before identity rejection = %#v, want none", events)
			}

			store.mu.Lock()
			defer store.mu.Unlock()
			element, readErr := store.arrayValues["doc:array:D1"].ArrayAt([]int64{0})
			if readErr != nil {
				t.Fatal(readErr)
			}
			value, _ := element.Int64()
			if value != 31 || store.versions["doc:array:D1"] != 7 {
				t.Fatalf("Host array changed after preflight rejection: value=%d version=%d", value, store.versions["doc:array:D1"])
			}
			if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
				t.Fatalf("transaction lifecycle after preflight rejection = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
					store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
			}
		})
	}
}


type panickingArrayStorageIdentityReference struct {
	*orderedArrayReference
	calls int
}

func (r *panickingArrayStorageIdentityReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func (r *panickingArrayStorageIdentityReference) ArrayStorageIdentity() string {
	r.calls++
	panic(errors.New("array identity callback failure"))
}

func TestExternalSessionContainsArrayStorageIdentityPanicBeforeTransaction(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(41)); err != nil {
		t.Fatal(err)
	}
	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:P1": 9},
		arrayValues: map[string]govba.Value{"doc:array:P1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:P1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 4)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:P1", "opaque-array-P1")
	if err != nil {
		t.Fatal(err)
	}
	base := &conformanceArrayReference{
		conformanceReference: &conformanceReference{
			coordinator: coordinator.inner,
			domain: "document-1",
			location: location,
		},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	reference := &panickingArrayStorageIdentityReference{
		orderedArrayReference: &orderedArrayReference{
			conformanceArrayReference: base,
			coordinator: coordinator,
		},
	}

	session := govba.NewSession()
	source := `Public Sub TouchArray(ByRef values() As Long)
    values(0) = 100
End Sub`
	if err := session.RegisterModule("PanickingArrayIdentity", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PanickingArrayIdentity", "TouchArray", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("invocation succeeded after ArrayStorageIdentity panicked")
	}
	if reference.calls != 1 {
		t.Fatalf("ArrayStorageIdentity calls = %d, want exactly one", reference.calls)
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks after identity panic = %#v, want none", events)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:P1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 41 || store.versions["doc:array:P1"] != 9 {
		t.Fatalf("Host array changed after identity panic: value=%d version=%d", value, store.versions["doc:array:P1"])
	}
	if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
		t.Fatalf("transaction lifecycle after identity panic = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalSessionRejectsAliasedArrayMetadataIncompatibleWithSecondDeclaration(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(51)); err != nil {
		t.Fatal(err)
	}
	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:M1": 3},
		arrayValues: map[string]govba.Value{"doc:array:M1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:M1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 4)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:M1", "opaque-array-M1")
	if err != nil {
		t.Fatal(err)
	}
	makeReference := func() *orderedIdentityArrayReference {
		base := &conformanceArrayReference{
			conformanceReference: &conformanceReference{
				coordinator: coordinator.inner,
				domain: "document-1",
				location: location,
			},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		}
		return &orderedIdentityArrayReference{
			orderedArrayReference: &orderedArrayReference{
				conformanceArrayReference: base,
				coordinator: coordinator,
			},
		}
	}

	session := govba.NewSession()
	source := `Public Sub ConflictingArrayDeclarations(ByRef numbers() As Long, ByRef labels() As String)
    numbers(0) = numbers(0) + 1
    labels(0) = "changed"
End Sub`
	if err := session.RegisterModule("ArrayMetadataConflict", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ArrayMetadataConflict", "ConflictingArrayDeclarations", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: makeReference()},
		{Value: govba.Empty(), Reference: makeReference()},
	})
	if err == nil {
		t.Fatal("invocation succeeded with one array location bound to incompatible element declarations")
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks after declaration mismatch = %#v, want none", events)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:M1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 51 || store.versions["doc:array:M1"] != 3 {
		t.Fatalf("Host array changed after metadata mismatch: value=%d version=%d", value, store.versions["doc:array:M1"])
	}
	if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
		t.Fatalf("transaction lifecycle after metadata mismatch = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalSessionRejectsAliasedArrayRankMismatchBeforeTransaction(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(61)); err != nil {
		t.Fatal(err)
	}
	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:R1": 6},
		arrayValues: map[string]govba.Value{"doc:array:R1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:R1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 4)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:R1", "opaque-array-R1")
	if err != nil {
		t.Fatal(err)
	}
	makeReference := func() *orderedIdentityArrayReference {
		base := &conformanceArrayReference{
			conformanceReference: &conformanceReference{
				coordinator: coordinator.inner,
				domain: "document-1",
				location: location,
			},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		}
		return &orderedIdentityArrayReference{
			orderedArrayReference: &orderedArrayReference{
				conformanceArrayReference: base,
				coordinator: coordinator,
			},
		}
	}

	session := govba.NewSession()
	source := `Public Sub ConflictingArrayRanks(ByRef values() As Long, ByRef matrix(,) As Long)
    values(0) = values(0) + 1
End Sub`
	if err := session.RegisterModule("ArrayRankConflict", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ArrayRankConflict", "ConflictingArrayRanks", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: makeReference()},
		{Value: govba.Empty(), Reference: makeReference()},
	})
	if err == nil {
		t.Fatal("invocation succeeded with one rank-1 array aliased to rank-2 parameter")
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks after rank mismatch = %#v, want none", events)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:R1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 61 || store.versions["doc:array:R1"] != 6 {
		t.Fatalf("Host array changed after rank mismatch: value=%d version=%d", value, store.versions["doc:array:R1"])
	}
	if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
		t.Fatalf("transaction lifecycle after rank mismatch = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type countedDescriptorReference struct {
	*orderedReference
	calls int
	panicOnDescribe bool
}

func (r *countedDescriptorReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	r.calls++
	if r.panicOnDescribe {
		panic("descriptor callback failure")
	}
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalSessionSamplesTransactionDescriptorOnceAndContainsPanic(t *testing.T) {
	for _, panicOnDescribe := range []bool{false, true} {
		name := "success"
		if panicOnDescribe {
			name = "panic"
		}
		t.Run(name, func(t *testing.T) {
			store := &conformanceStore{
				values: map[string]govba.Value{"doc:cell:DESC": govba.Long(12)},
				versions: map[string]uint64{"doc:cell:DESC": 2},
			}
			events := make([]string, 0, 4)
			coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
			location, err := govba.NewHostArgumentLocation("doc:cell:DESC", "opaque-DESC")
			if err != nil {
				t.Fatal(err)
			}
			base := &orderedReference{
				conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: location},
				coordinator: coordinator,
			}
			reference := &countedDescriptorReference{orderedReference: base, panicOnDescribe: panicOnDescribe}

			session := govba.NewSession()
			source := `Public Sub Increment(ByRef value As Long)
    value = value + 1
End Sub`
			if err := session.RegisterModule("DescriptorSampling", source); err != nil {
				t.Fatal(err)
			}
			_, _, invokeErr := session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "DescriptorSampling", "Increment", []govba.HostProcedureArgument{
				{Value: govba.Empty(), Reference: reference},
			})
			if reference.calls != 1 {
				t.Fatalf("transaction descriptor callback calls = %d, want exactly one", reference.calls)
			}
			if panicOnDescribe {
				if invokeErr == nil {
					t.Fatal("invocation succeeded after descriptor callback panic")
				}
				if len(events) != 0 {
					t.Fatalf("transaction callbacks after descriptor panic = %#v, want none", events)
				}
				store.mu.Lock()
				defer store.mu.Unlock()
				value, _ := store.values["doc:cell:DESC"].Int64()
				if value != 12 || store.versions["doc:cell:DESC"] != 2 {
					t.Fatalf("Host value/version changed after descriptor panic: %d/%d", value, store.versions["doc:cell:DESC"])
				}
				if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
					t.Fatalf("transaction lifecycle after descriptor panic = %d/%d/%d/%d, want all zero",
						store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
				}
				return
			}
			if invokeErr != nil {
				t.Fatalf("invoke: %v", invokeErr)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			value, _ := store.values["doc:cell:DESC"].Int64()
			if value != 13 || store.versions["doc:cell:DESC"] != 3 {
				t.Fatalf("committed Host value/version = %d/%d, want 13/3", value, store.versions["doc:cell:DESC"])
			}
			if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
				t.Fatalf("transaction lifecycle = %d/%d/%d/%d, want 1/1/0/1",
					store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
			}
		})
	}
}

// Source: host_argument_transaction_context_integration_test.go
type contextTransferTestTransaction struct {
	govba.HostArgumentTransaction
	closeCalls int
	closeErrs  []error
}

func (tx *contextTransferTestTransaction) Close() error {
	tx.closeCalls++
	if tx.closeCalls <= len(tx.closeErrs) {
		return tx.closeErrs[tx.closeCalls-1]
	}
	return nil
}

type contextTransferTestCoordinator struct {
	govba.HostArgumentTransactionCoordinator
	transaction *contextTransferTestTransaction
}

func (*contextTransferTestCoordinator) Identity() string { return "context-transfer-test" }

func (c *contextTransferTestCoordinator) Begin(
	context.Context,
	string,
	[]govba.HostArgumentLocation,
) (govba.HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not be called")
}

func (c *contextTransferTestCoordinator) BeginHostArgumentTransaction(
	_ context.Context,
	_ string,
	_ []govba.HostArgumentLocation,
	operationID govba.HostArgumentTransactionOperationID,
	fingerprint string,
) (govba.HostArgumentTransactionBeginResult, error) {
	return govba.HostArgumentTransactionBeginResult{
		Transaction: c.transaction,
		Resolution: govba.HostArgumentTransactionResolution{
			State:       govba.HostArgumentTransactionResolutionCommitted,
			OperationID: operationID,
			Fingerprint: fingerprint,
			CommitDecisionRecorded: true,
		},
	}, nil
}

func TestRejectedIdempotentBeginCleanupTransfersIntoRealEvaluationContext(t *testing.T) {
	operationID, err := govba.NewHostArgumentTransactionOperationID("context-transfer-operation-001")
	if err != nil {
		t.Fatal(err)
	}
	location, err := govba.NewHostArgumentLocation("cell-A", new(struct{}))
	if err != nil {
		t.Fatal(err)
	}
	fingerprintInput := govba.HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "context-transfer-test",
		DomainIdentity:      "workbook-1",
		OperationKind:       "ByRefWrite",
		Locations:           []govba.HostArgumentLocation{location},
	}
	request, err := govba.NewHostArgumentTransactionOperationRequest(operationID, fingerprintInput)
	if err != nil {
		t.Fatal(err)
	}

	initialCloseErr := errors.New("transient adapter Close failure")
	contextCloseErr := errors.New("context teardown Close still unavailable")
	tx := &contextTransferTestTransaction{closeErrs: []error{initialCloseErr, contextCloseErr, nil}}
	coordinator := &contextTransferTestCoordinator{transaction: tx}
	_, beginErr := request.Begin(context.Background(), coordinator)
	if !errors.Is(beginErr, govba.ErrInvalidHostArgumentTransaction) || !errors.Is(beginErr, initialCloseErr) {
		t.Fatalf("Begin error does not preserve rejected response and Close failure: %v", beginErr)
	}
	var cleanupErr *govba.HostArgumentTransactionRejectedCleanupError
	if !errors.As(beginErr, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error", beginErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("initial Close calls = %d, want 1", tx.closeCalls)
	}

	ctx := interpreter.NewEvaluationContext(semantic.ModuleOptions{})
	if err := cleanupErr.TransferCleanupTo(ctx); err != nil {
		t.Fatalf("TransferCleanupTo real EvaluationContext: %v", err)
	}
	if err := cleanupErr.RetryCleanup(); !errors.Is(err, govba.ErrHostArgumentTransactionCleanupTransferred) {
		t.Fatalf("manual retry after transfer = %v, want ownership-transferred error", err)
	}
	if err := ctx.Close(); !errors.Is(err, contextCloseErr) {
		t.Fatalf("first EvaluationContext.Close error = %v, want retained adapter Close failure", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("adapter Close calls after first context teardown = %d, want 2", tx.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second EvaluationContext.Close should finish transaction cleanup: %v", err)
	}
	if tx.closeCalls != 3 {
		t.Fatalf("adapter Close calls after second context teardown = %d, want exactly 3", tx.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated completed EvaluationContext.Close: %v", err)
	}
	if tx.closeCalls != 3 {
		t.Fatalf("repeated completed context Close called adapter Close again: %d", tx.closeCalls)
	}
}

// Source: host_argument_transaction_external_conformance_test.go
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

// Source: host_argument_transaction_external_test.go
type externalTransactionReference struct {
	coordinator govba.HostArgumentTransactionCoordinator
	domain      string
	location    govba.HostArgumentLocation
}

func (r *externalTransactionReference) Read() (govba.Value, error) { return govba.Long(1), nil }
func (r *externalTransactionReference) Write(govba.Value) error   { return nil }
func (r *externalTransactionReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

type externalTransactionCoordinator struct{}

func (externalTransactionCoordinator) Identity() string { return "test-coordinator" }
func (externalTransactionCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

type externalTransaction struct{}

func (externalTransaction) Read(context.Context, govba.HostArgumentLocation) (govba.Value, error) {
	return govba.Long(1), nil
}
func (externalTransaction) Stage(context.Context, govba.HostArgumentLocation, govba.Value) error {
	return nil
}
func (externalTransaction) Commit(context.Context) error   { return nil }
func (externalTransaction) Rollback(context.Context) error { return nil }
func (externalTransaction) Close() error                    { return nil }

var (
	_ govba.HostArgumentTransactionReference   = (*externalTransactionReference)(nil)
	_ govba.HostArgumentTransactionCoordinator = externalTransactionCoordinator{}
	_ govba.HostArgumentTransaction            = externalTransaction{}
)

func TestExternalAdapterCanConstructOpaqueTransactionLocation(t *testing.T) {
	handle := &struct{ key string }{key: "document-cell"}
	location, err := govba.NewHostArgumentLocation("sheet1!A1", handle)
	if err != nil {
		t.Fatalf("construct location: %v", err)
	}
	if location.Identity() != "sheet1!A1" {
		t.Fatalf("identity = %q", location.Identity())
	}
	if location.Handle() != handle {
		t.Fatal("opaque handle was not preserved")
	}
}

func TestExternalAdapterCannotConstructLocationWithoutIdentityOrHandle(t *testing.T) {
	if _, err := govba.NewHostArgumentLocation("", new(int)); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("empty identity error = %v", err)
	}
	if _, err := govba.NewHostArgumentLocation("location", nil); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("nil handle error = %v", err)
	}
}

func TestExternalTransactionCoordinatorReceivesScopedLocationSet(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-token")
	if err != nil {
		t.Fatal(err)
	}
	coordinator := externalTransactionCoordinator{}
	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{location})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Read(context.Background(), location); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := tx.Stage(context.Background(), location, govba.Long(2)); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}


type externalContextKey struct{}

type contextCapturingCoordinator struct { seen []any }
func (c *contextCapturingCoordinator) Identity() string { return "context-capturing-coordinator" }
func (c *contextCapturingCoordinator) Begin(ctx context.Context, _ string, _ []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	c.seen = append(c.seen, ctx.Value(externalContextKey{}))
	return &contextCapturingTransaction{coordinator:c}, nil
}
type contextCapturingTransaction struct { coordinator *contextCapturingCoordinator }
func (tx *contextCapturingTransaction) Read(ctx context.Context, _ govba.HostArgumentLocation) (govba.Value, error) {
	tx.coordinator.seen = append(tx.coordinator.seen, ctx.Value(externalContextKey{}))
	return govba.Long(1), nil
}
func (tx *contextCapturingTransaction) Stage(ctx context.Context, _ govba.HostArgumentLocation, _ govba.Value) error {
	tx.coordinator.seen = append(tx.coordinator.seen, ctx.Value(externalContextKey{}))
	return nil
}
func (tx *contextCapturingTransaction) Commit(ctx context.Context) error {
	tx.coordinator.seen = append(tx.coordinator.seen, ctx.Value(externalContextKey{}))
	return nil
}
func (*contextCapturingTransaction) Rollback(context.Context) error { return nil }
func (*contextCapturingTransaction) Close() error { return nil }

func TestExternalSessionContextAwareHostInvocationPropagatesContext(t *testing.T) {
	session := govba.NewSession()
	source := `Public Sub Increment(ByRef value As Long)
    value = value + 1
End Sub`
	if err := session.RegisterModule("ExternalContext", source); err != nil { t.Fatal(err) }
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-cell")
	if err != nil { t.Fatal(err) }
	coordinator := &contextCapturingCoordinator{}
	reference := &externalTransactionReference{coordinator:coordinator, domain:"document-1", location:location}
	marker := &struct{ id string }{id:"request-42"}
	ctx := context.WithValue(context.Background(), externalContextKey{}, marker)
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "ExternalContext", "Increment", []govba.HostProcedureArgument{
		{Value:govba.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	if len(coordinator.seen) != 4 { t.Fatalf("context observations = %d, want Begin/Read/Stage/Commit", len(coordinator.seen)) }
	for i, got := range coordinator.seen {
		if got != marker { t.Fatalf("operation %d got context value %#v, want marker", i, got) }
	}
}

// Source: host_argument_transaction_validation_test.go
func TestDescribeHostArgumentTransactionReferenceReturnsValidatedDescriptor(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("  sheet1!A1  ", "opaque-cell")
	if err != nil {
		t.Fatal(err)
	}
	reference := &externalTransactionReference{
		coordinator: externalTransactionCoordinator{},
		domain:      "  workbook-1  ",
		location:    location,
	}

	descriptor, err := govba.DescribeHostArgumentTransactionReference(reference)
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if descriptor.CoordinatorID != "test-coordinator" {
		t.Fatalf("coordinator = %q", descriptor.CoordinatorID)
	}
	if descriptor.DomainIdentity != "workbook-1" {
		t.Fatalf("domain = %q", descriptor.DomainIdentity)
	}
	if descriptor.Location.Identity() != "sheet1!A1" {
		t.Fatalf("location = %q", descriptor.Location.Identity())
	}
	if descriptor.Location.Handle() != "opaque-cell" {
		t.Fatal("opaque handle changed")
	}
}

type plainHostReference struct{}

func (plainHostReference) Read() (govba.Value, error) { return govba.Long(1), nil }
func (plainHostReference) Write(govba.Value) error    { return nil }

type invalidDescriptorReference struct {
	externalTransactionReference
	panicOnDescribe bool
}

func (r *invalidDescriptorReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	if r.panicOnDescribe {
		panic("adapter panic")
	}
	return r.coordinator, r.domain, r.location, nil
}

type emptyIdentityCoordinator struct{}

func (emptyIdentityCoordinator) Identity() string { return "  " }
func (emptyIdentityCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

type panickingIdentityCoordinator struct{}

func (panickingIdentityCoordinator) Identity() string { panic("identity panic") }
func (panickingIdentityCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

func TestDescribeHostArgumentTransactionReferenceRejectsInvalidDescriptors(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("cell", "opaque")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		ref  govba.HostArgumentReference
	}{
		{
			name: "missing capability",
			ref:  plainHostReference{},
		},
		{
			name: "empty domain",
			ref: &invalidDescriptorReference{
				externalTransactionReference: externalTransactionReference{
					coordinator: externalTransactionCoordinator{},
					location:    location,
				},
			},
		},
		{
			name: "empty coordinator identity",
			ref: &invalidDescriptorReference{
				externalTransactionReference: externalTransactionReference{
					coordinator: emptyIdentityCoordinator{},
					domain:      "doc",
					location:    location,
				},
			},
		},
		{
			name: "descriptor panic",
			ref: &invalidDescriptorReference{
				externalTransactionReference: externalTransactionReference{
					coordinator: externalTransactionCoordinator{},
					domain:      "doc",
					location:    location,
				},
				panicOnDescribe: true,
			},
		},
		{
			name: "coordinator identity panic",
			ref: &externalTransactionReference{
				coordinator: panickingIdentityCoordinator{},
				domain:      "doc",
				location:    location,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := govba.DescribeHostArgumentTransactionReference(test.ref); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestNewHostArgumentLocationRejectsTypedNilHandle(t *testing.T) {
	var handle *struct{ key string }
	if _, err := govba.NewHostArgumentLocation("cell", handle); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("typed-nil handle error = %v", err)
	}
}

type namedTransactionCoordinator string

func (c namedTransactionCoordinator) Identity() string { return string(c) }
func (namedTransactionCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

func TestDescribeHostArgumentTransactionSetDeduplicatesLocations(t *testing.T) {
	firstLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "first-handle")
	if err != nil {
		t.Fatal(err)
	}
	aliasLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "alias-handle")
	if err != nil {
		t.Fatal(err)
	}
	secondLocation, err := govba.NewHostArgumentLocation("sheet1!B1", "second-handle")
	if err != nil {
		t.Fatal(err)
	}
	references := []govba.HostArgumentReference{
		&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: firstLocation},
		&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: aliasLocation},
		&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: secondLocation},
	}

	descriptors, err := govba.DescribeHostArgumentTransactionSet(references)
	if err != nil {
		t.Fatalf("describe set: %v", err)
	}
	if len(descriptors) != 2 {
		t.Fatalf("descriptor count = %d, want 2", len(descriptors))
	}
	if descriptors[0].Location.Handle() != "first-handle" || descriptors[1].Location.Identity() != "sheet1!B1" {
		t.Fatalf("unexpected descriptor order/content: %#v", descriptors)
	}
}

func TestDescribeHostArgumentTransactionSetRejectsMixedCoordinatorOrDomain(t *testing.T) {
	locationA, err := govba.NewHostArgumentLocation("A1", "a")
	if err != nil {
		t.Fatal(err)
	}
	locationB, err := govba.NewHostArgumentLocation("B1", "b")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		refs []govba.HostArgumentReference
	}{
		{
			name: "mixed coordinators",
			refs: []govba.HostArgumentReference{
				&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: locationA},
				&externalTransactionReference{coordinator: namedTransactionCoordinator("other-coordinator"), domain: "book", location: locationB},
			},
		},
		{
			name: "mixed domains",
			refs: []govba.HostArgumentReference{
				&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book-a", location: locationA},
				&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book-b", location: locationB},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := govba.DescribeHostArgumentTransactionSet(test.refs); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
				t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
			}
		})
	}
}

func TestDescribeHostArgumentTransactionSetRejectsEmptyInput(t *testing.T) {
	if _, err := govba.DescribeHostArgumentTransactionSet(nil); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
		t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}

func TestDescribeHostArgumentTransactionReferenceRejectsZeroLocation(t *testing.T) {
	reference := &externalTransactionReference{
		coordinator: externalTransactionCoordinator{},
		domain:      "document",
		location:    govba.HostArgumentLocation{},
	}
	if _, err := govba.DescribeHostArgumentTransactionReference(reference); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
		t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}


// ---- Consolidated from host_array_argument_value_test.go ----
// ---- Consolidated from host_array_argument_value_test.go ----
import (
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestHostArrayArgumentMetadataValidateValue(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -2, Upper: 2}},
	}
	value, err := govba.ArrayWithBounds(metadata.Bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching array value rejected: %v", err)
	}

	tests := []struct {
		name  string
		value govba.Value
	}{
		{
			name: "non-array value",
			value: govba.Empty(),
		},
		{
			name: "different bounds",
			value: mustPublicHostArray(t, []govba.ArrayBound{{Lower: 0, Upper: 4}}, govba.Long(0)),
		},
		{
			name: "different element subtype",
			value: mustPublicHostArray(t, metadata.Bounds, govba.String("")),
		},
		{
			name: "different scalar element default",
			value: mustPublicHostArray(t, metadata.Bounds, govba.Long(1)),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := metadata.ValidateValue(test.value); err == nil {
				t.Fatal("accepted value inconsistent with Host array metadata")
			}
		})
	}
}

func TestHostArrayArgumentMetadataValidateUnallocatedArrayValue(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0)}
	value := govba.UnallocatedArrayWithDefault(govba.Long(0))
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatalf("matching unallocated dynamic array rejected: %v", err)
	}
}

func mustPublicHostArray(t *testing.T, bounds []govba.ArrayBound, initial govba.Value) govba.Value {
	t.Helper()
	value, err := govba.ArrayWithBounds(bounds, initial)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestHostArrayArgumentMetadataValidateValueRejectsInvalidMetadata(t *testing.T) {
	value := mustPublicHostArray(t, []govba.ArrayBound{{Lower: 0, Upper: 1}}, govba.Long(0))
	tests := []struct {
		name     string
		metadata govba.HostArrayArgumentMetadata
	}{
		{
			name: "fixed array without bounds",
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Fixed: true},
		},
		{
			name: "invalid bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: 2, Upper: 1}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.metadata.ValidateValue(value); err == nil {
				t.Fatal("accepted invalid metadata while validating an array value")
			}
		})
	}
}

func TestHostArrayArgumentMetadataValidateValueIsReadOnly(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -1, Upper: 1}},
	}
	value := mustPublicHostArray(t, metadata.Bounds, govba.Long(0))
	beforeValue := value.Clone()
	beforeMetadata := metadata.Clone()
	if err := metadata.ValidateValue(value); err != nil {
		t.Fatal(err)
	}
	beforeBounds, _ := beforeValue.ArrayBounds()
	afterBounds, _ := value.ArrayBounds()
	beforeElements, _ := beforeValue.Elements()
	afterElements, _ := value.Elements()
	if len(beforeBounds) != len(afterBounds) || len(beforeElements) != len(afterElements) {
		t.Fatal("ValidateValue changed array shape")
	}
	for i := range beforeBounds {
		if beforeBounds[i] != afterBounds[i] {
			t.Fatal("ValidateValue changed array bounds")
		}
	}
	for i := range beforeElements {
		beforeNumber, beforeErr := beforeElements[i].Int64()
		afterNumber, afterErr := afterElements[i].Int64()
		if beforeErr != nil || afterErr != nil || beforeNumber != afterNumber {
			t.Fatal("ValidateValue changed array contents")
		}
	}
	if len(metadata.Bounds) != len(beforeMetadata.Bounds) ||
		metadata.Bounds[0] != beforeMetadata.Bounds[0] ||
		metadata.ElementDefault.Kind() != beforeMetadata.ElementDefault.Kind() {
		t.Fatal("ValidateValue mutated the supplied metadata")
	}
}


type publicSessionArrayReference struct {
	value    govba.Value
	metadata govba.HostArrayArgumentMetadata
	reads    int
	writes   int
}

func (r *publicSessionArrayReference) Read() (govba.Value, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *publicSessionArrayReference) Write(value govba.Value) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *publicSessionArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

var _ govba.HostArrayArgumentReference = (*publicSessionArrayReference)(nil)

type publicSessionVersionedArrayReference struct {
 value govba.Value
 metadata govba.HostArrayArgumentMetadata
 version string
 reads int
 writes int
}
func (r *publicSessionVersionedArrayReference) Read() (govba.Value, error) { r.reads++; return r.value.Clone(), nil }
func (r *publicSessionVersionedArrayReference) Write(value govba.Value) error { r.writes++; r.value = value.Clone(); return nil }
func (r *publicSessionVersionedArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) { return r.metadata.Clone(), nil }
func (r *publicSessionVersionedArrayReference) ArgumentReferenceIdentity() string { return "public-session-versioned-array" }
func (r *publicSessionVersionedArrayReference) ArrayStorageIdentity() string { return "public-session-versioned-array" }
func (r *publicSessionVersionedArrayReference) ReadArrayWithMetadataAndVersion() (govba.Value, govba.HostArrayArgumentMetadata, string, error) { r.reads++; return r.value.Clone(), r.metadata.Clone(), r.version, nil }
func (r *publicSessionVersionedArrayReference) CompareAndWriteArray(expected string, value govba.Value, metadata govba.HostArrayArgumentMetadata) (string, error) {
 if expected != r.version { return r.version, govba.ErrHostArrayVersionConflict }
 if err := metadata.ValidateValue(value); err != nil { return r.version, err }
 r.value = value.Clone(); r.metadata = metadata.Clone(); r.version = "v2"; r.writes++; return r.version, nil
}
var _ govba.VersionedHostArrayArgumentReference = (*publicSessionVersionedArrayReference)(nil)

type publicSessionConflictingArrayReference struct {
	publicSessionVersionedArrayReference
	conflictOnce bool
}

func (r *publicSessionConflictingArrayReference) CompareAndWriteArray(expected string, value govba.Value, metadata govba.HostArrayArgumentMetadata) (string, error) {
	if r.conflictOnce {
		r.conflictOnce = false
		// Simulate a concurrent Host writer winning after the VBA snapshot.
		concurrent, err := govba.ArrayWithBounds([]govba.ArrayBound{{Lower: -2, Upper: 0}}, govba.Long(0))
		if err != nil {
			return r.version, err
		}
		for index, number := range map[int64]int32{-2: 101, -1: 202, 0: 303} {
			if err := concurrent.SetArrayAt([]int64{index}, govba.Long(number)); err != nil {
				return r.version, err
			}
		}
		r.value = concurrent
		r.metadata = govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: []govba.ArrayBound{{Lower: -2, Upper: 0}},
		}
		r.version = "v2"
		return r.version, govba.ErrHostArrayVersionConflict
	}
	return r.publicSessionVersionedArrayReference.CompareAndWriteArray(expected, value, metadata)
}

var _ govba.VersionedHostArrayArgumentReference = (*publicSessionConflictingArrayReference)(nil)



// This exercises the exported Session entry point, not just the internal
// array evaluator: declaration metadata, array value, VBA mutation and
// Host write-back must all describe the same allocated array.
func TestExternalSessionByRefArrayMutationWritesBackValueAndMetadataShape(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: -1, Upper: 1}}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create Host array: %v", err)
	}
	if err := value.SetArrayAt([]int64{-1}, govba.Long(4)); err != nil {
		t.Fatalf("set first element: %v", err)
	}
	if err := value.SetArrayAt([]int64{0}, govba.Long(8)); err != nil {
		t.Fatalf("set second element: %v", err)
	}
	if err := value.SetArrayAt([]int64{1}, govba.Long(12)); err != nil {
		t.Fatalf("set third element: %v", err)
	}
	reference := &publicSessionArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
	}

	session := govba.NewSession()
	source := `Public Sub UpdateValues(ByRef values() As Long)
    values(-1) = values(-1) + 10
    values(0) = values(0) + 20
    values(1) = values(1) + 30
End Sub`
	if err := session.RegisterModule("PublicArrayByRef", source); err != nil {
		t.Fatalf("register array procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicArrayByRef", "UpdateValues",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public array ByRef procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host Read/Write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read written array bounds: %v", err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("written array bounds = %#v, want %#v", gotBounds, bounds)
	}
	for index, want := range map[int64]int64{-1: 14, 0: 28, 1: 42} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read written element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("written element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// An unallocated dynamic Host array must remain a valid ByRef argument. VBA
// may allocate it with ReDim during the call; the public Session bridge must
// publish the new allocation and preserve its non-zero lower bound.
func TestExternalSessionByRefUnallocatedArrayReDimWritesBackAllocation(t *testing.T) {
	reference := &publicSessionArrayReference{
		value: govba.UnallocatedArrayWithDefault(govba.Long(0)),
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
		},
	}
	session := govba.NewSession()
	source := `Public Sub AllocateValues(ByRef values() As Long)
    ReDim values(2 To 3)
    values(2) = 21
    values(3) = 34
End Sub`
	if err := session.RegisterModule("PublicArrayReDim", source); err != nil {
		t.Fatalf("register ReDim procedure: %v", err)
	}
	_, _, err := session.InvokePublicProcedureWithHostArguments(
		"PublicArrayReDim", "AllocateValues",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public ReDim procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host Read/Write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if !reference.value.IsArrayAllocated() {
		t.Fatal("Host array remained unallocated after VBA ReDim")
	}
	bounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read ReDim bounds: %v", err)
	}
	wantBounds := []govba.ArrayBound{{Lower: 2, Upper: 3}}
	if len(bounds) != len(wantBounds) || bounds[0] != wantBounds[0] {
		t.Fatalf("ReDim bounds = %#v, want %#v", bounds, wantBounds)
	}
	for index, want := range map[int64]int64{2: 21, 3: 34} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read ReDim element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("ReDim element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// Public Session coverage for rank-two arrays ensures ByRef mutation does not
// flatten dimensions or lose either dimension's lower/upper bounds.
func TestExternalSessionByRefMultidimensionalArrayMutationPreservesShape(t *testing.T) {
	bounds := []govba.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
	}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create rank-two Host array: %v", err)
	}
	initial := []struct {
		indices []int64
		value   int32
	}{
		{[]int64{-1, 2}, 5},
		{[]int64{-1, 3}, 7},
		{[]int64{0, 2}, 11},
		{[]int64{0, 3}, 13},
	}
	for _, item := range initial {
		if err := value.SetArrayAt(item.indices, govba.Long(item.value)); err != nil {
			t.Fatalf("set element %v: %v", item.indices, err)
		}
	}
	reference := &publicSessionArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
	}
	session := govba.NewSession()
	source := `Public Sub UpdateMatrix(ByRef values() As Long)
    values(-1, 2) = values(-1, 2) + 100
    values(-1, 3) = values(-1, 3) + 200
    values(0, 2) = values(0, 2) + 300
    values(0, 3) = values(0, 3) + 400
End Sub`
	if err := session.RegisterModule("PublicMatrixByRef", source); err != nil {
		t.Fatalf("register rank-two procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicMatrixByRef", "UpdateMatrix",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke rank-two ByRef procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host Read/Write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read rank-two written bounds: %v", err)
	}
	if len(gotBounds) != len(bounds) {
		t.Fatalf("written rank = %d, want %d", len(gotBounds), len(bounds))
	}
	for dimension := range bounds {
		if gotBounds[dimension] != bounds[dimension] {
			t.Fatalf("dimension %d bounds = %#v, want %#v", dimension, gotBounds[dimension], bounds[dimension])
		}
	}
	want := []int64{105, 207, 311, 413}
	for i, item := range initial {
		got, err := reference.value.ArrayAt(item.indices)
		if err != nil {
			t.Fatalf("read written element %v: %v", item.indices, err)
		}
		if number, err := got.Int64(); err != nil || number != want[i] {
			t.Fatalf("written element %v = %d, err=%v; want %d", item.indices, number, err, want[i])
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// ReDim Preserve through the exported Session API must publish both the
// resized value and matching Host metadata while retaining existing elements.
func TestExternalSessionByRefReDimPreserveWritesBackExpandedBoundsAndValues(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: -2, Upper: 0}}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create initial Host array: %v", err)
	}
	for index, number := range map[int64]int32{-2: 17, -1: 23, 0: 31} {
		if err := value.SetArrayAt([]int64{index}, govba.Long(number)); err != nil {
			t.Fatalf("initialize element %d: %v", index, err)
		}
	}
	reference := &publicSessionVersionedArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
		version: "v1",
	}
	session := govba.NewSession()
	source := `Public Sub GrowValues(ByRef values() As Long)
    ReDim Preserve values(-2 To 2)
    values(2) = 47
End Sub`
	if err := session.RegisterModule("PublicArrayPreserve", source); err != nil {
		t.Fatalf("register Preserve procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicArrayPreserve", "GrowValues",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public ReDim Preserve procedure: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host snapshot/compare-write calls = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if reference.version != "v2" {
		t.Fatalf("Host array version = %q, want v2", reference.version)
	}
	wantBounds := []govba.ArrayBound{{Lower: -2, Upper: 2}}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read written Preserve bounds: %v", err)
	}
	if len(gotBounds) != len(wantBounds) || gotBounds[0] != wantBounds[0] {
		t.Fatalf("written bounds = %#v, want %#v", gotBounds, wantBounds)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != wantBounds[0] {
		t.Fatalf("Host metadata bounds = %#v, want %#v", reference.metadata.Bounds, wantBounds)
	}
	for index, want := range map[int64]int64{-2: 17, -1: 23, 0: 31, 1: 0, 2: 47} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read preserved element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("preserved element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// A stale version must reject the entire VBA array write-back. The competing
// Host update remains intact; GoVBA must not fall back to an unconditional Write.
func TestExternalSessionByRefReDimPreserveVersionConflictDoesNotOverwriteConcurrentArray(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: -2, Upper: 0}}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create initial array: %v", err)
	}
	for index, number := range map[int64]int32{-2: 17, -1: 23, 0: 31} {
		if err := value.SetArrayAt([]int64{index}, govba.Long(number)); err != nil {
			t.Fatalf("initialize element %d: %v", index, err)
		}
	}
	reference := &publicSessionConflictingArrayReference{
		publicSessionVersionedArrayReference: publicSessionVersionedArrayReference{
			value: value,
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: bounds,
			},
			version: "v1",
		},
		conflictOnce: true,
	}
	session := govba.NewSession()
	source := `Public Sub CompetingResize(ByRef values() As Long)
    ReDim Preserve values(-2 To 2)
    values(-2) = 999
    values(2) = 47
End Sub`
	if err := session.RegisterModule("PublicArrayConflict", source); err != nil {
		t.Fatalf("register conflict procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicArrayConflict", "CompetingResize",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, govba.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want ErrHostArrayVersionConflict", err)
	}
	if reference.reads != 1 {
		t.Fatalf("atomic Host snapshots = %d, want 1", reference.reads)
	}
	if reference.writes != 0 {
		t.Fatalf("unconditional Host writes = %d, want 0", reference.writes)
	}
	if reference.version != "v2" {
		t.Fatalf("Host version = %q, want concurrent version v2", reference.version)
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read concurrent bounds: %v", err)
	}
	if len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("concurrent bounds overwritten: %#v, want %#v", gotBounds, bounds)
	}
	for index, want := range map[int64]int64{-2: 101, -1: 202, 0: 303} {
		got, err := reference.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read concurrent element %d: %v", index, err)
		}
		if number, err := got.Int64(); err != nil || number != want {
			t.Fatalf("concurrent element %d = %d, err=%v; want %d", index, number, err, want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// Public Session multidimensional Preserve must retain every dimension's
// lower bound and existing cells while extending only the final dimension.
func TestExternalSessionByRefMultidimensionalReDimPreserveExtendsLastDimension(t *testing.T) {
	bounds := []govba.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 2},
	}
	value, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatalf("create rank-two Host array: %v", err)
	}
	for _, item := range []struct {
		indices []int64
		value int32
	}{
		{[]int64{-1, 2}, 12},
		{[]int64{0, 2}, 34},
	} {
		if err := value.SetArrayAt(item.indices, govba.Long(item.value)); err != nil {
			t.Fatalf("initialize element %v: %v", item.indices, err)
		}
	}
	reference := &publicSessionVersionedArrayReference{
		value: value,
		metadata: govba.HostArrayArgumentMetadata{
			ElementDefault: govba.Long(0),
			Bounds: bounds,
		},
		version: "v1",
	}
	session := govba.NewSession()
	source := `Public Sub GrowMatrix(ByRef values() As Long)
    ReDim Preserve values(-1 To 0, 2 To 3)
    values(-1, 3) = 56
    values(0, 3) = 78
End Sub`
	if err := session.RegisterModule("PublicMatrixPreserve", source); err != nil {
		t.Fatalf("register matrix Preserve procedure: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArguments(
		"PublicMatrixPreserve", "GrowMatrix",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke public multidimensional Preserve: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 || reference.version != "v2" {
		t.Fatalf("Host snapshot/commit/version = %d/%d/%q, want 1/1/v2", reference.reads, reference.writes, reference.version)
	}
	wantBounds := []govba.ArrayBound{
		{Lower: -1, Upper: 0},
		{Lower: 2, Upper: 3},
	}
	gotBounds, err := reference.value.ArrayBounds()
	if err != nil {
		t.Fatalf("read matrix bounds: %v", err)
	}
	if len(gotBounds) != len(wantBounds) {
		t.Fatalf("matrix rank = %d, want %d", len(gotBounds), len(wantBounds))
	}
	for dimension := range wantBounds {
		if gotBounds[dimension] != wantBounds[dimension] {
			t.Fatalf("dimension %d bounds = %#v, want %#v", dimension, gotBounds[dimension], wantBounds[dimension])
		}
	}
	if len(reference.metadata.Bounds) != len(wantBounds) {
		t.Fatalf("metadata rank = %d, want %d", len(reference.metadata.Bounds), len(wantBounds))
	}
	for dimension := range wantBounds {
		if reference.metadata.Bounds[dimension] != wantBounds[dimension] {
			t.Fatalf("metadata dimension %d = %#v, want %#v", dimension, reference.metadata.Bounds[dimension], wantBounds[dimension])
		}
	}
	for _, item := range []struct {
		indices []int64
		want int64
	}{
		{[]int64{-1, 2}, 12},
		{[]int64{0, 2}, 34},
		{[]int64{-1, 3}, 56},
		{[]int64{0, 3}, 78},
	} {
		got, err := reference.value.ArrayAt(item.indices)
		if err != nil {
			t.Fatalf("read matrix element %v: %v", item.indices, err)
		}
		if number, err := got.Int64(); err != nil || number != item.want {
			t.Fatalf("matrix element %v = %d, err=%v; want %d", item.indices, number, err, item.want)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatalf("close Session: %v", err)
	}
}


// ---- Consolidated from host_array_argument_lease_panic_test.go ----
import (
	"context"
	"errors"
	"reflect"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

type metadataPanicArrayReference struct {
	value   govba.Value
	panic   error
	events  []string
	held    int
	writes  int
}

func (r *metadataPanicArrayReference) Read() (govba.Value, error) {
	r.events = append(r.events, "read")
	return r.value.Clone(), nil
}

func (r *metadataPanicArrayReference) Write(value govba.Value) error {
	r.events = append(r.events, "write")
	if r.held != 1 {
		return errors.New("array write without lease")
	}
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *metadataPanicArrayReference) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
	r.events = append(r.events, "metadata")
	panic(r.panic)
}

func (r *metadataPanicArrayReference) ArgumentReferenceIdentity() string {
	return "metadata-panic-array"
}

func (r *metadataPanicArrayReference) ArrayStorageIdentity() string {
	return "metadata-panic-array"
}

func (r *metadataPanicArrayReference) AcquireArgumentLease() (func() error, error) {
	r.events = append(r.events, "acquire")
	r.held++
	return func() error {
		r.events = append(r.events, "release")
		r.held--
		return nil
	}, nil
}

var _ govba.HostArrayArgumentReference = (*metadataPanicArrayReference)(nil)
var _ govba.HostArrayArgumentReferenceIdentity = (*metadataPanicArrayReference)(nil)
var _ govba.HostArgumentLease = (*metadataPanicArrayReference)(nil)

func TestExternalSessionReleasesArrayLeaseWhenMetadataCallbackPanics(t *testing.T) {
	value, err := govba.ArrayWithBounds([]govba.ArrayBound{{Lower: 0, Upper: 0}}, govba.Long(7))
	if err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("Host array metadata panic")
	reference := &metadataPanicArrayReference{value: value, panic: panicCause}

	session := govba.NewSession()
	source := `Public Sub Touch(ByRef values() As Long)
    values(0) = values(0) + 1
End Sub`
	if err := session.RegisterModule("MetadataPanicLease", source); err != nil {
		t.Fatalf("register module: %v", err)
	}

	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(
		context.Background(),
		"MetadataPanicLease",
		"Touch",
		[]govba.HostProcedureArgument{{Value: govba.Empty(), Reference: reference}},
	)
	if !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want original metadata panic cause", err)
	}
	var capabilityPanic *govba.HostArgumentCapabilityPanicError
	if !errors.As(err, &capabilityPanic) {
		t.Fatalf("invocation error type = %T, want *HostArgumentCapabilityPanicError", err)
	}
	if capabilityPanic.Capability != "array metadata" {
		t.Fatalf("panic capability = %q, want array metadata", capabilityPanic.Capability)
	}
	wantEvents := []string{"acquire", "metadata", "release"}
	if !reflect.DeepEqual(reference.events, wantEvents) {
		t.Fatalf("Host callback order = %#v, want %#v", reference.events, wantEvents)
	}
	if reference.held != 0 {
		t.Fatalf("remaining Host leases = %d, want 0", reference.held)
	}
	if reference.writes != 0 {
		t.Fatalf("Host writes = %d, want 0", reference.writes)
	}
}


// ---- Consolidated from host_array_argument_metadata_test.go ----
import (
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestHostArrayArgumentMetadataValidate(t *testing.T) {
	tests := []struct {
		name    string
		metadata govba.HostArrayArgumentMetadata
		wantErr bool
	}{
		{
			name: "allocated dynamic array",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: -2, Upper: 4}},
			},
		},
		{
			name: "unallocated dynamic array",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
			},
		},
		{
			name: "fixed array without bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Fixed: true,
			},
			wantErr: true,
		},
		{
			name: "invalid inclusive bounds",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Long(0),
				Bounds: []govba.ArrayBound{{Lower: 3, Upper: 2}},
			},
			wantErr: true,
		},
		{
			name: "object identity without type name",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Nothing(),
				ObjectTypeIdentity: "project.range",
			},
			wantErr: true,
		},
		{
			name: "object type without declaration identity",
			metadata: govba.HostArrayArgumentMetadata{
				ElementDefault: govba.Nothing(),
				ObjectTypeName: "Range",
			},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.metadata.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestHostArrayArgumentMetadataCloneOwnsBounds(t *testing.T) {
	metadata := govba.HostArrayArgumentMetadata{
		ElementDefault: govba.Long(0),
		Bounds: []govba.ArrayBound{{Lower: -1, Upper: 3}},
	}
	cloned := metadata.Clone()
	cloned.Bounds[0].Lower = 100
	if metadata.Bounds[0].Lower != -1 {
		t.Fatalf("mutating cloned metadata changed source lower bound to %d", metadata.Bounds[0].Lower)
	}
}
