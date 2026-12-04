package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCrossModulePrivateUDTByValAndByRefParametersRejectSameNamedForeignType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{
		Name: "CallerModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
		},
	}
	second := &ast.Module{
		Name: "CalleeModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("AcceptByVal", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("Record")}}, nil, ""),
			procedure("AcceptByRef", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("Record")}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatal(err)
	}

	for _, call := range []string{"CalleeModule.AcceptByVal(item)", "CalleeModule.AcceptByRef(item)"} {
		if err := ctx.ExecuteModule("CallerModule", parseStatementsForContext(call)); err == nil {
			t.Errorf("%s accepted a same-named UDT from a different Private declaration", call)
		}
	}
}

func TestCrossModulePrivateUDTFunctionReturnCannotAssignToSameNamedCallerType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "ReturnCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "target", Type: udtType("Record")}}},
		},
	}
	callee := &ast.Module{
		Name: "ReturnCallee",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Label", "String")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: udtType("Record")}}},
			procedure("BuildRecord", ast.FunctionProcedure, nil, udtType("Record"), "BuildRecord = source"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("ReturnCaller", parseStatementsForContext("target = ReturnCallee.BuildRecord()")); err == nil {
		t.Fatal("same-named Private UDT Function result must not assign across module declarations")
	}
}

func TestCrossModulePublicUDTByValParameterAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "PublicByValTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("SharedRecord")}}},
		},
	}
	consumer := &ast.Module{
		Name: "PublicByValConsumer",
		Declarations: []ast.Declaration{
			procedure("IncrementCopy", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("SharedRecord")}}, nil,
				"value.Value = value.Value + 1"),
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("PublicByValTypes", parseStatementsForContext("item.Value = 8: PublicByValConsumer.IncrementCopy(item)")); err != nil {
		t.Fatalf("Public UDT ByVal call should share declaration identity: %v", err)
	}
	item, err := ctx.modules["publicbyvaltypes"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	value, err := item.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 8 {
		t.Fatalf("ByVal mutation leaked into caller: item.Value = %d, want 8", got)
	}
}

func TestCrossModulePublicUDTByRefParameterAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "PublicTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("SharedRecord")}}},
		},
	}
	consumer := &ast.Module{
		Name: "Consumer",
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("SharedRecord")}}, nil,
				"value.Value = value.Value + 1"),
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("PublicTypes", parseStatementsForContext("item.Value = 4: Consumer.Increment(item)")); err != nil {
		t.Fatalf("Public UDT ByRef call should share declaration identity: %v", err)
	}
	item, err := ctx.modules["publictypes"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	value, err := item.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 5 {
		t.Fatalf("item.Value = %d, want 5", got)
	}
}

func TestCrossModulePrivateUDTVariantFunctionReturnCannotAssignToSameNamedCallerType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "VariantReturnCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: udtType("Record"),
			}}},
		},
	}
	callee := &ast.Module{
		Name: "VariantReturnCallee",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{
				udtField("Label", "String"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("Record"),
			}}},
			procedure("BuildVariantRecord", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildVariantRecord = source"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"target = VariantReturnCallee.BuildVariantRecord()",
	))
	if err == nil {
		t.Fatal("Variant Function result containing a foreign same-named Private UDT must not assign to caller's UDT")
	}
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assignment error = %v, want ErrUDTTypeMismatch", err)
	}
}


// A Variant result may carry an array whose elements are UDT values. The
// Variant return type must not erase the element declaration identity before
// the receiving module applies its own strongly typed array constraint.
func TestCrossModulePrivateUDTVariantArrayFunctionReturnRejectsSameNamedForeignElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "VariantArrayCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	callee := &ast.Module{
		Name: "VariantArrayCallee",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Label", "String")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("Record"), IsArray: true,
			}}},
			procedure("BuildRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildRecords = source"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatalf("register callee: %v", err)
	}
	if err := ctx.ExecuteModule(callee.Name, parseStatementsForContext(
		"ReDim source(0 To 0)\nsource(0).Label = \"foreign\"",
	)); err != nil {
		t.Fatalf("initialize callee array: %v", err)
	}

	if err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"ReDim target(5 To 5)\ntarget(5).Value = 17",
	)); err != nil {
		t.Fatalf("initialize destination array: %v", err)
	}
	err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"target = VariantArrayCallee.BuildRecords()",
	))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign Variant-returned foreign UDT array = %v, want ErrUDTTypeMismatch", err)
	}
	targetCell, err := ctx.modules[normalizeIdentifier(caller.Name)].variables.findVariable("target")
	if err != nil {
		t.Fatal(err)
	}
	target, err := targetCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if target.Kind() != runtime.ArrayKind || !target.IsArrayAllocated() {
		t.Fatalf("failed foreign-array assignment changed destination allocation: kind=%s allocated=%v", target.Kind(), target.IsArrayAllocated())
	}
	preserved, err := target.ArrayAt([]int64{5})
	if err != nil {
		t.Fatalf("destination array lost original bounds: %v", err)
	}
	preservedValue, err := preserved.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := preservedValue.Int64(); got != 17 {
		t.Fatalf("failed foreign-array assignment changed destination element: got %d, want 17", got)
	}
}


