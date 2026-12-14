package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestByRefUDTParameterMutatesCallerValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Name", Type: &ast.TypeReference{Name: "String"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("UpdateRecord", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "item", Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}}, nil, "item.Count = item.Count + 1: item.Name = \"updated\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("UDTByRef", parseStatementsForContext(`
record.Count = 4
record.Name = "before"
UpdateRecord(record)
`)); err != nil {
		t.Fatalf("call ByRef UDT procedure: %v", err)
	}

	got, err := ctx.modules[normalizeIdentifier("UDTByRef")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 5 {
		t.Fatalf("record.Count = %d, want 5", n)
	}
	name, err := got.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := name.Text(); value != "updated" {
		t.Fatalf("record.Name = %q, want updated", value)
	}
}

func TestByRefUDTParameterCanBeForwardedAcrossCallFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardUDTByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("Increment", ast.SubProcedure,
				[]*ast.Parameter{{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "target.Count = target.Count + 1"),
			procedure("Forward", ast.SubProcedure,
				[]*ast.Parameter{{Name: "source", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "Increment(source)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("ForwardUDTByRef", parseStatementsForContext(`
record.Count = 10
Forward(record)
`)); err != nil {
		t.Fatalf("forward ByRef UDT parameter: %v", err)
	}

	got, err := ctx.modules[normalizeIdentifier("ForwardUDTByRef")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := got.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := count.Int64(); n != 11 {
		t.Fatalf("record.Count = %d, want 11", n)
	}
}

func TestHostInjectedUDTValueDoesNotImplyVBADeclaredUDTType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(1)})
	if err := ctx.DeclareVariable("record", value); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "HostInjectedUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name:   "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Count", Type: &ast.TypeReference{Name: "Long"}}},
			},
			procedure("Touch", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}}},
				nil, "item.Count = item.Count + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Touch(record)")); err == nil {
		t.Fatal("host-injected value without VBA declaration metadata must not satisfy a typed ByRef UDT parameter")
	}
}


func TestByRefUDTArrayParameterMutatesCallerElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}},
			}}},
			procedure("IncrementRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "items(1).Count = items(1).Count + 10: items(2).Count = items(2).Count + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayByRef", parseStatementsForContext(`
