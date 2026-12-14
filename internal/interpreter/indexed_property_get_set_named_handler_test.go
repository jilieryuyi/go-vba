package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Indexed Property Get failures use the caller's named handler. A completed
// ByRef index mutation survives, while the failed expression leaves its target
// untouched and Resume Next advances beyond the read statement.
func TestIndexedPropertyGetByRefErrorUsesCallerNamedHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "IndexedPropertyGetNamedHandlerHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByRef}},
				ReturnType: longType,
				Body: parseStatementsForContext(
					"index = index + 1\n" +
						"Err.Raise 741, \"property.get.named\", \"named handler getter failure\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedPropertyGetNamedHandlerHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(30),
		"observed": runtime.Long(int32(-1)),
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"observed = item.Item(indexValue)\n" +
			"continued = continued + 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller named handler should handle indexed Property Get error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 31, "observed": -1, "captured": 741, "continued": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 741, "named handler getter failure")
	assertProcedureFrameRestoredWithErrorLabel(t, ctx, "Failed")
}

// Indexed Property Set failures follow the same named-handler contract as
// Property Let, including visibility of completed ByRef object replacement.
func TestIndexedPropertySetByRefErrorUsesCallerNamedHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "IndexedPropertySetNamedHandlerHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"index = index + 1\nSet newValue = Nothing\n" +
						"Err.Raise 742, \"property.set.named\", \"named handler setter failure\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New IndexedPropertySetNamedHandlerHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(50),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Set holder.Child(indexValue) = sourceObject\n" +
			"continued = continued + 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller named handler should handle indexed Property Set error: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := index.Int64(); got != 51 {
		t.Errorf("indexValue = %v, want 51", index)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s, want Nothing", source.Kind())
	}
	for name, want := range map[string]int64{"captured": 742, "continued": 1} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrClearedAfterResume(t, ctx, 742, "named handler setter failure")
	assertProcedureFrameRestoredWithErrorLabel(t, ctx, "Failed")
}

// The assignment form selects the matching indexed setter accessor: ordinary
// assignment dispatches Property Let, while Set assignment dispatches
// Property Set, even though both accessors share the same member name.
func TestIndexedPropertyAssignmentDispatchesLetAndSetByValueForm(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "IndexedLetSetDispatchHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "mLetCalls", Type: longType},
				{Name: "mSetCalls", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mLetCalls = mLetCalls + 1"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mSetCalls = mSetCalls + 1"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "LetCalls",
				ReturnType: longType, Body: parseStatementsForContext("LetCalls = mLetCalls"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "SetCalls",
				ReturnType: longType, Body: parseStatementsForContext("SetCalls = mSetCalls"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New IndexedLetSetDispatchHolder"))
	if err != nil { t.Fatalf("create holder: %v", err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("holder.Child(1) = 42")); err != nil {
		t.Fatalf("ordinary indexed assignment should dispatch Property Let: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child(1) = sourceObject")); err != nil {
		t.Fatalf("Set indexed assignment should dispatch Property Set: %v", err)
	}
	for expression, want := range map[string]int64{"holder.LetCalls": 1, "holder.SetCalls": 1} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil { t.Fatalf("evaluate %s: %v", expression, evalErr) }
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", expression, value, valueErr, want)
		}
	}
}
