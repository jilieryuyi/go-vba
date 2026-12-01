package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func udtType(name string) *ast.TypeReference {
	return &ast.TypeReference{Name: name}
}

func udtField(name, typeName string) *ast.VariableDeclarator {
	return &ast.VariableDeclarator{Name: name, Type: udtType(typeName)}
}

func TestRegisterModuleInitializesDeclaredUDTVariables(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTModule",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{
				udtField("X", "Long"), udtField("Y", "Double"), udtField("Label", "String"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "origin", Type: udtType("Point")},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	value, err := ctx.modules["udtmodule"].variables.Get("origin")
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.UserDefinedKind {
		t.Fatalf("origin kind = %s, want UserDefined", value.Kind())
	}
	if name, err := value.UserDefinedTypeName(); err != nil || name != "Point" {
		t.Fatalf("UDT type = %q, %v; want Point", name, err)
	}
	for field, want := range map[string]runtime.Kind{
		"X": runtime.LongKind, "Y": runtime.DoubleKind, "Label": runtime.StringKind,
	} {
		got, err := value.Field(field)
		if err != nil {
			t.Fatal(err)
		}
		if got.Kind() != want {
			t.Errorf("origin.%s kind = %s, want %s", field, got.Kind(), want)
		}
	}
	if err := ctx.ExecuteModule("UDTModule", parseStatementsForContext("origin.X = 42: origin.Label = \"zero\"")); err != nil {
		t.Fatalf("execute UDT field writes: %v", err)
	}
	value, _ = ctx.modules["udtmodule"].variables.Get("origin")
	x, _ := value.Field("x")
	if n, _ := x.Int64(); n != 42 {
		t.Fatalf("origin.X = %d, want 42", n)
	}
}

func TestRegisterModuleInitializesNestedUDTDefaults(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Address", Fields: []*ast.VariableDeclarator{udtField("Zip", "Long")}},
			&ast.UserTypeDeclaration{Name: "Person", Fields: []*ast.VariableDeclarator{
				udtField("Name", "String"), udtField("Home", "Address"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "person", Type: udtType("Person")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT module: %v", err)
	}
	person, err := ctx.modules["nestedudt"].variables.Get("person")
	if err != nil {
		t.Fatal(err)
	}
	home, err := person.Field("Home")
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := home.UserDefinedTypeName(); name != "Address" {
		t.Fatalf("Home type = %q, want Address", name)
	}
	zip, _ := home.Field("Zip")
	if n, _ := zip.Int64(); n != 0 {
		t.Fatalf("Home.Zip = %d, want zero default", n)
	}
}

func TestRegisterModuleRejectsInvalidUDTAndRollsBackRegistry(t *testing.T) {
	tests := []struct {
		name  string
		field *ast.VariableDeclarator
	}{
		{name: "unknown field type", field: udtField("Value", "MissingType")},
		{name: "recursive value type", field: udtField("Next", "Node")},
		{name: "dimensions on scalar field", field: &ast.VariableDeclarator{Name: "Items", Type: udtType("Long"), Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "InvalidUDT", Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Node", Fields: []*ast.VariableDeclarator{test.field}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "value", Type: udtType("Node")}}},
			}}
			if err := ctx.RegisterModule(module); err == nil {
				t.Fatal("expected invalid UDT registration to fail")
			}
			if _, exists := ctx.userTypes["node"]; exists {
				t.Fatal("failed module registration leaked UDT into registry")
			}
			if _, exists := ctx.modules["invalidudt"]; exists {
				t.Fatal("failed module registration leaked module")
			}
		})
	}
}

func TestRegisterModuleRejectsDuplicateUDTName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{Name: "First", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("ID", "Long")}},
	}}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatal(err)
	}
	second := &ast.Module{Name: "Second", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "record", Fields: []*ast.VariableDeclarator{udtField("Name", "String")}},
	}}
	if err := ctx.RegisterModule(second); err == nil {
		t.Fatal("expected case-insensitive duplicate UDT name to fail")
	}
}

