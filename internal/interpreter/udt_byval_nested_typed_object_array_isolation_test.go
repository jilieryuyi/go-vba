package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByVal nested UDT snapshot must own an independent object-array container:
// replacing a local element with Nothing cannot clear the caller's element.
func TestByValNestedUDTTypedObjectArrayElementReplacementIsIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	className := "NestedArrayLeaseObject"
	classModule := &ast.Module{Name: className, Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register object class: %v", err)
	}

	objectType := &ast.TypeReference{Name: className, IsObject: true}
	recordType := &ast.TypeReference{Name: "ObjectArrayRecord"}
	module := &ast.Module{
		Name: "ByValNestedTypedObjectArrayIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ObjectArrayRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Items", Type: objectType, IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: recordType},
			}},
			procedure("ClearNestedObjectArrayElement", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: recordType, Passing: ast.ByVal},
			}, nil, "Set record.Items(0) = Nothing"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 0)\n"+
			"Set source.Items(0) = New "+className,
	)); err != nil {
		t.Fatalf("initialize nested object array: %v", err)
	}

	before, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read caller object before ByVal call: %v", err)
	}
	if before.Kind() != runtime.ObjectKind {
		t.Fatalf("initial source.Items(0) kind = %s; want Object", before.Kind())
	}
	beforeObject, err := before.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := beforeObject.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != className {
		t.Fatalf("initial object type = %T; want %s", beforeObject, className)
	}
	if err := runtime.CloseOwnedObjectReferences(before); err != nil {
		t.Fatalf("release initial object snapshot: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ClearNestedObjectArrayElement source")); err != nil {
		t.Fatalf("invoke ByVal nested object-array mutator: %v", err)
	}
	after, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read caller object after ByVal call: %v", err)
	}
	if after.Kind() != runtime.ObjectKind {
		t.Fatalf("caller source.Items(0) kind = %s; want Object (ByVal replacement must remain local)", after.Kind())
	}
	afterObject, err := after.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := afterObject.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != className {
		t.Fatalf("caller object type after ByVal call = %T; want %s", afterObject, className)
	}
	if err := runtime.CloseOwnedObjectReferences(after); err != nil {
		t.Fatalf("release resulting object snapshot: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
