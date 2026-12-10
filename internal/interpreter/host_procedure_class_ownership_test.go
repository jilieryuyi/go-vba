package interpreter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// This test uses a real classInstance rather than a synthetic
// ObjectReferenceOwner. A Host ByRef stage owns two snapshots (original and
// current); both must pin the source Context until invocation cleanup drains
// them. Releasing the caller's original Variant must not dispose the object
// while either staged snapshot remains alive.
func TestHostProcedureStagePinsRealClassInstanceUntilCleanup(t *testing.T) {
	source := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "HostByRefPinnedClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mValue",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Value = mValue"),
			},
		},
	}
	if err := source.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := source.Evaluate(parseExpressionForContext("New HostByRefPinnedClass"))
	if err != nil {
		t.Fatalf("construct class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read class object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("object type = %T, want *classInstance", object)
	}

	hostContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	writer := &variable{name: "hostByRefWriter"}
	busySibling := &variable{name: "hostByRefBusySibling"}
	stage := &hostProcedureStage{cells: []*variable{writer, busySibling}}
	if err := stage.initializeOwned(hostContext, value); err != nil {
		t.Fatalf("initialize Host ByRef stage: %v", err)
	}

	secondValue, err := source.Evaluate(parseExpressionForContext("New HostByRefPinnedClass"))
	if err != nil {
		t.Fatalf("construct replacement class: %v", err)
	}
	secondObject, err := secondValue.Object()
	if err != nil {
		t.Fatalf("read replacement class object: %v", err)
	}
	secondInstance, ok := secondObject.(*classInstance)
	if !ok {
		t.Fatalf("replacement object type = %T, want *classInstance", secondObject)
	}

	// A busy alias sibling rejects publication. The candidate's temporary
	// Host lease must be released while the original stage remains unchanged.
	busySibling.accessMu.Lock()
	rejectedErr := stage.assignAndPublish(writer, secondValue)
	busySibling.accessMu.Unlock()
	if !errors.Is(rejectedErr, ErrVariableBusy) {
		t.Fatalf("replace with busy alias sibling = %v, want ErrVariableBusy", rejectedErr)
	}
	secondInstance.referenceMu.Lock()
	referencesAfterRejectedCandidate := secondInstance.references
	secondInstance.referenceMu.Unlock()
	if referencesAfterRejectedCandidate != 1 {
		t.Fatalf("replacement references after rejected publication = %d, want caller-only reference (1)", referencesAfterRejectedCandidate)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 2 {
		t.Fatalf("foreign owners/references after rejected publication = %d/%d, want 1/2", owners, references)
	}
	if err := stage.assignAndPublish(writer, secondValue); err != nil {
		t.Fatalf("replace staged Class instance after retry: %v", err)
	}
	instance.referenceMu.Lock()
	firstReferences := instance.references
	instance.referenceMu.Unlock()
	secondInstance.referenceMu.Lock()
	secondReferences := secondInstance.references
	secondInstance.referenceMu.Unlock()
	if firstReferences != 3 || secondReferences != 2 {
		t.Fatalf("references after replacement = old:%d new:%d, want old caller+two retained snapshots (3), new caller+current snapshot (2)", firstReferences, secondReferences)
	}
	if instance.disposed || secondInstance.disposed {
		t.Fatal("a Class instance was disposed during Host ByRef replacement")
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 1 || references != 3 {
		t.Fatalf("foreign owners/references after replacement = %d/%d, want 1/3", owners, references)
	}

	if err := source.ReleaseObject(value); err != nil {
		t.Fatalf("release caller's original object reference: %v", err)
	}
	if err := source.ReleaseObject(secondValue); err != nil {
		t.Fatalf("release caller's replacement object reference: %v", err)
	}
	instance.referenceMu.Lock()
	firstReferences = instance.references
	instance.referenceMu.Unlock()
	secondInstance.referenceMu.Lock()
	secondReferences = secondInstance.references
	secondInstance.referenceMu.Unlock()
	if firstReferences != 2 || secondReferences != 1 {
		t.Fatalf("references after caller releases = old:%d new:%d, want old:2 new:1", firstReferences, secondReferences)
	}

	closeErr := source.Close()
	var foreignOwnerErr *ForeignClassOwnerReferencesError
	if !errors.As(closeErr, &foreignOwnerErr) {
		t.Fatalf("source Context.Close error = %v, want ForeignClassOwnerReferencesError", closeErr)
	}
	if instance.disposed || secondInstance.disposed {
		t.Fatal("source Context disposed a Class instance while Host ByRef leases remained")
	}

	if err := stage.closeOwned(hostContext); err != nil {
		t.Fatalf("release Host ByRef stage snapshots: %v", err)
	}
	if closed, outstanding := stage.owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("stage owner status after cleanup = closed:%t outstanding:%d, want closed: true, outstanding: 0", closed, outstanding)
	}
	if owners, references := source.foreignClassOwnerCounts(); owners != 0 || references != 0 {
		t.Fatalf("foreign owner counts after stage cleanup = %d/%d, want 0/0", owners, references)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("retry source Context.Close after Host cleanup: %v", err)
	}
	if !instance.disposed || !secondInstance.disposed {
		t.Fatalf("Class disposal after final Host lease release = old:%t new:%t, want both disposed", instance.disposed, secondInstance.disposed)
	}
}


// classHostArgumentReference models Host-owned object storage. Its owner token
// deliberately outlives one VBA invocation: a successful Host Write must keep
// the committed Class instance alive after the invocation stage is drained.
type classHostArgumentReference struct {
	value    runtime.Variant
	owner    *runtime.ObjectReferenceOwnerToken
	identity string
}

func newClassHostArgumentReference(value runtime.Variant, identity string) (*classHostArgumentReference, error) {
	owner := runtime.NewObjectReferenceOwnerToken()
	owned, err := runtime.CloneOwnedObjectReferencesFor(value, owner)
	if err != nil {
		owner.CloseAdmission()
		return nil, err
	}
	return &classHostArgumentReference{value: owned, owner: owner, identity: identity}, nil
}

func (r *classHostArgumentReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *classHostArgumentReference) Write(value runtime.Variant) error {
	next, err := runtime.CloneOwnedObjectReferencesFor(value, r.owner)
	if err != nil {
		return err
	}
	if err := runtime.CloseOwnedObjectReferences(r.value); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return err
	}
	r.value = next
	return nil
}

