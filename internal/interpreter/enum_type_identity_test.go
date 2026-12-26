package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCrossModulePrivateEnumByRefRejectsSameNamedForeignEnum(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "EnumCaller",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PrivateAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "current", Type: &ast.TypeReference{Name: "Mode"}}}},
		},
	}
	callee := &ast.Module{
		Name: "EnumCallee",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PrivateAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("AcceptMode", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Mode"}}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("EnumCaller", parseStatementsForContext("EnumCallee.AcceptMode(current)")); err == nil {
		t.Fatal("ByRef accepted a same-named Enum from a different Private declaration")
	}
}

func TestCrossModulePublicEnumByRefAcceptsSharedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	provider := &ast.Module{
		Name: "SharedEnumProvider",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "current", Type: &ast.TypeReference{Name: "Mode"}}}},
		},
	}
	consumer := &ast.Module{
		Name: "SharedEnumConsumer",
		Declarations: []ast.Declaration{
			procedure("SetMode", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Mode"}}}, nil,
				"value = 1"),
		},
	}
	if err := ctx.RegisterModule(provider); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("SharedEnumProvider", parseStatementsForContext("SharedEnumConsumer.SetMode(current)")); err != nil {
		t.Fatalf("ByRef should accept the shared Public Enum declaration: %v", err)
	}
	value, err := ctx.modules["sharedenumprovider"].variables.Get("current")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("current = %v, want 1", got)
	}
}


func TestByValEnumParameterAcceptsValueWithoutMatchingDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValEnumValues",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "plainNumber", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("CaptureMode", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Mode"}}}, nil,
				"result = value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("ByValEnumValues", parseStatementsForContext("plainNumber = 7: CaptureMode plainNumber")); err != nil {
		t.Fatalf("ByVal Enum parameter should accept a Long value: %v", err)
	}
	value, err := ctx.modules["byvalenumvalues"].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("result = %v, want 7", got)
	}
}

func TestByValEnumParameterCopiesEnumValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValEnumCopy",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "current", Type: &ast.TypeReference{Name: "Mode"}},
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("CaptureMode", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Mode"}}}, nil,
				"value = 9: result = value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("ByValEnumCopy", parseStatementsForContext("current = 1: CaptureMode current")); err != nil {
		t.Fatalf("ByVal Enum call: %v", err)
	}
	for name, want := range map[string]int64{"current": 1, "result": 9} {
		value, err := ctx.modules["byvalenumcopy"].variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v, want %d", name, got, want)
		}
	}
}


func TestEnumFunctionReturnCarriesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumFunctionReturn",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "current", Type: &ast.TypeReference{Name: "Mode"}},
				{Name: "copied", Type: &ast.TypeReference{Name: "Mode"}},
			}},
			procedure("GetMode", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Mode"}, "GetMode = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	returned, err := ctx.Evaluate(parseExpressionForContext("GetMode()"))
	if err != nil {
		t.Fatalf("GetMode(): %v", err)
	}
	name, identity, ok := returned.EnumType()
	if !ok || !strings.EqualFold(name, "Mode") || identity == "" {
		t.Fatalf("function result Enum metadata = %q, %q, %v", name, identity, ok)
	}
	if err := ctx.ExecuteModule("EnumFunctionReturn", parseStatementsForContext("current = GetMode(): copied = current")); err != nil {
		t.Fatalf("assign function result to Enum variables: %v", err)
	}
	for _, variableName := range []string{"current", "copied"} {
		cell, err := ctx.modules["enumfunctionreturn"].variables.findVariable(variableName)
		if err != nil {
			t.Fatal(err)
		}
		value, err := cell.currentValue()
		if err != nil {
			t.Fatal(err)
		}
		gotName, gotIdentity, tagged := value.EnumType()
		if !tagged || !strings.EqualFold(gotName, "Mode") || gotIdentity != identity {
			t.Fatalf("%s Enum metadata = %q, %q, %v; want identity %q", variableName, gotName, gotIdentity, tagged, identity)
		}
	}
}


func TestEnumArrayElementDefaultCarriesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumArrayIdentity",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "modes", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	cell, err := ctx.modules["enumarrayidentity"].variables.findVariable("modes")
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := cell.arrayElementDefault.EnumType()
	if !ok || !strings.EqualFold(name, "Mode") || identity == "" {
		t.Fatalf("Enum array element metadata = %q, %q, %v", name, identity, ok)
	}
	if value, err := cell.arrayElementDefault.Int64(); err != nil || value != 0 {
		t.Fatalf("Enum array default = %v, %v; want Long(0)", value, err)
	}
}


