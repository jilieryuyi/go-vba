package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/property_set_byref_error_semantics_test.go
func TestPropertySetByRefChangesRemainVisibleWhenSetterReturnsError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "FailingByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				// VBA ByRef parameters alias caller storage. A later runtime
				// error does not roll back assignments already performed.
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing\nMissingSetterContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New FailingByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected the setter's unresolved continuation call to fail")
	}

	index, evalErr := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 5 {
		t.Fatalf("indexValue = %v, %v; want 5 because completed ByRef writes remain visible after a later setter error", index, numberErr)
	}

	source, evalErr := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if evalErr != nil {
		t.Fatal(evalErr)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("sourceObject kind = %s; want Nothing because the completed ByRef object replacement is not rolled back", source.Kind())
	}
}

// Source: internal/interpreter/property_set_byref_forwarding_test.go
// Property Set's index and object value are both ByRef-capable parameters.
// Forwarding either one through another procedure must retain the original
// caller storage rather than binding a temporary accessor-local copy.
func TestIndexedPropertySetForwardsByRefArgumentsToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	classModule := &ast.Module{
		Name: "IndexedSetByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Advance",
				Parameters: []*ast.Parameter{{
					Name: "position", Type: longType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("position = position + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearObject",
				Parameters: []*ast.Parameter{{
					Name: "target", Type: variantType, Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("Advance index\nClearObject newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedSetByRefForwarding"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Item(indexValue) = sourceObject")); err != nil {
		t.Fatalf("execute indexed Property Set: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := index.Int64(); valueErr != nil || value != 8 {
		t.Fatalf("caller indexValue = %v, %v; want 8", index, valueErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("caller sourceObject kind = %s; want Nothing after forwarded ByRef object replacement", source.Kind())
	}
}

// Source: internal/interpreter/property_set_byref_test.go
func TestClassPropertySetByRefIndexAndObjectValueWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "ByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByRef Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject")); err != nil {
		t.Fatalf("assign Property Set with ByRef index and object value: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	indexNumber, err := index.Int64()
	if err != nil || indexNumber != 5 {
		t.Fatalf("indexValue = %v, %v; want 5 after ByRef index write-back", index, err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Fatalf("sourceObject kind = %s; want Nothing after Property Set ByRef replacement", source.Kind())
	}
}


// Parentheses around a Property Set value argument force a temporary just as
// they do for ordinary ByRef procedure arguments and Property Let values.
func TestClassPropertySetParenthesizedByRefValueDoesNotMutateCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant"}
	classModule := &ast.Module{
		Name: "ParenthesizedPropertySetByRef",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("Set newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertySetByRef"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = (sourceObject)")); err != nil {
		t.Fatalf("assign Property Set with parenthesized ByRef actual: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because parentheses force ByVal", source.Kind())
	}
}

// Source: internal/interpreter/property_set_byref_validation_test.go
func TestPropertySetByRefObjectTypeMismatchDoesNotExecuteSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExpectedPropertyChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register expected child class: %v", err)
	}

	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "ExpectedPropertyChild"}
	holderModule := &ast.Module{
		Name: "TypedByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	holder, err := ctx.Evaluate(parseExpressionForContext("New TypedByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected incompatible ByRef object declaration type to be rejected")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because setter must not execute after value type validation fails", index, numberErr)
	}
}

func TestPropertySetByRefConstantValueDoesNotExecuteSetter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	holderModule := &ast.Module{
		Name: "ConstantByRefPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	holder, err := ctx.Evaluate(parseExpressionForContext("New ConstantByRefPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareConstant("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected a constant expression to be rejected for a ByRef property value")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because setter must not execute after constant ByRef validation fails", index, numberErr)
	}
}

// A failed ByRef object-value binding must not enter the setter, write back
// earlier ByRef index arguments, or leak the evaluated host-object temporary.
func TestPropertySetByRefObjectBindingFailurePreservesIndexAndReleasesObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExpectedOwnedPropertyChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register expected child class: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "ExpectedOwnedPropertyChild"}
	holderModule := &ast.Module{
		Name: "OwnedByRefBindingFailureHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New OwnedByRefBindingFailureHolder"))
	if err != nil { t.Fatalf("create holder: %v", err) }
	if err := ctx.DeclareVariable("holder", holder); err != nil { t.Fatal(err) }

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(19)); err != nil { t.Fatal(err) }

	err = ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject"))
	if err == nil {
		t.Fatal("expected incompatible ByRef object type to reject setter binding")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil { t.Fatalf("read index: %v", err) }
	if got, valueErr := index.Int64(); valueErr != nil || got != 19 {
		t.Fatalf("indexValue = %v, %v; want 19 because failed value binding must not execute setter", index, valueErr)
	}
	if live := state.clones - state.releases; live != 1 {
		t.Fatalf("live source-object references after failed binding = %d (AddRef=%d Release=%d); want source variable only", live, state.clones, state.releases)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close evaluation context: %v", err) }
	if state.clones != state.releases {
		t.Fatalf("failed binding leaked object references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Resume Next after a failed indexed Property Set value binding must leave
// the next invocation free to bind a valid object and execute exactly once.
func TestPropertySetByRefBindingFailureResumeNextAllowsValidRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "RetryExpectedPropertyChild", Kind: ast.ClassModule}); err != nil {
		t.Fatalf("register expected class: %v", err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	childType := &ast.TypeReference{Name: "RetryExpectedPropertyChild"}
	holderModule := &ast.Module{
		Name: "ResumeAfterByRefSetBindingFailure",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mCalls", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: childType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("mCalls = mCalls + 1\nindex = index + 1"),
			},
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Calls", ReturnType: longType, Body: parseStatementsForContext("Calls = mCalls")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil { t.Fatalf("register holder: %v", err) }
	// A ByRef object parameter aliases caller storage, so the caller cell must
	// carry the parameter's declared object type. A `Dim x As <Class>` cell
	// records that declaration; an untyped host cell does not.
	slotModule := &ast.Module{
		Name: "ResumeAfterByRefSetBindingFailureSlot",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access:    ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "RetryExpectedPropertyChild"}}},
			},
		},
	}
	if err := ctx.RegisterModule(slotModule); err != nil {
		t.Fatalf("register slot module: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ResumeAfterByRefSetBindingFailure"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set ResumeAfterByRefSetBindingFailureSlot.Value = New RetryExpectedPropertyChild")); err != nil {
		t.Fatalf("seed typed slot: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("wrongObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare wrong object: %v", err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(30)); err != nil { t.Fatal(err) }
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"Set holder.Child(indexValue) = wrongObject\n" +
			"Set holder.Child(indexValue) = ResumeAfterByRefSetBindingFailureSlot.Value",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue into valid setter call: %v", err)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil { t.Fatalf("read index: %v", err) }
	if got, valueErr := index.Int64(); valueErr != nil || got != 31 {
		t.Fatalf("indexValue = %v, %v; want 31 (only valid setter invocation executes)", index, valueErr)
	}
	mCalls, err := ctx.Evaluate(parseExpressionForContext("holder.Calls"))
	if err != nil { t.Fatalf("read setter mCalls: %v", err) }
	if got, valueErr := mCalls.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("setter mCalls = %v, %v; want 1", mCalls, valueErr)
	}
	if live := state.clones - state.releases; live != 1 {
		t.Fatalf("wrong object live references after Resume Next = %d; want source variable only", live)
	}
	assertProcedureFrameRestored(t, ctx)
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if state.clones != state.releases {
		t.Fatalf("wrong object references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Source: internal/interpreter/property_set_byval_isolation_test.go
func TestPropertySetByValArgumentsDoNotWriteBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	module := &ast.Module{
		Name: "ByValPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nSet newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Set: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertySetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set holder.Child(indexValue) = sourceObject")); err != nil {
		t.Fatalf("assign Property Set with ByVal arguments: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := index.Int64(); numberErr != nil || number != 4 {
		t.Fatalf("indexValue = %v, %v; want 4 because ByVal index mutation must remain local", index, numberErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because ByVal Variant reassignment must not replace caller storage", source.Kind())
	}
}


// A ByVal Property Set value expression is evaluated by the assignment
// evaluator exactly once. The function call below mutates class state, so a
// second evaluation would be observable even though the setter receives a
// cloned value.
func TestPropertySetByValValueExpressionEvaluatedOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertySetByValSingleEvaluation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "calls", Type: longType},
				{Name: "source", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "CreateObject",
				ReturnType: objectType,
				Body: parseStatementsForContext("calls = calls + 1\nSet CreateObject = source"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Set newValue = Nothing"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertySetByValSingleEvaluation"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.source = sourceObject")); err != nil {
		t.Fatalf("initialize source object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.Child = item.CreateObject()")); err != nil {
		t.Fatalf("assign Property Set from function result: %v", err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.calls"))
	if err != nil {
		t.Fatalf("read function call count: %v", err)
	}
	if got, intErr := calls.Int64(); intErr != nil || got != 1 {
		t.Fatalf("item.calls = %v, %v; want 1 because the ByVal value expression must be evaluated once", calls, intErr)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if source.Kind() != runtime.ObjectKind {
		t.Fatalf("sourceObject kind = %s; want Object because setter-local ByVal assignment must not write back", source.Kind())
	}
}

// Source: internal/interpreter/property_set_mixed_byval_byref_object_test.go
// A Property Set accessor has an implicit assigned-value parameter. Verify
// that its ByVal index object owns a local reference slot while its ByRef
// assigned-value parameter still aliases the caller's variable.
func TestPropertySetMixedByValByRefObjectParametersKeepSlotsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	holderClass := &ast.Module{
		Name: "MixedPropertySetObjectHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "indexObject", Type: objectType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set indexObject = Nothing: Set newValue = Nothing",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderClass); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New MixedPropertySetObjectHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("assignedObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"Set holder.Child(indexObject) = assignedObject",
	)); err != nil {
		t.Fatalf("invoke mixed Property Set accessor: %v", err)
	}

	index, err := ctx.Evaluate(parseExpressionForContext("indexObject"))
	if err != nil {
		t.Fatalf("read caller index object: %v", err)
	}
	if index.Kind() != runtime.ObjectKind {
		t.Fatalf("caller indexObject kind = %s; want Object because ByVal setter slot is local", index.Kind())
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("assignedObject"))
	if err != nil {
		t.Fatalf("read caller assigned object: %v", err)
	}
	if assigned.Kind() != runtime.NothingKind {
		t.Fatalf("caller assignedObject kind = %s; want Nothing after ByRef setter parameter replacement", assigned.Kind())
	}
}

// Source: internal/interpreter/property_set_optional_byref_nested_forwarding_test.go
// Property Set index forwarding must keep omitted defaults local while a
// supplied ByRef variable remains connected to caller storage.
func TestPropertySetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalSetNestedByRefForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure, Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Advance index\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalSetNestedByRefForwarding"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child = child")); err != nil { t.Fatalf("set with omitted default: %v", err) }
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil { t.Fatal(err) }
	if got, e := mCaptured.Int64(); e != nil || got != 11 { t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, e) }
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 30 { t.Fatalf("callerIndex = %v (%v), want 30", caller, e) }

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(index:=callerIndex) = child")); err != nil {
		t.Fatalf("set with supplied ByRef variable: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil { t.Fatal(err) }
	if got, e := caller.Int64(); e != nil || got != 31 { t.Fatalf("callerIndex after supplied forwarding = %v (%v), want 31", caller, e) }
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil { t.Fatal(err) }
	if got, e := mCaptured.Int64(); e != nil || got != 31 { t.Fatalf("mCaptured supplied value = %v (%v), want 31", mCaptured, e) }
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_set_optional_byref_variant_default_test.go
// An omitted Optional Variant ByRef default in Property Set is local to the
// accessor. Explicitly supplying a variable must preserve ByRef write-back.
func TestPropertySetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertySet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertySet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Child = child")); err != nil {
		t.Fatalf("invoke Property Set with omitted Optional Variant default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("Set item.Child(index:=indexValue) = child")); err != nil {
		t.Fatalf("invoke Property Set with supplied Optional ByRef Variant: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 21 {
		t.Fatalf("mCaptured supplied ByRef value = %v (%v), want 21", mCaptured, convErr)
	}
}

// Source: internal/interpreter/property_set_optional_byref_variant_missing_test.go
// Property Set must preserve an omitted Optional Variant ByRef index as
// Missing, while explicit Empty and Nothing remain supplied values.
func TestPropertySetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantPropertySetMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "omitted", Type: booleanType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = omitted"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("omitted = IsMissing(index)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Set: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantPropertySetMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("emptyValue", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("nothingValue", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		stmt string
		want bool
	}{
		{name: "omitted", stmt: "Set item.Child = sourceObject", want: true},
		{name: "named omitted placeholder", stmt: "Set item.Child(index:=) = sourceObject", want: true},
		{name: "explicit Empty", stmt: "Set item.Child(index:=emptyValue) = sourceObject", want: false},
		{name: "explicit Nothing", stmt: "Set item.Child(index:=nothingValue) = sourceObject", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ctx.Execute(parseStatementsForContext(tc.stmt)); err != nil {
				t.Fatalf("%s: %v", tc.stmt, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("item.WasOmitted"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("WasOmitted = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

// Source: internal/interpreter/property_set_optional_default_test.go
func TestClassPropertySetOptionalIndexDefaultIsApplied(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalSetIndexHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedObject", Type: objectType},
				{Name: "indexValue", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
				},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = storedObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("indexValue = index\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "StoredIndex",
				ReturnType: longType,
				Body: parseStatementsForContext("StoredIndex = indexValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Get/Set with Optional default index: %v", err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New OptionalSetIndexHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatalf("assign while omitting Property Set Optional index: %v", err)
	}
	// The host API can express an omitted optional slot explicitly with Missing.
	// It must apply the declaration default just like an entirely omitted slot.
	holderObject, err := holder.Object()
	if err != nil {
		t.Fatal(err)
	}
	holderInstance, ok := holderObject.(*classInstance)
	if !ok {
		t.Fatalf("holder instance type = %T", holderObject)
	}
	if err := holderInstance.SetMemberWithArguments("Child", []runtime.Variant{runtime.Missing()}, child); err != nil {
		t.Fatalf("host Property Set with Missing Optional index: %v", err)
	}
	indexValue, err := ctx.Evaluate(parseExpressionForContext("holder.StoredIndex()"))
	if err != nil {
		t.Fatalf("read index captured by Property Set: %v", err)
	}
	index, err := indexValue.Int64()
	if err != nil || index != 5 {
		t.Fatalf("stored index = %v, %v; want default 5", indexValue, err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read object through Property Get: %v", err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Property Get returned %T, want *testHostObject", object)
	}
}

// Source: internal/interpreter/property_set_resume_recreates_getter_object_test.go
// Bare Resume must re-evaluate an object-valued Property Get. The factory
// retains the first result so the first and second object instances can both
// be inspected after the failed setter frame has unwound.
func TestPropertySetResumeRecreatesObjectReturnedByNestedPropertyGet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	childModule := &ast.Module{
		Name: "ResumeRetryObjectChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: longType}},
			},
		},
	}
	factoryModule := &ast.Module{
		Name: "ResumeRetryObjectFactory",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "getAttempts", Type: longType},
				{Name: "mFirstCreated", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: objectType,
				Body: parseStatementsForContext(
					"getAttempts = getAttempts + 1\n" +
						"Set Value = New ResumeRetryObjectChild\n" +
						"Value.Value = getAttempts\n" +
						"If getAttempts = 1 Then Set mFirstCreated = Value",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "FirstCreated",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set FirstCreated = mFirstCreated"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = getAttempts"),
			},
		},
	}
	sinkModule := &ast.Module{
		Name: "ResumeRetryObjectSink",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "setAttempts", Type: longType},
				{Name: "mStored", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext(
					"setAttempts = setAttempts + 1\n" +
						"If setAttempts = 1 Then Err.Raise 758, \"object.resume.retry\", \"retry object Property Set\"\n" +
						"Set mStored = newValue",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = mStored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Attempts",
				ReturnType: longType,
				Body: parseStatementsForContext("Attempts = setAttempts"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{childModule, factoryModule, sinkModule}); err != nil {
		t.Fatalf("register classes: %v", err)
	}

	factory, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryObjectFactory"))
	if err != nil {
		t.Fatal(err)
	}
	sink, err := ctx.Evaluate(parseExpressionForContext("New ResumeRetryObjectSink"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"factory": factory,
		"sink": sink,
		"captured": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Set sink.Child = factory.Value\n" +
			"continued = 1\n" +
			"GoTo Done\n" +
			"Failed:\n" +
			"captured = Err.Number\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the object-valued Property Set: %v", err)
	}

	for name, want := range map[string]int64{
		"captured": 758,
		"continued": 1,
		"factory.Attempts": 2,
		"sink.Attempts": 2,
		"factory.FirstCreated.Value": 1,
		"sink.Child.Value": 2,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	assertErrClearedAfterResume(t, ctx, 758, "retry object Property Set")
	assertProcedureFrameRestoredWithErrorLabel(t, ctx, "Failed")
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after object-valued Property Set Resume retry")
	}
}
