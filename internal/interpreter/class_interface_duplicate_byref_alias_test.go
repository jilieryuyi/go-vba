package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Replacing an interface reference through one of two aliased ByRef
// parameters must be immediately observable through the other parameter.
func TestDuplicateInterfaceByRefArgumentsShareReferenceReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "ISharedByRefTarget", Kind: ast.ClassModule}
	first := &ast.Module{Name: "FirstSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	second := &ast.Module{Name: "SecondSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	helper := &ast.Module{
		Name: "SharedInterfaceByRefHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceAndObserveAlias",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set writer = New SecondSharedByRefTarget\n" +
						"If observer Is writer Then\n" +
						"    Set observer = New FirstSharedByRefTarget\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, first, second}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As ISharedByRefTarget\nSet target = New FirstSharedByRefTarget",
	)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceAndObserveAlias target, target")); err != nil {
		t.Fatalf("invoke with duplicate interface ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface variable: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if name := object.VBATypeName(); name != "FirstSharedByRefTarget" {
		t.Fatalf("caller reference = %q, want FirstSharedByRefTarget; second alias must observe the first replacement", name)
	}
}


// Host-facing class invocation must stage duplicate caller references as one
// logical location: a write through the first ByRef parameter is immediately
// visible through the second, and the final shared value is committed once.
func TestHostClassInvocationDuplicateByRefArgumentsShareEnvironmentStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostDuplicateByRef", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostDuplicateByRef"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
	defer func() { if err := env.Close(); err != nil { t.Errorf("close Environment: %v", err) } }()
	reference, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	supplied := []HostCallArgument{
		{Name: "writer", Value: runtime.Long(1), Reference: reference},
		{Name: "observer", Value: runtime.Long(1), Reference: reference},
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", supplied)
	if err != nil { t.Fatalf("invoke duplicate ByRef aliases: %v", err) }
	got, err := env.Get("counter")
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 12 {
		t.Fatalf("caller counter = %d, want 12 (second alias must observe first alias write)", number)
	}
	for i, argument := range updated {
		if number, _ := argument.Value.Int64(); number != 12 {
			t.Errorf("updated argument %d = %v, want shared value 12", i, argument.Value)
		}
	}
}


type failingHostArgumentReference struct {
	identity string
	value runtime.Variant
	writeErrByCall map[int]error
	writeErr error
	reads int
	writes int
	identityReads int
	storageIdentityReads int
}

func (r *failingHostArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *failingHostArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	if err := r.writeErrByCall[r.writes]; err != nil { return err }
	if r.writeErr != nil { return r.writeErr }
	r.value = value.Clone()
	return nil
}

func (r *failingHostArgumentReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// If a later Host ByRef publication fails and compensation also fails, callers
// must be able to inspect both causes with errors.Is/errors.As rather than
// parsing a formatted suffix.
func TestHostClassByRefWritebackPreservesCommitAndCompensationErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefCompensation", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefCompensation"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	commitErr := errors.New("second destination rejected commit")
	rollbackErr := errors.New("first destination rejected compensation")
	first := &failingHostArgumentReference{
		identity: "first-location", value: runtime.Long(10),
		writeErrByCall: map[int]error{2: rollbackErr},
	}
	second := &failingHostArgumentReference{
		identity: "second-location", value: runtime.Long(20), writeErr: commitErr,
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateBoth", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if err == nil { t.Fatal("expected second Host ByRef publication to fail") }
	if !errors.Is(err, commitErr) {
		t.Fatalf("writeback error does not preserve commit cause: %v", err)
	}
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("writeback error does not preserve compensation cause: %v", err)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first destination = %d after failed compensation, want still-published 11", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination = %d, want unchanged 20", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write counts first=%d second=%d, want commit plus compensation attempts", first.writes, second.writes)
	}
}


type countedHostByRefIdentityReference struct {
	identity string
	value    runtime.Variant
	reads    int
	writes   int
}

