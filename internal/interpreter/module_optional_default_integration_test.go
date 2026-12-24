package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestQualifiedModuleOptionalDefaultUsesDeclaringModuleDuringRealCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	owner := &ast.Module{
		Name: "OptionalOwner",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "seed = 40"),
			procedure("ReadSeed", ast.FunctionProcedure, nil, longType, "ReadSeed = seed"),
			procedure("DefaultValue", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "value", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("seed + 2"), Type: longType},
			}, longType, "DefaultValue = value"),
		},
	}
	caller := &ast.Module{
		Name: "OptionalCaller",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "seed = 7"),
			procedure("ReadSeed", ast.FunctionProcedure, nil, longType, "ReadSeed = seed"),
			procedure("ReadOwnerDefault", ast.FunctionProcedure, nil, longType,
				"ReadOwnerDefault = OptionalOwner.DefaultValue()"),
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("OptionalOwner", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize owner module: %v", err)
	}
	if err := ctx.ExecuteModule("OptionalCaller", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize caller module: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("OptionalCaller.ReadOwnerDefault()"))
	if err != nil {
		t.Fatalf("invoke qualified module procedure: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 42 {
		t.Fatalf("optional default result = %v (%v), want 42 from declaring module seed=40", value, err)
	}

	for _, tc := range []struct {
		module string
		want   int64
	}{
		{module: "OptionalOwner", want: 40},
		{module: "OptionalCaller", want: 7},
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.module + ".ReadSeed()"))
		if err != nil {
			t.Fatalf("read %s seed: %v", tc.module, err)
		}
		if number, convErr := got.Int64(); convErr != nil || number != tc.want {
			t.Fatalf("%s seed = %v (%v), want %d", tc.module, got, convErr, tc.want)
		}
	}
}


func TestQualifiedModuleOptionalByRefDefaultIsLocalAndSuppliedArgumentAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}

	owner := &ast.Module{
		Name: "OptionalByRefOwner",
		Declarations: []ast.Declaration{
			procedure("IncrementOptional", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "value", Type: longType, Passing: ast.ByRef,
				Optional: true, Default: parseExpressionForContext("5"),
			}}, longType, "value = value + 1\nIncrementOptional = value"),
		},
	}
	caller := &ast.Module{
		Name: "OptionalByRefCaller",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "counter", Type: longType}},
			},
			procedure("Initialize", ast.SubProcedure, nil, nil, "counter = 20"),
			procedure("ReadCounter", ast.FunctionProcedure, nil, longType, "ReadCounter = counter"),
			procedure("CallOmitted", ast.FunctionProcedure, nil, longType,
				"CallOmitted = OptionalByRefOwner.IncrementOptional()"),
			procedure("CallSupplied", ast.FunctionProcedure, nil, longType,
				"CallSupplied = OptionalByRefOwner.IncrementOptional(counter)"),
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatalf("register owner module: %v", err)
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller module: %v", err)
	}
	if err := ctx.ExecuteModule("OptionalByRefCaller", parseStatementsForContext("Initialize")); err != nil {
		t.Fatalf("initialize caller module: %v", err)
	}

	omitted, err := ctx.Evaluate(parseExpressionForContext("OptionalByRefCaller.CallOmitted()"))
	if err != nil {
		t.Fatalf("call qualified procedure with omitted Optional ByRef: %v", err)
	}
	if got, convErr := omitted.Int64(); convErr != nil || got != 6 {
		t.Fatalf("omitted Optional ByRef result = %v (%v), want local default 6", omitted, convErr)
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("OptionalByRefCaller.ReadCounter()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := counter.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller counter after omitted Optional ByRef = %v (%v), want unchanged 20", counter, convErr)
	}

	supplied, err := ctx.Evaluate(parseExpressionForContext("OptionalByRefCaller.CallSupplied()"))
	if err != nil {
		t.Fatalf("call qualified procedure with supplied ByRef: %v", err)
	}
	if got, convErr := supplied.Int64(); convErr != nil || got != 21 {
		t.Fatalf("supplied ByRef result = %v (%v), want 21", supplied, convErr)
	}
	counter, err = ctx.Evaluate(parseExpressionForContext("OptionalByRefCaller.ReadCounter()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := counter.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller counter after supplied ByRef = %v (%v), want 21", counter, convErr)
	}
}


func TestOptionalVariantPreservesMissingEmptyAndNothingKinds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("EchoOptional", ast.FunctionProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByVal, Optional: true, Type: variantType,
		}}, variantType, "If IsObject(value) Then\nSet EchoOptional = value\nElse\nEchoOptional = value\nEnd If"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		call string
		want runtime.Kind
	}{
		{name: "omitted", call: "EchoOptional()", want: runtime.MissingKind},
		{name: "explicit Empty", call: "EchoOptional(Empty)", want: runtime.EmptyKind},
		{name: "explicit Nothing", call: "EchoOptional(Nothing)", want: runtime.NothingKind},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.call))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.call, err)
			}
			if got := value.Kind(); got != tc.want {
				t.Fatalf("%s returned Variant kind %v, want %v", tc.call, got, tc.want)
			}
		})
	}
}


