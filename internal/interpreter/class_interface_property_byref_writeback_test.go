package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing an interface-valued Property Get to a ByRef parameter must retain
// the property's assignable location: replacing the parameter must flow back
// through the matching Property Set rather than mutating a detached temporary.
func TestInterfaceValuedPropertyGetPassedByRefWritesBackThroughSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childType := &ast.TypeReference{Name: "IByRefPropertyChild", IsObject: true}
	holderModule := &ast.Module{
		Name: "ByRefInterfacePropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "mChild",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
				}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure,
				Name: "Child", ReturnType: childType,
				Body: parseStatementsForContext("Set Child = mChild"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "value", Type: childType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set mChild = value"),
			},
		},
	}
	childContract := &ast.Module{Name: "IByRefPropertyChild", Kind: ast.ClassModule}
	first := &ast.Module{Name: "FirstByRefPropertyChild", Kind: ast.ClassModule, Implements: []string{"IByRefPropertyChild"}}
	second := &ast.Module{Name: "SecondByRefPropertyChild", Kind: ast.ClassModule, Implements: []string{"IByRefPropertyChild"}}
	helper := &ast.Module{
		Name: "ByRefInterfacePropertyHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceInterfaceChild",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: childType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New SecondByRefPropertyChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceThenFailInterfaceChild",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: childType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceInterfaceChild target\nMissingAfterInterfaceReplacement"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardReplaceInterfaceChild",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: childType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceThenFailInterfaceChild target"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childContract, first, second, holderModule}); err != nil {
		t.Fatalf("register class modules: %v", err)
	}
	caller := &ast.Module{
		Name: "ByRefInterfacePropertyCaller", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure, Name: "RunReplacement",
			Body: parseStatementsForContext("On Error Resume Next\nForwardReplaceInterfaceChild holder.Child\ncapturedError = Err.Number\ncontinued = 1"),
		}},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim holder As ByRefInterfacePropertyHolder
Set holder = New ByRefInterfacePropertyHolder
Set holder.Child = New FirstByRefPropertyChild
`)); err != nil {
		t.Fatalf("initialize property holder: %v", err)
	}

	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("RunReplacement")); err != nil {
		t.Fatalf("caller Resume Next should handle nested replacement error: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read property after ByRef call: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("property kind = %s, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read property object: %v", err)
	}
	if got := objectTypeName(t, object); got != "SecondByRefPropertyChild" {
		t.Fatalf("Property Set write-back retained %q, want SecondByRefPropertyChild despite later nested error", got)
	}
	if value, err := ctx.Resolve("capturedError"); err != nil { t.Fatal(err) } else if number, numberErr := value.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v, %v; want non-zero nested accessor error", value, numberErr)
	}
	if value, err := ctx.Resolve("continued"); err != nil { t.Fatal(err) } else if number, numberErr := value.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continued = %v, %v; want 1 after Resume Next", value, numberErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
