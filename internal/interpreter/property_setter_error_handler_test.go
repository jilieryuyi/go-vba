package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
