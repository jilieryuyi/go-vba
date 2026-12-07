package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertyLetByRefBindingFailureDoesNotPartiallyWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AtomicPropertyBindingHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicPropertyBindingHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Item(indexValue) = sourceValue")); err == nil {
		t.Fatal("expected ByRef value argument type mismatch")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	number, err := index.Int64()
	if err != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because argument binding must fail before setter execution", index, err)
	}
}


// Structural validation for a Property Let signature must run before any
// supplied index expression is evaluated. A missing required index must not
// trigger side effects in an earlier index expression.
func TestPropertyLetMissingRequiredIndexDoesNotEvaluateSuppliedIndices(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
	}}); err != nil {
		t.Fatal(err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "RequiredIndexPreflightHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByVal},
					{Name: "columnIndex", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New RequiredIndexPreflightHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(NextIndex()) = 9"))
	if err == nil {
		t.Fatal("expected missing required property index error")
	}
	if !errors.Is(err, runtime.ErrArgumentNotOptional) {
		t.Fatalf("error = %v, want ErrArgumentNotOptional", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("property index expression ran before required-index preflight: sequence = %d, want 0", got)
	}
}


// Unknown named Property Let index arguments must be rejected by the shared
// slot planner before any supplied index expression is evaluated.
func TestPropertyLetUnknownNamedIndexDoesNotEvaluateAnyIndexExpression(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "UnknownNamedLetPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New UnknownNamedLetPreflight"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("holder.Item(NextIndex(), missing:=NextIndex()) = 9"))
	if err == nil { t.Fatal("expected unknown named Property Let index error") }
	if !errors.Is(err, runtime.ErrNamedArgumentNotFound) {
		t.Fatalf("error = %v, want ErrNamedArgumentNotFound", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("invalid Property Let evaluated an index expression: sequence = %d, want 0", got)
	}
}

// Property Set must share the same side-effect-free named-slot preflight as
// Property Let, including when the final value is an object expression.
func TestPropertySetUnknownNamedIndexDoesNotEvaluateIndexOrValueExpressions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
		procedure("NextObject", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Object", IsObject: true},
			"sequence = sequence + 1\nSet NextObject = Nothing"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "UnknownNamedSetPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New UnknownNamedSetPreflight"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(NextIndex(), missing:=NextIndex()) = NextObject()"))
	if err == nil { t.Fatal("expected unknown named Property Set index error") }
	if !errors.Is(err, runtime.ErrNamedArgumentNotFound) {
		t.Fatalf("error = %v, want ErrNamedArgumentNotFound", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("invalid Property Set evaluated index/value expressions: sequence = %d, want 0", got)
	}
}


// Duplicate named slots and positional arguments after a named slot are
// structural errors. Neither Property Let nor Property Set may evaluate any
// supplied expression while rejecting these call shapes.
func TestIndexedPropertySetterInvalidArgumentOrderingDoesNotEvaluateExpressions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextIndex", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextIndex = sequence"),
		procedure("NextObject", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Object", IsObject: true},
			"sequence = sequence + 1\nSet NextObject = Nothing"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "SetterArgumentOrderingPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New SetterArgumentOrderingPreflight"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	cases := []struct {
		name string
		stmt string
		want error
	}{
		{
			name: "Let duplicate named index",
			stmt: "holder.Item(row:=NextIndex(), ROW:=NextIndex()) = 9",
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "Let positional after named index",
			stmt: "holder.Item(row:=NextIndex(), NextIndex()) = 9",
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "Set duplicate named index",
			stmt: "Set holder.Child(index:=NextIndex(), INDEX:=NextIndex()) = NextObject()",
			want: runtime.ErrWrongNumberOfArguments,
		},
		{
			name: "Set positional after named index",
			stmt: "Set holder.Child(index:=NextIndex(), NextIndex()) = NextObject()",
			want: runtime.ErrWrongNumberOfArguments,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ctx.Execute(parseStatementsForContext(tc.stmt))
			if err == nil { t.Fatal("expected structural argument binding error") }
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want errors.Is(_, %v)", err, tc.want)
			}
			sequence, resolveErr := ctx.Resolve("sequence")
			if resolveErr != nil { t.Fatal(resolveErr) }
			if got, _ := sequence.Int64(); got != 0 {
				t.Fatalf("invalid setter call evaluated an argument expression: sequence = %d, want 0", got)
			}
		})
	}
}

// The final setter value parameter is supplied only by the assignment RHS;
// even a matching named argument must not expose that internal slot.
func TestPropertySetterRejectsNamedImplicitValueBeforeEvaluatingAnything(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NextSetterValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextSetterValue = sequence"),
	}}); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ImplicitSetterValueNotNamed",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(""),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	holder, err := ctx.Evaluate(parseExpressionForContext("New ImplicitSetterValueNotNamed"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("holder.Item(newValue:=NextSetterValue()) = NextSetterValue()"))
	if err == nil { t.Fatal("expected implicit setter value parameter to be rejected as a named index") }
	if !errors.Is(err, runtime.ErrNamedArgumentNotFound) {
		t.Fatalf("error = %v, want ErrNamedArgumentNotFound", err)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil { t.Fatal(err) }
	if got, _ := sequence.Int64(); got != 0 {
		t.Fatalf("invalid named setter value evaluated an expression: sequence = %d, want 0", got)
	}
}