// Property Get must preserve the declaration identity of UDT array elements
// even when the property itself is declared As Variant.
func TestCrossModulePrivateUDTVariantPropertyGetArrayRejectsSameNamedForeignElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "VariantPropertyArrayCaller",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "target", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	source := &ast.Module{
		Name: "VariantPropertyArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record", Access: ast.PrivateAccess,
				Fields: []*ast.VariableDeclarator{udtField("Label", "String")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	provider := &ast.Module{
		Name: "VariantPropertyArrayProvider",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mRecords", Type: &ast.TypeReference{Name: "Variant"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Items",
				ReturnType: &ast.TypeReference{Name: "Variant"},
				Body: parseStatementsForContext("Items = mRecords"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: &ast.TypeReference{Name: "Variant"}, Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("mRecords = newItems"),
			},
		},
	}
	for _, module := range []*ast.Module{caller, source} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module %s: %v", module.Name, err)
		}
	}
	if err := ctx.RegisterClassModule(provider); err != nil {
		t.Fatalf("register Property Get provider: %v", err)
	}
	if err := ctx.ExecuteModule(source.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\nrecords(0).Label = \"foreign\"",
	)); err != nil {
		t.Fatalf("initialize source UDT array: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New VariantPropertyArrayProvider"))
	if err != nil {
		t.Fatalf("create property provider: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare property provider: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = records")); err != nil {
		t.Fatalf("store source array in Variant property: %v", err)
	}

	if err := ctx.ExecuteModule(caller.Name, parseStatementsForContext(
		"ReDim target(7 To 7)\ntarget(7).Value = 23",
	)); err != nil {
		t.Fatalf("initialize Property Get destination array: %v", err)
	}
	err = ctx.ExecuteModule(caller.Name, parseStatementsForContext("target = holder.Items"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign Variant Property Get foreign UDT array = %v, want ErrUDTTypeMismatch", err)
	}
	targetCell, err := ctx.modules[normalizeIdentifier(caller.Name)].variables.findVariable("target")
	if err != nil {
		t.Fatal(err)
	}
	target, err := targetCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if target.Kind() != runtime.ArrayKind || !target.IsArrayAllocated() {
		t.Fatalf("failed Property Get assignment changed destination allocation: kind=%s allocated=%v", target.Kind(), target.IsArrayAllocated())
	}
	preserved, err := target.ArrayAt([]int64{7})
	if err != nil {
		t.Fatalf("Property Get assignment changed destination bounds: %v", err)
	}
	preservedValue, err := preserved.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := preservedValue.Int64(); got != 23 {
		t.Fatalf("failed Property Get assignment changed destination element: got %d, want 23", got)
	}
}


// A Variant return must not reject an array when both modules resolve the
// element type to the same public UDT declaration.
func TestCrossModulePublicUDTVariantArrayFunctionReturnAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "SharedVariantArrayProvider",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "SharedRecord", Access: ast.PublicAccess,
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: udtType("SharedRecord"), IsArray: true},
			}},
			procedure("BuildSharedRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"}, "BuildSharedRecords = source"),
		},
	}
	consumer := &ast.Module{
		Name: "SharedVariantArrayConsumer",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "target", Type: udtType("SharedRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatalf("register provider: %v", err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatalf("register consumer: %v", err)
	}
	if err := ctx.ExecuteModule(provider.Name, parseStatementsForContext(
		"ReDim source(2 To 2)\nsource(2).Value = 42",
	)); err != nil {
		t.Fatalf("initialize shared UDT array: %v", err)
	}
	if err := ctx.ExecuteModule(consumer.Name, parseStatementsForContext(
		"target = SharedVariantArrayProvider.BuildSharedRecords()",
	)); err != nil {
		t.Fatalf("assign shared public UDT array through Variant return: %v", err)
	}
	target, err := ctx.modules[normalizeIdentifier(consumer.Name)].variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	if !target.IsArrayAllocated() {
		t.Fatal("target array should be allocated after successful assignment")
	}
	value, err := target.ArrayAt([]int64{2})
	if err != nil {
		t.Fatalf("read copied element at preserved lower bound: %v", err)
	}
	field, err := value.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := field.Int64(); got != 42 {
		t.Fatalf("copied Value = %d, want 42", got)
	}
}