func TestDeclaredUDTFieldAssignmentsApplyTypeConversion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "TypedUDT", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{
			udtField("X", "Long"), udtField("Caption", "String"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "point", Type: udtType("Point")}}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("TypedUDT", parseStatementsForContext("point.X = \"27\"")); err != nil {
		t.Fatalf("convert string to declared Long field: %v", err)
	}
	point, _ := ctx.modules["typedudt"].variables.Get("point")
	x, _ := point.Field("X")
	if x.Kind() != runtime.LongKind {
		t.Fatalf("Point.X kind = %s, want Long", x.Kind())
	}
	if n, _ := x.Int64(); n != 27 {
		t.Fatalf("Point.X = %d, want 27", n)
	}
	if err := ctx.ExecuteModule("TypedUDT", parseStatementsForContext("point.X = \"not-a-number\"")); err == nil {
		t.Fatal("expected invalid conversion into Long field to fail")
	}
	point, _ = ctx.modules["typedudt"].variables.Get("point")
	x, _ = point.Field("X")
	if n, _ := x.Int64(); n != 27 {
		t.Fatalf("failed assignment changed Point.X to %d; want 27", n)
	}
}

func TestDeclaredUDTFieldRejectsWrongNestedUDTType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "NestedTypedUDT", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Address", Fields: []*ast.VariableDeclarator{udtField("Zip", "Long")}},
		&ast.UserTypeDeclaration{Name: "Person", Fields: []*ast.VariableDeclarator{udtField("Home", "Address")}},
		&ast.UserTypeDeclaration{Name: "Company", Fields: []*ast.VariableDeclarator{udtField("Code", "Long")}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "person", Type: udtType("Person")},
			{Name: "company", Type: udtType("Company")},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("NestedTypedUDT", parseStatementsForContext("person.Home = company")); err == nil {
		t.Fatal("expected assigning a different UDT type to fail")
	}
}

func TestRegisterModuleInitializesAndExecutesFixedArrayUDTFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Grid", Fields: []*ast.VariableDeclarator{
				{
					Name: "Values", Type: udtType("Long"), IsArray: true,
					Dimensions: []*ast.ArrayBound{{
						Lower: parseExpressionForContext("2"),
						Upper: parseExpressionForContext("4"),
					}},
				},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "grid", Type: udtType("Grid")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT with fixed array field: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayFields", parseStatementsForContext("grid.Values(2) = 17: grid.Values(4) = 29")); err != nil {
		t.Fatalf("assign UDT array elements: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayFields", parseStatementsForContext("grid.Values(2) = \"31\"")); err != nil {
		t.Fatalf("convert value assigned to typed UDT array element: %v", err)
	}
	if err := ctx.ExecuteModule("UDTArrayFields", parseStatementsForContext("grid.Values(2) = \"invalid\"")); err == nil {
		t.Fatal("expected invalid value assigned to typed UDT array element to fail")
	}
	value, err := ctx.modules["udtarrayfields"].variables.Get("grid")
	if err != nil {
		t.Fatal(err)
	}
	values, err := value.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := values.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: 2, Upper: 4}) {
		t.Fatalf("array bounds = %#v, want [2 To 4]", bounds)
	}
	for index, want := range map[int64]int64{2: 31, 3: 0, 4: 29} {
		got, err := values.ArrayAt([]int64{index})
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != want {
			t.Errorf("Values(%d) = %d, want %d", index, number, want)
		}
	}
}

func TestRegisterModuleSupportsDynamicUDTArrayFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "DynamicUDTArray", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{
			Name: "Values", Type: udtType("Long"), IsArray: true,
		}}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT with dynamic array field: %v", err)
	}
	if _, exists := ctx.userTypes["record"]; !exists {
		t.Fatal("registered UDT definition is missing")
	}
	value, err := ctx.modules["dynamicudtarray"].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	array, err := value.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic UDT array field must be initially unallocated")
	}
}

func TestUDTArrayFieldElementCanBePassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayByRef",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Grid", Fields: []*ast.VariableDeclarator{{
				Name: "Values", Type: udtType("Long"), IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Lower: parseExpressionForContext("1"),
					Upper: parseExpressionForContext("3"),
				}},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "grid", Type: udtType("Grid")}}},
			procedure("IncrementValue", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: udtType("Long")}},
				nil, "item = item + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("UDTArrayByRef", parseStatementsForContext("grid.Values(2) = 40: IncrementValue grid.Values(2)")); err != nil {
		t.Fatalf("pass UDT array element ByRef: %v", err)
	}
	ctx.procedures[normalizeIdentifier("IncrementText")] = procedure("IncrementText", ast.SubProcedure,
		[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: udtType("String")}}, nil, `item = item & "x"`)
	if _, err := ctx.Evaluate(parseExpressionForContext("IncrementText(grid.Values(2))")); err == nil {
		t.Fatal("expected ByRef String parameter to reject Long array element")
	}
	grid, err := ctx.modules["udtarraybyref"].variables.Get("grid")
	if err != nil {
		t.Fatal(err)
	}
	values, _ := grid.Field("Values")
	got, err := values.ArrayAt([]int64{2})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 41 {
		t.Fatalf("ByRef UDT array element = %d, want 41", number)
	}
}

