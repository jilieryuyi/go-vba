package interpreter

import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type blockingHostProcedureReference struct {
	entered chan struct{}
	release chan struct{}
	once sync.Once
}

func (r *blockingHostProcedureReference) Read() (runtime.Variant, error) {
	r.once.Do(func() { close(r.entered) })
	<-r.release
	return runtime.Long(4), nil
}

func (*blockingHostProcedureReference) Write(runtime.Variant) error { return nil }
func (*blockingHostProcedureReference) ArgumentReferenceIdentity() string {
	return "blocking-host-procedure-reference"
}

func TestHostProcedureInvocationAdmissionIsConcurrencySafe(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostInvocationAdmission",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	reference := &blockingHostProcedureReference{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	firstDone := make(chan error, 1)
	go func() {
		_, _, err := ctx.InvokePublicProcedureWithHostArguments(
			"HostInvocationAdmission", "Increment",
			[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
		)
		firstDone <- err
	}()
	<-reference.entered

	_, _, secondErr := ctx.InvokePublicProcedureWithHostArguments(
		"HostInvocationAdmission", "Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(secondErr, ErrHostArgumentInvocationReentrant) {
		t.Fatalf("concurrent invocation error = %v, want ErrHostArgumentInvocationReentrant", secondErr)
	}

	close(reference.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first invocation failed after release: %v", err)
	}
	if !ctx.hostArgumentInvocationActive.Load() {
		t.Fatal("invocation admission flag remained set after invocation completed")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after invocation: %v", err)
	}
}