func TestIsMissingRecognizesOnlyOmittedOptionalVariant(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CheckMissing", ast.FunctionProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByVal, Optional: true, Type: variantType,
		}}, booleanType, "CheckMissing = IsMissing(value)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		call string
		want bool
	}{
		{name: "omitted Optional Variant", call: "CheckMissing()", want: true},
		{name: "explicit Empty", call: "CheckMissing(Empty)", want: false},
		{name: "explicit Nothing", call: "CheckMissing(Nothing)", want: false},
		{name: "explicit scalar", call: "CheckMissing(42)", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.call))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.call, err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %v (%v), want %v", tc.call, got, err, tc.want)
			}
		})
	}
}

func TestIsMissingRequiresExactlyOneArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, expression := range []string{"IsMissing()", "IsMissing(1, 2)"} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected arity error", expression)
		}
	}
}

func TestMissingPlaceholderEvaluatesOptionalDefaultInsteadOfForcingMissing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("OptionalPair", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("11"), Type: longType},
			{Name: "second", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("22"), Type: longType},
		}, longType, "OptionalPair = first + second"),
		procedure("OptionalVariantDefault", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("99"), Type: variantType},
		}, variantType, "OptionalVariantDefault = value"),
		procedure("OptionalVariantMissing", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Optional: true, Type: variantType},
		}, variantType, "OptionalVariantMissing = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("OptionalPair(, 7)"))
	if err != nil {
		t.Fatalf("evaluate omitted first optional parameter: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 18 {
		t.Fatalf("OptionalPair(, 7) = %v (%v), want 18 (11 + 7)", value, convErr)
	}

	value, err = ctx.Evaluate(parseExpressionForContext("OptionalVariantDefault()"))
	if err != nil {
		t.Fatalf("evaluate omitted Optional Variant with default: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 99 {
		t.Fatalf("OptionalVariantDefault() = %v (%v), want default 99", value, convErr)
	}

	value, err = ctx.Evaluate(parseExpressionForContext("OptionalVariantMissing(,)"))
	if err != nil {
		t.Fatalf("evaluate omitted Optional Variant without default: %v", err)
	}
	if got := value.Kind(); got != runtime.MissingKind {
		t.Fatalf("OptionalVariantMissing(,) kind = %v, want Missing", got)
	}
}

func TestNamedOmittedOptionalArgumentUsesDeclarationDefault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NamedOptionalPair", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("11"), Type: longType},
			{Name: "second", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("22"), Type: longType},
		}, longType, "NamedOptionalPair = first + second"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("NamedOptionalPair(first:=, second:=7)"))
	if err != nil {
		t.Fatalf("evaluate named omitted Optional argument: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 18 {
		t.Fatalf("NamedOptionalPair(first:=, second:=7) = %v (%v), want 18", value, convErr)
	}
}

func TestNamedOmittedOptionalDefaultBindsAfterExplicitArgumentEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextNamedValue", ast.FunctionProcedure, nil, longType,
			"sequence = sequence + 1\nNextNamedValue = sequence"),
		procedure("NamedDefaultOrder", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("11"), Type: longType},
			{Name: "second", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("22"), Type: longType},
		}, longType, "NamedDefaultOrder = first + second"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("NamedDefaultOrder(first:=, second:=NextNamedValue())"))
	if err != nil {
		t.Fatalf("evaluate named omission with explicit side effect: %v", err)
	}
	if got, convErr := runtime.Convert(value, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := got.Int64(); number != 12 {
		t.Fatalf("NamedDefaultOrder result = %v, want 12 (default 11 + explicit result 1)", value)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := sequence.Int64(); convErr != nil || got != 1 {
		t.Fatalf("explicit argument side effect = %v, %v; want 1", sequence, convErr)
	}
}


// A named omission follows the same local-default rule as an empty
// positional slot: an Optional ByRef parameter with a declared default has
// no caller storage to alias. Supplying the same parameter by name must,
// however, retain normal ByRef write-back.
func TestNamedOmittedOptionalByRefDefaultIsLocalAndNamedSupplyAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("IncrementOptionalNamed", ast.FunctionProcedure, []*ast.Parameter{{
			Name: "value", Type: longType, Passing: ast.ByRef,
			Optional: true, Default: parseExpressionForContext("5"),
		}}, longType, "value = value + 1\nIncrementOptionalNamed = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	omitted, err := ctx.Evaluate(parseExpressionForContext("IncrementOptionalNamed(value:=)"))
	if err != nil {
		t.Fatalf("call with named omitted Optional ByRef: %v", err)
	}
	if got, convErr := omitted.Int64(); convErr != nil || got != 6 {
		t.Fatalf("named omitted result = %v (%v), want local default incremented to 6", omitted, convErr)
	}
	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := counter.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller counter after named omission = %v (%v), want unchanged 20", counter, convErr)
	}

	supplied, err := ctx.Evaluate(parseExpressionForContext("IncrementOptionalNamed(value:=counter)"))
	if err != nil {
		t.Fatalf("call with named supplied Optional ByRef: %v", err)
	}
	if got, convErr := supplied.Int64(); convErr != nil || got != 21 {
		t.Fatalf("named supplied result = %v (%v), want 21", supplied, convErr)
	}
	counter, err = ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := counter.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller counter after named ByRef supply = %v (%v), want 21", counter, convErr)
	}
}