func (r *countedHostByRefIdentityReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *countedHostByRefIdentityReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *countedHostByRefIdentityReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostClassInvocationExplicitIdentitySnapshotsAndCommitsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostExplicitIdentityByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostExplicitIdentityByRef"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	reference := &countedHostByRefIdentityReference{
		identity: "shared-host-location",
		value:    runtime.Long(5),
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: reference},
		{Name: "observer", Value: runtime.Long(5), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke aliased Host ByRef arguments: %v", err)
	}
	if reference.reads != 1 {
		t.Fatalf("Host reference reads = %d, want one snapshot for the shared location", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("Host reference writes = %d, want one commit for the shared location", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 16 {
		t.Fatalf("Host value = %d, want 16 after both aliases mutate shared staged storage", got)
	}
	for i, argument := range updated {
		if got, _ := argument.Value.Int64(); got != 16 {
			t.Errorf("updated argument %d = %d, want shared value 16", i, got)
		}
	}
}

func TestHostClassInvocationRejectsIncompatibleExplicitIdentityBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostIncompatibleIdentityByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "AcceptAliases",
				Parameters: []*ast.Parameter{
					{Name: "number", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "text", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("number = number + 1\ntext = text & \"!\""),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostIncompatibleIdentityByRef"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	reference := &countedHostByRefIdentityReference{
		identity: "one-physical-location",
		value:    runtime.Long(5),
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("AcceptAliases", []HostCallArgument{
		{Name: "number", Value: runtime.Long(5), Reference: reference},
		{Name: "text", Value: runtime.String("5"), Reference: reference},
	})
	if err == nil {
		t.Fatal("incompatible declarations sharing one Host identity must be rejected")
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("Host callbacks before alias declaration rejection: reads=%d writes=%d, want 0/0",
			reference.reads, reference.writes)
	}
}


func TestHostClassInvocationAliasedCommitFailureCreatesOneRetryableCompensation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostAliasedByRefCompensation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedByRefCompensation"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	commitErr := errors.New("shared Host location rejected commit")
	compensationErr := errors.New("shared Host location rejected compensation")
	reference := &failingHostArgumentReference{
		identity: "one-shared-location",
		value:    runtime.Long(5),
		writeErrByCall: map[int]error{
			1: commitErr,
			2: compensationErr,
		},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: reference},
		{Name: "observer", Value: runtime.Long(5), Reference: reference},
	})
	if err == nil {
		t.Fatal("expected shared Host commit and compensation to fail")
	}
	if !errors.Is(err, commitErr) || !errors.Is(err, compensationErr) {
		t.Fatalf("writeback error lost commit or compensation cause: %v", err)
	}
	var writebackErr *HostByRefWritebackError
	if !errors.As(err, &writebackErr) {
		t.Fatalf("writeback error type = %T, want *HostByRefWritebackError", err)
	}
	if writebackErr.PendingCompensations != 1 {
		t.Fatalf("pending compensations in writeback error = %d, want one shared-location task",
			writebackErr.PendingCompensations)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("recovery queue size = %d, want one task for the aliased location", got)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ArgumentIndex != 1 {
		t.Fatalf("recovery tasks = %+v, want one task attributed to first argument", tasks)
	}
	if reference.writes != 2 {
		t.Fatalf("Host writes before retry = %d, want commit plus one compensation attempt", reference.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry shared-location compensation: %v", err)
	}
	if reference.writes != 3 {
		t.Fatalf("Host writes after retry = %d, want exactly one additional restore", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 5 {
		t.Fatalf("Host value after compensation retry = %d, want original value 5", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("recovery queue after retry = %d, want 0", got)
	}
}


type aliasRecoveryLeaseCapability struct {
	identity string
	acquires int
	releases int
}

func (r *aliasRecoveryLeaseCapability) ArgumentReferenceIdentity() string {
	return r.identity
}

func (r *aliasRecoveryLeaseCapability) Read() (runtime.Variant, error) {
	return runtime.Variant{}, errors.New("lease-only alias wrapper must not be used for reads")
}

func (r *aliasRecoveryLeaseCapability) Write(runtime.Variant) error {
	return errors.New("lease-only alias wrapper must not be used for writes")
}

func (r *aliasRecoveryLeaseCapability) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquires++
	return func() error {
		r.releases++
		return nil
	}, nil
}

func TestHostClassAliasedByRefNegotiatesRecoveryLeaseAcrossWrappers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostAliasedRecoveryLease",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedRecoveryLease"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	commitErr := errors.New("shared Host location rejected commit")
	compensationErr := errors.New("shared Host location rejected compensation")
	first := &failingHostArgumentReference{
		identity: "shared-location",
		value: runtime.Long(5),
		writeErrByCall: map[int]error{1: commitErr, 2: compensationErr},
	}
	// The first wrapper owns Read/Write, while a later wrapper for the same
	// physical identity contributes the optional recovery-lease capability.
	leaseProvider := &aliasRecoveryLeaseCapability{identity: "shared-location"}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: first},
		{Name: "observer", Value: runtime.Long(5), Reference: leaseProvider},
	})
	if err == nil {
		t.Fatal("expected commit and compensation to fail")
	}
	if !errors.Is(err, commitErr) || !errors.Is(err, compensationErr) {
		t.Fatalf("writeback error lost commit or compensation cause: %v", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 {
		t.Fatalf("pending recovery tasks = %d, want one shared-location task", len(tasks))
	}
	if !tasks[0].RecoveryLeaseHeld {
		t.Fatal("recovery lease from the later alias wrapper was not acquired")
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 0 {
		t.Fatalf("lease acquire/release counts before retry = %d/%d, want 1/0",
			leaseProvider.acquires, leaseProvider.releases)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry shared Host compensation: %v", err)
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 1 {
		t.Fatalf("lease acquire/release counts after retry = %d/%d, want 1/1",
			leaseProvider.acquires, leaseProvider.releases)
	}
	if got, _ := first.value.Int64(); got != 5 {
		t.Fatalf("Host value after retry = %d, want original value 5", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", got)
	}
}


// A recovery lease supplied by a later alias wrapper remains part of the
// shared-location recovery task until its release callback succeeds. A failed
// release must not cause the Host value to be restored a second time.
type retryableAliasRecoveryLeaseCapability struct {
	aliasRecoveryLeaseCapability
	releaseFailures map[int]error
}

func (r *retryableAliasRecoveryLeaseCapability) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquires++
	return func() error {
		r.releases++
		return r.releaseFailures[r.releases]
	}, nil
}

func TestHostClassAliasedByRefRetainsLaterWrapperLeaseAfterReleaseFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAliasedRecoveryLeaseRelease",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedRecoveryLeaseRelease"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}

	commitErr := errors.New("shared Host location rejected commit")
	compensationErr := errors.New("shared Host location rejected compensation")
	releaseErr := errors.New("shared Host recovery lease release failed")
	first := &failingHostArgumentReference{
		identity: "shared-location-release",
		value: runtime.Long(5),
		writeErrByCall: map[int]error{1: commitErr, 2: compensationErr},
	}
	leaseProvider := &retryableAliasRecoveryLeaseCapability{
		aliasRecoveryLeaseCapability: aliasRecoveryLeaseCapability{identity: "shared-location-release"},
		releaseFailures: map[int]error{1: releaseErr},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: first},
		{Name: "observer", Value: runtime.Long(5), Reference: leaseProvider},
	})
	if err == nil || !errors.Is(err, commitErr) || !errors.Is(err, compensationErr) {
		t.Fatalf("initial writeback error = %v, want commit and compensation causes", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending recovery tasks = %d, want 1", got)
	}

	if err := instance.RetryHostByRefCompensation(); err == nil || !errors.Is(err, releaseErr) {
		t.Fatalf("first recovery retry error = %v, want lease release failure", err)
	}
	if got, _ := first.value.Int64(); got != 5 {
		t.Fatalf("Host value after restore = %d, want original value 5", got)
	}
	if first.writes != 3 {
		t.Fatalf("Host writes after release failure = %d, want commit, compensation, and one restore", first.writes)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending recovery tasks after release failure = %d, want retained task", got)
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 1 {
		t.Fatalf("lease acquire/release counts after first retry = %d/%d, want 1/1",
			leaseProvider.acquires, leaseProvider.releases)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained lease release: %v", err)
	}
	if first.writes != 3 {
		t.Fatalf("Host writes after lease release retry = %d, want no duplicate restore", first.writes)
	}
	if leaseProvider.acquires != 1 || leaseProvider.releases != 2 {
		t.Fatalf("lease acquire/release counts after final retry = %d/%d, want 1/2",
			leaseProvider.acquires, leaseProvider.releases)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after final retry = %d, want 0", got)
	}
}


func TestHostClassAliasedByRefReadsSharedSnapshotOnlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostAliasedSingleSnapshot",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostAliasedSingleSnapshot"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class object = %T, want *classInstance", object)
	}
	reference := &failingHostArgumentReference{
		identity: "single-snapshot-location",
		value: runtime.Long(5),
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", []HostCallArgument{
		{Name: "writer", Value: runtime.Long(5), Reference: reference},
		{Name: "observer", Value: runtime.Long(5), Reference: reference},
	})
	if err != nil {
		t.Fatalf("invoke aliased ByRef procedure: %v", err)
	}
	if reference.reads != 1 {
		t.Fatalf("Host reads = %d, want exactly one shared transaction snapshot", reference.reads)
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes = %d, want one commit for shared storage", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 16 {
		t.Fatalf("Host value = %d, want 16 after both aliases update shared value", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
}


type classHostArrayArgumentReference struct {
	identity string
	value runtime.Variant
	metadata runtime.ArrayArgumentMetadata
	reads int
	writes int
	identityReads int
	storageIdentityReads int
}

func (r *classHostArrayArgumentReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}
func (r *classHostArrayArgumentReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	bounds, err := value.ArrayBounds()
	if err != nil { return err }
	r.metadata.Bounds = append([]runtime.ArrayBound(nil), bounds...)
	return nil
}
func (r *classHostArrayArgumentReference) ArgumentReferenceIdentity() string {
	r.identityReads++
	return r.identity
}
func (r *classHostArrayArgumentReference) ArrayStorageIdentity() string {
	r.storageIdentityReads++
	return r.identity
}
func (r *classHostArrayArgumentReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

func TestHostClassByRefArrayPreservesDeclarationMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostClassByRefArray",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "ResizeWrongRank",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2, 0 To 1)"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "IncrementArray",
				Parameters: []*ast.Parameter{{
					Name: "values",
					Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef,
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostClassByRefArray"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(41)); err != nil { t.Fatal(err) }
	reference := &classHostArrayArgumentReference{
		identity: "class-array-storage",
		value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	if _, _, err := instance.InvokeMemberWithNamedArguments("ResizeWrongRank", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}}); err == nil {
		t.Fatal("ReDim with a rank different from the declared Host array parameter should fail")
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("Host reads/writes after rejected rank change = %d/%d, want 1/0", reference.reads, reference.writes)
	}
	// Count the valid invocation independently: callback capabilities must
	// be sampled once per invocation, not once for the lifetime of the wrapper.
	reference.reads = 0
	reference.identityReads = 0
	reference.storageIdentityReads = 0
	if _, _, err := instance.InvokeMemberWithNamedArguments("IncrementArray", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}}); err != nil {
		t.Fatalf("invoke class ByRef array member: %v", err)
	}
	if reference.reads != 1 || reference.writes != 1 {
		t.Fatalf("Host array reads/writes = %d/%d, want 1/1", reference.reads, reference.writes)
	}
	if reference.identityReads != 1 || reference.storageIdentityReads != 1 {
		t.Fatalf("Host array identity callbacks = %d/%d, want 1/1", reference.identityReads, reference.storageIdentityReads)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("Host array metadata bounds = %#v, want [0 To 2]", reference.metadata.Bounds)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if n, _ := got.Int64(); n != 42 {
		t.Fatalf("Host array element = %v, want 42", got)
	}
}


type classVersionedHostArrayReference struct {
	*classHostArrayArgumentReference
	version string
	casWrites int
	failCAS bool
	transactionIdentity string
}

func (r *classVersionedHostArrayReference) HostArgumentTransactionIdentity() string {
	return r.transactionIdentity
}

func (r *classVersionedHostArrayReference) ReadArrayWithMetadataAndVersion() (runtime.Variant, runtime.ArrayArgumentMetadata, string, error) {
	return r.value.Clone(), r.metadata.Clone(), r.version, nil
}

func (r *classVersionedHostArrayReference) CompareAndWriteArray(expected string, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (string, error) {
	if r.failCAS || expected != r.version {
		return r.version, runtime.ErrHostArrayVersionConflict
	}
	r.value = value.Clone()
	r.metadata = metadata.Clone()
	r.version = r.version + "-next"
	r.casWrites++
	return r.version, nil
}

func TestHostClassByRefArrayUsesVersionedAtomicWriteback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VersionedHostClassArray",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef, IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New VersionedHostClassArray"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(8)); err != nil { t.Fatal(err) }
	base := &classHostArrayArgumentReference{
		identity: "versioned-class-array", value: array,
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.Long(0),
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	reference := &classVersionedHostArrayReference{classHostArrayArgumentReference: base, version: "v1"}
	if _, _, err := instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}}); err != nil {
		t.Fatalf("invoke versioned class ByRef array: %v", err)
	}
	if reference.casWrites != 1 {
		t.Fatalf("CompareAndWriteArray calls = %d, want 1", reference.casWrites)
	}
	if reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("legacy Read/Write calls = %d/%d, want 0/0", reference.reads, reference.writes)
	}
	if reference.version != "v1-next" {
		t.Fatalf("version = %q, want v1-next", reference.version)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) {
		t.Fatalf("committed bounds = %#v, want [0 To 2]", reference.metadata.Bounds)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if n, _ := got.Int64(); n != 9 {
		t.Fatalf("committed element = %v, want 9", got)
	}
}


