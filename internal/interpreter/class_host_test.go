package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
	"time"
)

// Source: internal/interpreter/class_host_alias_lease_negotiation_test.go
type classHostAliasLeaseReference struct {
	*sharedIdentityHostByRefReference
	acquireCalls int
	releaseCalls int
	held int
}

func (r *classHostAliasLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.acquireCalls++
	r.held++
	return func() error {
		r.releaseCalls++
		if r.held != 1 {
			return errClassHostAliasLeaseState
		}
		r.held--
		return nil
	}, nil
}

var errClassHostAliasLeaseState = errors.New("unexpected Class Host alias Lease state")

func TestClassHostAliasedByRefNegotiatesOneLeaseFromLaterWrapper(t *testing.T) {
	state := &sharedIdentityHostByRefState{value: runtime.Long(40)}
	first := &sharedIdentityHostByRefReference{state: state}
	second := &classHostAliasLeaseReference{
		sharedIdentityHostByRefReference: &sharedIdentityHostByRefReference{state: state},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateAliasedHostArgumentsWithLease",
		Parameters: []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("first = first + 1\nsecond = second + 10"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostAliasedByRefLeaseNegotiation"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Long(40), Reference: first},
		{Name: "second", Value: runtime.Long(40), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Class Host ByRef arguments: %v", err)
	}
	if second.acquireCalls != 1 || second.releaseCalls != 1 || second.held != 0 {
		t.Fatalf("later alias Lease acquire/release/held = %d/%d/%d; want 1/1/0",
			second.acquireCalls, second.releaseCalls, second.held)
	}
	if state.reads != 1 || state.writes != 1 {
		t.Fatalf("shared Host reads/writes = %d/%d; want one snapshot and one publication",
			state.reads, state.writes)
	}
	if got, _ := state.value.Int64(); got != 51 {
		t.Fatalf("shared Host value = %d; want 51", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		if got, convErr := argument.Value.Int64(); convErr != nil || got != 51 {
			t.Fatalf("updated argument %d = %v, %v; want 51", index+1, got, convErr)
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_array_cross_capability_alias_test.go
type classHostArrayLeaseStorage struct {
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	version string
	leaseAcquires int
	leaseReleases int
	snapshots int
	compares int
	legacyWrites int
	reads int
}

type classHostArrayLeaseWrapper struct { storage *classHostArrayLeaseStorage }

func (r *classHostArrayLeaseWrapper) ArgumentReferenceIdentity() string { return "class-host-array-location" }
func (r *classHostArrayLeaseWrapper) ArrayStorageIdentity() string { return "class-host-array-location" }
func (r *classHostArrayLeaseWrapper) HostArgumentTransactionIdentity() string { return "class-host-array-transaction" }
func (r *classHostArrayLeaseWrapper) Read() (runtime.Variant, error) {
	r.storage.reads++
	return runtime.CloneOwnedObjectReferences(r.storage.value)
}
func (r *classHostArrayLeaseWrapper) Write(value runtime.Variant) error {
	r.storage.legacyWrites++
	r.storage.value = value.Clone()
	return nil
}
func (r *classHostArrayLeaseWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.metadata.Clone(), nil
}
func (r *classHostArrayLeaseWrapper) AcquireArgumentLease() (func() error, error) {
	r.storage.leaseAcquires++
	return func() error {
		r.storage.leaseReleases++
		return nil
	}, nil
}

type classHostVersionedArrayWrapper struct { storage *classHostArrayLeaseStorage }

func (r *classHostVersionedArrayWrapper) ArgumentReferenceIdentity() string { return "class-host-array-location" }
func (r *classHostVersionedArrayWrapper) ArrayStorageIdentity() string { return "class-host-array-location" }
func (r *classHostVersionedArrayWrapper) HostArgumentTransactionIdentity() string { return "class-host-array-transaction" }
func (r *classHostVersionedArrayWrapper) Read() (runtime.Variant, error) {
	r.storage.reads++
	return runtime.CloneOwnedObjectReferences(r.storage.value)
}
func (r *classHostVersionedArrayWrapper) Write(value runtime.Variant) error {
	r.storage.legacyWrites++
	r.storage.value = value.Clone()
	return nil
}
func (r *classHostVersionedArrayWrapper) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.storage.metadata.Clone(), nil
}
func (r *classHostVersionedArrayWrapper) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	r.storage.snapshots++
	value, err := runtime.CloneOwnedObjectReferences(r.storage.value)
	if err != nil {
		return runtime.Variant{}, runtime.ArrayArgumentMetadata{}, "", err
	}
	return value, r.storage.metadata.Clone(), r.storage.version, nil
}
func (r *classHostVersionedArrayWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	if expected != r.storage.version {
		return r.storage.version, runtime.ErrHostArrayVersionConflict
	}
	r.storage.value = value.Clone()
	r.storage.metadata = metadata.Clone()
	r.storage.version += "-next"
	return r.storage.version, nil
}

var (
	_ runtime.ArrayArgumentReferenceIdentity = (*classHostArrayLeaseWrapper)(nil)
	_ runtime.ArgumentReferenceLease = (*classHostArrayLeaseWrapper)(nil)
	_ runtime.HostArgumentTransactionIdentity = (*classHostArrayLeaseWrapper)(nil)
	_ runtime.VersionedArrayArgumentReference = (*classHostVersionedArrayWrapper)(nil)
	_ runtime.ArrayArgumentReferenceIdentity = (*classHostVersionedArrayWrapper)(nil)
	_ runtime.HostArgumentTransactionIdentity = (*classHostVersionedArrayWrapper)(nil)
)

func TestClassHostArrayLeaseAndVersionedCASCanComeFromSeparateAliases(t *testing.T) {
	initialBounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	value, err := runtime.ArrayWithBounds(initialBounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil { t.Fatal(err) }
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil { t.Fatal(err) }
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: initialBounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostVersionedArrayWrapper{storage: storage}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateCrossCapabilityAliases",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("ReDim Preserve first(0 To 2): first(2) = 40: second(2) = second(2) + 2"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayCrossCapability"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: leaseWrapper},
		{Name: "second", Value: runtime.Empty(), Reference: versionedWrapper},
	})
	if err != nil {
		t.Fatalf("invoke Class Host array aliases with split capabilities: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("versioned snapshots/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("Host array version = %q; want v1-next", storage.version)
	}
	wantBounds := []runtime.ArrayBound{{Lower: 0, Upper: 2}}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != wantBounds[0] {
		t.Fatalf("Host array bounds = %#v, %v; want %#v", gotBounds, err, wantBounds)
	}
	got, err := storage.value.ArrayAt([]int64{2})
	if err != nil { t.Fatal(err) }
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("Host array element 2 = %v, %v; want 42", got, numberErr)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		if argument.Value.Kind() != runtime.ArrayKind {
			t.Fatalf("updated argument %d kind = %s; want Array", index+1, argument.Value.Kind())
		}
		updatedValue, readErr := argument.Value.ArrayAt([]int64{2})
		if readErr != nil {
			t.Fatalf("read updated argument %d element: %v", index+1, readErr)
		}
		if number, numberErr := updatedValue.Int64(); numberErr != nil || number != 42 {
			t.Fatalf("updated argument %d element 2 = %v, %v; want 42", index+1, number, numberErr)
		}
	}
	if err := instance.dispose(); err != nil { t.Fatalf("dispose class instance: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close EvaluationContext: %v", err) }
}


type classHostMismatchedVersionedArrayWrapper struct {
	*classHostVersionedArrayWrapper
}

func (r *classHostMismatchedVersionedArrayWrapper) HostArgumentTransactionIdentity() string {
	return "different-class-host-transaction"
}

func TestClassHostArraySplitCapabilitiesRejectDifferentTransactionDomainsBeforeAccess(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostMismatchedVersionedArrayWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "RejectMismatchedArrayTransactions",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("first(0) = second(0)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayMismatchedTransactionIdentity"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err = instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: leaseWrapper},
		{Name: "second", Value: runtime.Empty(), Reference: versionedWrapper},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("mismatched Host transaction identities error = %v; want ErrUnsupportedArgument", err)
	}
	if storage.leaseAcquires != 0 || storage.leaseReleases != 0 {
		t.Fatalf("Lease acquire/release before transaction identity rejection = %d/%d; want 0/0",
			storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 0 || storage.compares != 0 || storage.reads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("Host access before transaction identity rejection: snapshots=%d CAS=%d reads=%d writes=%d; want all zero",
			storage.snapshots, storage.compares, storage.reads, storage.legacyWrites)
	}
	if err := instance.dispose(); err != nil { t.Fatalf("dispose class instance: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close EvaluationContext: %v", err) }
}

// Source: internal/interpreter/class_host_array_lease_release_retry_test.go
var errClassHostArrayLeaseReleaseOnce = errors.New("injected Class Host array lease release failure")

type classHostArrayFailOnceLeaseWrapper struct {
	*classHostArrayLeaseWrapper
	releaseAttempts int
}

func (r *classHostArrayFailOnceLeaseWrapper) AcquireArgumentLease() (func() error, error) {
	r.storage.leaseAcquires++
	return func() error {
		r.releaseAttempts++
		r.storage.leaseReleases++
		if r.releaseAttempts == 1 {
			return errClassHostArrayLeaseReleaseOnce
		}
		return nil
	}, nil
}

func TestClassHostVersionedArrayCommitRetainsFailedLeaseReleaseForContextClose(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 1}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := value.SetArrayAt([]int64{1}, runtime.Long(20)); err != nil {
		t.Fatal(err)
	}
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	lease := &classHostArrayFailOnceLeaseWrapper{
		classHostArrayLeaseWrapper: &classHostArrayLeaseWrapper{storage: storage},
	}
	versioned := &classHostVersionedArrayWrapper{storage: storage}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "CommitArrayBeforeLeaseReleaseRetry",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("ReDim Preserve first(0 To 2): first(2) = 40: second(2) = second(2) + 2"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayLeaseReleaseRetry"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}
	// This manually constructed instance is owned by ctx; register it so
	// Context.Close performs the deferred disposal after retrying the lease.
	ctx.registerClassInstance(instance)

	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(invokeErr, errClassHostArrayLeaseReleaseOnce) {
		t.Fatalf("Class Host array invocation error = %v; want retained Lease release failure", invokeErr)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(invokeErr, &releaseErr) {
		t.Fatalf("Class Host array invocation error = %v; want HostArgumentLeaseReleaseError", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 || lease.releaseAttempts != 1 {
		t.Fatalf("Lease acquire/release attempts = %d/%d/%d; want 1/1/1",
			storage.leaseAcquires, storage.leaseReleases, lease.releaseAttempts)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("versioned snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "v1-next" {
		t.Fatalf("array version = %q; want committed v1-next", storage.version)
	}
	gotBounds, boundsErr := storage.value.ArrayBounds()
	if boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("committed array bounds = %#v, %v; want 0 To 2", gotBounds, boundsErr)
	}
	got, getErr := storage.value.ArrayAt([]int64{2})
	if getErr != nil {
		t.Fatal(getErr)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("committed array element 2 = %v, %v; want 42", got, numberErr)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanup = %d; want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if instance.isDisposed() {
		t.Fatal("Class instance was unexpectedly disposed before context close")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry for committed array's retained Lease: %v", err)
	}
	if storage.leaseReleases != 2 || lease.releaseAttempts != 2 {
		t.Fatalf("Lease release attempts after Close = %d/%d; want 2/2",
			storage.leaseReleases, lease.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host lease cleanup after Close = %d; want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if !instance.isDisposed() || !ctx.closed || ctx.closing {
		t.Fatalf("final lifecycle state: disposed=%t closed=%t closing=%t; want true/true/false",
			instance.isDisposed(), ctx.closed, ctx.closing)
	}
}

// Source: internal/interpreter/class_host_array_storage_identity_rejection_test.go
type classHostMismatchedArrayStorageIdentityWrapper struct {
	*classHostVersionedArrayWrapper
}

func (r *classHostMismatchedArrayStorageIdentityWrapper) ArrayStorageIdentity() string {
	return "different-array-storage-location"
}

func TestClassHostArraySplitCapabilitiesRejectMismatchedArrayStorageIdentityBeforeAccess(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: bounds,
			ElementTypeIdentity: "class-host-array-long-v1",
		},
		version: "v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostMismatchedArrayStorageIdentityWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "RejectMismatchedArrayStorageIdentity",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext("first(0) = second(0)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostArrayMismatchedStorageIdentity"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err = instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: leaseWrapper},
		{Name: "second", Value: runtime.Empty(), Reference: versionedWrapper},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("mismatched array storage identity error = %v; want ErrUnsupportedArgument", err)
	}
	if storage.leaseAcquires != 0 || storage.leaseReleases != 0 {
		t.Fatalf("Lease acquire/release before array identity rejection = %d/%d; want 0/0",
			storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 0 || storage.compares != 0 || storage.reads != 0 || storage.legacyWrites != 0 {
		t.Fatalf("Host access before array identity rejection: snapshots=%d CAS=%d reads=%d writes=%d; want all zero",
			storage.snapshots, storage.compares, storage.reads, storage.legacyWrites)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_byref_writeback_lifecycle_test.go
type blockingHostWritebackReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *blockingHostWritebackReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingHostWritebackReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestHostByRefWritebackRetainsClassInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "Increment",
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
		}},
		Body: parseStatementsForContext("value = value + 1"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "HostByRefWritebackLifecycle"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}
	reference := &blockingHostWritebackReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(40),
	}
	callDone := make(chan error, 1)
	go func() {
		_, _, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{{
			Name: "value", Value: runtime.Long(40), Reference: reference,
		}})
		callDone <- err
	}()

	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef write-back did not reach the blocking callback")
	}

	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("dispose during Host ByRef write-back = %v, want ErrClassInstanceInvocationsInProgress", err)
	}
	if instance.fields == nil || instance.isDisposed() {
		t.Fatal("instance fields were released while Host ByRef write-back was in progress")
	}
	instance.referenceMu.Lock()
	active := instance.activeInvocations
	instance.referenceMu.Unlock()
	if active == 0 {
		t.Fatal("Host ByRef transaction did not retain an active invocation lease")
	}

	close(reference.resume)
	select {
	case err := <-callDone:
		if err != nil {
			t.Fatalf("Host member call: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef write-back did not finish after callback resumed")
	}
	if got, _ := reference.value.Int64(); got != 41 {
		t.Fatalf("Host reference after write-back = %d, want 41", got)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after Host ByRef transaction completed: %v", err)
	}
	if !instance.isDisposed() || instance.fields != nil {
		t.Fatal("instance should be fully disposed after the transaction releases its lease")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}


type blockingHostCompensationReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
	writes  int
}

func (r *blockingHostCompensationReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingHostCompensationReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		return errors.New("simulated Host publication failure")
	}
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestHostByRefCompensationRetainsClassInvocationLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "IncrementForCompensation",
		Parameters: []*ast.Parameter{{
			Name: "value",
			Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef,
		}},
		Body: parseStatementsForContext("value = value + 1"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "HostByRefCompensationLifecycle"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}
	reference := &blockingHostCompensationReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(70),
	}
	callDone := make(chan error, 1)
	go func() {
		_, _, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{{
			Name: "value", Value: runtime.Long(70), Reference: reference,
		}})
		callDone <- err
	}()

	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef compensation did not reach the blocking restore callback")
	}
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("dispose during Host ByRef compensation = %v, want ErrClassInstanceInvocationsInProgress", err)
	}
	if instance.fields == nil || instance.isDisposed() {
		t.Fatal("instance fields were released while Host ByRef compensation was in progress")
	}

	close(reference.resume)
	select {
	case err := <-callDone:
		if err == nil {
			t.Fatal("Host publication failure should be returned after successful compensation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Host ByRef compensation did not finish after callback resumed")
	}
	if got, _ := reference.value.Int64(); got != 70 {
		t.Fatalf("Host reference after compensation = %d, want original value 70", got)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose after Host ByRef compensation completed: %v", err)
	}
	if !instance.isDisposed() {
		t.Fatal("instance should be disposed after compensation releases its invocation lease")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

type sharedIdentityHostByRefState struct {
	value runtime.Variant
	reads int
	writes int
	commitErr error
	rollbackErr error
}

type sharedIdentityHostByRefReference struct {
	state *sharedIdentityHostByRefState
}

func (r *sharedIdentityHostByRefReference) ArgumentReferenceIdentity() string {
	return "shared-class-host-cell"
}

func (r *sharedIdentityHostByRefReference) Read() (runtime.Variant, error) {
	r.state.reads++
	return r.state.value.Clone(), nil
}

func (r *sharedIdentityHostByRefReference) Write(value runtime.Variant) error {
	r.state.writes++
	switch r.state.writes {
	case 1:
		// Model a Host callback that publishes the value but reports an
		// uncertain failure. The interpreter must still attempt compensation.
		r.state.value = value.Clone()
		return r.state.commitErr
	case 2:
		// The immediate restore fails, leaving one durable recovery task.
		return r.state.rollbackErr
	default:
		r.state.value = value.Clone()
		return nil
	}
}

func TestClassHostByRefDuplicateAliasesRetainOneRetryableRecovery(t *testing.T) {
	commitErr := errors.New("shared Host publication outcome uncertain")
	rollbackErr := errors.New("shared Host compensation temporarily unavailable")
	state := &sharedIdentityHostByRefState{
		value: runtime.Long(40), commitErr: commitErr, rollbackErr: rollbackErr,
	}
	// These are distinct adapter wrappers over one physical Host location.
	first := &sharedIdentityHostByRefReference{state: state}
	second := &sharedIdentityHostByRefReference{state: state}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateAliasedHostArguments",
		Parameters: []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("first = first + 1\nsecond = second + 10"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostByRefSharedIdentity"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Long(40), Reference: first},
		{Name: "second", Value: runtime.Long(40), Reference: second},
	})
	if !errors.Is(err, commitErr) || !errors.Is(err, rollbackErr) {
		t.Fatalf("write-back error = %v, want both commit and compensation causes", err)
	}
	var writebackErr *HostByRefWritebackError
	if !errors.As(err, &writebackErr) {
		t.Fatalf("write-back error type = %T, want *HostByRefWritebackError", err)
	}
	if writebackErr.PendingCompensations != 1 {
		t.Fatalf("pending compensations = %d, want one shared-identity recovery task", writebackErr.PendingCompensations)
	}
	if state.reads != 1 {
		t.Fatalf("Host reads = %d, want one snapshot for both aliases", state.reads)
	}
	if state.writes != 2 {
		t.Fatalf("Host writes after failed publication = %d, want commit plus one compensation", state.writes)
	}
	if got, _ := state.value.Int64(); got != 51 {
		t.Fatalf("Host value after uncertain publication and failed compensation = %d, want 51", got)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ArgumentIndex != 1 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("shared-identity recovery tasks = %+v, want one pending task for the canonical first argument", tasks)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry shared-identity compensation: %v", err)
	}
	if state.writes != 3 {
		t.Fatalf("Host writes after recovery retry = %d, want exactly one additional restore", state.writes)
	}
	if got, _ := state.value.Int64(); got != 40 {
		t.Fatalf("Host value after recovery retry = %d, want original value 40", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recoveries after successful retry = %d, want 0", pending)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestClassHostByRefDuplicateAliasesRejectIncompatibleDeclarationsBeforeRead(t *testing.T) {
	state := &sharedIdentityHostByRefState{value: runtime.Long(12)}
	first := &sharedIdentityHostByRefReference{state: state}
	second := &sharedIdentityHostByRefReference{state: state}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "RejectIncompatibleAliasedArguments",
		Parameters: []*ast.Parameter{
			{Name: "numberValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "textValue", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("numberValue = numberValue + 1"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostByRefAliasDeclarationValidation"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "numberValue", Value: runtime.Long(12), Reference: first},
		{Name: "textValue", Value: runtime.Long(12), Reference: second},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("incompatible aliased declarations error = %v, want ErrUnsupportedArgument", err)
	}
	if state.reads != 0 || state.writes != 0 {
		t.Fatalf("Host access before alias declaration rejection = reads %d, writes %d; want 0/0", state.reads, state.writes)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recoveries after preflight rejection = %d, want 0", pending)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

func TestClassHostByRefDuplicateAliasesPublishOneSharedValue(t *testing.T) {
	state := &sharedIdentityHostByRefState{value: runtime.Long(40)}
	first := &sharedIdentityHostByRefReference{state: state}
	second := &sharedIdentityHostByRefReference{state: state}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateAndPublishAliasedHostArguments",
		Parameters: []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("first = first + 1\nsecond = second + 10"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostByRefSharedIdentitySuccess"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Long(40), Reference: first},
		{Name: "second", Value: runtime.Long(40), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host ByRef procedure: %v", err)
	}
	if state.reads != 1 {
		t.Fatalf("Host reads = %d, want one shared snapshot", state.reads)
	}
	if state.writes != 1 {
		t.Fatalf("Host writes = %d, want one publication for the shared location", state.writes)
	}
	if got, _ := state.value.Int64(); got != 51 {
		t.Fatalf("published shared Host value = %d, want 51 after both alias mutations", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated Host arguments = %d, want 2", len(updated))
	}
	for i, argument := range updated {
		if got, _ := argument.Value.Int64(); got != 51 {
			t.Fatalf("updated argument %d = %d, want shared final value 51", i, got)
		}
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recoveries after successful publication = %d, want 0", pending)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

type isolatedHostByRefDomain struct {
	identity string
	value runtime.Variant
	writes int
	failPublication bool
	events *[]string
}

type isolatedHostByRefReference struct {
	domain *isolatedHostByRefDomain
}

func (r *isolatedHostByRefReference) ArgumentReferenceIdentity() string {
	return r.domain.identity
}

func (r *isolatedHostByRefReference) Read() (runtime.Variant, error) {
	return r.domain.value.Clone(), nil
}

func (r *isolatedHostByRefReference) Write(value runtime.Variant) error {
	r.domain.writes++
	if r.domain.events != nil {
		*r.domain.events = append(*r.domain.events, r.domain.identity)
	}
	if r.domain.failPublication && r.domain.writes == 1 {
		return errors.New("second Host domain publication failed")
	}
	r.domain.value = value.Clone()
	return nil
}

func TestClassHostByRefDistinctDomainsRollbackInReverseCommitOrder(t *testing.T) {
	events := make([]string, 0, 4)
	firstDomain := &isolatedHostByRefDomain{
		identity: "host-domain-a", value: runtime.Long(10), events: &events,
	}
	secondDomain := &isolatedHostByRefDomain{
		identity: "host-domain-b", value: runtime.Long(20), failPublication: true, events: &events,
	}
	first := &isolatedHostByRefReference{domain: firstDomain}
	second := &isolatedHostByRefReference{domain: secondDomain}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateDistinctHostDomains",
		Parameters: []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("first = first + 1\nsecond = second + 10"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostByRefDistinctDomainsRollback"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil {
		t.Fatal("invoke distinct Host domains: want second-domain publication error")
	}
	var writebackErr *HostByRefWritebackError
	if !errors.As(err, &writebackErr) {
		t.Fatalf("write-back error type = %T, want *HostByRefWritebackError", err)
	}
	if writebackErr.PendingCompensations != 0 {
		t.Fatalf("pending compensations = %d, want 0 after successful rollback", writebackErr.PendingCompensations)
	}
	if got, _ := firstDomain.value.Int64(); got != 10 {
		t.Fatalf("first Host domain after rollback = %d, want original 10", got)
	}
	if got, _ := secondDomain.value.Int64(); got != 20 {
		t.Fatalf("second Host domain after rollback = %d, want original 20", got)
	}
	if firstDomain.writes != 2 || secondDomain.writes != 2 {
		t.Fatalf("Host write counts: first=%d second=%d, want 2/2 (publication/restore and failed publication/restore)",
			firstDomain.writes, secondDomain.writes)
	}
	wantEvents := []string{"host-domain-a", "host-domain-b", "host-domain-b", "host-domain-a"}
	if len(events) != len(wantEvents) {
		t.Fatalf("Host write event count = %d, want %d: %v", len(events), len(wantEvents), events)
	}
	for i, want := range wantEvents {
		if events[i] != want {
			t.Fatalf("Host write event %d = %q, want %q; full order: %v", i, events[i], want, events)
		}
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks = %d, want 0", pending)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

type partiallyRecoverableHostByRefDomain struct {
	identity string
	value runtime.Variant
	writes int
	events *[]string
	failPublication bool
	failFirstRestore bool
}

type partiallyRecoverableHostByRefReference struct {
	domain *partiallyRecoverableHostByRefDomain
}

func (r *partiallyRecoverableHostByRefReference) ArgumentReferenceIdentity() string {
	return r.domain.identity
}

func (r *partiallyRecoverableHostByRefReference) Read() (runtime.Variant, error) {
	return r.domain.value.Clone(), nil
}

func (r *partiallyRecoverableHostByRefReference) Write(value runtime.Variant) error {
	d := r.domain
	d.writes++
	if d.events != nil {
		*d.events = append(*d.events, d.identity)
	}
	if d.failPublication && d.writes == 1 {
		// The Host may have applied the write before reporting an error.
		d.value = value.Clone()
		return errors.New("publication outcome uncertain")
	}
	if d.failFirstRestore && d.writes == 2 {
		return errors.New("temporary restore failure")
	}
	d.value = value.Clone()
	return nil
}

func TestClassHostByRefPartialDomainRollbackRetainsOnlyFailedDomain(t *testing.T) {
	events := make([]string, 0, 5)
	firstDomain := &partiallyRecoverableHostByRefDomain{
		identity: "partial-domain-a", value: runtime.Long(10), events: &events,
	}
	secondDomain := &partiallyRecoverableHostByRefDomain{
		identity: "partial-domain-b", value: runtime.Long(20), events: &events,
		failPublication: true, failFirstRestore: true,
	}
	first := &partiallyRecoverableHostByRefReference{domain: firstDomain}
	second := &partiallyRecoverableHostByRefReference{domain: secondDomain}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutatePartiallyRecoverableDomains",
		Parameters: []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("first = first + 1\nsecond = second + 10"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostByRefPartialDomainRollback"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil {
		t.Fatal("invoke partially recoverable Host domains: want publication failure")
	}
	var writebackErr *HostByRefWritebackError
	if !errors.As(err, &writebackErr) {
		t.Fatalf("write-back error type = %T, want *HostByRefWritebackError", err)
	}
	if writebackErr.PendingCompensations != 1 {
		t.Fatalf("pending compensations = %d, want only failed second-domain restore", writebackErr.PendingCompensations)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ArgumentIndex != 2 ||
		tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("recovery tasks = %+v, want one pending task for second argument", tasks)
	}
	if got, _ := firstDomain.value.Int64(); got != 10 {
		t.Fatalf("first Host domain after successful rollback = %d, want 10", got)
	}
	if got, _ := secondDomain.value.Int64(); got != 30 {
		t.Fatalf("second Host domain after failed rollback = %d, want uncertain published value 30", got)
	}
	wantInitialEvents := []string{
		"partial-domain-a", "partial-domain-b",
		"partial-domain-b", "partial-domain-a",
	}
	if len(events) != len(wantInitialEvents) {
		t.Fatalf("initial callback events = %v, want %v", events, wantInitialEvents)
	}
	for i, want := range wantInitialEvents {
		if events[i] != want {
			t.Fatalf("initial callback event %d = %q, want %q; events=%v", i, events[i], want, events)
		}
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry failed second-domain restore: %v", err)
	}
	if got, _ := firstDomain.value.Int64(); got != 10 {
		t.Fatalf("first Host domain after retry = %d, want 10", got)
	}
	if got, _ := secondDomain.value.Int64(); got != 20 {
		t.Fatalf("second Host domain after retry = %d, want 20", got)
	}
	if firstDomain.writes != 2 || secondDomain.writes != 3 {
		t.Fatalf("Host writes after retry: first=%d second=%d, want 2/3 (successful domain must not replay)",
			firstDomain.writes, secondDomain.writes)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", pending)
	}
	if len(events) != 5 || events[4] != "partial-domain-b" {
		t.Fatalf("retry callback order = %v, want only second-domain retry appended", events)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_close_integration_test.go
var errCloseDuringHostByRefLeaseRelease = errors.New("injected first Host lease release failure")

type closeDuringHostByRefLease struct {
	context        *EvaluationContext
	value          runtime.Variant
	closeErr       error
	held           int
	releaseAttempts int
}

func (r *closeDuringHostByRefLease) Read() (runtime.Variant, error) {
	// Close is deliberately requested from inside the admitted Host callback.
	// It must reject teardown before changing the context's closing state.
	r.closeErr = r.context.Close()
	return r.value.Clone(), nil
}

func (r *closeDuringHostByRefLease) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Host ByRef write occurred without its argument lease")
	}
	r.value = value.Clone()
	return nil
}

func (*closeDuringHostByRefLease) ArgumentReferenceIdentity() string {
	return "close-during-class-host-byref"
}

func (r *closeDuringHostByRefLease) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseAttempts++
		if r.releaseAttempts == 1 {
			return errCloseDuringHostByRefLeaseRelease
		}
		r.held--
		return nil
	}, nil
}

func TestClassHostInvocationCloseRejectionAndLeaseCleanupRetry(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	reference := &closeDuringHostByRefLease{
		context: ctx,
		value:   runtime.Long(10),
	}

	_, _, invokeErr := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: reference},
		{Name: "second", Value: runtime.Long(20)},
	})
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(invokeErr, &releaseErr) {
		t.Fatalf("class Host invocation error = %v, want HostArgumentLeaseReleaseError", invokeErr)
	}
	if !errors.Is(invokeErr, errCloseDuringHostByRefLeaseRelease) {
		t.Fatalf("invocation error chain = %v, want the retained Host lease release failure", invokeErr)
	}
	if !errors.Is(reference.closeErr, ErrClassInstanceCleanupPending) || !errors.Is(reference.closeErr, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("Close from Host Read callback = %v, want class cleanup pending and active invocation errors", reference.closeErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after deferred Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		t.Fatal("class instance was disposed while its Host invocation was active")
	}
	if reference.held != 1 || reference.releaseAttempts != 1 {
		t.Fatalf("lease after failed invocation cleanup: held=%d attempts=%d, want 1 and 1", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host lease cleanup entries = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host ByRef value = %d, want committed value 11", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after invocation and retained lease cleanup: %v", err)
	}
	if reference.held != 0 || reference.releaseAttempts != 2 {
		t.Fatalf("lease after Close retry: held=%d attempts=%d, want 0 and 2", reference.held, reference.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host lease cleanup entries after retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if !instance.isDisposed() {
		t.Fatal("Close retry did not dispose the class instance after releasing its Host lease")
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful Close: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
}

// Source: internal/interpreter/class_host_partial_acquire_test.go
var (
	errClassHostSecondLeaseAcquire = errors.New("injected second Class Host lease acquisition failure")
	errClassHostFirstLeaseRelease  = errors.New("injected first Class Host lease release failure")
)

type classHostPartialAcquireLeaseReference struct {
	identity       string
	value          runtime.Variant
	closeErr       error
	onAcquire      func()
	acquireErr     error
	releaseErr     error
	held           int
	releaseAttempts int
}

func (r *classHostPartialAcquireLeaseReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *classHostPartialAcquireLeaseReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Class Host ByRef write occurred without its lease")
	}
	r.value = value.Clone()
	return nil
}

func (r *classHostPartialAcquireLeaseReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *classHostPartialAcquireLeaseReference) AcquireArgumentLease() (func() error, error) {
	if r.onAcquire != nil {
		r.onAcquire()
	}
	if r.acquireErr != nil {
		// Return a release callback as well as the acquisition error to model
		// adapters that acquired resources before discovering a later failure.
		r.held++
		return r.release, r.acquireErr
	}
	r.held++
	return r.release, nil
}

func (r *classHostPartialAcquireLeaseReference) release() error {
	r.releaseAttempts++
	if r.releaseErr != nil {
		if r.releaseAttempts == 1 {
			return r.releaseErr
		}
	}
	if r.held > 0 {
		r.held--
	}
	return nil
}

func TestClassHostPartialLeaseAcquisitionRollbackTransfersToContextClose(t *testing.T) {
	instance := newHostByRefAliasTestInstance(t)
	ctx := instance.context
	first := &classHostPartialAcquireLeaseReference{
		identity: "a-class-first",
		value:    runtime.Long(10),
		releaseErr: errClassHostFirstLeaseRelease,
	}
	partial := &classHostPartialAcquireLeaseReference{
		identity:   "z-class-partial",
		value:      runtime.Long(20),
		acquireErr: errClassHostSecondLeaseAcquire,
	}
	partial.onAcquire = func() {
		partial.closeErr = ctx.Close()
	}
	// Keep the re-entrant Close result on the reference whose acquisition
	// callback initiates it, without changing the public Host reference API.

	_, _, invokeErr := instance.InvokeMemberWithNamedArguments("Mutate", []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: first},
		{Name: "second", Value: runtime.Empty(), Reference: partial},
	})
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(invokeErr, &acquireErr) {
		t.Fatalf("class Host invocation error = %v, want HostArgumentLeaseAcquireError", invokeErr)
	}
	if !errors.Is(invokeErr, errClassHostSecondLeaseAcquire) {
		t.Fatalf("invocation error = %v, want second lease acquisition failure", invokeErr)
	}
	if !errors.Is(invokeErr, errClassHostFirstLeaseRelease) {
		t.Fatalf("invocation error = %v, want first lease rollback failure", invokeErr)
	}
	if !errors.Is(partial.closeErr, ErrClassInstanceCleanupPending) ||
		!errors.Is(partial.closeErr, ErrClassInstanceInvocationsInProgress) {
		t.Fatalf("re-entrant Close = %v, want cleanup-pending and invocation-in-progress causes", partial.closeErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after rejected re-entrant Close: closed=%t closing=%t, want false/true", ctx.closed, ctx.closing)
	}
	if instance.isDisposed() {
		t.Fatal("class instance was disposed while partial acquisition was unwinding")
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("first lease after failed rollback: held=%d attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	if partial.held != 0 || partial.releaseAttempts != 1 {
		t.Fatalf("partially acquired second lease after rollback: held=%d attempts=%d, want 0 and 1", partial.held, partial.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host cleanup callbacks = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after partial acquisition rollback: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("first lease after Close retry: held=%d attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
	if partial.held != 0 || partial.releaseAttempts != 1 {
		t.Fatalf("second lease was unexpectedly released again: held=%d attempts=%d, want 0 and 1", partial.held, partial.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host cleanup callbacks after Close retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if !instance.isDisposed() {
		t.Fatal("Close retry did not dispose the class instance")
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after successful Close: closed=%t closing=%t, want true/false", ctx.closed, ctx.closing)
	}
}

// Source: internal/interpreter/class_host_typed_object_array_alias_test.go
func TestClassHostTypedObjectArrayAliasesCommitReplacementAndPreserveIdentity(t *testing.T) {
	const (
		customerTypeName = "Customer"
		customerIdentity = "project.crm::customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: customerTypeName,
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	original := &arrayIdentityTestObject{name: customerTypeName, identity: customerIdentity}
	replacement := &arrayIdentityTestObject{name: customerTypeName, identity: customerIdentity}
	value, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 1}},
		runtime.Nothing(),
	)
	if err != nil {
		t.Fatalf("create Host object array: %v", err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.ObjectValue(original)); err != nil {
		t.Fatalf("initialize Host object array: %v", err)
	}
	storage := &classHostArrayLeaseStorage{
		value: value,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Nothing(),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			ObjectTypeName: customerTypeName,
			ObjectTypeIdentity: customerIdentity,
		},
		version: "customer-v1",
	}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostVersionedArrayWrapper{storage: storage}

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: customerTypeName, IsObject: true},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceAliasedCustomerArrayElements",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
			{
				Name: customerTypeName + "Replacement",
				Type: &ast.TypeReference{Name: customerTypeName, IsObject: true},
				Passing: ast.ByVal,
			},
		},
		Body: parseStatementsForContext(
			"Set first(0) = CustomerReplacement\n" +
				"Set second(1) = first(0)",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayAliases"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "CustomerReplacement", Value: runtime.ObjectValue(replacement)},
	})
	if err != nil {
		t.Fatalf("invoke Class Host typed object array procedure: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1-next" {
		t.Fatalf("Host object array version = %q; want customer-v1-next", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("committed Host object array no longer matches declared metadata: %v", err)
	}
	for _, index := range []int64{0, 1} {
		element, elementErr := storage.value.ArrayAt([]int64{index})
		if elementErr != nil {
			t.Fatalf("read committed object array element %d: %v", index, elementErr)
		}
		object, objectErr := element.Object()
		if objectErr != nil || object != replacement {
			t.Fatalf("committed element %d object = %p, err=%v; want replacement %p", index, object, objectErr, replacement)
		}
		typed, ok := object.(interface {
			VBATypeName() string
			VBATypeIdentity() string
		})
		if !ok || typed.VBATypeName() != customerTypeName || typed.VBATypeIdentity() != customerIdentity {
			t.Fatalf("committed element %d lost declared object identity: %T, provider=%t", index, object, ok)
		}
	}
	if len(updated) != 3 {
		t.Fatalf("updated argument count = %d; want 3", len(updated))
	}
	for aliasIndex := 0; aliasIndex < 2; aliasIndex++ {
		for _, elementIndex := range []int64{0, 1} {
			element, elementErr := updated[aliasIndex].Value.ArrayAt([]int64{elementIndex})
			if elementErr != nil {
				t.Fatalf("read returned alias %d element %d: %v", aliasIndex+1, elementIndex, elementErr)
			}
			object, objectErr := element.Object()
			if objectErr != nil || object != replacement {
				t.Fatalf("returned alias %d element %d = %p, err=%v; want replacement %p",
						aliasIndex+1, elementIndex, object, objectErr, replacement)
			}
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_typed_object_array_conflict_test.go
type classHostObjectArrayConflictWrapper struct {
	*classHostVersionedArrayWrapper
	externalValue runtime.Variant
	externalMetadata runtime.ArrayArgumentMetadata
}

func (r *classHostObjectArrayConflictWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	if expected != r.storage.version {
		return r.storage.version, runtime.ErrHostArrayVersionConflict
	}
	r.storage.value = r.externalValue.Clone()
	r.storage.metadata = r.externalMetadata.Clone()
	r.storage.version += "-external"
	return r.storage.version, runtime.ErrHostArrayVersionConflict
}

func TestClassHostTypedObjectArrayConflictPreservesConcurrentHostReplacement(t *testing.T) {
	const (
		typeName = "Customer"
		identity = "project.crm::customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: typeName,
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	initialObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	stagedObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	externalObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	newArray := func(first, second interface{}) runtime.Variant {
		value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
		if err != nil {
			t.Fatalf("create Host Customer array: %v", err)
		}
		if first != nil {
			if err := value.SetArrayAt([]int64{-1}, runtime.ObjectValue(first)); err != nil {
				t.Fatalf("set first Customer element: %v", err)
			}
		}
		if second != nil {
			if err := value.SetArrayAt([]int64{0}, runtime.ObjectValue(second)); err != nil {
				t.Fatalf("set second Customer element: %v", err)
			}
		}
		return value
	}
	initial := newArray(initialObject, initialObject)
	external := newArray(externalObject, externalObject)
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: bounds,
		ObjectTypeName: typeName,
		ObjectTypeIdentity: identity,
	}
	storage := &classHostArrayLeaseStorage{
		value: initial,
		metadata: metadata,
		version: "customer-v1",
	}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostObjectArrayConflictWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
		externalValue: external,
		externalMetadata: metadata,
	}
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: typeName, IsObject: true},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceCustomerThenConflict",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
			{
				Name: "replacement",
				Type: &ast.TypeReference{Name: typeName, IsObject: true},
				Passing: ast.ByVal,
			},
		},
		Body: parseStatementsForContext(
			"Set first(-1) = replacement\n" +
				"Set second(0) = first(-1)",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayConflict"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}
	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "replacement", Value: runtime.ObjectValue(stagedObject)},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("Class Host invocation error = %v; want version conflict", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1-external" {
		t.Fatalf("Host array version = %q; want external version", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("concurrent Host array does not match declared metadata: %v", err)
	}
	for _, index := range []int64{-1, 0} {
		element, err := storage.value.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read concurrent Host element %d: %v", index, err)
		}
		object, err := element.Object()
		if err != nil || object != externalObject {
			t.Fatalf("Host element %d = %p, err=%v; want concurrent replacement %p", index, object, err, externalObject)
		}
		typed, ok := object.(interface{ VBATypeIdentity() string })
		if !ok || typed.VBATypeIdentity() != identity {
			t.Fatalf("Host element %d lost project-qualified identity: %T, provider=%t", index, object, ok)
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_typed_object_array_element_byref_test.go
func TestClassHostTypedObjectArrayElementByRefRejectsWrongClassWithoutCommit(t *testing.T) {
	const (
		customerName = "Customer"
		customerID = "project.crm::customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, module := range []*ast.Module{
		{Name: customerName, Kind: ast.ClassModule},
		{Name: "WrongCustomer", Kind: ast.ClassModule},
	} {
		if err := ctx.RegisterClassModuleWithIdentity("project.crm", module); err != nil {
			t.Fatalf("register class %s: %v", module.Name, err)
		}
	}
	original := &arrayIdentityTestObject{name: customerName, identity: customerID}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("create Host Customer array: %v", err)
	}
	if err := value.SetArrayAt([]int64{0}, runtime.ObjectValue(original)); err != nil {
		t.Fatalf("initialize Host Customer array: %v", err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: bounds,
		ObjectTypeName: customerName,
		ObjectTypeIdentity: customerID,
	}
	storage := &classHostArrayLeaseStorage{value: value, metadata: metadata, version: "customer-v1"}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostVersionedArrayWrapper{storage: storage}

	arrayParameter := &ast.Parameter{
		Name: "items",
		Type: &ast.TypeReference{Name: customerName, IsObject: true},
		Passing: ast.ByRef,
		Dimensions: []*ast.ArrayBound{{}},
	}
	elementParameter := &ast.Parameter{
		Name: "target",
		Type: &ast.TypeReference{Name: customerName, IsObject: true},
		Passing: ast.ByRef,
	}
	replaceElement := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceCustomerElement",
		Parameters: []*ast.Parameter{elementParameter},
		Body: parseStatementsForContext("Set target = New WrongCustomer"),
	}
	arrayAliasParameter := *arrayParameter
	arrayAliasParameter.Name = "itemsAlias"
	outer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ForwardHostCustomerElement",
		Parameters: []*ast.Parameter{arrayParameter, &arrayAliasParameter},
		Body: parseStatementsForContext("ReplaceCustomerElement items(0)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayByRef"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(outer.Name): {outer},
				normalizeIdentifier(replaceElement.Name): {replaceElement},
			},
		},
		fields: NewEnvironment(),
	}
	_, _, invokeErr := instance.invokeNamedProcedure(outer, []HostCallArgument{
		{Name: "items", Value: runtime.Empty(), Reference: lease},
		{Name: "itemsAlias", Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(invokeErr, ErrObjectTypeMismatch) {
		t.Fatalf("Class Host invocation error = %v; want ErrObjectTypeMismatch", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 0 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/0/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1" {
		t.Fatalf("Host version = %q; want unchanged customer-v1", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("Host array metadata validation: %v", err)
	}
	got, err := storage.value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read Host Customer element: %v", err)
	}
	object, err := got.Object()
	if err != nil || object != original {
		t.Fatalf("Host Customer element = %p, err=%v; want original %p", object, err, original)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_typed_object_array_element_forwarding_test.go
// A Host typed object-array element remains a live ByRef location when it is
// forwarded into a nested procedure. The final replacement must be committed
// once for the shared array even though the caller supplied two array aliases.
func TestClassHostTypedObjectArrayElementByRefForwardingCommitsOnce(t *testing.T) {
	const (
		customerName = "Customer"
		customerID   = "project.crm::customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: customerName,
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	original := &arrayIdentityTestObject{name: customerName, identity: customerID}
	replacement := &arrayIdentityTestObject{name: customerName, identity: customerID}
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	value, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("create Host Customer array: %v", err)
	}
	if err := value.SetArrayAt([]int64{-1}, runtime.ObjectValue(original)); err != nil {
		t.Fatalf("initialize Host Customer array: %v", err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: bounds,
		ObjectTypeName: customerName,
		ObjectTypeIdentity: customerID,
	}
	storage := &classHostArrayLeaseStorage{value: value, metadata: metadata, version: "customer-v1"}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostVersionedArrayWrapper{storage: storage}

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: customerName, IsObject: true},
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	replaceElement := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ReplaceCustomerElement",
		Parameters: []*ast.Parameter{
			{Name: "target", Type: &ast.TypeReference{Name: customerName, IsObject: true}, Passing: ast.ByRef},
			{Name: "replacement", Type: &ast.TypeReference{Name: customerName, IsObject: true}, Passing: ast.ByVal},
		},
		Body: parseStatementsForContext("Set target = replacement"),
	}
	outer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "ForwardHostCustomerElement",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
			{Name: "CustomerReplacement", Type: &ast.TypeReference{Name: customerName, IsObject: true}, Passing: ast.ByVal},
		},
		Body: parseStatementsForContext("ReplaceCustomerElement first(-1), CustomerReplacement\nSet second(0) = first(-1)"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostTypedObjectArrayForwarding"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(outer.Name): {outer},
				normalizeIdentifier(replaceElement.Name): {replaceElement},
			},
		},
		fields: NewEnvironment(),
	}
	_, updated, err := instance.invokeNamedProcedure(outer, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "CustomerReplacement", Value: runtime.ObjectValue(replacement)},
	})
	if err != nil {
		t.Fatalf("invoke nested Host object-array ByRef forwarding: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "customer-v1-next" {
		t.Fatalf("Host version = %q; want customer-v1-next", storage.version)
	}
	if err := storage.metadata.ValidateValue(storage.value); err != nil {
		t.Fatalf("committed Host metadata validation: %v", err)
	}
	for _, index := range []int64{-1, 0} {
		got, readErr := storage.value.ArrayAt([]int64{index})
		if readErr != nil {
			t.Fatalf("read committed element %d: %v", index, readErr)
		}
		object, objectErr := got.Object()
		if objectErr != nil || object != replacement {
			t.Fatalf("committed element %d = %p, err=%v; want replacement %p", index, object, objectErr, replacement)
		}
	}
	if len(updated) != 3 {
		t.Fatalf("updated argument count = %d; want 3", len(updated))
	}
	for alias := 0; alias < 2; alias++ {
		for _, index := range []int64{-1, 0} {
			got, readErr := updated[alias].Value.ArrayAt([]int64{index})
			if readErr != nil {
				t.Fatalf("read returned alias %d element %d: %v", alias+1, index, readErr)
			}
			object, objectErr := got.Object()
			if objectErr != nil || object != replacement {
				t.Fatalf("returned alias %d element %d = %p, err=%v; want replacement %p",
					alias+1, index, object, objectErr, replacement)
			}
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_typed_object_array_ownership_conflict_test.go
type classHostOwnedCustomerState struct {
	clones                 int
	releases               int
	nextReferenceID        int
	cloneRefs              map[int]string
	releaseAttemptsByRef   map[int]int
	successfulReleasesByRef map[int]int
	failedReleasesByRef    map[int]int
	cloneAttempts          map[string]int
	releaseFailures        map[string]int
	releaseAttempts        map[string]int
}

var errClassHostOwnedCustomerRelease = errors.New("injected Customer Release failure")

type classHostOwnedCustomer struct {
	state      *classHostOwnedCustomerState
	id         string
	referenceID int
	closed     bool
}

func (o *classHostOwnedCustomer) VBATypeName() string     { return "Customer" }
func (o *classHostOwnedCustomer) VBATypeIdentity() string { return "project.crm::customer" }
func (o *classHostOwnedCustomer) CloneAutomationObjectReference() (runtime.Object, error) {

	o.state.clones++
	o.state.nextReferenceID++
	referenceID := o.state.nextReferenceID
	if o.state.cloneRefs == nil { o.state.cloneRefs = make(map[int]string) }
	o.state.cloneRefs[referenceID] = o.id
	if o.state.cloneAttempts != nil {
		o.state.cloneAttempts[o.id]++
	}
	return &classHostOwnedCustomer{state: o.state, id: o.id, referenceID: referenceID}, nil
}
func (o *classHostOwnedCustomer) Close() error {
	if o.closed {
		return nil
	}

	o.state.releaseAttempts[o.id]++
	if o.state.releaseAttemptsByRef == nil { o.state.releaseAttemptsByRef = make(map[int]int) }
	o.state.releaseAttemptsByRef[o.referenceID]++
	if o.state.releaseFailures[o.id] > 0 {
		o.state.releaseFailures[o.id]--
		if o.state.failedReleasesByRef == nil { o.state.failedReleasesByRef = make(map[int]int) }
		o.state.failedReleasesByRef[o.referenceID]++
		return errClassHostOwnedCustomerRelease
	}
	o.closed = true
	o.state.releases++
	if o.state.successfulReleasesByRef == nil { o.state.successfulReleasesByRef = make(map[int]int) }
	o.state.successfulReleasesByRef[o.referenceID]++
	return nil
}

type classHostOwnedObjectArrayConflictWrapper struct {
	*classHostVersionedArrayWrapper
	external runtime.Variant
}

func (r *classHostOwnedObjectArrayConflictWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	r.storage.value = r.external.Clone()
	r.storage.metadata = metadata.Clone()
	r.storage.version += "-external"
	return r.storage.version, runtime.ErrHostArrayVersionConflict
}

func TestHostProcedureStageCloseRetriesFailedOwnedArrayRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &classHostOwnedCustomerState{
		releaseFailures: map[string]int{"replacement-a": 1},
		releaseAttempts: make(map[string]int),
	}
	object := &classHostOwnedCustomer{state: state, id: "replacement-a"}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}

	stage := &hostProcedureStage{}
	if err := stage.initializeOwned(ctx, array); err != nil {
		t.Fatalf("initialize owned Host stage: %v", err)
	}
	if err := stage.closeOwned(ctx); !errors.Is(err, errClassHostOwnedCustomerRelease) {
		t.Fatalf("close stage error = %v; want injected Release failure", err)
	}
	// The caller-owned array element is transferred as a source snapshot;
	// initializeOwned also creates independent original and current array clones.
	// All three references are therefore released during stage close. The
	// first Release fails once, while the other two complete immediately.
	if got := state.releaseAttempts["replacement-a"]; got != 3 {
		t.Fatalf("initial stage cleanup Release attempts = %d; want 3 (one failed, two succeeded)", got)
	}
	if got := state.releases; got != 2 {
		t.Fatalf("successful stage cleanup Releases = %d; want 2 before Context retry", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext and retry staged Release: %v", err)
	}
	if got := state.releaseAttempts["replacement-a"]; got != 4 {
		t.Fatalf("total staged Release attempts = %d; want 4 including Context retry", got)
	}
	if state.releases != 3 {
		t.Fatalf("successful staged Releases = %d; want 3", state.releases)
	}
	if state.releaseFailures["replacement-a"] != 0 {
		t.Fatalf("remaining injected Release failures = %d; want 0", state.releaseFailures["replacement-a"])
	}
}

func TestClassHostTypedObjectArrayConflictReleasesStagedObjectReferences(t *testing.T) {
	const (
		typeName = "Customer"
		identity = "project.crm::customer"
	)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModuleWithIdentity("project.crm", &ast.Module{
		Name: typeName, Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register Customer class: %v", err)
	}

	state := &classHostOwnedCustomerState{
		cloneAttempts: make(map[string]int),
		releaseFailures: map[string]int{"replacement-a": 1, "replacement-b": 1},
		releaseAttempts: make(map[string]int),
	}
	initialObject := &classHostOwnedCustomer{state: state, id: "initial"}
	initial, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{-1}, runtime.ObjectValue(initialObject)); err != nil { t.Fatal(err) }
	externalObject := &arrayIdentityTestObject{name: typeName, identity: identity}
	external, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -1, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := external.SetArrayAt([]int64{-1}, runtime.ObjectValue(externalObject)); err != nil { t.Fatal(err) }

	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(), Bounds: bounds,
		ObjectTypeName: typeName, ObjectTypeIdentity: identity,
	}
	storage := &classHostArrayLeaseStorage{value: initial, metadata: metadata, version: "customer-v1"}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostOwnedObjectArrayConflictWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
		external: external,
	}

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Type: &ast.TypeReference{Name: typeName, IsObject: true},
			Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "StageOwnedCustomerThenConflict",
		Parameters: []*ast.Parameter{
			arrayParameter("first"), arrayParameter("second"),
			{Name: "replacementA", Type: &ast.TypeReference{Name: typeName, IsObject: true}, Passing: ast.ByVal},
			{Name: "replacementB", Type: &ast.TypeReference{Name: typeName, IsObject: true}, Passing: ast.ByVal},
		},
		Body: parseStatementsForContext("Set first(-1) = replacementA: Set first(0) = replacementB"),
	}
	replacementA := &classHostOwnedCustomer{state: state, id: "replacement-a"}
	replacementB := &classHostOwnedCustomer{state: state, id: "replacement-b"}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostOwnedObjectArrayConflict"},
			procedures: map[string][]*ast.ProcedureDeclaration{normalizeIdentifier(procedure.Name): {procedure}},
		},
		fields: NewEnvironment(),
	}

	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
		{Name: "replacementA", Value: runtime.ObjectValue(replacementA)},
		{Name: "replacementB", Value: runtime.ObjectValue(replacementB)},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v; want Host array version conflict", invokeErr)
	}
	if !errors.Is(invokeErr, errClassHostOwnedCustomerRelease) {
		t.Fatalf("invoke error = %v; want staged-reference Release failure to remain observable", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 || storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("lease/snapshot/CAS/legacy writes = %d/%d/%d/%d/%d; want 1/1/1/1/0",
			storage.leaseAcquires, storage.leaseReleases, storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if err := instance.dispose(); err != nil { t.Fatalf("dispose Class instance: %v", err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close EvaluationContext: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(initial); err != nil { t.Fatalf("release original Host array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(external); err != nil { t.Fatalf("release external Host array: %v", err) }
	if state.clones == 0 {
		t.Fatal("test did not acquire any owned object references")
	}
	for _, id := range []string{"replacement-a", "replacement-b"} {
		if state.releaseFailures[id] != 0 {
			t.Fatalf("context teardown did not retry staged replacement %q Release; remaining injected failures=%d", id, state.releaseFailures[id])
		}
		if state.releaseAttempts[id] < 2 {
			t.Fatalf("staged replacement %q Release attempts = %d; want failed attempt plus teardown retry", id, state.releaseAttempts[id])
		}
	}
	if state.releases != state.clones {
		t.Fatalf("owned object references leaked after CAS conflict: AddRef=%d Release=%d cloneAttempts=%v releaseAttempts=%v cloneRefs=%v releaseAttemptsByRef=%v successfulReleasesByRef=%v failedReleasesByRef=%v remainingFailures=%v",
			state.clones, state.releases, state.cloneAttempts, state.releaseAttempts, state.cloneRefs,
			state.releaseAttemptsByRef, state.successfulReleasesByRef, state.failedReleasesByRef, state.releaseFailures)
	}
	for referenceID, logicalID := range state.cloneRefs {
		if got := state.successfulReleasesByRef[referenceID]; got != 1 {
			t.Errorf("owned clone %s reference #%d successful Releases = %d; want exactly 1 (attempts=%d failures=%d)",
				logicalID, referenceID, got, state.releaseAttemptsByRef[referenceID], state.failedReleasesByRef[referenceID])
		}
	}
}

// Source: internal/interpreter/class_host_versioned_udt_array_alias_test.go
func TestClassHostVersionedUDTArrayAliasesCommitNestedFieldMutationOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	recordType := &ast.TypeReference{Name: "ItemRecord"}
	module := &ast.Module{
		Name: "ClassHostVersionedUDTArrayAliases",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ItemRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}
	identity := ctx.userTypeIdentity("ItemRecord")
	if identity == "" {
		t.Fatal("missing ItemRecord declaration identity")
	}
	defaultRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(0)})
	record := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(5)})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, defaultRecord)
	if err != nil {
		t.Fatalf("create Host UDT array: %v", err)
	}
	if err := array.SetArrayAt([]int64{-1}, record); err != nil {
		t.Fatalf("initialize Host UDT array: %v", err)
	}
	storage := &classHostArrayLeaseStorage{
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultRecord,
			Bounds: bounds,
			ElementTypeIdentity: identity,
		},
		version: "udt-v1",
	}
	leaseWrapper := &classHostArrayLeaseWrapper{storage: storage}
	versionedWrapper := &classHostVersionedArrayWrapper{storage: storage}

	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: recordType,
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateUDTArrayAliases",
		Parameters: []*ast.Parameter{
			arrayParameter("first"),
			arrayParameter("second"),
		},
		Body: parseStatementsForContext(
			"first(-1).Value = first(-1).Value + 1\n" +
				"second(-1).Value = second(-1).Value + 10",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostVersionedUDTArrayAliases"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: leaseWrapper},
		{Name: "second", Value: runtime.Empty(), Reference: versionedWrapper},
	})
	if err != nil {
		t.Fatalf("invoke Class Host UDT array aliases: %v", err)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "udt-v1-next" {
		t.Fatalf("Host UDT array version = %q; want udt-v1-next", storage.version)
	}
	gotBounds, err := storage.value.ArrayBounds()
	if err != nil || len(gotBounds) != 1 || gotBounds[0] != bounds[0] {
		t.Fatalf("Host UDT array bounds = %#v, %v; want %#v", gotBounds, err, bounds)
	}
	gotRecord, err := storage.value.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatalf("read committed UDT element: %v", err)
	}
	gotValue, err := gotRecord.Field("Value")
	if err != nil {
		t.Fatalf("read committed UDT field: %v", err)
	}
	if got, valueErr := gotValue.Int64(); valueErr != nil || got != 16 {
		t.Fatalf("committed UDT Value = %v, %v; want 16", gotValue, valueErr)
	}
	if gotIdentity, identityErr := gotRecord.UserDefinedTypeIdentity(); identityErr != nil || gotIdentity != identity {
		t.Fatalf("committed UDT identity = %q, %v; want %q", gotIdentity, identityErr, identity)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		element, elementErr := argument.Value.ArrayAt([]int64{-1})
		if elementErr != nil {
			t.Fatalf("read updated argument %d: %v", index+1, elementErr)
		}
		field, fieldErr := element.Field("Value")
		if fieldErr != nil {
			t.Fatalf("read updated argument %d field: %v", index+1, fieldErr)
		}
		if got, valueErr := field.Int64(); valueErr != nil || got != 16 {
			t.Fatalf("updated argument %d UDT field = %v, %v; want 16", index+1, field, valueErr)
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}

// Source: internal/interpreter/class_host_versioned_udt_array_conflict_test.go
type classHostUDTArrayConflictWrapper struct {
	*classHostVersionedArrayWrapper
	externalValue runtime.Variant
	externalMetadata runtime.ArrayArgumentMetadata
}

func (r *classHostUDTArrayConflictWrapper) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	r.storage.compares++
	if expected != r.storage.version {
		return r.storage.version, runtime.ErrHostArrayVersionConflict
	}
	// Model a concurrent Host-side replacement between the VBA snapshot and
	// publication. The adapter must preserve this newer value, not overwrite it.
	r.storage.value = r.externalValue.Clone()
	r.storage.metadata = r.externalMetadata.Clone()
	r.storage.version = r.storage.version + "-external"
	return r.storage.version, runtime.ErrHostArrayVersionConflict
}

func TestClassHostVersionedUDTArrayConflictPreservesConcurrentHostReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	recordType := &ast.TypeReference{Name: "ItemRecord"}
	module := &ast.Module{
		Name: "ClassHostVersionedUDTArrayConflict",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ItemRecord",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}
	identity := ctx.userTypeIdentity("ItemRecord")
	defaultRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(0)})
	initialRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(5)})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}}
	initial, err := runtime.ArrayWithBounds(bounds, defaultRecord)
	if err != nil {
		t.Fatalf("create initial UDT array: %v", err)
	}
	if err := initial.SetArrayAt([]int64{-1}, initialRecord); err != nil {
		t.Fatalf("initialize initial UDT array: %v", err)
	}
	storage := &classHostArrayLeaseStorage{
		value: initial,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultRecord,
			Bounds: bounds,
			ElementTypeIdentity: identity,
		},
		version: "udt-v1",
	}
	externalRecord := runtime.UserDefinedValueWithIdentity("ItemRecord", identity,
		map[string]runtime.Variant{"Value": runtime.Long(777)})
	external, err := runtime.ArrayWithBounds(bounds, defaultRecord)
	if err != nil {
		t.Fatalf("create concurrent UDT array: %v", err)
	}
	if err := external.SetArrayAt([]int64{-1}, externalRecord); err != nil {
		t.Fatalf("initialize concurrent UDT array: %v", err)
	}
	lease := &classHostArrayLeaseWrapper{storage: storage}
	versioned := &classHostUDTArrayConflictWrapper{
		classHostVersionedArrayWrapper: &classHostVersionedArrayWrapper{storage: storage},
		externalValue: external,
		externalMetadata: runtime.ArrayArgumentMetadata{
			ElementDefault: defaultRecord,
			Bounds: bounds,
			ElementTypeIdentity: identity,
		},
	}
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: recordType,
			Passing: ast.ByRef,
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateConflictingUDTArray",
		Parameters: []*ast.Parameter{arrayParameter("first"), arrayParameter("second")},
		Body: parseStatementsForContext(
			"first(-1).Value = first(-1).Value + 1\n" +
				"second(-1).Value = second(-1).Value + 10",
		),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: module.Name},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, _, invokeErr := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Empty(), Reference: lease},
		{Name: "second", Value: runtime.Empty(), Reference: versioned},
	})
	if !errors.Is(invokeErr, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("Class Host invocation error = %v; want Host array version conflict", invokeErr)
	}
	if storage.leaseAcquires != 1 || storage.leaseReleases != 1 {
		t.Fatalf("Lease acquire/release = %d/%d; want 1/1", storage.leaseAcquires, storage.leaseReleases)
	}
	if storage.snapshots != 1 || storage.compares != 1 || storage.legacyWrites != 0 {
		t.Fatalf("snapshot/CAS/legacy writes = %d/%d/%d; want 1/1/0",
			storage.snapshots, storage.compares, storage.legacyWrites)
	}
	if storage.version != "udt-v1-external" {
		t.Fatalf("Host array version = %q; want concurrent external version", storage.version)
	}
	got, err := storage.value.ArrayAt([]int64{-1})
	if err != nil {
		t.Fatalf("read concurrent Host array element: %v", err)
	}
	field, err := got.Field("Value")
	if err != nil {
		t.Fatalf("read concurrent UDT field: %v", err)
	}
	if value, valueErr := field.Int64(); valueErr != nil || value != 777 {
		t.Fatalf("concurrent Host UDT field = %v, %v; want 777 (stale VBA value must not overwrite it)", field, valueErr)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose Class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
