package interpreter

import (
	"strconv"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Typed interface arrays must store interface projections without losing the
// concrete object identity, including when an element is passed ByRef.
func TestInterfaceArrayElementPreservesIdentityThroughByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	interfaceContract := &ast.Module{
		Name: "IArrayReader",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "Read",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
			},
		},
	}
	implementation := func(name string, result int64) *ast.Module {
		return &ast.Module{
			Name: name,
			Kind: ast.ClassModule,
			Implements: []string{"IArrayReader"},
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Access: ast.PrivateAccess,
					Kind: ast.FunctionProcedure,
					Name: "_IArrayReader_Read",
					ReturnType: longType,
					Parameters: []*ast.Parameter{{Name: "offset", Type: longType, Passing: ast.ByVal}},
					Body: parseStatementsForContext("_IArrayReader_Read = offset + " + interfaceArrayIntLiteral(result)),
				},
			},
		}
	}
	if err := ctx.RegisterClassModules([]*ast.Module{
		interfaceContract,
		implementation("ArrayReaderOne", 10),
		implementation("ArrayReaderTwo", 20),
	}); err != nil {
		t.Fatalf("register interface and implementations: %v", err)
	}
	module := &ast.Module{
		Name: "InterfaceArrayByRefHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceReader",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: &ast.TypeReference{Name: "IArrayReader", IsObject: true}, Passing: ast.ByRef},
					{Name: "replacement", Type: &ast.TypeReference{Name: "IArrayReader", IsObject: true}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set target = replacement"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register ByRef helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim first As ArrayReaderOne
Dim second As ArrayReaderTwo
Dim readers(0 To 0) As IArrayReader
Set first = New ArrayReaderOne
Set second = New ArrayReaderTwo
Set readers(0) = first
`)); err != nil {
		t.Fatalf("initialize typed interface array: %v", err)
	}

	assertIs := func(expression string, want bool) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != want {
			t.Fatalf("%s = %v, %v; want %v", expression, got, err, want)
		}
	}
	assertIs("readers(0) Is first", true)
	assertIs("readers(0) Is second", false)

	if err := ctx.Execute(parseStatementsForContext("ReplaceReader readers(0), second")); err != nil {
		t.Fatalf("pass interface array element ByRef: %v", err)
	}
	assertIs("readers(0) Is first", false)
	assertIs("readers(0) Is second", true)

	result, err := ctx.Evaluate(parseExpressionForContext("readers(0).Read(2)"))
	if err != nil {
		t.Fatalf("dispatch through ByRef-updated interface array element: %v", err)
	}
	converted, err := runtime.Convert(result, runtime.LongKind)
	if err != nil {
		t.Fatalf("convert interface array dispatch result: %v", err)
	}
	if got, err := converted.Int64(); err != nil || got != 22 {
		t.Fatalf("interface array dispatch result = %v, %v; want 22", got, err)
	}
}

func interfaceArrayIntLiteral(value int64) string {
	return strconv.FormatInt(value, 10)
}