func TestHostClassByRefArrayCASConflictDoesNotBlindWrite(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ConflictingHostClassArray", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"},
					Passing: ast.ByRef, IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ConflictingHostClassArray"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(17)); err != nil { t.Fatal(err) }
	base := &classHostArrayArgumentReference{
		identity: "conflicting-class-array", value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
	}
	reference := &classVersionedHostArrayReference{classHostArrayArgumentReference: base, version: "v1", failCAS: true}
	_, _, err = instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{{
		Name: "values", Value: array.Clone(), Reference: reference,
	}})
	if !errors.Is(err, runtime.ErrHostArrayVersionConflict) {
		t.Fatalf("invoke error = %v, want version conflict", err)
	}
	if reference.casWrites != 0 || reference.reads != 0 || reference.writes != 0 {
		t.Fatalf("CAS/legacy callback counts = %d/%d/%d, want 0/0/0", reference.casWrites, reference.reads, reference.writes)
	}
	if reference.version != "v1" {
		t.Fatalf("version = %q, want unchanged v1", reference.version)
	}
	if len(reference.metadata.Bounds) != 1 || reference.metadata.Bounds[0] != (runtime.ArrayBound{Lower: 0, Upper: 1}) {
		t.Fatalf("conflicted metadata bounds = %#v, want original bounds", reference.metadata.Bounds)
	}
	got, err := reference.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if n, _ := got.Int64(); n != 17 {
		t.Fatalf("conflicted Host element = %v, want unchanged 17", got)
	}
}


