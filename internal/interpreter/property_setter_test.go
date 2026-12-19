package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/property_setter_binding_atomicity_test.go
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

// Source: internal/interpreter/property_setter_error_handler_test.go
// Property Let errors must unwind to the caller's Resume Next handler while
// preserving both Err metadata and writes already made through ByRef aliases.
func TestPropertyLetByRefErrorResumesCallerAndPreservesErrState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetResumeNextHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"index = index + 1\nnewValue = newValue + 2\n" +
						"Err.Raise 721, \"property.let\", \"Property Let failed\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetResumeNextHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(4),
		"sourceValue": runtime.Long(10),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"holder.Item(indexValue) = sourceValue\n" +
			"continued = continued + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Let error: %v", err)
	}
	for name, want := range map[string]int64{
		"indexValue": 5, "sourceValue": 12, "continued": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 721, "Property Let failed", "property.let")
	assertProcedureFrameRestored(t, ctx)
}

// Property Set follows the same caller-handler propagation contract. The
// ByRef object replacement is observable even though the setter then raises.
func TestPropertySetByRefErrorResumesCallerAndPreservesErrState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "PropertySetResumeNextHolder",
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
						"Err.Raise 722, \"property.set\", \"Property Set failed\"",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertySetResumeNextHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"indexValue": runtime.Long(8),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set holder.Child(indexValue) = sourceObject\n" +
			"continued = continued + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Set error: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := index.Int64(); got != 9 {
		t.Errorf("indexValue = %v, want 9", index)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s, want Nothing", source.Kind())
	}
	continued, err := ctx.Evaluate(parseExpressionForContext("continued"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := continued.Int64(); got != 1 {
		t.Errorf("continued = %v, want 1", continued)
	}
	assertErrMetadata(t, ctx, 722, "Property Set failed", "property.set")
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/property_setter_multi_index_atomicity_test.go
// A setter with several ByRef index parameters must not start executing when
// binding its final ByRef value parameter fails. In particular, none of the
// earlier index aliases may be modified as a side effect of the failed call.
func TestPropertyLetMultipleByRefIndicesRemainUnchangedWhenValueBindingFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "AtomicMultiIndexPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByRef},
					{Name: "columnIndex", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("rowIndex = rowIndex + 1\ncolumnIndex = columnIndex + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicMultiIndexPropertyHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]int32{"rowValue": 3, "columnValue": 8} {
		if err := ctx.DeclareVariable(name, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not a Long")); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(rowValue, columnValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected final ByRef value argument type mismatch")
	}
	for name, want := range map[string]int64{"rowValue": 3, "columnValue": 8} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", name, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because failed binding must not execute the setter", name, value, intErr, want)
		}
	}
}


// Property Set uses object assignment semantics for its final value argument.
// A scalar value must be rejected before the setter runs, without partially
// writing back any earlier ByRef index arguments.
func TestPropertySetMultipleByRefIndicesRemainUnchangedWhenValueBindingFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	module := &ast.Module{
		Name: "AtomicMultiIndexPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "rowIndex", Type: longType, Passing: ast.ByRef},
					{Name: "columnIndex", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("rowIndex = rowIndex + 1\ncolumnIndex = columnIndex + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New AtomicMultiIndexPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]int32{"rowValue": 3, "columnValue": 8} {
		if err := ctx.DeclareVariable(name, runtime.Long(int32(value))); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.String("not an object")); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(rowValue, columnValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected Property Set object value argument type mismatch")
	}
	for name, want := range map[string]int64{"rowValue": 3, "columnValue": 8} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("evaluate %s: %v", name, evalErr)
		}
		got, intErr := value.Int64()
		if intErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because failed binding must not execute the setter", name, value, intErr, want)
		}
	}
}

// Source: internal/interpreter/property_setter_signature_test.go
func TestValidatePropertySetterSignature(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}

	tests := []struct {
		name       string
		procedure  *ast.ProcedureDeclaration
		wantError  bool
		wantIndexes int
	}{
		{
			name: "valid scalar setter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantIndexes: 1,
		},
		{
			name: "valid optional Variant index",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
			},
			wantIndexes: 1,
		},
		{
			name: "required index follows Optional index",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "optionalIndex", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "requiredIndex", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "ParamArray index is not supported",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "indices", Type: variantType, Passing: ast.ByVal, ParamArray: true},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "invalid value passing mode",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: variantType, Passing: ast.PassingMode(2)},
				},
			},
			wantError: true,
		},
		{
			name: "Optional value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, Optional: true},
				},
			},
			wantError: true,
		},
		{
			name: "ByVal array value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, IsArray: true},
				},
			},
			wantError: true,
		},
		{
			name: "empty value parameter name",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: " ", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "default expression on required value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, Default: parseExpressionForContext("1")},
				},
			},
			wantError: true,
		},
		{
			name: "wrong procedure kind",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "NotASetter",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			indexes, value, err := validatePropertySetterSignature(test.procedure)
			if (err != nil) != test.wantError {
				t.Fatalf("validatePropertySetterSignature() error = %v, wantError %v", err, test.wantError)
			}
			if test.wantError {
				return
			}
			if len(indexes) != test.wantIndexes {
				t.Fatalf("index parameter count = %d, want %d", len(indexes), test.wantIndexes)
			}
			if value == nil || value.Name != "newValue" {
				t.Fatalf("value parameter = %#v, want newValue", value)
			}
		})
	}
}

func TestValidatePropertySetterSignatureRejectsNilAndMissingValue(t *testing.T) {
	if _, _, err := validatePropertySetterSignature(nil); err == nil {
		t.Fatal("expected nil setter to be rejected")
	}
	if _, _, err := validatePropertySetterSignature(&ast.ProcedureDeclaration{
		Kind: ast.PropertySetProcedure,
		Name: "Empty",
	}); err == nil {
		t.Fatal("expected setter without a value parameter to be rejected")
	}
}


func TestValidatePropertySetterSignatureRejectsDuplicateIndexAndValueName(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure,
		Name: "Item",
		Parameters: []*ast.Parameter{
			{Name: "index", Type: longType, Passing: ast.ByVal},
			{Name: "INDEX", Type: longType, Passing: ast.ByVal},
		},
	}
	if _, _, err := validatePropertySetterSignature(procedure); err == nil {
		t.Fatal("expected duplicate index/value parameter name to be rejected")
	}
}
