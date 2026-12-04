package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type udtByValHostCounter struct {
	calls int
}

func (c *udtByValHostCounter) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Increment") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	if len(arguments) != 0 {
		return runtime.Variant{}, ErrUnsupportedArgument
	}
	c.calls++
	return runtime.Long(int32(c.calls)), nil
}

func TestByValVariantUDTClonesValuesButPreservesHostObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.UserDefinedValue("Payload", map[string]runtime.Variant{
		"Count": runtime.Long(3),
		"Ref":   runtime.ObjectValue(counter),
	})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatal(err)
	}

	module := &ast.Module{
		Name: "UDTByValObjectIdentity",
		Declarations: []ast.Declaration{
			procedure("TouchPayload", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "item.Count = item.Count + 1: item.Ref.Increment"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("TouchPayload(payload)")},
	}); err != nil {
		t.Fatalf("call ByVal Variant with UDT payload: %v", err)
	}

	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 3 {
		t.Fatalf("caller payload.Count = %d, want 3 (ByVal value copy)", n)
	}
	ref, err := got.Field("Ref")
	if err != nil {
		t.Fatal(err)
	}
	object, err := ref.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("caller UDT field no longer references the original host object")
	}
	if counter.calls != 1 {
		t.Fatalf("host object Increment calls = %d, want 1 (reference identity preserved)", counter.calls)
	}
}


func TestByValVariantUDTPreservesAliasedHostObjectFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	payload := runtime.UserDefinedValue("Payload", map[string]runtime.Variant{
		"Left":  runtime.ObjectValue(counter),
		"Right": runtime.ObjectValue(counter),
		"Count": runtime.Long(4),
	})
	if err := ctx.DeclareVariable("payload", payload); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "UDTByValAliasedHostObjects",
		Declarations: []ast.Declaration{
			procedure("TouchAliasedPayload", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "item.Left.Increment: item.Right.Increment: item.Count = 100"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("TouchAliasedPayload(payload)")},
	}); err != nil {
		t.Fatalf("call ByVal Variant with aliased host object fields: %v", err)
	}

	got, err := ctx.Variables.Get("payload")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"Left", "Right"} {
		value, fieldErr := got.Field(field)
		if fieldErr != nil {
			t.Fatalf("read caller field %s: %v", field, fieldErr)
		}
		object, objectErr := value.Object()
		if objectErr != nil {
			t.Fatalf("read caller object %s: %v", field, objectErr)
		}
		if object != counter {
			t.Fatalf("caller field %s lost original host object identity", field)
		}
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 4 {
		t.Fatalf("caller payload.Count = %d, want 4 (ByVal UDT value must be isolated)", n)
	}
	if counter.calls != 2 {
		t.Fatalf("shared host object Increment calls = %d, want 2 (alias identity must be preserved)", counter.calls)
	}
}

func TestByValVariantArrayIsolatedFromCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	values := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Long(10), runtime.Long(20)}, 0)
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByValVariantArrayIsolation",
		Declarations: []ast.Declaration{
			procedure("ChangeArray", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "items(0) = 99: items(1) = 88"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("ChangeArray(values)")},
	}); err != nil {
		t.Fatalf("call ByVal Variant array parameter: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{0: 10, 1: 20} {
		value, err := got.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		number, err := value.Int64()
		if err != nil || number != want {
			t.Fatalf("caller values(%d) = %d, %v; want %d (ByVal isolation)", index, number, err, want)
		}
	}
}


func TestByValVariantArrayDeepCopiesNestedUDTAndPreservesHostObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	counter := &udtByValHostCounter{}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(7),
		"Ref":   runtime.ObjectValue(counter),
	})
	values := runtime.ArrayWithLowerBound([]runtime.Variant{record}, 0)
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByValVariantArrayNestedUDT",
		Declarations: []ast.Declaration{
			procedure("ChangeNestedRecord", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
				}}, nil, "items(0).Count = 99: items(0).Ref.Increment"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("ChangeNestedRecord(values)")},
	}); err != nil {
		t.Fatalf("call ByVal Variant array with nested UDT: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	callerRecord, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := callerRecord.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, numberErr := count.Int64(); numberErr != nil || n != 7 {
		t.Fatalf("caller values(0).Count = %v, %v; want 7 (nested UDT value isolation)", count, numberErr)
	}
	ref, err := callerRecord.Field("Ref")
	if err != nil {
		t.Fatal(err)
	}
	object, err := ref.Object()
	if err != nil {
		t.Fatal(err)
	}
	if object != counter {
		t.Fatal("nested UDT copy changed the host object reference identity")
	}
	if counter.calls != 1 {
		t.Fatalf("nested UDT host object calls = %d, want 1", counter.calls)
	}
}


func TestByRefVariantArrayForwardsNestedUDTMutationAcrossProcedureFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	values := runtime.Array([]runtime.Variant{
		runtime.UserDefinedValue("Record", map[string]runtime.Variant{
			"Count": runtime.Long(5),
		}),
	})
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	variantByRef := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Passing: ast.ByRef,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		}
	}
	module := &ast.Module{
		Name: "ByRefVariantArrayNestedUDTForwarding",
		Declarations: []ast.Declaration{
			procedure("MutateNestedRecord", ast.SubProcedure,
				[]*ast.Parameter{variantByRef("items")}, nil,
				"items(0).Count = items(0).Count + 10"),
			procedure("ForwardNestedRecord", ast.SubProcedure,
				[]*ast.Parameter{variantByRef("items")}, nil,
				"MutateNestedRecord items"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("ForwardNestedRecord(values)")},
	}); err != nil {
		t.Fatalf("forward ByRef Variant array through two procedure frames: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	record, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := count.Int64(); numberErr != nil || number != 15 {
		t.Fatalf("caller values(0).Count = %v, %v; want 15 after nested ByRef forwarding", count, numberErr)
	}
}


func TestByRefUDTFieldInsideVariantArrayElementWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	values := runtime.Array([]runtime.Variant{
		runtime.UserDefinedValue("Record", map[string]runtime.Variant{
			"Count": runtime.Long(12),
		}),
	})
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByRefUDTFieldInsideVariantArray",
		Declarations: []ast.Declaration{
			procedure("IncrementField", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "value", Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Long"},
				}}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute([]ast.Statement{
		&ast.ExpressionStatement{Expression: parseExpressionForContext("IncrementField values(0).Count")},
	}); err != nil {
		t.Fatalf("pass nested UDT field as ByRef argument: %v", err)
	}
	got, err := ctx.Variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	record, err := got.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := count.Int64(); numberErr != nil || number != 13 {
		t.Fatalf("caller values(0).Count = %v, %v; want 13 after ByRef field write-back", count, numberErr)
	}
}
