package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Caller Resume Next must catch both value and object property setter errors.
// Completed ByRef writes inside each accessor remain visible, while execution
// advances to the next caller statement and does not leak accessor frames.
func TestPropertyLetAndSetByRefErrorsFlowThroughCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	forwarders := &ast.Module{
		Name: "PropertyLetSetResumeNextForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateLetArgumentsThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "newValue", Type: variantType, Passing: ast.ByRef},
			}, nil,
				"index = index + 1\n"+
					"newValue = newValue + 2\n"+
					"Err.Raise 781, \"property.let.resume.next\", \"Property Let failed\""),
			procedure("MutateSetArgumentsThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "newValue", Type: variantType, Passing: ast.ByRef},
			}, nil,
				"index = index + 1\n"+
					"Set newValue = Nothing\n"+
					"Err.Raise 782, \"property.set.resume.next\", \"Property Set failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register ByRef forwarders: %v", err)
	}
	module := &ast.Module{
		Name: "PropertyLetSetResumeNextHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateLetArgumentsThenFail index, newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateSetArgumentsThenFail index, newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetSetResumeNextHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"letIndex": runtime.Long(10),
		"letValue": runtime.Long(20),
		"setIndex": runtime.Long(30),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"afterLet": runtime.Long(0),
		"afterSet": runtime.Long(0),
		"letErr": runtime.Long(0),
		"setErr": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"holder.Item(letIndex) = letValue\n" +
			"letErr = Err.Number\n" +
			"afterLet = afterLet + 1\n" +
			"Set holder.Child(setIndex) = sourceObject\n" +
			"setErr = Err.Number\n" +
			"afterSet = afterSet + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Let and Set failures: %v", err)
	}

	for name, want := range map[string]int64{
		"letIndex": 11,
		"letValue": 22,
		"setIndex": 31,
		"letErr": 781,
		"setErr": 782,
		"afterLet": 1,
		"afterSet": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s; want Nothing after completed Property Set ByRef write", source.Kind())
	}
	assertErrMetadata(t, ctx, 782, "Property Set failed", "property.set.resume.next")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after Property Let/Set failures")
	}
}


// Duplicate caller locations must remain one alias even when the property
// accessor forwards them through another procedure frame before raising.
func TestPropertyLetNestedForwardingPreservesDuplicateByRefAliasOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	forwarders := &ast.Module{
		Name: "DuplicatePropertyLetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateDuplicateIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 783, \"property.let.duplicate.alias\", \"Duplicate alias setter failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register duplicate-alias forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "DuplicatePropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateDuplicateIndicesThenFail first, second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Let class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New DuplicatePropertyLetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"holder.Item(sharedIndex, sharedIndex) = 1\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle duplicate-alias forwarded setter error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116; both forwarded formals must alias the same caller cell before caller continuation", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 783 {
		t.Fatalf("capturedError = %v (%v), want 783", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 783, "Duplicate alias setter failed", "property.let.duplicate.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after duplicate-alias Property Let failure")
	}
}


// Property Set's implicit assigned-object parameter is ByVal in this
// signature. Duplicate indexed ByRef arguments must still alias through a
// nested call, while the assigned object remains isolated from that alias
// forwarding and the caller's Resume Next handles the raised error.
func TestPropertySetNestedDuplicateByRefIndicesResumeNextKeepsAssignedObjectIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "DuplicatePropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateDuplicateSetIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 784, \"property.set.duplicate.alias\", \"Duplicate alias Property Set failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register duplicate-alias Property Set forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "DuplicatePropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateDuplicateSetIndicesThenFail first, second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New DuplicatePropertySetHolder"))
	if err != nil {
		t.Fatalf("create Property Set holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	sourceObject := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(sourceObject)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child(sharedIndex, sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle duplicate-alias Property Set error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116 after both indexed ByRef aliases and caller continuation", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 784 {
		t.Fatalf("capturedError = %v (%v), want 784", captured, valueErr)
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	actual, valueErr := assigned.Object()
	if valueErr != nil || actual != sourceObject {
		t.Fatalf("sourceObject identity = %v (%v), want original object %p; implicit Property Set value is ByVal", actual, valueErr, sourceObject)
	}
	assertErrMetadata(t, ctx, 784, "Duplicate alias Property Set failed", "property.set.duplicate.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after duplicate-alias Property Set failure")
	}
}


// Parentheses around the first indexed actual force a temporary slot. The
// second actual remains a true ByRef alias; nested forwarding must preserve
// that distinction rather than accidentally merging the two locations.
func TestPropertySetNestedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "ParenthesizedPropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateParenthesizedAndAliasedThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "temporary", Type: longType, Passing: ast.ByRef},
				{Name: "actual", Type: longType, Passing: ast.ByRef},
			}, nil,
				"temporary = temporary + 1\n"+
					"actual = actual + 10\n"+
					"Err.Raise 785, \"property.set.parenthesized.alias\", \"Parenthesized alias boundary failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register parenthesized Property Set forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "ParenthesizedPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "temporary", Type: longType, Passing: ast.ByRef},
					{Name: "actual", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateParenthesizedAndAliasedThenFail temporary, actual"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertySetHolder"))
	if err != nil {
		t.Fatalf("create Property Set holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child((sharedIndex), sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle parenthesized Property Set error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 115 {
		t.Fatalf("sharedIndex = %v (%v), want 115; only the unparenthesized second actual may write through", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 785 {
		t.Fatalf("capturedError = %v (%v), want 785", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 785, "Parenthesized alias boundary failed", "property.set.parenthesized.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after parenthesized Property Set failure")
	}
}


// Named arguments reorder the accessor's formal mapping, and the accessor
// reorders them again while forwarding. Both actuals intentionally identify
// the same caller cell; name-based binding must not split that alias.
func TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "NamedReorderedPropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateNamedDuplicateIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 786, \"property.set.named.alias\", \"Named reordered alias failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register named-reordered forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "NamedReorderedPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateNamedDuplicateIndicesThenFail(second:=second, first:=first)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NamedReorderedPropertySetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child(second:=sharedIndex, first:=sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle named-reordered Property Set failure: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116 after named/reordered alias forwarding", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 786 {
		t.Fatalf("capturedError = %v (%v), want 786", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 786, "Named reordered alias failed", "property.set.named.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after named-reordered Property Set failure")
	}
}


// Property Let has a distinct setter dispatch path from Property Set. Keep
// its parenthesized temporary separate from the true caller ByRef cell even
// after named arguments are reordered through another procedure frame.
func TestPropertyLetNestedNamedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	forwarders := &ast.Module{
		Name: "NamedParenthesizedPropertyLetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateNamedLetIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 787, \"property.let.named.parenthesized\", \"Named parenthesized Let failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register named Property Let forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "NamedParenthesizedPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateNamedLetIndicesThenFail(second:=second, first:=first)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Let class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NamedParenthesizedPropertyLetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"holder.Item(second:=(sharedIndex), first:=sharedIndex) = 1\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle named Property Let failure: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 106 {
		t.Fatalf("sharedIndex = %v (%v), want 106; parenthesized temporary must not write through", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 787 {
		t.Fatalf("capturedError = %v (%v), want 787", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 787, "Named parenthesized Let failed", "property.let.named.parenthesized")
	assertProcedureFrameRestored(t, ctx)
	if ctx.handlerActive || ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after named Property Let failure")
	}
}