records(1).Count = 3
records(2).Count = 7
IncrementRecords records
`)); err != nil {
		t.Fatalf("call ByRef UDT array procedure: %v", err)
	}
	records, err := ctx.modules[normalizeIdentifier("UDTArrayByRef")].variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{1: 13, 2: 27} {
		item, err := records.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		count, err := item.Field("Count")
		if err != nil {
			t.Fatal(err)
		}
		got, err := count.Int64()
		if err != nil || got != want {
			t.Fatalf("records(%d).Count = %d, %v; want %d", index, got, err, want)
		}
	}
}

func TestByRefUDTArrayParameterRejectsDifferentElementType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayTypeMismatch",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "RecordA", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.UserTypeDeclaration{Name: "RecordB", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "RecordB"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("1")}},
			}}},
			procedure("ConsumeRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "RecordA"}, IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "items(0).Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	err := ctx.ExecuteModule("UDTArrayTypeMismatch", parseStatementsForContext("ConsumeRecords(records)"))
	if err == nil {
		t.Fatal("expected ByRef UDT array element type mismatch")
	}
}


func TestByRefUDTArrayParameterRejectsUnallocatedForeignProjectArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayProjectBoundary",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}},
			},
			procedure("ConsumeRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"},
					IsArray: true, Dimensions: []*ast.ArrayBound{{}},
				}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	foreignRecord := runtime.UserDefinedValueWithIdentity(
		"Record", "another-project.record",
		map[string]runtime.Variant{"Value": runtime.Long(0)},
	)
	foreignArray := runtime.UnallocatedArrayWithDefault(foreignRecord)
	if err := ctx.DeclareVariable("foreignItems", foreignArray); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext("ConsumeRecords(foreignItems)"))
	if err == nil {
		t.Fatal("expected unallocated foreign-project UDT array to be rejected by typed ByRef parameter")
	}
}


func TestByValUDTParameterRejectsForeignNestedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValNestedIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			procedure("Consume", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("OuterRecord"),
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	var consume *ast.ProcedureDeclaration
	for _, declaration := range module.Declarations {
		if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "Consume" {
			consume = candidate
			break
		}
	}
	if consume == nil {
		t.Fatal("Consume procedure not registered")
	}
	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(7)},
	)
	outer := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	_, err := ctx.invokeProcedureDeclaration(consume, state, []procedureArgument{{value: outer}})
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("ByVal nested foreign UDT argument error = %v, want ErrUDTTypeMismatch", err)
	}
}

func TestByRefUDTParameterRejectsForeignNestedDeclaration(t *testing.T) {
	for _, forcedByVal := range []bool{false, true} {
		name := "ByRef alias"
		if forcedByVal {
			name = "parenthesized ByRef argument"
		}
		t.Run(name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "ByRefNestedIdentity",
				Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
						udtField("Value", "Long"),
					}},
					&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
						{Name: "Inner", Type: udtType("InnerRecord")},
					}},
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
						Name: "item", Type: udtType("OuterRecord"),
					}}},
					procedure("Consume", ast.SubProcedure, []*ast.Parameter{{
						Name: "target", Passing: ast.ByRef, Type: udtType("OuterRecord"),
					}}, nil, ""),
				},
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			state := ctx.modules[normalizeIdentifier(module.Name)]
			var consume *ast.ProcedureDeclaration
			for _, declaration := range module.Declarations {
				if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "Consume" {
					consume = candidate
					break
				}
			}
			if consume == nil {
				t.Fatal("Consume procedure not registered")
			}

			foreignInner := runtime.UserDefinedValueWithIdentity(
				"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
				map[string]runtime.Variant{"Value": runtime.Long(7)},
			)
			outer := runtime.UserDefinedValueWithIdentity(
				"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
				map[string]runtime.Variant{"Inner": foreignInner},
			)

			var argument procedureArgument
			if forcedByVal {
				argument = procedureArgument{value: outer, forcedByVal: true}
			} else {
				cell, err := state.variables.findVariable("item")
				if err != nil {
					t.Fatalf("find declared UDT cell: %v", err)
				}
				// Simulate a corrupted/foreign value entering through an unsafe host
				// boundary while preserving the caller cell's declared outer identity.
				cell.value = outer
				argument = procedureArgument{cell: cell, value: outer}
			}

			_, err := ctx.invokeProcedureDeclaration(consume, state, []procedureArgument{argument})
			if !errors.Is(err, ErrUDTTypeMismatch) {
				t.Fatalf("nested foreign UDT argument error = %v, want ErrUDTTypeMismatch", err)
			}
		})
	}
}

func TestUDTArrayElementAssignmentRejectsForeignNestedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayNestedIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("OuterRecord"), IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(7)},
	)
	outer := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	state := ctx.modules[normalizeIdentifier(module.Name)]
	ctx.Variables, ctx.currentModule = state.variables, state
	cell, err := ctx.resolveLValue(parseExpressionForContext("records(0)"))
	if err != nil {
		ctx.Variables, ctx.currentModule = previousVariables, previousModule
		t.Fatalf("resolve UDT array element: %v", err)
	}
	err = cell.assignValue(outer, ast.LetAssignment)
	ctx.Variables, ctx.currentModule = previousVariables, previousModule
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("nested foreign UDT array element assignment error = %v, want ErrUDTTypeMismatch", err)
	}

	records, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	element, err := records.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := inner.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if identity != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("failed assignment changed array element identity to %q", identity)
	}
}

func TestMultidimensionalUDTArrayPreserveRetainsNestedIdentityAndRejectsForeignElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MultiDimensionalUDTPreserveIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("OuterRecord"), IsArray: true,
				Dimensions: []*ast.ArrayBound{
					{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("1")},
					{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("1")},
				},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(`
