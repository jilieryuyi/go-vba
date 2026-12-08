package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestNestedProcedureHostDefaultMemberPartialByRefFailureReachesOuterGoToHandler(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(16)},
		failure: hostFailure,
	}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NestedHostByRefErrorPropagation",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "capturedNumber", Type: longType},
				{Name: "capturedDescription", Type: variantType},
				{Name: "capturedSource", Type: variantType},
				{Name: "capturedHelpFile", Type: variantType},
				{Name: "capturedHelpContext", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardToHost",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: variantType, Passing: ast.ByRef},
					{Name: "second", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("obj(first, second)"),
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"first": runtime.Long(7),
		"second": runtime.Long(20),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatalf("declare %s: %v", name, err) }
	}
	err := ctx.Execute(parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"ForwardToHost first, second\n" +
			"second = second + 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"capturedHelpFile = Err.HelpFile\n" +
			"capturedHelpContext = Err.HelpContext\n" +
			"Resume Next\n" +
			"Done:",
	))
	if err != nil { t.Fatalf("outer GoTo handler did not recover nested Host failure: %v", err) }
	for name, want := range map[string]int64{
		"first": 17, "second": 21, "capturedNumber": 4605, "capturedHelpContext": 88,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "Document is locked",
		"capturedSource": "Office.Document.Update",
		"capturedHelpFile": "office-help.chm",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive { t.Fatalf("handler remains active after Resume Next: %+v", ctx.resumeState) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}
