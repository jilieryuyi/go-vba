package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type failingByRefHostProperty struct {
	reads  int
	writes int
	err    error
}

func (o *failingByRefHostProperty) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Value") {
		return runtime.Variant{}, fmt.Errorf("unknown member %s", name)
	}
	o.reads++
	return runtime.Variant{}, o.err
}

func (o *failingByRefHostProperty) LetMember(name string, value runtime.Variant) error {
	if !strings.EqualFold(name, "Value") {
		return fmt.Errorf("unknown member %s", name)
	}
	o.writes++
	return nil
}

func (o *failingByRefHostProperty) SetMember(name string, value runtime.Variant) error {
	return o.LetMember(name, value)
}

// A failed Host Property Get is an argument-capture failure. It must be
// reported once, before later argument expressions execute; retrying the
// getter during validation would duplicate external side effects and obscure
// the original adapter error.
func TestByRefHostPropertyGetterFailureIsNotRetriedDuringArgumentBinding(t *testing.T) {
	getErr := errors.New("property getter failed")
	host := &failingByRefHostProperty{err: getErr}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByRefHostPropertyGetterFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "NoOp",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "trigger", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "LaterArgument",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("obj.Value = 20\nLaterArgument = 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("NoOp(obj.Value, LaterArgument())"))
	if !errors.Is(err, getErr) {
		t.Fatalf("call error = %v, want original Property Get error", err)
	}
	if host.reads != 1 {
		t.Fatalf("Host Property Get count = %d, want exactly 1", host.reads)
	}
	if host.writes != 0 {
		t.Fatalf("Host Property Let count = %d, want 0 because later argument must not run", host.writes)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("close context: %v", closeErr)
	}
}

type multiPropertyByRefCaptureHost struct {
	firstReads  int
	secondReads int
	writes      int
	firstValue  runtime.Variant
	secondErr   error
}

func (o *multiPropertyByRefCaptureHost) ReadMember(name string) (runtime.Variant, error) {
	switch {
	case strings.EqualFold(name, "First"):
		o.firstReads++
		return o.firstValue.Clone(), nil
	case strings.EqualFold(name, "Second"):
		o.secondReads++
		return runtime.Variant{}, o.secondErr
	default:
		return runtime.Variant{}, fmt.Errorf("unknown member %s", name)
	}
}

func (o *multiPropertyByRefCaptureHost) LetMember(name string, value runtime.Variant) error {
	o.writes++
	if strings.EqualFold(name, "First") {
		o.firstValue = value.Clone()
	}
	return nil
}

func (o *multiPropertyByRefCaptureHost) SetMember(name string, value runtime.Variant) error {
	return o.LetMember(name, value)
}

// If a later ByRef Host property fails to capture, earlier captured arguments
// must not be written back and the failing getter must not be retried.
func TestByRefHostPropertyLaterGetterFailureDoesNotWriteEarlierArgument(t *testing.T) {
	getErr := errors.New("second property getter failed")
	host := &multiPropertyByRefCaptureHost{
		firstValue: runtime.Long(10),
		secondErr:  getErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByRefHostPropertyLaterGetterFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = 20\nsecond = 30"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("MutateBoth(obj.First, obj.Second)"))
	if !errors.Is(err, getErr) {
		t.Fatalf("call error = %v, want original second Property Get error", err)
	}
	if host.firstReads != 1 || host.secondReads != 1 {
		t.Fatalf("Host Property Get counts = first:%d second:%d, want 1 each", host.firstReads, host.secondReads)
	}
	if host.writes != 0 {
		t.Fatalf("Host Property Let count = %d, want 0 after failed argument capture", host.writes)
	}
	if got, valueErr := host.firstValue.Int64(); valueErr != nil || got != 10 {
		t.Fatalf("first Host property = %v (%v), want unchanged 10", host.firstValue, valueErr)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("close context: %v", closeErr)
	}
}

 
// A Host Property Get failure during ByRef argument binding must enter the
// caller's normal VBA error-handler path. Resume Next continues at the next
// statement and exposes the original failure through Err.Number.
func TestByRefHostPropertyGetterFailureRespectsCallerResumeNext(t *testing.T) {
	getErr := errors.New("handled property getter failure")
	host := &failingByRefHostProperty{err: getErr}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByRefHostPropertyGetterResumeNext",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "NoOp",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Run",
				Body: parseStatementsForContext("On Error Resume Next\nNoOp obj.Value\ncapturedError = Err.Number\ncontinued = 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next should handle Host Property Get failure: %v", err)
	}
	captured, err := ctx.Resolve("capturedError")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v (%v), want non-zero", captured, numberErr)
	}
	continued, err := ctx.Resolve("continued")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := continued.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continued = %v (%v), want 1 after Resume Next", continued, numberErr)
	}
	if host.reads != 1 || host.writes != 0 {
		t.Fatalf("Host property calls = reads:%d writes:%d, want 1/0", host.reads, host.writes)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
