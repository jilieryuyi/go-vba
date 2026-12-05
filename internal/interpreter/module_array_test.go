package interpreter

import (
	"strconv"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestModuleLevelArraysAndOptionBase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ModuleArrayHost",
		Options: []*ast.OptionStatement{
			{Name: "Base", Value: parseExpressionForContext("1")},
		},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{
					{Name: "dynamicValues", Type: longType, IsArray: true},
					{Name: "fixedValues", Type: longType, IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("3")}}},
				},
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "GetBounds",
				ReturnType: longType,
				Body: parseStatementsForContext(
					"ReDim dynamicValues(2 To 4)\n" +
						"dynamicValues(2) = 5\n" +
						"fixedValues(1) = 10\n" +
						"GetBounds = LBound(fixedValues) * 100 + UBound(fixedValues) * 10 + UBound(dynamicValues)",
				),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "GetArrayFunctionBounds",
				ReturnType: longType,
				Body:       parseStatementsForContext("GetArrayFunctionBounds = LBound(Array(10, 20)) * 10 + UBound(Array(10, 20))"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("GetBounds()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := result.Int64(); number != 134 {
		t.Fatalf("module array bounds result = %v, want 134", result)
	}
	arrayBounds, err := ctx.Evaluate(parseExpressionForContext("GetArrayFunctionBounds()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := arrayBounds.Int64(); number != 12 {
		t.Fatalf("Array/LBound/UBound result = %v, want 12", arrayBounds)
	}
	if err := ctx.ExecuteModule("ModuleArrayHost", parseStatementsForContext("fixedValues(3) = 30")); err != nil {
		t.Fatal(err)
	}
	updated, err := ctx.Evaluate(parseExpressionForContext("GetBounds()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := updated.Int64(); number != 134 {
		t.Fatalf("module array bounds after ExecuteModule = %v, want 134", updated)
	}
}

func TestArrayBuiltinUsesCurrentOptionBaseAndRejectsInvalidDimension(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	array, err := ctx.Evaluate(parseExpressionForContext("Array(3, 4, 5)"))
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0].Lower != 1 || bounds[0].Upper != 3 {
		t.Fatalf("Array bounds = %+v, want 1 To 3", bounds)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("LBound(Array(1), 2)")); err == nil {
		t.Fatal("expected invalid dimension error")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("UBound(Array())")); err != nil {
		t.Fatalf("UBound of an empty Array result should expose its upper bound: %v", err)
	}
}

func TestRegisterModuleKeepsModuleVariablesIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	makeModule := func(name, procedureName string, initial int32) *ast.Module {
		return &ast.Module{
			Name: name,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "value", Type: &ast.TypeReference{Name: "Long"}}}},
				&ast.ProcedureDeclaration{
					Kind:       ast.FunctionProcedure,
					Name:       procedureName,
					ReturnType: &ast.TypeReference{Name: "Long"},
					Body:       parseStatementsForContext(procedureName + " = value + " + strconv.FormatInt(int64(initial), 10)),
				},
			},
		}
	}
	if err := ctx.RegisterModule(makeModule("ModuleOne", "ReadModuleOne", 1)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(makeModule("ModuleTwo", "ReadModuleTwo", 10)); err != nil {
		t.Fatal(err)
	}
	one, err := ctx.Evaluate(parseExpressionForContext("ReadModuleOne()"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := ctx.Evaluate(parseExpressionForContext("ReadModuleTwo()"))
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := one.Int64(); a != 1 {
		t.Fatalf("module one value = %v, want 1", one)
	}
	if b, _ := two.Int64(); b != 10 {
		t.Fatalf("module two value = %v, want 10", two)
	}
	if _, err := ctx.Variables.Get("value"); err == nil {
		t.Fatal("module variable must not leak into project root")
	}
}


func TestDynamicArrayReDimLocksRankAfterFirstSuccessfulAllocation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DynamicRank",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register dynamic array: %v", err)
	}
	if err := ctx.ExecuteModule("DynamicRank", parseStatementsForContext("ReDim values(2): values(2) = 42")); err != nil {
		t.Fatalf("first ReDim: %v", err)
	}
	cell, err := ctx.modules["dynamicrank"].variables.findVariable("values")
	if err != nil { t.Fatal(err) }
	if cell.arrayRank != 1 {
		t.Fatalf("locked array rank = %d, want 1", cell.arrayRank)
	}
	before, err := cell.currentValue()
	if err != nil { t.Fatal(err) }
	beforeBounds, err := before.ArrayBounds()
	if err != nil { t.Fatal(err) }

	if err := ctx.ExecuteModule("DynamicRank", parseStatementsForContext("ReDim values(0 To 1, 0 To 1)")); err == nil {
		t.Fatal("ReDim with a different rank should fail")
	}
	after, err := cell.currentValue()
	if err != nil { t.Fatal(err) }
	afterBounds, err := after.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(afterBounds) != len(beforeBounds) || afterBounds[0] != beforeBounds[0] {
		t.Fatalf("failed rank-changing ReDim mutated bounds: before=%#v after=%#v", beforeBounds, afterBounds)
	}
	value, err := after.ArrayAt([]int64{2})
	if err != nil { t.Fatal(err) }
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("existing element after rejected ReDim = %v, want 42", value)
	}
}

