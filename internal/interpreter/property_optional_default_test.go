package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassPropertyOptionalIndexDefaultIsAppliedToLetAndGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	defaultIndex := parseExpressionForContext("5")
	module := &ast.Module{
		Name: "OptionalDefaultIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: defaultIndex, Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Get/Let with Optional default index: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 40")); err != nil {
		t.Fatalf("assign while omitting Optional index: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read while omitting Optional index: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 50 {
		t.Fatalf("item.Value = %v, %v; want 50 (setter and getter defaults both applied)", got, err)
	}
}


func TestClassPropertyOptionalDefaultRestoresInstanceAfterNestedMethodCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalPropertyNestedScope",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "seed", Type: longType},
				{Name: "stored", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "SetSeed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("seed = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "ReadSeed",
				ReturnType: longType, Body: parseStatementsForContext("ReadSeed = seed"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("ReadSeed() + seed"),
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{
					{
						Name: "index", Type: longType, Passing: ast.ByVal,
						Optional: true, Default: parseExpressionForContext("ReadSeed() + seed"),
					},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class with Optional property accessors: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalPropertyNestedScope"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.SetSeed 40")); err != nil {
		t.Fatalf("initialize instance field: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 5")); err != nil {
		t.Fatalf("Property Let with omitted Optional index: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("item.Value()"))
	if err != nil {
		t.Fatalf("Property Get with omitted Optional index: %v", err)
	}
	if got, convErr := runtime.Convert(result, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := got.Int64(); number != 165 {
		t.Fatalf("property result = %v, want 165 (setter stores 85; getter adds 80)", result)
	}

	callerSeed, err := ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after property defaults = %v, %v; want 7", callerSeed, convErr)
	}
}


// An Optional index after a required index is a real omitted slot, not a
// positional shift: the Property Let value argument must still bind to the
// final declared parameter and the default must be evaluated for column.
func TestIndexedPropertyLetOmittedTrailingOptionalIndexKeepsValueSlot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "TrailingOptionalLetIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = row * 100 + column * 10 + newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New TrailingOptionalLetIndex"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Item(2) = 5")); err != nil {
		t.Fatalf("Property Let with omitted trailing Optional index: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 275 {
		t.Fatalf("stored value = %v, want 275 (row 2, default column 7, value 5)", got)
	}
}

// Property Set has the same index-slot rule, while retaining object assignment
// semantics for the implicit final value parameter.
func TestIndexedPropertySetOmittedTrailingOptionalIndexKeepsObjectValueSlot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "TrailingOptionalSetIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType},
				{Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Optional: true, Default: parseExpressionForContext("9"), Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("storedIndex = row * 100 + column\nSet storedObject = newValue"),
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
	instance, err := ctx.Evaluate(parseExpressionForContext("New TrailingOptionalSetIndex"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	child := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(3) = sourceObject")); err != nil {
		t.Fatalf("Property Set with omitted trailing Optional index: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil { t.Fatal(err) }
	if number, _ := index.Int64(); number != 309 {
		t.Fatalf("stored index = %v, want 309 (row 3, default column 9)", index)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil { t.Fatal(err) }
	actual, err := stored.Object()
	if err != nil { t.Fatal(err) }
	if actual != child {
		t.Fatalf("stored object identity = %p, want %p", actual, child)
	}
}

// Named omission must preserve the setter's implicit final value slot. The
// assignment value is not a caller-visible named index argument.
func TestIndexedPropertyLetNamedOmittedOptionalIndexKeepsImplicitValueSlot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NamedOmittedOptionalLetIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = row * 100 + column * 10 + newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType, Body: parseStatementsForContext("Value = stored")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedOmittedOptionalLetIndex"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("item.Item(row:=2, column:=) = 5")); err != nil {
		t.Fatalf("named omitted Optional Property Let index: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil { t.Fatal(err) }
	if number, _ := got.Int64(); number != 275 {
		t.Fatalf("stored value = %v, want 275", got)
	}
}

func TestIndexedPropertySetNamedOmittedOptionalIndexKeepsImplicitObjectValueSlot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "NamedOmittedOptionalSetIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedIndex", Type: longType}, {Name: "storedObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Optional: true, Default: parseExpressionForContext("9"), Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("storedIndex = row * 100 + column\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Index",
				ReturnType: longType, Body: parseStatementsForContext("Index = storedIndex")},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: objectType, Body: parseStatementsForContext("Set Child = storedObject")},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedOmittedOptionalSetIndex"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	child := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(child)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(row:=3, column:=) = sourceObject")); err != nil {
		t.Fatalf("named omitted Optional Property Set index: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil { t.Fatal(err) }
	if number, _ := index.Int64(); number != 309 {
		t.Fatalf("stored index = %v, want 309", index)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil { t.Fatal(err) }
	actual, err := stored.Object()
	if err != nil { t.Fatal(err) }
	if actual != child { t.Fatalf("stored object identity = %p, want %p", actual, child) }
}

// Property Get uses the same named-omission semantics as ordinary procedures:
// the omitted slot receives its declaration default, while later named
// expressions are evaluated exactly once in source order.
func TestIndexedPropertyGetNamedOmittedOptionalArgumentEvaluatesRemainingNamedValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextGetColumn", ast.FunctionProcedure, nil, longType,
			"sequence = sequence + 1\nNextGetColumn = sequence"),
	}}); err != nil { t.Fatal(err) }

	module := &ast.Module{
		Name: "NamedOmittedOptionalGetIndex",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByVal},
					{Name: "column", Type: longType, Optional: true, Default: parseExpressionForContext("20"), Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = row * 100 + column"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedOmittedOptionalGetIndex"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }

	got, err := ctx.Evaluate(parseExpressionForContext("item.Value(row:=, column:=NextGetColumn())"))
	if err != nil { t.Fatalf("named omitted Optional Property Get: %v", err) }
	if number, _ := got.Int64(); number != 1001 {
		t.Fatalf("Property Get result = %v, want 1001 (row default 10, column expression 1)", got)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if number, _ := sequence.Int64(); number != 1 {
		t.Fatalf("remaining named expression evaluated %v times, want exactly once", sequence)
	}
}

// Reordered named Property Get arguments bind by parameter name, not by their
// source position, and the supplied expressions retain source-order evaluation.
func TestIndexedPropertyGetReorderedNamedArgumentsKeepSourceEvaluationOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextGetValue", ast.FunctionProcedure, nil, longType,
			"sequence = sequence + 1\nNextGetValue = sequence"),
	}}); err != nil { t.Fatal(err) }

	module := &ast.Module{
		Name: "ReorderedNamedPropertyGet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByVal},
					{Name: "second", Type: longType, Passing: ast.ByVal},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("Value = first * 10 + second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New ReorderedNamedPropertyGet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }

	got, err := ctx.Evaluate(parseExpressionForContext("item.Value(second:=NextGetValue(), first:=NextGetValue())"))
	if err != nil { t.Fatalf("reordered named Property Get: %v", err) }
	if number, _ := got.Int64(); number != 21 {
		t.Fatalf("Property Get result = %v, want 21 (second=1, first=2)", got)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if number, _ := sequence.Int64(); number != 2 {
		t.Fatalf("named Property Get expression count = %v, want 2", sequence)
	}
}
