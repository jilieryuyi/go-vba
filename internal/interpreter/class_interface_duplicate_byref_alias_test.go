package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Replacing an interface reference through one of two aliased ByRef
// parameters must be immediately observable through the other parameter.
func TestDuplicateInterfaceByRefArgumentsShareReferenceReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "ISharedByRefTarget", Kind: ast.ClassModule}
	first := &ast.Module{Name: "FirstSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	second := &ast.Module{Name: "SecondSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	helper := &ast.Module{
		Name: "SharedInterfaceByRefHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceAndObserveAlias",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set writer = New SecondSharedByRefTarget\n" +
						"If observer Is writer Then\n" +
						"    Set observer = New FirstSharedByRefTarget\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, first, second}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As ISharedByRefTarget\nSet target = New FirstSharedByRefTarget",
	)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceAndObserveAlias target, target")); err != nil {
		t.Fatalf("invoke with duplicate interface ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface variable: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if name := object.VBATypeName(); name != "FirstSharedByRefTarget" {
		t.Fatalf("caller reference = %q, want FirstSharedByRefTarget; second alias must observe the first replacement", name)
	}
}


// Host-facing class invocation must stage duplicate caller references as one
// logical location: a write through the first ByRef parameter is immediately
// visible through the second, and the final shared value is committed once.
func TestHostClassInvocationDuplicateByRefArgumentsShareEnvironmentStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostDuplicateByRef", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateAliases",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: longType, Passing: ast.ByRef},
					{Name: "observer", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("writer = writer + 1\nobserver = observer + 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostDuplicateByRef"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
	defer func() { if err := env.Close(); err != nil { t.Errorf("close Environment: %v", err) } }()
	reference, err := env.DispatchReference("counter")
	if err != nil { t.Fatal(err) }
	supplied := []HostCallArgument{
		{Name: "writer", Value: runtime.Long(1), Reference: reference},
		{Name: "observer", Value: runtime.Long(1), Reference: reference},
	}
	_, updated, err := instance.InvokeMemberWithNamedArguments("UpdateAliases", supplied)
	if err != nil { t.Fatalf("invoke duplicate ByRef aliases: %v", err) }
	got, err := env.Get("counter")
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 12 {
		t.Fatalf("caller counter = %d, want 12 (second alias must observe first alias write)", number)
	}
	for i, argument := range updated {
		if number, _ := argument.Value.Int64(); number != 12 {
			t.Errorf("updated argument %d = %v, want shared value 12", i, argument.Value)
		}
	}
}