records(1, 1).Inner.Value = 42
ReDim Preserve records(0 To 1, 0 To 2)
`)); err != nil {
		t.Fatalf("initialize and preserve multidimensional UDT array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	records, err := state.variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	defaultValue, err := records.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	defaultIdentity, err := defaultValue.UserDefinedTypeIdentity()
	if err != nil || defaultIdentity != ctx.userTypeIdentity("OuterRecord") {
		t.Fatalf("preserved array default identity = %q, %v; want %q", defaultIdentity, err, ctx.userTypeIdentity("OuterRecord"))
	}

	preserved, err := records.ArrayAt([]int64{1, 1})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := preserved.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	innerIdentity, err := inner.UserDefinedTypeIdentity()
	if err != nil || innerIdentity != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("preserved nested identity = %q, %v; want %q", innerIdentity, err, ctx.userTypeIdentity("InnerRecord"))
	}

	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(9)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	element, err := ctx.resolveLValue(parseExpressionForContext("records(1, 2)"))
	if err != nil {
		t.Fatalf("resolve newly preserved multidimensional element: %v", err)
	}
	if err := element.assignValue(foreignOuter, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign nested value assignment after Preserve = %v, want ErrUDTTypeMismatch", err)
	}
	unchanged, err := records.ArrayAt([]int64{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	unchangedInner, err := unchanged.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	unchangedIdentity, err := unchangedInner.UserDefinedTypeIdentity()
	if err != nil || unchangedIdentity != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("rejected write changed new element nested identity = %q, %v", unchangedIdentity, err)
	}
}

func TestByRefUDTArrayParameterRejectsForeignNestedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefUDTArrayNestedIdentity",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: udtType("OuterRecord"), IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("ConsumeRecords", ast.SubProcedure, []*ast.Parameter{{
				Name: "items", Passing: ast.ByRef, Type: udtType("OuterRecord"),
				IsArray: true, Dimensions: []*ast.ArrayBound{{}},
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("records(0).Inner.Value = 1")); err != nil {
		t.Fatalf("initialize valid UDT array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	arrayCell, err := state.variables.findVariable("records")
	if err != nil {
		t.Fatalf("find declared array: %v", err)
	}
	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(99)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	corrupted := arrayCell.value.Clone()
	if err := corrupted.SetArrayAt([]int64{0}, foreignOuter); err != nil {
		t.Fatalf("inject foreign nested UDT element: %v", err)
	}
	arrayCell.value = corrupted

	var consume *ast.ProcedureDeclaration
	for _, declaration := range module.Declarations {
		if candidate, ok := declaration.(*ast.ProcedureDeclaration); ok && candidate.Name == "ConsumeRecords" {
			consume = candidate
			break
		}
	}
	if consume == nil {
		t.Fatal("ConsumeRecords procedure not registered")
	}
	_, err = ctx.invokeProcedureDeclaration(consume, state, []procedureArgument{{
		cell: arrayCell, value: arrayCell.value,
	}})
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("ByRef UDT array with foreign nested declaration = %v, want ErrUDTTypeMismatch", err)
	}
}


func TestByValUDTParameterDeepCopiesNestedUDTArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValNestedUDTArrayIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
				{Name: "Children", Type: udtType("LeafRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateCopy", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("ContainerRecord"),
			}}, nil, "item.Count = 200: item.Children(0).Value = 300"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(`