func (r *classHostArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *classHostArgumentReference) Close() error {
	if r == nil || r.owner == nil {
		return nil
	}
	r.owner.CloseAdmission()
	if err := runtime.CloseOwnedObjectReferences(r.value); err != nil {
		return err
	}
	r.value = runtime.Empty()
	if closed, outstanding := r.owner.Status(); !closed || outstanding != 0 {
		return fmt.Errorf("Host object owner status after close = closed:%t outstanding:%d", closed, outstanding)
	}
	return nil
}

func TestInvokePublicProcedureWithHostArgumentsRetainsCommittedClassValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"HostClassBefore", "HostClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassCommit",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{
					Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set item = New HostClassAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Host procedure module: %v", err)
	}

	initial, err := ctx.Evaluate(parseExpressionForContext("New HostClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class object: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	hostReference, err := newClassHostArgumentReference(initial, "workbook:sheet1:A1")
	if err != nil {
		t.Fatalf("initialize Host object storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release caller's initial Class reference: %v", err)
	}

	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostClassCommit",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: hostReference}},
	)
	if err != nil {
		t.Fatalf("invoke Host ByRef Class replacement: %v", err)
	}

	committedObject, err := hostReference.value.Object()
	if err != nil {
		t.Fatalf("read committed Host object: %v", err)
	}
	committedInstance, ok := committedObject.(*classInstance)
	if !ok {
		t.Fatalf("committed Host object type = %T, want *classInstance", committedObject)
	}
	if committedInstance.className() != "HostClassAfter" {
		t.Fatalf("committed Host class = %q, want HostClassAfter", committedInstance.className())
	}
	if !initialInstance.disposed {
		t.Fatal("replaced initial Class remains alive after Host committed the replacement and invocation cleanup")
	}
	if closed, outstanding := hostReference.owner.Status(); closed || outstanding != 1 {
		t.Fatalf("Host storage owner after invocation = closed:%t outstanding:%d, want false/1", closed, outstanding)
	}

	// The invocation stage has already been cleaned up. The remaining owner
	// lease belongs to the Host adapter and must keep the committed object alive.
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while Host storage retained the committed Class")
	}
	if committedInstance.disposed {
		t.Fatal("committed Class was disposed while Host storage still owned it")
	}
	if err := hostReference.Close(); err != nil {
		t.Fatalf("release Host-owned committed Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after Host storage release: %v", err)
	}
	if !committedInstance.disposed {
		t.Fatal("committed Class was not disposed after Host storage released its final lease")
	}
}


// classHostTransactionCoordinator is a minimal transactional Host adapter.
// It keeps staged object references in transaction-local ownership and only
// transfers them into persistent storage after Commit.
type classHostTransactionCoordinator struct {
	storage       *classHostArgumentReference
	beginCalls    int
	beginErr      error
	beginRetainsStorage bool
	commitCalls   int
	rollbackCalls int
	closeCalls    int
	stageErr      error
	stagePanic    any
	commitErr     error
	commitPanic   any
	commitPanicBeforePublication bool
	commitPublishesBeforeError bool
	rollbackErr   error
	rollbackPanic any
	closePanics   []any
	closeErrors   []error
	stagedClass   *classInstance
}

func (c *classHostTransactionCoordinator) Identity() string {
	return "class-host-transaction-coordinator"
}

func (c *classHostTransactionCoordinator) Begin(_ context.Context, _ string, _ []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.beginCalls++
	tx := &classHostTransaction{coordinator: c, owner: runtime.NewObjectReferenceOwnerToken()}
	if c.beginRetainsStorage {
		value, err := c.storage.Read()
		if err != nil {
			return tx, err
		}
		object, err := value.Object()
		if err == nil {
			tx.coordinator.stagedClass, _ = object.(*classInstance)
		}
		tx.staged, err = runtime.CloneOwnedObjectReferencesFor(value, tx.owner)
		if err != nil {
			return tx, err
		}
		tx.hasStaged = true
	}
	return tx, c.beginErr
}

