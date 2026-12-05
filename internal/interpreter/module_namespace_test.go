package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestQualifiedModuleProceduresAndAmbiguousUnqualifiedCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{
		Name: "FirstModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 11"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "PrivateValue", Access: ast.PrivateAccess,
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("PrivateValue = 7"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadPrivate",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("ReadPrivate = PrivateValue()"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadFirstValue",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("ReadFirstValue = Value()"),
			},
		},
	}
	second := &ast.Module{
		Name: "SecondModule",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 22"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "CallPrivate",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("CallPrivate = FirstModule.PrivateValue()"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadSecondValue",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("ReadSecondValue = Value()"),
			},
		},
	}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatal(err)
	}
	firstValue, err := ctx.Evaluate(parseExpressionForContext("FirstModule.Value()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := firstValue.Int64(); number != 11 {
		t.Fatalf("FirstModule.Value = %v, want 11", firstValue)
	}
	secondValue, err := ctx.Evaluate(parseExpressionForContext("SecondModule.Value()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := secondValue.Int64(); number != 22 {
		t.Fatalf("SecondModule.Value = %v, want 22", secondValue)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Value()")); !errors.Is(err, ErrAmbiguousProcedure) {
		t.Fatalf("unqualified duplicate procedure error = %v, want ErrAmbiguousProcedure", err)
	}
	firstLocal, err := ctx.Evaluate(parseExpressionForContext("FirstModule.ReadFirstValue()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := firstLocal.Int64(); number != 11 {
		t.Fatalf("FirstModule local unqualified Value = %v, want 11", firstLocal)
	}
	secondLocal, err := ctx.Evaluate(parseExpressionForContext("SecondModule.ReadSecondValue()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := secondLocal.Int64(); number != 22 {
		t.Fatalf("SecondModule local unqualified Value = %v, want 22", secondLocal)
	}
	privateValue, err := ctx.Evaluate(parseExpressionForContext("FirstModule.ReadPrivate()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := privateValue.Int64(); number != 7 {
		t.Fatalf("same-module Private call = %v, want 7", privateValue)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("SecondModule.CallPrivate()")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("cross-module Private call error = %v, want ErrMemberNotAccessible", err)
	}
}

func TestClassMemberRemainsCallableWhenModuleProcedureNameIsAmbiguous(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, item := range []*ast.Module{
		{
			Name: "ValueModuleA",
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "Value", ReturnType: &ast.TypeReference{Name: "Long"}, Body: parseStatementsForContext("Value = 1")},
			},
		},
		{
			Name: "ValueModuleB",
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "Value", ReturnType: &ast.TypeReference{Name: "Long"}, Body: parseStatementsForContext("Value = 2")},
			},
		},
	} {
		if err := ctx.RegisterModule(item); err != nil {
			t.Fatal(err)
		}
	}
	classModule := &ast.Module{
		Name: "ValueClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 9"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ValueClass"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("item.Value()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := result.Int64(); number != 9 {
		t.Fatalf("class member Value = %v, want 9", result)
	}
}

func TestQualifiedModulePublicMembersAndArrays(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "QualifiedData",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "Counter", Type: longType},
					{Name: "Items", Type: longType, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}}},
				},
			},
			&ast.VariableDeclaration{
				Access:    ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Secret", Type: longType}},
			},
			&ast.ConstantDeclaration{
				Access: ast.PublicAccess,
				Name:   "Limit",
				Type:   longType,
				Value:  parseExpressionForContext("99"),
			},
			&ast.ConstantDeclaration{
				Access: ast.PrivateAccess,
				Name:   "PrivateLimit",
				Type:   longType,
				Value:  parseExpressionForContext("17"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadSecret",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadSecret = Secret + PrivateLimit"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "ChangeSecret",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("Secret = value"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"QualifiedData.Counter = 8\n" +
			"QualifiedData.Items(1) = 12\n" +
			"QualifiedData.Items(2) = 14",
	)); err != nil {
		t.Fatal(err)
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("QualifiedData.Counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := counter.Int64(); number != 8 {
		t.Fatalf("qualified module variable = %v, want 8", counter)
	}
	limit, err := ctx.Evaluate(parseExpressionForContext("QualifiedData.Limit"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := limit.Int64(); number != 99 {
		t.Fatalf("qualified module constant = %v, want 99", limit)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("QualifiedData.Items(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := item.Int64(); number != 14 {
		t.Fatalf("qualified module array value = %v, want 14", item)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("QualifiedData.Secret")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("Private module variable read error = %v, want ErrMemberNotAccessible", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("QualifiedData.PrivateLimit")); !errors.Is(err, ErrMemberNotAccessible) {
		t.Fatalf("Private module constant read error = %v, want ErrMemberNotAccessible", err)
	}
	if err := ctx.ExecuteModule("QualifiedData", parseStatementsForContext("QualifiedData.Secret = 5")); err != nil {
		t.Fatalf("module must be able to access its Private member: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("QualifiedData.ReadSecret()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := result.Int64(); number != 22 {
		t.Fatalf("module Private member result = %v, want 22", result)
	}
}

func TestQualifiedModulePublicVariableCanBePassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RefData",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access:    ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{Name: "Counter", Type: longType}},
			},
		},
	}
	service := &ast.Module{
		Name: "RefService",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "Increment",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByRef}},
				Body:       parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("RefService.Increment RefData.Counter")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("RefData.Counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 1 {
		t.Fatalf("ByRef qualified module member = %v, want 1", value)
	}
}

func TestPublicModuleVariablesResolveUnqualifiedAcrossModules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	data := &ast.Module{
		Name: "GlobalData",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "GlobalCounter", Type: longType},
				},
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadGlobalCounter",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadGlobalCounter = GlobalCounter"),
			},
		},
	}
	service := &ast.Module{
		Name: "GlobalService",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "IncrementGlobal",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByRef}},
				Body:       parseStatementsForContext("value = value + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadGlobalFromService",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadGlobalFromService = GlobalCounter"),
			},
		},
	}
	if err := ctx.RegisterModule(data); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("GlobalService", parseStatementsForContext("GlobalCounter = 4")); err != nil {
		t.Fatal(err)
	}
	read, err := ctx.Evaluate(parseExpressionForContext("GlobalService.ReadGlobalFromService()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := read.Int64(); number != 4 {
		t.Fatalf("unqualified Public module read = %v, want 4", read)
	}
	if err := ctx.Execute(parseStatementsForContext("GlobalService.IncrementGlobal GlobalCounter")); err != nil {
		t.Fatal(err)
	}
	read, err = ctx.Evaluate(parseExpressionForContext("GlobalData.ReadGlobalCounter()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := read.Int64(); number != 5 {
		t.Fatalf("ByRef global module variable = %v, want 5", read)
	}
}

func TestUnqualifiedDuplicatePublicModuleVariablesAreAmbiguous(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, module := range []*ast.Module{
		{
			Name: "GlobalOne",
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "SharedValue", Type: &ast.TypeReference{Name: "Long"}}}},
			},
		},
		{
			Name: "GlobalTwo",
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "SharedValue", Type: &ast.TypeReference{Name: "Long"}}}},
			},
		},
	} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ctx.Resolve("SharedValue"); !errors.Is(err, ErrAmbiguousIdentifier) {
		t.Fatalf("duplicate Public module variable error = %v, want ErrAmbiguousIdentifier", err)
	}
	if err := ctx.assign("SharedValue", runtime.Long(1), ast.LetAssignment); !errors.Is(err, ErrAmbiguousIdentifier) {
		t.Fatalf("duplicate Public module assignment error = %v, want ErrAmbiguousIdentifier", err)
	}
}

