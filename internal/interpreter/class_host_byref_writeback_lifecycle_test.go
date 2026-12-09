package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
