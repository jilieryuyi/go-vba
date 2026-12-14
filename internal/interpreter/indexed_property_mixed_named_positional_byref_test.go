package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestIndexedPropertyLetMixedPositionalNamedArgumentsPreserveByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "MixedBindingIndexedLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + column\nstored = row + newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType, Body: parseStatementsForContext("Value = stored"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New MixedBindingIndexedLet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(10)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Item(rowIndex, column:=3) = 7")); err != nil {
		t.Fatalf("mixed positional/named Property Let: %v", err)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := row.Int64(); got != 13 {
		t.Fatalf("ByRef rowIndex = %v, want 13", row)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 20 {
		t.Fatalf("stored Property Let value = %v, want 20", value)
	}
}

func TestIndexedPropertySetMixedPositionalNamedArgumentsPreserveByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "MixedBindingIndexedSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType},
				{Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + column\nstoredIndex = row\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Index",
				ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: objectType, Body: parseStatementsForContext("Set Child = storedObject"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New MixedBindingIndexedSet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(20)); err != nil { t.Fatal(err) }
	child := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Item(rowIndex, column:=4) = sourceObject")); err != nil {
		t.Fatalf("mixed positional/named Property Set: %v", err)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := row.Int64(); got != 24 {
		t.Fatalf("ByRef rowIndex = %v, want 24", row)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil { t.Fatal(err) }
	if got, _ := index.Int64(); got != 24 {
		t.Fatalf("stored index = %v, want 24", index)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil { t.Fatal(err) }
	actual, err := stored.Object()
	if err != nil { t.Fatal(err) }
	if actual != child {
		t.Fatalf("stored object identity = %p, want %p", actual, child)
	}
}


func TestIndexedPropertyLetMixedArgumentsPreserveDuplicateByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "MixedDuplicateAliasLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\ncolumn = column + 10\nstored = row + column + newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = stored")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New MixedDuplicateAliasLet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Item(sharedIndex, column:=sharedIndex) = 1")); err != nil {
		t.Fatalf("mixed duplicate-ByRef Property Let: %v", err)
	}
	shared, err := ctx.Resolve("sharedIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := shared.Int64(); got != 16 {
		t.Fatalf("shared ByRef storage = %v, want 16 (both formals must alias one cell)", shared)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 33 {
		t.Fatalf("stored value = %v, want 33 (both formals read the one aliased cell)", value)
	}
}

func TestIndexedPropertySetMixedArgumentsPreserveDuplicateByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "MixedDuplicateAliasSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType}, {Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\ncolumn = column + 10\nstoredIndex = row + column\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: objectType, Body: parseStatementsForContext("Set Child = storedObject")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New MixedDuplicateAliasSet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil { t.Fatal(err) }
	child := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Item(sharedIndex, column:=sharedIndex) = sourceObject")); err != nil {
		t.Fatalf("mixed duplicate-ByRef Property Set: %v", err)
	}
	shared, err := ctx.Resolve("sharedIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := shared.Int64(); got != 16 {
		t.Fatalf("shared ByRef storage = %v, want 16", shared)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil { t.Fatal(err) }
	if got, _ := index.Int64(); got != 32 {
		t.Fatalf("stored index = %v, want 32", index)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil { t.Fatal(err) }
	actual, err := stored.Object()
	if err != nil { t.Fatal(err) }
	if actual != child { t.Fatalf("stored object identity = %p, want %p", actual, child) }
}


func TestIndexedPropertyLetParenthesizedAndTrueByRefSlotsRemainDistinct(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "MixedTemporaryAndAliasLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\ncolumn = column + 10\nstored = row + column + newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = stored")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New MixedTemporaryAndAliasLet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Item((sharedIndex), column:=sharedIndex) = 1")); err != nil {
		t.Fatalf("mixed temporary/alias Property Let: %v", err)
	}
	shared, err := ctx.Resolve("sharedIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := shared.Int64(); got != 15 {
		t.Fatalf("true ByRef caller storage = %v, want 15; parenthesized first argument must be isolated", shared)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 22 {
		t.Fatalf("stored value = %v, want 22 (temporary row 6 + aliased column 15 + value 1)", value)
	}
}

func TestIndexedPropertySetParenthesizedAndTrueByRefSlotsRemainDistinct(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "MixedTemporaryAndAliasSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType}, {Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\ncolumn = column + 10\nstoredIndex = row + column\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: objectType, Body: parseStatementsForContext("Set Child = storedObject")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New MixedTemporaryAndAliasSet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil { t.Fatal(err) }
	child := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Item((sharedIndex), column:=sharedIndex) = sourceObject")); err != nil {
		t.Fatalf("mixed temporary/alias Property Set: %v", err)
	}
	shared, err := ctx.Resolve("sharedIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := shared.Int64(); got != 15 {
		t.Fatalf("true ByRef caller storage = %v, want 15", shared)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil { t.Fatal(err) }
	if got, _ := index.Int64(); got != 21 {
		t.Fatalf("stored index = %v, want 21", index)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil { t.Fatal(err) }
	actual, err := stored.Object()
	if err != nil { t.Fatal(err) }
	if actual != child { t.Fatalf("stored object identity = %p, want %p", actual, child) }
}


func TestIndexedPropertyLetNamedFirstReorderedArgumentsPreserveByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NamedFirstReorderedIndexedLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + column\nstored = row + newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = stored")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedFirstReorderedIndexedLet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(10)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Item(column:=3, row:=rowIndex) = 7")); err != nil {
		t.Fatalf("named-first reordered Property Let: %v", err)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := row.Int64(); got != 13 { t.Fatalf("ByRef rowIndex = %v, want 13", row) }
	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatal(err) }
	if got, _ := value.Int64(); got != 20 { t.Fatalf("stored value = %v, want 20", value) }
}

func TestIndexedPropertySetNamedFirstReorderedArgumentsPreserveByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "NamedFirstReorderedIndexedSet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType}, {Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + column\nstoredIndex = row\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index", ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Child", ReturnType: objectType, Body: parseStatementsForContext("Set Child = storedObject")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedFirstReorderedIndexedSet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(20)); err != nil { t.Fatal(err) }
	child := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Item(column:=4, row:=rowIndex) = sourceObject")); err != nil {
		t.Fatalf("named-first reordered Property Set: %v", err)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil { t.Fatal(err) }
	if got, _ := row.Int64(); got != 24 { t.Fatalf("ByRef rowIndex = %v, want 24", row) }
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil { t.Fatal(err) }
	if got, _ := index.Int64(); got != 24 { t.Fatalf("stored index = %v, want 24", index) }
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil { t.Fatal(err) }
	actual, err := stored.Object()
	if err != nil { t.Fatal(err) }
	if actual != child { t.Fatalf("stored object identity = %p, want %p", actual, child) }
}