func TestEnumArrayElementAssignmentRetainsDestinationProjectIdentity(t *testing.T) {
	newContext := func(t *testing.T, projectIdentity string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(projectIdentity); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "EnumArray",
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "current", Type: &ast.TypeReference{Name: "Mode"}},
					{Name: "modes", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		if err := ctx.ExecuteModule("EnumArray", parseStatementsForContext("current = 1: ReDim modes(0 To 0): modes(0) = current")); err != nil {
			t.Fatal(err)
		}
		value, err := ctx.modules["enumarray"].variables.Get("current")
		if err != nil {
			t.Fatal(err)
		}
		return ctx, value
	}
	first, firstValue := newContext(t, "guid:{enum-project-a}")
	_, secondValue := newContext(t, "guid:{enum-project-b}")
	firstArray, err := first.modules["enumarray"].variables.findVariable("modes")
	if err != nil {
		t.Fatal(err)
	}
	// modes is a private module variable. Resolve its element while the
	// owning module is the active lexical scope, as module code would.
	previousVariables, previousModule := first.Variables, first.currentModule
	first.Variables, first.currentModule = first.modules["enumarray"].variables, first.modules["enumarray"]
	defer func() { first.Variables, first.currentModule = previousVariables, previousModule }()
	element, err := first.resolveLValue(parseExpressionForContext("modes(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if err := element.assignValue(secondValue, ast.LetAssignment); err != nil {
		t.Fatalf("assign foreign Enum value to Enum array element: %v", err)
	}
	stored, err := firstArray.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	actual, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	name, identity, ok := actual.EnumType()
	wantIdentity := first.projectIdentity + ".enumarray.mode"
	if !ok || !strings.EqualFold(name, "Mode") || identity != wantIdentity {
		t.Fatalf("array element Enum metadata = %q, %q, %v; want destination identity %q", name, identity, ok, wantIdentity)
	}
	firstName, firstIdentity, firstTagged := firstValue.EnumType()
	secondName, secondIdentity, secondTagged := secondValue.EnumType()
	if !firstTagged || !secondTagged || firstIdentity == secondIdentity || !strings.EqualFold(firstName, "Mode") || !strings.EqualFold(secondName, "Mode") {
		t.Fatalf("test values do not represent distinct project Enum declarations: first=%q/%q/%v second=%q/%q/%v", firstName, firstIdentity, firstTagged, secondName, secondIdentity, secondTagged)
	}
}

func TestEnumByRefRejectsPlainLongParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "EnumToLongCaller",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "current", Type: &ast.TypeReference{Name: "Mode"}}}},
		},
	}
	callee := &ast.Module{
		Name: "EnumToLongCallee",
		Declarations: []ast.Declaration{
			procedure("AcceptLong", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}}}, nil, "value = 99"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	err := ctx.ExecuteModule("EnumToLongCaller", parseStatementsForContext("current = 1: EnumToLongCallee.AcceptLong(current)"))
	if err == nil {
		t.Fatal("ByRef accepted an Enum variable for a plain Long parameter")
	}
	value, getErr := ctx.modules["enumtolongcaller"].variables.Get("current")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 1 {
		t.Fatalf("caller Enum = %v, %v; want unchanged 1", got, numberErr)
	}
}


func TestEnumArrayByRefRejectsPlainLongArrayParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "EnumArrayToLongCaller",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "modes", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}}},
		},
	}
	callee := &ast.Module{
		Name: "EnumArrayToLongCallee",
		Declarations: []ast.Declaration{
			procedure("AcceptLongArray", ast.SubProcedure,
				[]*ast.Parameter{{Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, IsArray: true}}, nil,
				"values(0) = 99"),
		},
	}
	if err := ctx.RegisterModule(caller); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(callee); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("EnumArrayToLongCaller", parseStatementsForContext("ReDim modes(0 To 0): modes(0) = 1")); err != nil {
		t.Fatal(err)
	}
	err := ctx.ExecuteModule("EnumArrayToLongCaller", parseStatementsForContext("EnumArrayToLongCallee.AcceptLongArray modes"))
	if err == nil {
		t.Fatal("ByRef accepted an Enum array for a plain Long array parameter")
	}
	cell, findErr := ctx.modules["enumarraytolongcaller"].variables.findVariable("modes")
	if findErr != nil {
		t.Fatal(findErr)
	}
	array, valueErr := cell.currentValue()
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	value, valueErr := array.ArrayAt([]int64{0})
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 1 {
		t.Fatalf("caller Enum array element = %v, %v; want unchanged 1", got, numberErr)
	}
}


func TestEnumArrayIdentitySurvivesThreeProcedureByRefForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	caller := &ast.Module{
		Name: "EnumForwardCaller",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "modes", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}}},
		},
	}
	middle := &ast.Module{
		Name: "EnumForwardMiddle",
		Declarations: []ast.Declaration{
			procedure("ForwardEnumArray", ast.SubProcedure,
				[]*ast.Parameter{{Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}},
				nil, "EnumForwardRelay.ForwardAgain values"),
		},
	}
	relay := &ast.Module{
		Name: "EnumForwardRelay",
		Declarations: []ast.Declaration{
			procedure("ForwardAgain", ast.SubProcedure,
				[]*ast.Parameter{{Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}},
				nil, "EnumForwardSink.AcceptLongArray values"),
		},
	}
	sink := &ast.Module{
		Name: "EnumForwardSink",
		Declarations: []ast.Declaration{
			procedure("AcceptLongArray", ast.SubProcedure,
				[]*ast.Parameter{{Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, IsArray: true}},
				nil, "values(0) = 99"),
		},
	}
	for _, module := range []*ast.Module{caller, middle, relay, sink} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register %s: %v", module.Name, err)
		}
	}
	if err := ctx.ExecuteModule(caller.Name, parseStatementsForContext("ReDim modes(0 To 0): modes(0) = 1")); err != nil {
		t.Fatal(err)
	}
	err := ctx.ExecuteModule(caller.Name, parseStatementsForContext("EnumForwardMiddle.ForwardEnumArray modes"))
	if err == nil {
		t.Fatal("Enum array identity was lost while forwarding ByRef through three procedure frames")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "enum") {
		t.Fatalf("forwarding failed for an unrelated reason: %v", err)
	}
	cell, findErr := ctx.modules["enumforwardcaller"].variables.findVariable("modes")
	if findErr != nil {
		t.Fatal(findErr)
	}
	array, valueErr := cell.currentValue()
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	value, valueErr := array.ArrayAt([]int64{0})
	if valueErr != nil {
		t.Fatal(valueErr)
	}
	if got, numberErr := value.Int64(); numberErr != nil || got != 1 {
		t.Fatalf("caller Enum array element = %v, %v; want unchanged 1", got, numberErr)
	}
}
