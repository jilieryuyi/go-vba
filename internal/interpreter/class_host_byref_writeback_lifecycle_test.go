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