source.Count = 10
ReDim source.Children(0 To 0)
source.Children(0).Value = 20
MutateCopy source
`)); err != nil {
		t.Fatalf("invoke ByVal UDT procedure: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	count, err := source.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 10 {
		t.Fatalf("caller Count = %d, %v; want 10 after ByVal mutation", got, err)
	}
	children, err := source.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 20 {
		t.Fatalf("caller nested array value = %d, %v; want 20 after ByVal mutation", got, err)
	}
	identity, err := child.UserDefinedTypeIdentity()
	if err != nil || identity != ctx.userTypeIdentity("LeafRecord") {
		t.Fatalf("caller nested array identity = %q, %v; want declared identity %q", identity, err, ctx.userTypeIdentity("LeafRecord"))
	}
}


func TestByValUDTParameterClonesVariantArrayPayload(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValUDTVariantArrayIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateVariantCopy", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("ContainerRecord"),
			}}, nil, "item.Payload(0).Value = 300"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateVariantCopy source")); err != nil {
		t.Fatalf("invoke ByVal UDT with Variant array payload: %v", err)
	}

	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 20 {
		t.Fatalf("caller Variant array payload value = %d, %v; want 20", got, err)
	}
	identity, err := storedLeaf.UserDefinedTypeIdentity()
	if err != nil || identity != ctx.userTypeIdentity("LeafRecord") {
		t.Fatalf("caller Variant array nested identity = %q, %v; want %q", identity, err, ctx.userTypeIdentity("LeafRecord"))
	}
}


func TestByRefVariantUDTFieldAliasesNestedArrayStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTFieldAlias",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutatePayload", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload(0).Value = 777"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutatePayload source.Payload")); err != nil {
		t.Fatalf("invoke ByRef Variant UDT field: %v", err)
	}

	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 777 {
		t.Fatalf("caller Variant field after ByRef mutation = %d, %v; want 777", got, err)
	}
}


func TestByRefScalarParameterStillRejectsArrayArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefScalarRejectsArrayArgument",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
			procedure("ConsumeLong", ast.SubProcedure, []*ast.Parameter{{
				Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			}}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ConsumeLong values"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef Long receiving array = %v, want ErrUnsupportedArgument", err)
	}
}


func TestByRefVariantUDTFieldReplacesArrayAndKeepsAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTFieldArrayReplacement",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: udtType("ContainerRecord")},
				{Name: "replacement", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			procedure("ReplacePayload", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload = replacement: payload(0) = 999"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	replacement, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	replacementCell, err := state.variables.findVariable("replacement")
	if err != nil {
		t.Fatal(err)
	}
	if err := replacementCell.assignValue(replacement, ast.LetAssignment); err != nil {
		t.Fatalf("initialize replacement array: %v", err)
	}
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReplacePayload source.Payload")); err != nil {
		t.Fatalf("replace ByRef Variant UDT field: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	if payload.Kind() != runtime.ArrayKind {
		t.Fatalf("caller Variant field kind = %s, want Array", payload.Kind())
	}
	value, err := payload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 999 {
		t.Fatalf("caller replacement array element = %d, %v; want 999", got, err)
	}
}


func TestByRefVariantUDTFieldCanBeReassignedToScalar(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTFieldScalarReplacement",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: udtType("ContainerRecord")}}},
			procedure("ReplacePayloadWithScalar", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload = 123"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ReplacePayloadWithScalar source.Payload")); err != nil {
		t.Fatalf("replace ByRef Variant field with scalar: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := payload.Int64(); err != nil || got != 123 {
		t.Fatalf("caller Variant field = %d, %v; want 123", got, err)
	}
}


// A typed UDT array can be forwarded as two aliases and one ByVal snapshot.
// The nested procedure must mutate the caller through both aliases while
// keeping the ByVal array's field updates local to the callee.
func TestMixedByRefUDTArrayAliasesAndByValSnapshotAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MixedUDTArrayParameterForwarding",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Lower: parseExpressionForContext("1"),
					Upper: parseExpressionForContext("2"),
				}},
			}}},
			procedure("MutateInner", ast.SubProcedure,
				[]*ast.Parameter{
					{Name: "left", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "right", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "snapshot", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				}, nil,
				"left(1).Count = left(1).Count + 1: " +
					"right(2).Count = right(2).Count + 2: " +
					"snapshot(1).Count = snapshot(1).Count + 100: " +
					"snapshot(2).Count = snapshot(2).Count + 200"),
			procedure("Forward", ast.SubProcedure,
				[]*ast.Parameter{
					{Name: "first", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "second", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
					{Name: "copy", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				}, nil, "MutateInner first, second, copy"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"records(1).Count = 10\n" +
			"records(2).Count = 20\n" +
			"Forward records, records, records",
	)); err != nil {
		t.Fatalf("forward mixed UDT array parameters: %v", err)
	}
	records, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range map[int64]int64{1: 11, 2: 22} {
		record, err := records.ArrayAt([]int64{index})
		if err != nil {
			t.Fatalf("read records(%d): %v", index, err)
		}
		count, err := record.Field("Count")
		if err != nil {
			t.Fatalf("read records(%d).Count: %v", index, err)
		}
		if got, err := count.Int64(); err != nil || got != want {
			t.Fatalf("records(%d).Count = %v, %v; want %d after mixed UDT array forwarding", index, got, err, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}
