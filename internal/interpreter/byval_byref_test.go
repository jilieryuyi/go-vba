package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/byval_byref_three_level_interface_forwarding_test.go
// A typed interface view follows the same frame-slot rules as Object: the
// inner ByVal clear is local, while the middle ByRef clear aliases the outer
// ByVal slot but must not rebind the caller's interface variable.
func TestThreeLevelMixedByValByRefInterfaceForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const contractName = "IThreeLevelForwardedView"
	const implementationName = "ThreeLevelForwardedViewImplementation"
	contract := &ast.Module{Name: contractName, Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: implementationName,
		Kind: ast.ClassModule,
		Implements: []string{contractName},
	}
	interfaceParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: contractName, IsObject: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelInterfaceForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerClearInterfaceByVal",
				Parameters: []*ast.Parameter{interfaceParam("value", ast.ByVal)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleForwardInterfaceByRef",
				Parameters: []*ast.Parameter{
					interfaceParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerClearInterfaceByVal value\n" +
						"If value Is Nothing Then\n" +
						"    innerWasIsolated = False\n" +
						"Else\n" +
						"    innerWasIsolated = True\n" +
						"End If\n" +
						"Set value = Nothing",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "OuterForwardInterfaceByVal",
				Parameters: []*ast.Parameter{
					interfaceParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "outerWasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleForwardInterfaceByRef value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    outerWasCleared = True\n" +
						"Else\n" +
						"    outerWasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementation}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As " + contractName + "\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Dim outerWasCleared As Boolean\n" +
			"Set target = New " + implementationName,
	)); err != nil {
		t.Fatalf("initialize caller interface view: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardInterfaceByVal target, innerWasIsolated, outerWasCleared")); err != nil {
		t.Fatalf("execute three-level interface forwarding: %v", err)
	}
	for _, check := range []struct {
		name string
		want bool
	}{
		{name: "innerWasIsolated", want: true},
		{name: "outerWasCleared", want: true},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(check.name))
		if err != nil {
			t.Fatalf("read %s: %v", check.name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != check.want {
			t.Fatalf("%s = %v, %v; want %t", check.name, got, boolErr, check.want)
		}
	}
	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface view: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller interface kind = %s; want Object", target.Kind())
	}
	object, err := target.Object()
	if err != nil {
		t.Fatalf("read caller interface object: %v", err)
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller interface object %T does not expose VBA class identity", object)
	}
	if got := provider.VBATypeName(); got != implementationName {
		t.Fatalf("caller interface resolves to %q; want %s", got, implementationName)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/byval_byref_three_level_object_forwarding_test.go
// Exercise a three-frame mixed chain: caller -> ByVal outer -> ByRef middle
// -> ByVal inner. The innermost ByVal clear is local to that frame; the middle
// ByRef clear aliases the outer ByVal slot; neither rebinding reaches caller.
func TestThreeLevelMixedByValByRefObjectForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ThreeLevelForwardedObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}
	objectParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Object", IsObject: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerByValMutateAndClear",
				Parameters: []*ast.Parameter{objectParam("value", ast.ByVal)},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleByRefForward",
				Parameters: []*ast.Parameter{
					objectParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerByValMutateAndClear value\n" +
						"If value Is Nothing Then\n" +
						"    innerWasIsolated = False\n" +
						"Else\n" +
						"    innerWasIsolated = True\n" +
						"End If\n" +
						"Set value = Nothing",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "OuterByValForward",
				Parameters: []*ast.Parameter{
					objectParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleByRefForward value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    wasCleared = True\n" +
						"Else\n" +
						"    wasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Dim wasCleared As Boolean\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Set target = New ThreeLevelForwardedObject\n" +
			"target.Value = 20",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterByValForward target, innerWasIsolated, wasCleared")); err != nil {
		t.Fatalf("execute three-level mixed forwarding: %v", err)
	}

	isolated, err := ctx.Evaluate(parseExpressionForContext("innerWasIsolated"))
	if err != nil {
		t.Fatalf("read inner ByVal isolation result: %v", err)
	}
	if got, boolErr := isolated.Bool(); boolErr != nil || !got {
		t.Fatalf("middle ByRef slot remained bound after inner ByVal clear = %v, %v; want True", got, boolErr)
	}
	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read outer slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer ByVal slot cleared = %v, %v; want True", got, boolErr)
	}
	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s; want Object", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object mutation: %v", err)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 21 {
		t.Fatalf("target.Value = %v, %v; want 21", value, numberErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/byval_byref_three_level_variant_interface_forwarding_test.go
// A Variant containing an implemented interface view is copied through
// ByVal frames as a value, while its object identity remains stable. Nested
// ByRef rebinding must stop at the outer local Variant slot.
func TestThreeLevelMixedByValByRefVariantInterfaceForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const contractName = "IThreeLevelVariantView"
	const implementationName = "ThreeLevelVariantViewImplementation"
	contract := &ast.Module{Name: contractName, Kind: ast.ClassModule}
	implementation := &ast.Module{
		Name: implementationName,
		Kind: ast.ClassModule,
		Implements: []string{contractName},
	}
	variantParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelVariantInterfaceHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerClearVariantInterfaceByVal",
				Parameters: []*ast.Parameter{variantParam("value", ast.ByVal)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleForwardVariantInterfaceByRef",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerClearVariantInterfaceByVal value\n" +
						"If value Is Nothing Then\n" +
						"    innerWasIsolated = False\n" +
						"Else\n" +
						"    innerWasIsolated = True\n" +
						"End If\n" +
						"Set value = Nothing",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "OuterForwardVariantInterfaceByVal",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "outerWasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleForwardVariantInterfaceByRef value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    outerWasCleared = True\n" +
						"Else\n" +
						"    outerWasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, implementation}); err != nil {
		t.Fatalf("register interface and implementation: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim view As " + contractName + "\n" +
			"Dim payload As Variant\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Dim outerWasCleared As Boolean\n" +
			"Set view = New " + implementationName + "\n" +
			"Set payload = view",
	)); err != nil {
		t.Fatalf("initialize caller Variant interface: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardVariantInterfaceByVal payload, innerWasIsolated, outerWasCleared")); err != nil {
		t.Fatalf("execute three-level Variant interface forwarding: %v", err)
	}
	for _, check := range []struct {
		name string
		want bool
	}{
		{name: "innerWasIsolated", want: true},
		{name: "outerWasCleared", want: true},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(check.name))
		if err != nil {
			t.Fatalf("read %s: %v", check.name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != check.want {
			t.Fatalf("%s = %v, %v; want %t", check.name, got, boolErr, check.want)
		}
	}
	identity, err := ctx.Evaluate(parseExpressionForContext("payload Is view"))
	if err != nil {
		t.Fatalf("compare caller Variant and interface identity: %v", err)
	}
	if got, boolErr := identity.Bool(); boolErr != nil || !got {
		t.Fatalf("payload Is view = %v, %v; want True", got, boolErr)
	}
	payload, err := ctx.Evaluate(parseExpressionForContext("payload"))
	if err != nil {
		t.Fatalf("read caller Variant: %v", err)
	}
	if payload.Kind() != runtime.ObjectKind {
		t.Fatalf("caller payload kind = %s; want Object", payload.Kind())
	}
	object, err := payload.Object()
	if err != nil {
		t.Fatalf("read caller Variant object: %v", err)
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller Variant object %T does not expose VBA class identity", object)
	}
	if got := provider.VBATypeName(); got != implementationName {
		t.Fatalf("caller Variant resolves to %q; want %s", got, implementationName)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/byval_byref_three_level_variant_object_forwarding_test.go
// Variant copies its value container across ByVal boundaries while preserving
// an object reference held by that value. A deeper ByRef alias may clear the
// outer local Variant slot, but must not reach the caller's Variant.
func TestThreeLevelMixedByValByRefVariantObjectForwardingKeepsSlotBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	const className = "ThreeLevelVariantObject"
	objectClass := &ast.Module{
		Name: className,
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
		},
	}
	variantParam := func(name string, mode ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: mode,
		}
	}
	helpers := &ast.Module{
		Name: "ThreeLevelVariantForwardingHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InnerClearVariantByVal",
				Parameters: []*ast.Parameter{variantParam("value", ast.ByVal)},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MiddleForwardVariantByRef",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByRef),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"InnerClearVariantByVal value\n" +
						"If value Is Nothing Then\n" +
						"    innerWasIsolated = False\n" +
						"Else\n" +
						"    innerWasIsolated = True\n" +
						"End If\n" +
						"Set value = Nothing",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "OuterForwardVariantByVal",
				Parameters: []*ast.Parameter{
					variantParam("value", ast.ByVal),
					{Name: "innerWasIsolated", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
					{Name: "outerWasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MiddleForwardVariantByRef value, innerWasIsolated\n" +
						"If value Is Nothing Then\n" +
						"    outerWasCleared = True\n" +
						"Else\n" +
						"    outerWasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim payload As Variant\n" +
			"Dim innerWasIsolated As Boolean\n" +
			"Dim outerWasCleared As Boolean\n" +
			"Set payload = New " + className + "\n" +
			"payload.Value = 30",
	)); err != nil {
		t.Fatalf("initialize caller Variant: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardVariantByVal payload, innerWasIsolated, outerWasCleared")); err != nil {
		t.Fatalf("execute three-level Variant forwarding: %v", err)
	}
	for _, check := range []struct {
		name string
		want bool
	}{
		{name: "innerWasIsolated", want: true},
		{name: "outerWasCleared", want: true},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(check.name))
		if err != nil {
			t.Fatalf("read %s: %v", check.name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != check.want {
			t.Fatalf("%s = %v, %v; want %t", check.name, got, boolErr, check.want)
		}
	}
	payload, err := ctx.Evaluate(parseExpressionForContext("payload"))
	if err != nil {
		t.Fatalf("read caller Variant: %v", err)
	}
	if payload.Kind() != runtime.ObjectKind {
		t.Fatalf("caller payload kind = %s; want Object", payload.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("payload.Value"))
	if err != nil {
		t.Fatalf("read shared object field: %v", err)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 31 {
		t.Fatalf("payload.Value = %v, %v; want 31", value, numberErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}