type classLeaseHostArrayReference struct {
	*classHostArrayArgumentReference
	transactionIdentity string
	acquires int
	releases int
}

func (r *classLeaseHostArrayReference) HostArgumentTransactionIdentity() string {
	return r.transactionIdentity
}

func (r *classLeaseHostArrayReference) AcquireArgumentLease() (func() error, error) {
	r.acquires++
	return func() error {
		r.releases++
		return nil
	}, nil
}


func TestHostClassByRefArraySharesMatchingLeaseAndVersionedDomain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MatchingLeaseArrayDomain", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
					{Name: "mirror", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
				},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New MatchingLeaseArrayDomain"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(23)); err != nil { t.Fatal(err) }
	versioned := &classVersionedHostArrayReference{
		classHostArrayArgumentReference: &classHostArrayArgumentReference{
			identity: "same-storage", value: array,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
		},
		version: "v1", transactionIdentity: "same-transaction",
	}
	lease := &classLeaseHostArrayReference{
		classHostArrayArgumentReference: &classHostArrayArgumentReference{
			identity: "same-storage", value: array,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
		},
		transactionIdentity: "same-transaction",
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{
		{Name: "values", Value: array.Clone(), Reference: versioned},
		{Name: "mirror", Value: array.Clone(), Reference: lease},
	})
	if err != nil { t.Fatalf("invoke matching transaction domain: %v", err) }
	if lease.acquires != 1 || lease.releases != 1 {
		t.Fatalf("lease acquire/release = %d/%d, want 1/1", lease.acquires, lease.releases)
	}
	if versioned.casWrites != 1 || versioned.writes != 0 || versioned.reads != 0 {
		t.Fatalf("versioned CAS/legacy callbacks = %d/%d/%d, want 1/0/0", versioned.casWrites, versioned.writes, versioned.reads)
	}
	if versioned.version != "v1-next" {
		t.Fatalf("version = %q, want v1-next", versioned.version)
	}
	bounds, err := versioned.metadata.BoundsSnapshot()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0].Lower != 0 || bounds[0].Upper != 2 {
		t.Fatalf("committed bounds = %#v, want 0 To 2", bounds)
	}
	got, err := versioned.value.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if number, ok := got.Int64(); !ok || number != 24 {
		t.Fatalf("committed element = %v, want 24", got)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }
}

