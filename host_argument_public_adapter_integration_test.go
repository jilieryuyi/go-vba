package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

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