type classHostTransaction struct {
	coordinator *classHostTransactionCoordinator
	owner       *runtime.ObjectReferenceOwnerToken
	staged      runtime.Variant
	hasStaged   bool
	committed   bool
	closeIndex  int
}

func (tx *classHostTransaction) Read(_ context.Context, _ runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return tx.coordinator.storage.Read()
}

func (tx *classHostTransaction) Stage(_ context.Context, _ runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	if object, objectErr := value.Object(); objectErr == nil {
		if instance, ok := object.(*classInstance); ok {
			tx.coordinator.stagedClass = instance
		}
	}
	next, err := runtime.CloneOwnedObjectReferencesFor(value, tx.owner)
	if err != nil {
		return err
	}
	if tx.hasStaged {
		if err := runtime.CloseOwnedObjectReferences(tx.staged); err != nil {
			_ = runtime.CloseOwnedObjectReferences(next)
			return err
		}
	}
	tx.staged, tx.hasStaged = next, true
	if tx.coordinator.stagePanic != nil {
		panic(tx.coordinator.stagePanic)
	}
	return tx.coordinator.stageErr
}

func (tx *classHostTransaction) Commit(context.Context) error {
	if !tx.hasStaged {
		return errors.New("transaction has no staged Class value")
	}
	tx.coordinator.commitCalls++
	if tx.coordinator.commitErr != nil && !tx.coordinator.commitPublishesBeforeError {
		return tx.coordinator.commitErr
	}
	if tx.coordinator.commitPanicBeforePublication {
		panic(tx.coordinator.commitPanic)
	}
	if err := tx.coordinator.storage.Write(tx.staged); err != nil {
		return err
	}
	tx.committed = true
	if tx.coordinator.commitPanic != nil {
		panic(tx.coordinator.commitPanic)
	}
	return tx.coordinator.commitErr
}

func (tx *classHostTransaction) Rollback(context.Context) error {
	tx.coordinator.rollbackCalls++
	if tx.coordinator.rollbackPanic != nil {
		panic(tx.coordinator.rollbackPanic)
	}
	if tx.coordinator.rollbackErr != nil {
		return tx.coordinator.rollbackErr
	}
	if tx.hasStaged {
		if err := runtime.CloseOwnedObjectReferences(tx.staged); err != nil {
			return err
		}
		tx.staged, tx.hasStaged = runtime.Empty(), false
	}
	return nil
}

func (tx *classHostTransaction) Close() error {
	tx.coordinator.closeCalls++
	tx.owner.CloseAdmission()
	if tx.closeIndex < len(tx.coordinator.closePanics) {
		panicValue := tx.coordinator.closePanics[tx.closeIndex]
		tx.closeIndex++
		if panicValue != nil {
			panic(panicValue)
		}
	}
	if tx.closeIndex < len(tx.coordinator.closeErrors) {
		err := tx.coordinator.closeErrors[tx.closeIndex]
		tx.closeIndex++
		if err != nil {
			return err
		}
	}
	if tx.hasStaged {
		if err := runtime.CloseOwnedObjectReferences(tx.staged); err != nil {
			return err
		}
		tx.staged, tx.hasStaged = runtime.Empty(), false
	}
	if closed, outstanding := tx.owner.Status(); !closed || outstanding != 0 {
		return fmt.Errorf("transaction owner after Close = closed:%t outstanding:%d", closed, outstanding)
	}
	return nil
}

type classHostTransactionalReference struct {
	storage     *classHostArgumentReference
	coordinator *classHostTransactionCoordinator
	location    runtime.HostArgumentTransactionLocation
}

func (r *classHostTransactionalReference) Read() (runtime.Variant, error) {
	return r.storage.Read()
}

func (r *classHostTransactionalReference) Write(value runtime.Variant) error {
	return r.storage.Write(value)
}

func (r *classHostTransactionalReference) ArgumentReferenceIdentity() string {
	return r.location.Identity
}

func (r *classHostTransactionalReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: r.coordinator.Identity(),
		DomainIdentity: "workbook-transaction-domain",
		Location: r.location,
	}, nil
}

func TestInvokePublicProcedureWithHostTransactionCommitsClassOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"TxClassBefore", "TxClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransaction",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New TxClassAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register transaction module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New TxClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:B2")
	if err != nil {
		t.Fatalf("initialize transactional Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:B2", Handle: "opaque:B2"},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransaction",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("invoke transactional Class replacement: %v", err)
	}
	object, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read committed transactional Host value: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.className() != "TxClassAfter" {
		t.Fatalf("committed transactional object = %T (%v), want TxClassAfter", object, ok)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if closed, outstanding := storage.owner.Status(); closed || outstanding != 1 {
		t.Fatalf("persistent Host owner after transaction = closed:%t outstanding:%d, want false/1", closed, outstanding)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while transactionally committed Host storage retained a Class")
	}
	if instance.disposed {
		t.Fatal("transactionally committed Class was disposed after transaction Close")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release transactionally committed Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after transaction storage release: %v", err)
	}
	if !instance.disposed {
		t.Fatal("transactionally committed Class was not disposed after Host storage release")
	}
}


