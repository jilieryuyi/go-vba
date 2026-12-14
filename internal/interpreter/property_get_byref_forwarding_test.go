package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Get index arguments are ordinary VBA procedure parameters: a ByRef
// index must alias the caller's l-value, including when forwarded to another
// procedure from inside the accessor.
func TestIndexedPropertyGetForwardsByRefArgumentToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefForwarding",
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
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("Advance index\nItem = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefForwarding"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("item.Item(indexValue)"))
	if err != nil {
		t.Fatalf("evaluate indexed Property Get: %v", err)
	}
	if value, valueErr := got.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("Property Get result = %v, %v; want 41", got, valueErr)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if value, valueErr := index.Int64(); valueErr != nil || value != 41 {
		t.Fatalf("caller indexValue = %v, %v; want 41 after forwarded ByRef mutation", index, valueErr)
	}
}


// ByRef index writes performed by a Property Get remain visible when a later
// statement in the accessor raises an error. The failed read does not roll
// back mutations that have already happened through the caller's alias.
func TestIndexedPropertyGetByRefWritebackSurvivesAccessorError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "IndexedGetByRefErrorWriteback",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: longType, Passing: ast.ByRef,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("index = index + 1\nMissingGetContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New IndexedGetByRefErrorWriteback"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(40)); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("item.Item(indexValue)")); err == nil {
		t.Fatal("expected Property Get continuation error")
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatalf("read caller index after failed Property Get: %v", err)
	}
	if got, convErr := index.Int64(); convErr != nil || got != 41 {
		t.Fatalf("indexValue = %v, %v; want 41 because completed ByRef writes are not rolled back by a later accessor error", index, convErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// A named omitted Optional slot must not shift a later named ByRef Property
// Get index. The later argument must still alias caller storage.
func TestIndexedPropertyGetNamedOmissionPreservesLaterByRefAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "NamedOmissionByRefPropertyGet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Optional: true, Default: parseExpressionForContext("6"), Passing: ast.ByVal},
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("0"), Passing: ast.ByRef},
				},
				ReturnType: longType,
				Body: parseStatementsForContext("index = index + row\nItem = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New NamedOmissionByRefPropertyGet"))
	if err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("indexValue", runtime.Long(10)); err != nil { t.Fatal(err) }

	got, err := ctx.Evaluate(parseExpressionForContext("item.Item(row:=, index:=indexValue)"))
	if err != nil { t.Fatalf("evaluate named omitted Property Get: %v", err) }
	if value, valueErr := got.Int64(); valueErr != nil || value != 16 {
		t.Fatalf("Property Get result = %v, %v; want 16", got, valueErr)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil { t.Fatal(err) }
	if value, valueErr := index.Int64(); valueErr != nil || value != 16 {
		t.Fatalf("caller indexValue = %v, %v; want 16 after ByRef mutation", index, valueErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
