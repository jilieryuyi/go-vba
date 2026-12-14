package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestNestedHostPropertySetFailureIsConsumedByIntermediateHandler(t *testing.T) {
	cause := errors.New("intermediate Property Set failure")
	failure := runtime.NewHostError(4611, "Intermediate object handler owns this error", "Office.Node.Child", "office-help.chm", 92, cause)
	host := &failingSetterByRefDispatchHost{mutateTo: runtime.Nothing(), failure: failure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionInOut, ByReference: true},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	module := &ast.Module{Name: "IntermediateHostPropertySetHandler", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "handledNumber", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "handledDescription", Type: &ast.TypeReference{Name: "String"}},
			{Name: "handledSource", Type: &ast.TypeReference{Name: "String"}},
			{Name: "afterHandler", Type: &ast.TypeReference{Name: "Long"}},
		}},
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ForwardObjectSetter", Parameters: []*ast.Parameter{{Name: "target", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByRef}}, Body: parseStatementsForContext(
			"On Error GoTo Handler\nSet obj.Item = target\nafterHandler = afterHandler + 1\nExit Sub\n" +
				"Handler:\nhandledNumber = Err.Number\nhandledDescription = Err.Description\nhandledSource = Err.Source\nResume Next",
		)},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nForwardObjectSetter child\n")); err != nil {
		t.Fatalf("intermediate handler should consume Host Property Set error: %v", err)
	}
	value, err := ctx.Resolve("child"); if err != nil { t.Fatal(err) }
	if value.Kind() != runtime.NothingKind { t.Fatalf("ByRef child after partial setter callback = %v, want Nothing", value) }
	for name, want := range map[string]int64{"handledNumber":4611, "afterHandler":1} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		if got, convErr := value.Int64(); convErr != nil || got != want { t.Errorf("%s = %v (%v), want %d", name, value, convErr, want) }
	}
	for name, want := range map[string]string{"handledDescription":"Intermediate object handler owns this error", "handledSource":"Office.Node.Child"} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		if got, convErr := value.Text(); convErr != nil || got != want { t.Errorf("%s = %q (%v), want %q", name, got, convErr, want) }
	}
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPutRef { t.Fatalf("Property Set dispatches = %+v", host.requests) }
	if ctx.resumeState.handlerActive { t.Fatalf("handler state leaked after nested procedure returned: %+v", ctx.resumeState) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
