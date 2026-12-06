package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func registerRecursiveIndexedSetterFailure(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	longType := &ast.TypeReference{Name: "Long"}
	helpers := &ast.Module{
		Name: "RecursiveIndexedSetterFailureHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AdvanceSetterIndex", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"index = index + 1\n"+
					"If depth > 1 Then AdvanceSetterIndex index, depth - 1\n"+
					"If depth = 1 Then Err.Raise 9, \"indexed.setter.deepest\", \"temporary indexed setter failure\""),
		},
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register recursive setter helper: %v", err)
	}
}

func assertParenthesizedSetterCallerState(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	for name, want := range map[string]int64{"indexValue": 50, "continued": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, valueErr := value.Int64()
		if valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 9, "temporary indexed setter failure", "indexed.setter.deepest")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after indexed setter unwind")
	}
}

func TestIndexedPropertyLetParenthesizedByRefIndexTemporaryIsolatedOnRecursiveError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerRecursiveIndexedSetterFailure(t, ctx)
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ParenthesizedIndexedPropertyLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("AdvanceSetterIndex index, 3\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedIndexedPropertyLet"))
	if err != nil {
		t.Fatalf("create Property Let instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(50)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	caller := &ast.Module{
		Name: "ParenthesizedIndexedPropertyLetCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AssignIndexedValue", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"item.Item((indexValue)) = 123\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register Property Let caller: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("AssignIndexedValue")); err != nil {
		t.Fatalf("caller Resume Next should handle Property Let failure: %v", err)
	}
	assertParenthesizedSetterCallerState(t, ctx)
}

func TestIndexedPropertySetParenthesizedByRefIndexTemporaryIsolatedOnRecursiveError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerRecursiveIndexedSetterFailure(t, ctx)
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	module := &ast.Module{
		Name: "ParenthesizedIndexedPropertySet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("AdvanceSetterIndex index, 3\nSet stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedIndexedPropertySet"))
	if err != nil {
		t.Fatalf("create Property Set instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(50)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	caller := &ast.Module{
		Name: "ParenthesizedIndexedPropertySetCaller",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("AssignIndexedObject", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"Set item.Child((indexValue)) = sourceObject\n"+
					"continued = 1"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register Property Set caller: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("AssignIndexedObject")); err != nil {
		t.Fatalf("caller Resume Next should handle Property Set failure: %v", err)
	}
	assertParenthesizedSetterCallerState(t, ctx)
}
