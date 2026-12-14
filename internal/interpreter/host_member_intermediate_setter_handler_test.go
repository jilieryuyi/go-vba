package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestNestedHostPropertyLetFailureIsConsumedByIntermediateHandler(t *testing.T) {
	cause := errors.New("intermediate Property Let failure")
	failure := runtime.NewHostError(4610, "Intermediate handler owns this error", "Office.Range.Value", "office-help.chm", 91, cause)
	host := &failingSetterByRefDispatchHost{mutateTo: runtime.Long(50), failure: failure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "index", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
		typelib.Parameter{Name: "rhs", Type: "String", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	module := &ast.Module{Name: "IntermediateHostSetterHandler", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "handledNumber", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "handledDescription", Type: &ast.TypeReference{Name: "String"}},
			{Name: "handledSource", Type: &ast.TypeReference{Name: "String"}},
			{Name: "afterHandler", Type: &ast.TypeReference{Name: "Long"}},
		}},
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ForwardSetter", Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}}, Body: parseStatementsForContext(
			"On Error GoTo Handler\nobj.Item(index) = \"changed\"\nafterHandler = afterHandler + 1\nExit Sub\n" +
				"Handler:\nhandledNumber = Err.Number\nhandledDescription = Err.Description\nhandledSource = Err.Source\nResume Next",
		)},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("indexValue", runtime.Long(7)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nForwardSetter indexValue\nindexValue = indexValue + 1")); err != nil {
		t.Fatalf("intermediate handler should consume Host setter error: %v", err)
	}
	for name, want := range map[string]int64{"indexValue":51, "handledNumber":4610, "afterHandler":1} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		if got, convErr := value.Int64(); convErr != nil || got != want { t.Errorf("%s = %v (%v), want %d", name, value, convErr, want) }
	}
	for name, want := range map[string]string{"handledDescription":"Intermediate handler owns this error", "handledSource":"Office.Range.Value"} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		if got, convErr := value.Text(); convErr != nil || got != want { t.Errorf("%s = %q (%v), want %q", name, got, convErr, want) }
	}
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPut { t.Fatalf("Property Let dispatches = %+v", host.requests) }
	if ctx.resumeState.handlerActive { t.Fatalf("handler state leaked after nested procedure returned: %+v", ctx.resumeState) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