func TestPublicModuleDynamicArrayWorksAcrossModuleExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	data := &ast.Module{
		Name: "SharedArrayData",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "SharedValues", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
		},
	}
	service := &ast.Module{
		Name: "SharedArrayService",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Setup",
				Body: parseStatementsForContext(
					"ReDim SharedValues(1 To 2)\n" +
						"SharedValues(1) = 4\n" +
						"Increment SharedValues(1)",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("value = value + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadFirst",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("ReadFirst = SharedValues(1)"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Reset",
				Body: parseStatementsForContext(
					"Erase SharedValues\n" +
						"ReDim SharedValues(0 To 1)\n" +
						"SharedValues(1) = 9",
				),
			},
		},
	}
	if err := ctx.RegisterModule(data); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(service); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("SharedArrayService.Setup()")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("SharedArrayService.ReadFirst()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 5 {
		t.Fatalf("cross-module Public array element after ByRef = %v, want 5", value)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("SharedArrayService.Reset()")); err != nil {
		t.Fatal(err)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("SharedArrayService.ReadFirst()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 9 {
		t.Fatalf("cross-module Public array element after Erase/ReDim = %v, want 9", value)
	}
}


func TestOptionCompareIsIsolatedAcrossNestedModuleCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Compare: semantic.CompareBinary})
	booleanType := &ast.TypeReference{Name: "Boolean"}
	makeOptions := func(mode string) []*ast.OptionStatement {
		return []*ast.OptionStatement{{Name: "Compare", Value: parseExpressionForContext(mode)}}
	}
	textModule := &ast.Module{
		Name:    "TextCompareModule",
		Kind:    ast.StandardModule,
		Options: makeOptions("Text"),
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "LocalTextEqual", ReturnType: booleanType,
				Body: parseStatementsForContext(`LocalTextEqual = ("Alpha" = "alpha")`),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "CallBinaryModule", ReturnType: booleanType,
				Body: parseStatementsForContext(`CallBinaryModule = BinaryCompareModule.LocalBinaryEqual()`),
			},
		},
	}
	binaryModule := &ast.Module{
		Name:    "BinaryCompareModule",
		Kind:    ast.StandardModule,
		Options: makeOptions("Binary"),
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "LocalBinaryEqual", ReturnType: booleanType,
				Body: parseStatementsForContext(`LocalBinaryEqual = ("Alpha" = "alpha")`),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "CallTextModule", ReturnType: booleanType,
				Body: parseStatementsForContext(`CallTextModule = TextCompareModule.LocalTextEqual()`),
			},
		},
	}
	for _, module := range []*ast.Module{textModule, binaryModule} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register %s: %v", module.Name, err)
		}
	}
	assertBoolean := func(expression string, want bool) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		actual, err := value.Bool()
		if err != nil || actual != want {
			t.Fatalf("%s = %v, %v; want %v", expression, actual, err, want)
		}
	}
	// Each procedure must use its declaring module's comparison mode.
	assertBoolean("TextCompareModule.LocalTextEqual()", true)
	assertBoolean("BinaryCompareModule.LocalBinaryEqual()", false)
	// Nested calls must not overwrite the caller's comparison mode.
	assertBoolean("TextCompareModule.CallBinaryModule()", false)
	assertBoolean("BinaryCompareModule.CallTextModule()", true)
	// Root evaluation must retain the context's original Binary mode.
	value, err := ctx.Evaluate(parseExpressionForContext(`"Alpha" = "alpha"`))
	if err != nil {
		t.Fatal(err)
	}
	if equal, _ := value.Bool(); equal {
		t.Fatal("project-root comparison inherited a module's Text mode")
	}
}