func TestRegisterModuleInitializesMultidimensionalUDTArrayFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTMatrix",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Matrix", Fields: []*ast.VariableDeclarator{{
				Name: "Cells", Type: udtType("Long"), IsArray: true,
				Dimensions: []*ast.ArrayBound{
					{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")},
					{Lower: parseExpressionForContext("3"), Upper: parseExpressionForContext("4")},
				},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "matrix", Type: udtType("Matrix")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("UDTMatrix", parseStatementsForContext("matrix.Cells(2, 4) = 56")); err != nil {
		t.Fatalf("assign multidimensional UDT array element: %v", err)
	}
	matrix, _ := ctx.modules["udtmatrix"].variables.Get("matrix")
	cells, _ := matrix.Field("Cells")
	bounds, err := cells.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 2 || bounds[0] != (runtime.ArrayBound{Lower: 1, Upper: 2}) || bounds[1] != (runtime.ArrayBound{Lower: 3, Upper: 4}) {
		t.Fatalf("matrix bounds = %#v, want [1 To 2, 3 To 4]", bounds)
	}
	got, err := cells.ArrayAt([]int64{2, 4})
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 56 {
		t.Fatalf("matrix.Cells(2, 4) = %d, want 56", number)
	}
}

func TestRegisterModuleValidatesUnusedUDTDeclarations(t *testing.T) {
	tests := []struct {
		name  string
		types []*ast.UserTypeDeclaration
		want  string
	}{
		{
			name: "unknown field type",
			types: []*ast.UserTypeDeclaration{{
				Name:   "UnusedRecord",
				Fields: []*ast.VariableDeclarator{udtField("Payload", "MissingRecord")},
			}},
			want: "references unknown type",
		},
		{
			name: "duplicate field names",
			types: []*ast.UserTypeDeclaration{{
				Name:   "DuplicateFields",
				Fields: []*ast.VariableDeclarator{udtField("Value", "Long"), udtField("value", "String")},
			}},
			want: "duplicate field",
		},
		{
			name: "recursive value type",
			types: []*ast.UserTypeDeclaration{
				{Name: "First", Fields: []*ast.VariableDeclarator{udtField("Next", "Second")}},
				{Name: "Second", Fields: []*ast.VariableDeclarator{udtField("Previous", "First")}},
			},
			want: "recursive VBA UDT",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.RegisterModule(&ast.Module{Name: "InvalidTypes", Declarations: []ast.Declaration{
				test.types[0],
				func() ast.Declaration {
					if len(test.types) > 1 {
						return test.types[1]
					}
					return nil
				}(),
			}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("RegisterModule error = %v, want containing %q", err, test.want)
			}
			if ctx.modules["invalidtypes"] != nil {
				t.Fatal("failed UDT validation must not register the module")
			}
			if len(ctx.userTypes) != 0 {
				t.Fatal("failed UDT validation must not publish any types")
			}
		})
	}
}

func TestRegisterModuleValidatesForwardDeclaredNestedUDTGraph(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ForwardUDTGraph",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Envelope", Fields: []*ast.VariableDeclarator{udtField("Body", "Payload")}},
			&ast.UserTypeDeclaration{Name: "Payload", Fields: []*ast.VariableDeclarator{udtField("Count", "Long")}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register forward-declared UDT graph: %v", err)
	}
	if _, ok := ctx.userTypes["envelope"]; !ok {
		t.Fatal("Envelope declaration was not committed")
	}
	if _, ok := ctx.userTypes["payload"]; !ok {
		t.Fatal("Payload declaration was not committed")
	}
}
func TestRegisterModulesIsolatesSameNamedPrivateUDTs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.Module{Name: "FirstTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("FirstValue", "Long"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "firstRecord", Type: udtType("Record")}}},
	}}
	second := &ast.Module{Name: "SecondTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("SecondValue", "String"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "secondRecord", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(first); err != nil {
		t.Fatalf("register first module: %v", err)
	}
	if err := ctx.RegisterModule(second); err != nil {
		t.Fatalf("register second module with same-named private UDT: %v", err)
	}
	firstType := ctx.modules["firsttypes"].userTypes["record"]
	secondType := ctx.modules["secondtypes"].userTypes["record"]
	if firstType == nil || secondType == nil || firstType == secondType {
		t.Fatalf("module UDT identities were not isolated: first=%p second=%p", firstType, secondType)
	}
	if _, exported := ctx.userTypes["record"]; exported {
		t.Fatal("Private UDT must not enter the project-wide public type registry")
	}
	if err := ctx.ExecuteModule("FirstTypes", parseStatementsForContext("firstRecord.FirstValue = 17")); err != nil {
		t.Fatalf("execute first module with private Record: %v", err)
	}
	if err := ctx.ExecuteModule("SecondTypes", parseStatementsForContext("secondRecord.SecondValue = \"private\"")); err != nil {
		t.Fatalf("execute second module with private Record: %v", err)
	}
	firstValue, err := ctx.modules["firsttypes"].variables.Get("firstRecord")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstValue.Field("FirstValue"); err != nil {
		t.Fatalf("first module Record shape was not preserved: %v", err)
	}
	if _, err := firstValue.Field("SecondValue"); err == nil {
		t.Fatal("first module unexpectedly resolved the second module's private field")
	}
	secondValue, err := ctx.modules["secondtypes"].variables.Get("secondRecord")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secondValue.Field("SecondValue"); err != nil {
		t.Fatalf("second module Record shape was not preserved: %v", err)
	}
	if _, err := secondValue.Field("FirstValue"); err == nil {
		t.Fatal("second module unexpectedly resolved the first module's private field")
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "NoPrivateAccess", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: udtType("Record")}}},
	}}); err == nil {
		t.Fatal("module without its own declaration must not resolve another module's Private UDT")
	}
}

