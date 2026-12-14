package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
