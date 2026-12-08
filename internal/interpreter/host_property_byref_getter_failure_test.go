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
				Parameters: []*ast.Parameter{{
					Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef,
					{Name: "trigger", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				}},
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