func TestRegisterModuleImportsPublicUDTIntoModuleTypeScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &ast.Module{Name: "SharedTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "SharedRecord", Fields: []*ast.VariableDeclarator{
			udtField("Value", "Long"),
		}},
	}}
	consumer := &ast.Module{Name: "Consumer", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "record", Type: udtType("SharedRecord")}}},
	}}
	if err := ctx.RegisterModule(library); err != nil {
		t.Fatalf("register public type module: %v", err)
	}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatalf("register consumer of public UDT: %v", err)
	}
	if ctx.modules["consumer"].userTypes["sharedrecord"] == nil {
		t.Fatal("consumer module did not receive public UDT in its type scope")
	}
	if err := ctx.ExecuteModule("Consumer", parseStatementsForContext("record.Value = 23")); err != nil {
		t.Fatalf("execute consumer using public UDT: %v", err)
	}
}


func TestModulePrivateUDTShadowsProjectPublicUDT(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{Name: "PublicDefinitions", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("PublicValue", "Long"),
		}},
	}}); err != nil {
		t.Fatalf("register public Record: %v", err)
	}
	privateModule := &ast.Module{Name: "PrivateDefinitions", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("PrivateValue", "String"),
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "privateRecord", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(privateModule); err != nil {
		t.Fatalf("register private shadowing Record: %v", err)
	}
	consumer := &ast.Module{Name: "PublicConsumer", Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "publicRecord", Type: udtType("Record")}}},
	}}
	if err := ctx.RegisterModule(consumer); err != nil {
		t.Fatalf("register consumer of public Record: %v", err)
	}
	privateType := ctx.modules["privatedefinitions"].userTypes["record"]
	publicType := ctx.modules["publicconsumer"].userTypes["record"]
	if privateType == nil || publicType == nil || privateType == publicType {
		t.Fatalf("private shadow did not preserve separate declarations: private=%p public=%p", privateType, publicType)
	}
	if err := ctx.ExecuteModule("PrivateDefinitions", parseStatementsForContext("privateRecord.PrivateValue = \"local\"")); err != nil {
		t.Fatalf("execute private Record module: %v", err)
	}
	if err := ctx.ExecuteModule("PublicConsumer", parseStatementsForContext("publicRecord.PublicValue = 42")); err != nil {
		t.Fatalf("execute public Record consumer: %v", err)
	}
}