func TestInvokePublicProcedureWithHostTransactionRollsBackClassReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"RollbackClassBefore", "RollbackClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransactionRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New RollbackClassAfter\nNoSuchProcedure"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register rollback module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New RollbackClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:C3")
	if err != nil {
		t.Fatalf("initialize rollback Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:C3", Handle: "opaque:C3"},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransactionRollback",
		"ReplaceThenFail",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation unexpectedly succeeded after unknown procedure call")
	}
	object, readErr := storage.value.Object()
	if readErr != nil {
		t.Fatalf("read Host value after rollback: %v", readErr)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.className() != "RollbackClassBefore" {
		t.Fatalf("Host value after rollback = %T (%v), want original RollbackClassBefore", object, ok)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if closed, outstanding := storage.owner.Status(); closed || outstanding != 1 {
		t.Fatalf("persistent Host owner after rollback = closed:%t outstanding:%d, want false/1", closed, outstanding)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while original Host storage still retained its Class")
	}
	if instance.disposed {
		t.Fatal("original Host Class was disposed during rollback")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release original Host Class after rollback: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after rollback storage release: %v", err)
	}
	if !instance.disposed {
		t.Fatal("original Host Class was not disposed after storage release")
	}
}


// A failed Stage may have partially retained an object before returning an
// error. If Rollback and the first Close both fail, the transaction cleanup
// callback must keep that lease alive until EvaluationContext.Close retries it.
func TestHostTransactionRetainsRealClassUntilFailedCleanupRetry(t *testing.T) {
	stageFailure := errors.New("adapter Stage failed after retaining candidate")
	rollbackFailure := errors.New("adapter Rollback could not discard staged Class")
	closeFailure := errors.New("adapter Close could not release transaction")
	closeFailureAgain := errors.New("adapter Close still cannot release transaction")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"RetryClassBefore", "RetryClassAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransactionCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New RetryClassAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register cleanup retry module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New RetryClassBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:D4")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:     storage,
		stageErr:    stageFailure,
		rollbackErr: rollbackFailure,
		closeErrors: []error{closeFailure, closeFailureAgain, nil},
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:D4", Handle: "opaque:D4"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransactionCleanupRetry",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	for _, cause := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(invokeErr, cause) {
			t.Fatalf("invocation error %v does not preserve cause %v", invokeErr, cause)
		}
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil {
		t.Fatal("transaction did not capture the staged real Class instance")
	}
	if stagedInstance.className() != "RetryClassAfter" {
		t.Fatalf("staged Class = %q, want RetryClassAfter", stagedInstance.className())
	}
	// CloseAdmission has been called, but the staged object lease remains
	// outstanding until the retained cleanup callback succeeds.
	if stagedInstance.disposed {
		t.Fatal("staged Class disposed before the retained cleanup retry")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}

	if err := storage.Close(); err != nil {
		t.Fatalf("release original Host storage: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Host Class was not released after persistent storage closed")
	}
	if err := ctx.Close(); !errors.Is(err, closeFailureAgain) {
		t.Fatalf("first Context.Close retry error = %v, want second Close failure", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("transaction Close calls after first Context retry = %d, want 2", coordinator.closeCalls)
	}
	if stagedInstance.disposed {
		t.Fatal("staged Class was disposed while second Close retry was still pending")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close retry: %v", err)
	}
	if coordinator.closeCalls != 3 {
		t.Fatalf("transaction Close calls after second Context retry = %d, want 3", coordinator.closeCalls)
	}
	if !stagedInstance.disposed {
		t.Fatal("staged Class was not disposed after successful second Close retry")
	}
	if !ctx.closed {
		t.Fatal("EvaluationContext did not finish closing after transaction cleanup retry")
	}
}


// A definitive Commit failure must not publish the replacement and must not
// be confused with a successful commit. The transaction Close still owns and
// releases its staged Class snapshot.
func TestHostTransactionDefinitiveCommitFailureReleasesStagedClass(t *testing.T) {
	commitFailure := errors.New("adapter rejected Class publication")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CommitFailBefore", "CommitFailAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassTransactionCommitFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New CommitFailAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Commit-failure module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CommitFailBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:E5")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:   storage,
		commitErr: commitFailure,
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:E5", Handle: "opaque:E5"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassTransactionCommitFailure",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, commitFailure) {
		t.Fatalf("invocation error = %v, want definitive Commit failure", invokeErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after failed Commit: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "CommitFailBefore" {
		t.Fatalf("Host Class after failed Commit = %T, want original CommitFailBefore", hostObject)
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil || stagedInstance.className() != "CommitFailAfter" {
		t.Fatalf("staged Class after failed Commit = %v, want CommitFailAfter", stagedInstance)
	}
	if !stagedInstance.disposed {
		t.Fatal("staged Class was not released by successful transaction Close after definitive Commit failure")
	}
	if initialInstance.disposed {
		t.Fatal("original Host Class was disposed despite persistent storage retaining it")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release original Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after definitive Commit failure: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Host Class was not disposed after storage release")
	}
}


// An unknown Commit outcome may mean the Host published the new value before
// the transport failed. The interpreter must not Rollback or pretend the old
// value is authoritative; the Host's persistent owner must retain the new
// Class after transaction Close releases its staging lease.
func TestHostTransactionUnknownCommitOutcomeRetainsPublishedClass(t *testing.T) {
	transportFailure := errors.New("transport disconnected after Host publication")
	unknownCommit := errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, transportFailure)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"UnknownCommitBefore", "UnknownCommitAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassUnknownCommit",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New UnknownCommitAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register unknown-Commit module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New UnknownCommitBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:F6")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage: storage,
		commitErr: unknownCommit,
		commitPublishesBeforeError: true,
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:F6", Handle: "opaque:F6"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassUnknownCommit",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, runtime.ErrHostArgumentCommitOutcomeUnknown) || !errors.Is(invokeErr, transportFailure) {
		t.Fatalf("invocation error = %v, want unknown outcome and transport cause", invokeErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	object, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after unknown Commit: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok || instance.className() != "UnknownCommitAfter" {
		t.Fatalf("Host Class after unknown Commit = %T, want published UnknownCommitAfter", object)
	}
	if instance.disposed {
		t.Fatal("published Class was disposed when transaction staging owner closed")
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("Context.Close succeeded while Host storage still owned the published Class")
	}
	if instance.disposed {
		t.Fatal("published Class was disposed while persistent Host storage retained it")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after resolving unknown Commit ownership: %v", err)
	}
	if !instance.disposed {
		t.Fatal("published Class was not disposed after persistent Host storage released it")
	}
}


// Begin can fail after partially acquiring resources. A returned transaction
// handle must be closed even though VBA execution never starts; if that Close
// fails, the exact handle must survive in the Context cleanup registry.
func TestHostTransactionPartialBeginRetainsRealClassUntilCloseRetry(t *testing.T) {
	beginFailure := errors.New("adapter Begin failed after acquiring Class lease")
	closeFailure := errors.New("partial transaction Close failed")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "PartialBeginClass", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	module := &ast.Module{
		Name: "HostClassPartialBegin",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Noop",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("item = item"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register partial-Begin module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New PartialBeginClass"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	object, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", object)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:G7")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage: storage,
		beginErr: beginFailure,
		beginRetainsStorage: true,
		closeErrors: []error{closeFailure, nil},
	}
	reference := &classHostTransactionalReference{
		storage: storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:G7", Handle: "opaque:G7"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassPartialBegin",
		"Noop",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, beginFailure) || !errors.Is(invokeErr, closeFailure) {
		t.Fatalf("invocation error = %v, want partial Begin and Close failures", invokeErr)
	}
	if coordinator.stagedClass != initialInstance {
		t.Fatal("partial Begin did not retain the real Host Class instance")
	}
	if initialInstance.disposed {
		t.Fatal("Class was disposed while partial Begin cleanup remained pending")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("partial Begin lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host storage: %v", err)
	}
	if initialInstance.disposed {
		t.Fatal("Class was disposed before partial transaction cleanup retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retrying partial transaction cleanup: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("partial transaction Close calls after retry = %d, want 2", coordinator.closeCalls)
	}
	if !initialInstance.disposed {
		t.Fatal("Class was not disposed after partial transaction cleanup retry")
	}
}


// A panic after Stage has retained a real Class must be converted into an
// invocation error. The normal rollback path must still release the staged
// owner, while persistent Host storage remains untouched.
func TestHostTransactionStagePanicReleasesRetainedRealClass(t *testing.T) {
	stagePanic := errors.New("adapter Stage panicked after acquiring Class lease")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"StagePanicBefore", "StagePanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassStagePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New StagePanicAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Stage-panic module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New StagePanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:H8")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:    storage,
		stagePanic: stagePanic,
	}
	reference := &classHostTransactionalReference{
		storage:     storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:H8", Handle: "opaque:H8"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassStagePanic",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, stagePanic) {
		t.Fatalf("invocation error = %v, want Stage panic cause", invokeErr)
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil || stagedInstance.className() != "StagePanicAfter" {
		t.Fatalf("staged Class = %v, want StagePanicAfter", stagedInstance)
	}
	if !stagedInstance.disposed {
		t.Fatal("staged Class remained alive after successful Rollback and Close")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read persistent Host value: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "StagePanicBefore" {
		t.Fatalf("Host Class after Stage panic = %T, want original StagePanicBefore", hostObject)
	}
	if initialInstance.disposed {
		t.Fatal("original Host Class was disposed while persistent storage retained it")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after Stage panic: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Host Class was not disposed after storage release")
	}
}


// Rollback and Close panics after a staged real Class has been retained must
// become structured cleanup errors. The retry callback owns the same
// transaction handle and eventually releases the staged Class.
func TestHostTransactionRollbackAndClosePanicsRetainRealClassForRetry(t *testing.T) {
	rollbackPanic := errors.New("adapter Rollback panicked before releasing staged Class")
	closePanic := errors.New("adapter Close panicked before releasing staged Class")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CleanupPanicBefore", "CleanupPanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassCleanupPanics",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New CleanupPanicAfter\nNoSuchProcedure"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register cleanup-panic module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CleanupPanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:I9")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:       storage,
		rollbackPanic: rollbackPanic,
		closePanics:   []any{closePanic, nil},
	}
	reference := &classHostTransactionalReference{
		storage:     storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:I9", Handle: "opaque:I9"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassCleanupPanics",
		"ReplaceThenFail",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	for _, cause := range []error{rollbackPanic, closePanic} {
		if !errors.Is(invokeErr, cause) {
			t.Fatalf("invocation error %v does not preserve panic cause %v", invokeErr, cause)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(invokeErr, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", invokeErr)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!outcome.CloseAttempted || outcome.CloseSucceeded {
		t.Fatalf("transaction outcome = %+v, want rollback/close failures", outcome)
	}
	stagedInstance := coordinator.stagedClass
	if stagedInstance == nil || stagedInstance.className() != "CleanupPanicAfter" {
		t.Fatalf("staged Class = %v, want CleanupPanicAfter", stagedInstance)
	}
	if stagedInstance.disposed {
		t.Fatal("staged Class was disposed while transaction Close retry remained pending")
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read persistent Host value: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "CleanupPanicBefore" {
		t.Fatalf("Host Class after cleanup panics = %T, want original CleanupPanicBefore", hostObject)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retrying panicked transaction Close: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("transaction Close calls after retry = %d, want 2", coordinator.closeCalls)
	}
	if !stagedInstance.disposed || !initialInstance.disposed {
		t.Fatal("Class instances were not disposed after persistent and transaction owners released them")
	}
}


// A Commit panic after the Host has published the replacement is an unknown
// outcome, not a definite failure. The interpreter must avoid Rollback, close
// only the transaction staging owner, and preserve the Host's committed Class.
func TestHostTransactionCommitPanicAfterPublicationRetainsRealClass(t *testing.T) {
	commitPanic := errors.New("adapter Commit panicked after Host publication")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CommitPanicBefore", "CommitPanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	module := &ast.Module{
		Name: "HostClassCommitPanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Replace",
				Parameters: []*ast.Parameter{{Name: "item", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set item = New CommitPanicAfter"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register Commit-panic module: %v", err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CommitPanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:J10")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage:       storage,
		commitPanic:   commitPanic,
		commitPublishesBeforeError: true,
	}
	reference := &classHostTransactionalReference{
		storage:     storage,
		coordinator: coordinator,
		location: runtime.HostArgumentTransactionLocation{Identity: "sheet1:J10", Handle: "opaque:J10"},
	}
	_, _, invokeErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostClassCommitPanic",
		"Replace",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(invokeErr, commitPanic) || !errors.Is(invokeErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("invocation error = %v, want unknown Commit outcome and panic cause", invokeErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(invokeErr, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", invokeErr)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown ||
		outcome.RollbackAttempted || !outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("transaction outcome = %+v, want unknown Commit and successful Close without Rollback", outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after Commit panic: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance.className() != "CommitPanicAfter" {
		t.Fatalf("Host Class after Commit panic = %T, want published CommitPanicAfter", hostObject)
	}
	if hostInstance.disposed {
		t.Fatal("published Class was disposed after transaction staging owner closed")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context after Commit panic: %v", err)
	}
	if !hostInstance.disposed || !initialInstance.disposed {
		t.Fatal("Class instances were not disposed after Host storage and Context released ownership")
	}
}


// The retained cleanup callback is itself idempotent: after one retry closes
// the transaction successfully, repeated callback invocations must not call
// adapter Close again or release the staged Class twice.
func TestHostTransactionCloseRetryCallbackIsIdempotent(t *testing.T) {
	closeFailure := errors.New("first adapter Close attempt failed")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "IdempotentCloseClass", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register Class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New IdempotentCloseClass"))
	if err != nil {
		t.Fatalf("construct Class: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read Class: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("Class object type = %T, want *classInstance", object)
	}
	tx := &classHostTransaction{
		coordinator: &classHostTransactionCoordinator{
			closeErrors: []error{closeFailure},
		},
		owner:     runtime.NewObjectReferenceOwnerToken(),
		staged:    runtime.Empty(),
		hasStaged: false,
	}
	tx.staged, err = runtime.CloneOwnedObjectReferencesFor(value, tx.owner)
	if err != nil {
		t.Fatalf("clone Class into transaction owner: %v", err)
	}
	tx.hasStaged = true
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release caller Class reference: %v", err)
	}
	if err := tx.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("first Close error = %v, want injected failure", err)
	}
	if instance.disposed {
		t.Fatal("Class was disposed while first Close failure retained the staged lease")
	}
	scope := &hostArgumentTransactionScope{transaction: tx, closeErr: closeFailure}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed Close did not produce a retained cleanup callback")
	}
	if err := retry(); err != nil {
		t.Fatalf("first cleanup callback invocation: %v", err)
	}
	if !instance.disposed {
		t.Fatal("Class was not disposed after successful retry")
	}
	if err := retry(); err != nil {
		t.Fatalf("second cleanup callback invocation: %v", err)
	}
	if tx.coordinator.closeCalls != 2 {
		t.Fatalf("adapter Close calls = %d, want exactly 2 (initial failure + one successful retry)", tx.coordinator.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


// A Commit panic is conservatively outcome-unknown even when this test adapter
// happens to panic before its publication point. The interpreter cannot infer
// that fact from a panic crossing the adapter boundary and must not Rollback.
func TestHostTransactionCommitPanicBeforePublicationIsStillUnknown(t *testing.T) {
	commitPanic := errors.New("adapter Commit panicked before publication")
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"CommitPanicBefore", "CommitPanicAfter"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("New CommitPanicBefore"))
	if err != nil {
		t.Fatalf("construct initial Class: %v", err)
	}
	initialObject, err := initial.Object()
	if err != nil {
		t.Fatalf("read initial Class: %v", err)
	}
	initialInstance, ok := initialObject.(*classInstance)
	if !ok {
		t.Fatalf("initial object type = %T, want *classInstance", initialObject)
	}
	replacement, err := ctx.Evaluate(parseExpressionForContext("New CommitPanicAfter"))
	if err != nil {
		t.Fatalf("construct replacement Class: %v", err)
	}
	replacementObject, err := replacement.Object()
	if err != nil {
		t.Fatalf("read replacement Class: %v", err)
	}
	replacementInstance, ok := replacementObject.(*classInstance)
	if !ok {
		t.Fatalf("replacement object type = %T, want *classInstance", replacementObject)
	}
	storage, err := newClassHostArgumentReference(initial, "workbook:sheet1:J11")
	if err != nil {
		t.Fatalf("initialize Host storage: %v", err)
	}
	if err := ctx.ReleaseObject(initial); err != nil {
		t.Fatalf("release initial caller reference: %v", err)
	}
	if err := ctx.ReleaseObject(replacement); err != nil {
		t.Fatalf("release replacement caller reference: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{
		storage: storage,
		commitPanic: commitPanic,
		commitPanicBeforePublication: true,
	}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	tx.staged, err = runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(replacementInstance), tx.owner)
	if err != nil {
		t.Fatalf("retain replacement in transaction: %v", err)
	}
	tx.hasStaged = true
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}
	if err := scope.commit(); !errors.Is(err, commitPanic) || !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown outcome and panic cause", err)
	}
	finishErr := scope.finish(nil)
	if !errors.Is(finishErr, commitPanic) || !errors.Is(finishErr, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("finish error = %v, want preserved Commit panic", finishErr)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(finishErr, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", finishErr)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || !outcome.CommitOutcomeUnknown ||
		outcome.RollbackAttempted || !outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("transaction outcome = %+v, want unknown Commit and successful Close without Rollback", outcome)
	}
	if coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/1", coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	hostObject, err := storage.value.Object()
	if err != nil {
		t.Fatalf("read Host value after pre-publication panic: %v", err)
	}
	hostInstance, ok := hostObject.(*classInstance)
	if !ok || hostInstance != initialInstance {
		t.Fatalf("Host Class after pre-publication panic = %T (%v), want original Class", hostObject, hostInstance)
	}
	if initialInstance.disposed {
		t.Fatal("original Host Class was disposed after unknown Commit outcome")
	}
	if !replacementInstance.disposed {
		t.Fatal("unpublished replacement Class was not released by successful transaction Close")
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release persistent Host Class: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
	if !initialInstance.disposed {
		t.Fatal("original Class was not disposed after Host storage release")
	}
}


// Nested UDT and Array values must retain every Class leaf through Host
// staging, and Rollback must release the complete object graph.
func TestHostTransactionRollbackReleasesNestedArrayUDTClassOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"NestedRollbackA", "NestedRollbackB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	values := make([]runtime.Variant, 0, 2)
	instances := make([]*classInstance, 0, 2)
	for _, name := range []string{"NestedRollbackA", "NestedRollbackB"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		values = append(values, value)
		instances = append(instances, instance)
	}
	record := runtime.UserDefinedValueWithIdentity("NestedRecord", "module:NestedRecord", map[string]runtime.Variant{
		"First": runtime.ObjectValue(instances[0]),
		"Items": runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.ObjectValue(instances[1])}),
		}),
	})
	payload := runtime.Array([]runtime.Variant{record})
	storage, err := newClassHostArgumentReference(runtime.Empty(), "workbook:sheet1:J12")
	if err != nil {
		t.Fatalf("initialize empty Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1:J12", Handle: "opaque:J12"}
	if err := tx.Stage(context.Background(), location, payload); err != nil {
		t.Fatalf("Stage nested UDT/Array payload: %v", err)
	}
	for _, value := range values {
		if err := ctx.ReleaseObject(value); err != nil {
			t.Fatalf("release caller Class reference: %v", err)
		}
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed while transaction owns the staged object graph", i)
		}
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("Rollback nested object graph: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after nested Rollback: %v", err)
	}
	for i, instance := range instances {
		if !instance.disposed {
			t.Fatalf("nested Class %d remained alive after Rollback and Close", i)
		}
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("close empty Host storage: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Commit transfers ownership of every nested Class leaf from the transaction
// owner to persistent Host storage; closing the transaction must not dispose
// any leaf still reachable from the committed Host value.
func TestHostTransactionCommitRetainsNestedArrayUDTClassOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"NestedCommitA", "NestedCommitB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	values := make([]runtime.Variant, 0, 2)
	instances := make([]*classInstance, 0, 2)
	for _, name := range []string{"NestedCommitA", "NestedCommitB"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		values = append(values, value)
		instances = append(instances, instance)
	}
	record := runtime.UserDefinedValueWithIdentity("NestedCommitRecord", "module:NestedCommitRecord", map[string]runtime.Variant{
		"First": runtime.ObjectValue(instances[0]),
		"Items": runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.ObjectValue(instances[1])}),
		}),
	})
	payload := runtime.Array([]runtime.Variant{record})
	storage, err := newClassHostArgumentReference(runtime.Empty(), "workbook:sheet1:J13")
	if err != nil {
		t.Fatalf("initialize empty Host storage: %v", err)
	}
	coordinator := &classHostTransactionCoordinator{storage: storage}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1:J13", Handle: "opaque:J13"}
	if err := tx.Stage(context.Background(), location, payload); err != nil {
		t.Fatalf("Stage nested UDT/Array payload: %v", err)
	}
	for _, value := range values {
		if err := ctx.ReleaseObject(value); err != nil {
			t.Fatalf("release caller Class reference: %v", err)
		}
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("Commit nested object graph: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after nested Commit: %v", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed although committed Host storage owns it", i)
		}
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release committed Host object graph: %v", err)
	}
	for i, instance := range instances {
		if !instance.disposed {
			t.Fatalf("nested Class %d remained alive after Host storage released the object graph", i)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


// A failed transaction Close must retain its nested Class graph until the
// adapter's Close retry succeeds, without disturbing the Host's committed
// ownership lease.
func TestHostTransactionNestedArrayUDTCommitSurvivesCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"NestedRetryA", "NestedRetryB"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	values := make([]runtime.Variant, 0, 2)
	instances := make([]*classInstance, 0, 2)
	for _, name := range []string{"NestedRetryA", "NestedRetryB"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New " + name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instance, ok := object.(*classInstance)
		if !ok {
			t.Fatalf("%s object type = %T, want *classInstance", name, object)
		}
		values = append(values, value)
		instances = append(instances, instance)
	}
	record := runtime.UserDefinedValueWithIdentity("NestedRetryRecord", "module:NestedRetryRecord", map[string]runtime.Variant{
		"First": runtime.ObjectValue(instances[0]),
		"Items": runtime.Array([]runtime.Variant{
			runtime.Array([]runtime.Variant{runtime.ObjectValue(instances[1])}),
		}),
	})
	payload := runtime.Array([]runtime.Variant{record})
	storage, err := newClassHostArgumentReference(runtime.Empty(), "workbook:sheet1:J14")
	if err != nil {
		t.Fatalf("initialize empty Host storage: %v", err)
	}
	closeFailure := errors.New("injected nested graph transaction Close failure")
	coordinator := &classHostTransactionCoordinator{storage: storage, closeErrors: []error{closeFailure}}
	tx := &classHostTransaction{coordinator: coordinator, owner: runtime.NewObjectReferenceOwnerToken()}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1:J14", Handle: "opaque:J14"}
	if err := tx.Stage(context.Background(), location, payload); err != nil {
		t.Fatalf("Stage nested UDT/Array payload: %v", err)
	}
	for _, value := range values {
		if err := ctx.ReleaseObject(value); err != nil {
			t.Fatalf("release caller Class reference: %v", err)
		}
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("Commit nested object graph: %v", err)
	}
	if err := tx.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("first transaction Close = %v, want injected failure", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed after failed transaction Close", i)
		}
	}
	scope := &hostArgumentTransactionScope{transaction: tx, closeErr: closeFailure}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed nested graph Close did not retain a cleanup callback")
	}
	if err := retry(); err != nil {
		t.Fatalf("retry transaction Close: %v", err)
	}
	for i, instance := range instances {
		if instance.disposed {
			t.Fatalf("nested Class %d disposed after transaction cleanup retry while Host still owns it", i)
		}
	}
	if err := retry(); err != nil {
		t.Fatalf("repeat successful cleanup callback: %v", err)
	}
	if coordinator.closeCalls != 2 {
		t.Fatalf("transaction Close calls = %d, want 2", coordinator.closeCalls)
	}
	if err := storage.Close(); err != nil {
		t.Fatalf("release committed Host object graph: %v", err)
	}
	for i, instance := range instances {
		if !instance.disposed {
			t.Fatalf("nested Class %d remained alive after Host storage release", i)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