func TestDynamicArrayRankIsNotLockedByFailedFirstReDim(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DynamicRankRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule("DynamicRankRetry", parseStatementsForContext("ReDim values(3 To 1)")); err == nil {
		t.Fatal("expected invalid first ReDim bounds")
	}
	cell, err := ctx.modules["dynamicrankretry"].variables.findVariable("values")
	if err != nil { t.Fatal(err) }
	if cell.arrayRank != 0 {
		t.Fatalf("failed ReDim locked rank to %d, want 0", cell.arrayRank)
	}
	if err := ctx.ExecuteModule("DynamicRankRetry", parseStatementsForContext("ReDim values(0 To 1, 0 To 2)")); err != nil {
		t.Fatalf("valid first two-dimensional ReDim after failed attempt: %v", err)
	}
	if cell.arrayRank != 2 {
		t.Fatalf("successful first ReDim rank = %d, want 2", cell.arrayRank)
	}
}


func TestEraseDynamicArrayAllowsReDimWithNewRank(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DynamicRankAfterErase",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim values(0 To 2): values(1) = 17")); err != nil { t.Fatalf("initial ReDim: %v", err) }
	cell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("values")
	if err != nil { t.Fatal(err) }
	if cell.arrayRank != 1 { t.Fatalf("initial rank = %d, want 1", cell.arrayRank) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Erase values")); err != nil { t.Fatalf("Erase dynamic array: %v", err) }
	if cell.arrayRank != 0 { t.Fatalf("rank after Erase = %d, want 0", cell.arrayRank) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim values(0 To 1, 0 To 1)")); err != nil { t.Fatalf("ReDim with new rank after Erase: %v", err) }
	if cell.arrayRank != 2 { t.Fatalf("rank after reallocation = %d, want 2", cell.arrayRank) }
}


func TestReDimPreserveRejectsNonFinalDimensionChangeWithoutMutatingDeclaredArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PreserveAtomicity",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim values(1 To 2, 1 To 2): values(2, 2) = 73")); err != nil { t.Fatalf("initial allocation: %v", err) }
	cell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("values")
	if err != nil { t.Fatal(err) }
	before, err := cell.currentValue()
	if err != nil { t.Fatal(err) }
	beforeBounds, err := before.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReDim Preserve values(1 To 3, 1 To 2)")); err == nil { t.Fatal("expected Preserve to reject a non-final dimension change") }
	after, err := cell.currentValue()
	if err != nil { t.Fatal(err) }
	afterBounds, err := after.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(afterBounds) != len(beforeBounds) { t.Fatalf("rank changed after rejected Preserve: before=%v after=%v", beforeBounds, afterBounds) }
	for i := range beforeBounds { if beforeBounds[i] != afterBounds[i] { t.Fatalf("bounds changed after rejected Preserve: before=%v after=%v", beforeBounds, afterBounds) } }
	value, err := after.ArrayAt([]int64{2, 2})
	if err != nil { t.Fatal(err) }
	if number, _ := value.Int64(); number != 73 { t.Fatalf("element after rejected Preserve = %v, want 73", value) }
	if cell.arrayRank != 2 { t.Fatalf("rank metadata after rejected Preserve = %d, want 2", cell.arrayRank) }
}


func TestOptionBaseIsIsolatedAcrossRegisteredModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 0})
	makeModule := func(name string, base int) *ast.Module {
		return &ast.Module{
			Name: name,
			Kind: ast.StandardModule,
			Options: []*ast.OptionStatement{{
				Name:  "Base",
				Value: parseExpressionForContext(strconv.Itoa(base)),
			}},
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
					Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
				}}},
			},
		}
	}
	for _, item := range []struct {
		name string
		base int
	}{
		{name: "ZeroBasedModule", base: 0},
		{name: "OneBasedModule", base: 1},
	} {
		if err := ctx.RegisterModule(makeModule(item.name, item.base)); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}
	// Alternate module execution to catch accidental leakage of the active
	// module's Option Base into the next module's ReDim statement.
	for _, item := range []struct {
		name  string
		lower int64
	}{
		{name: "OneBasedModule", lower: 1},
		{name: "ZeroBasedModule", lower: 0},
		{name: "OneBasedModule", lower: 1},
		{name: "ZeroBasedModule", lower: 0},
	} {
		if err := ctx.ExecuteModule(item.name, parseStatementsForContext("ReDim values(3)")); err != nil {
			t.Fatalf("execute %s: %v", item.name, err)
		}
		module := ctx.modules[normalizeIdentifier(item.name)]
		array, err := module.variables.Get("values")
		if err != nil {
			t.Fatalf("resolve %s.values: %v", item.name, err)
		}
		bounds, err := array.ArrayBounds()
		if err != nil {
			t.Fatalf("bounds for %s.values: %v", item.name, err)
		}
		if len(bounds) != 1 || bounds[0].Lower != item.lower || bounds[0].Upper != 3 {
			t.Fatalf("%s bounds = %#v, want %d To 3", item.name, bounds, item.lower)
		}
	}
	// Returning to the project root must restore its own default option set.
	array, err := ctx.Evaluate(parseExpressionForContext("Array(10, 20)"))
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0].Lower != 0 || bounds[0].Upper != 1 {
		t.Fatalf("project-root Array bounds = %#v, want 0 To 1", bounds)
	}
}