func TestHostClassByRefArrayRejectsMismatchedLeaseTransactionDomain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MismatchedLeaseArrayDomain", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Resize",
				Parameters: []*ast.Parameter{
					{Name: "values", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
					{Name: "mirror", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}}},
				},
				Body: parseStatementsForContext("ReDim Preserve values(0 To 2)\nvalues(0) = values(0) + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New MismatchedLeaseArrayDomain"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.Long(23)); err != nil { t.Fatal(err) }
	base := &classHostArrayArgumentReference{
		identity: "shared-storage-domain", value: array,
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
	}
	versioned := &classVersionedHostArrayReference{classHostArrayArgumentReference: base, version: "v1", transactionIdentity: "version-domain"}
	lease := &classLeaseHostArrayReference{
		classHostArrayArgumentReference: &classHostArrayArgumentReference{
			identity: "shared-storage-domain", value: array,
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}}},
		},
		transactionIdentity: "different-lease-domain",
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("Resize", []HostCallArgument{
		{Name: "values", Value: array.Clone(), Reference: versioned},
		{Name: "mirror", Value: array.Clone(), Reference: lease},
	})
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("invoke error = %v, want unsupported transaction-domain error", err)
	}
	if lease.acquires != 0 || lease.releases != 0 {
		t.Fatalf("lease acquire/release = %d/%d, want 0/0 before identity validation", lease.acquires, lease.releases)
	}
	if versioned.casWrites != 0 || versioned.reads != 0 || versioned.writes != 0 {
		t.Fatalf("versioned CAS/legacy callbacks = %d/%d/%d, want 0/0/0", versioned.casWrites, versioned.reads, versioned.writes)
	}
	if lease.reads != 0 || lease.writes != 0 {
		t.Fatalf("lease wrapper reads/writes = %d/%d, want 0/0", lease.reads, lease.writes)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatal(err) }
}
