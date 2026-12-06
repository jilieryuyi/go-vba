package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestRegisterModuleAssignsDistinctIdentitiesToSameNamedPrivateUDTs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	modules := []*ast.Module{
		{
			Name: "FirstModule",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
			},
		},
		{
			Name: "SecondModule",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
			},
		},
	}
	for _, module := range modules {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register %s: %v", module.Name, err)
		}
	}

	first, err := ctx.modules["firstmodule"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.modules["secondmodule"].variables.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	firstIdentity, err := first.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	secondIdentity, err := second.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if firstIdentity == secondIdentity {
		t.Fatalf("same-named Private UDT declarations share identity %q", firstIdentity)
	}
	if firstIdentity != "firstmodule.record" || secondIdentity != "secondmodule.record" {
		t.Fatalf("unexpected declaration identities: %q and %q", firstIdentity, secondIdentity)
	}
}

func TestPublicUDTIdentityBelongsToDeclaringModule(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	declaration := &ast.UserTypeDeclaration{
		Name:   "SharedRecord",
		Access: ast.PublicAccess,
		Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
	}
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TypesModule",
		Declarations: []ast.Declaration{
			declaration,
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "source", Type: udtType("SharedRecord")}}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterModule(&ast.Module{
		Name: "ConsumerModule",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "copy", Type: udtType("SharedRecord")}}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	source, err := ctx.modules["typesmodule"].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	copy, err := ctx.modules["consumermodule"].variables.Get("copy")
	if err != nil {
		t.Fatal(err)
	}
	sourceIdentity, _ := source.UserDefinedTypeIdentity()
	copyIdentity, _ := copy.UserDefinedTypeIdentity()
	if sourceIdentity != "typesmodule.sharedrecord" || copyIdentity != sourceIdentity {
		t.Fatalf("Public UDT identities = %q and %q; both must belong to TypesModule", sourceIdentity, copyIdentity)
	}
}

func TestSameNamedUDTsInDifferentProjectsHaveDistinctRuntimeIdentities(t *testing.T) {
	newProjectContext := func(guid string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		model, err := project.New("SharedProject")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Common",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{
					Name: "Record", Access: ast.PrivateAccess,
					Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
				},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "item", Type: udtType("Record")}}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		value, err := ctx.modules["common"].variables.Get("item")
		if err != nil {
			t.Fatal(err)
		}
		return ctx, value
	}

	first, firstValue := newProjectContext("{PROJECT-A}")
	second, secondValue := newProjectContext("{PROJECT-B}")
	firstIdentity, _ := firstValue.UserDefinedTypeIdentity()
	secondIdentity, _ := secondValue.UserDefinedTypeIdentity()
	if firstIdentity == secondIdentity {
		t.Fatalf("same-named UDTs in separate projects share identity %q", firstIdentity)
	}
	if firstIdentity != "guid:{project-a}.common.record" || secondIdentity != "guid:{project-b}.common.record" {
		t.Fatalf("project-scoped UDT identities = %q and %q", firstIdentity, secondIdentity)
	}
	if err := first.SetProjectIdentity("guid:changed"); !errors.Is(err, ErrProjectIdentityImmutable) {
		t.Fatalf("changing project identity after registration = %v, want ErrProjectIdentityImmutable", err)
	}
	if err := second.SetProjectIdentity("guid:changed"); !errors.Is(err, ErrProjectIdentityImmutable) {
		t.Fatalf("changing second project identity after registration = %v, want ErrProjectIdentityImmutable", err)
	}
}


func TestRegisterVBAUDTLayoutRejectsDeclaredFieldTypeMismatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "Types",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{udtField("Count", "Long")},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Double and Long happen to occupy the same number of bytes in this
	// codec, but they are not interchangeable VBA field declarations.
	wrong, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Count", Kind: runtime.DoubleKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(wrong); err == nil {
		t.Fatal("expected a same-width but different declared field type to be rejected")
	}

	correct, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Count", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(correct); err != nil {
		t.Fatalf("register matching layout: %v", err)
	}
}

func TestRegisterVBAUDTLayoutRejectsArrayShapeMismatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "ArrayTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{{
					Name: "Values", Type: udtType("Long"), IsArray: true,
					Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
				}},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Values", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err == nil {
		t.Fatal("expected scalar layout for declared array field to be rejected")
	}
}


func TestSameNamedUDTArrayElementsRejectValuesFromDifferentProjects(t *testing.T) {
	newContext := func(t *testing.T, guid string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		model, err := project.New("SharedProject")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Common",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "item", Type: udtType("Record")},
					{Name: "items", Type: udtType("Record"), IsArray: true},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		if err := ctx.ExecuteModule("Common", parseStatementsForContext("item.Value = 17: ReDim items(0 To 0): items(0) = item")); err != nil {
			t.Fatal(err)
		}
		value, err := ctx.modules["common"].variables.Get("item")
		if err != nil {
			t.Fatal(err)
		}
		return ctx, value
	}
	first, firstValue := newContext(t, "{ARRAY-UDT-PROJECT-A}")
	second, secondValue := newContext(t, "{ARRAY-UDT-PROJECT-B}")
	element, err := first.resolveLValue(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if err := element.assignValue(firstValue, ast.LetAssignment); err != nil {
		t.Fatalf("assign same-project UDT array element: %v", err)
	}
	if err := element.assignValue(secondValue, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign same-named foreign-project UDT array element = %v, want ErrUDTTypeMismatch", err)
	}
	stored, err := first.modules["common"].variables.Get("items")
	if err != nil {
		t.Fatal(err)
	}
	arrayElement, err := stored.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := arrayElement.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity, _ := firstValue.UserDefinedTypeIdentity()
	if identity != wantIdentity {
		t.Fatalf("stored UDT array element identity = %q, want %q", identity, wantIdentity)
	}
}

func TestUDTArrayFieldBulkAssignmentRejectsForeignProjectElements(t *testing.T) {
	newValue := func(t *testing.T, guid string) (*EvaluationContext, runtime.Variant) {
		t.Helper()
		model, err := project.New("ArrayFieldProject")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Types",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		value := runtime.UserDefinedValueWithIdentity("Record", ctx.userTypeIdentity("Record"), map[string]runtime.Variant{
			"Value": runtime.Long(0),
		})
		return ctx, value
	}
	first, firstValue := newValue(t, "{ARRAY-FIELD-PROJECT-A}")
	second, secondValue := newValue(t, "{ARRAY-FIELD-PROJECT-B}")
	identity := first.userTypeIdentity("Record")

	sameProject, err := runtime.ArrayWithLowerBound([]runtime.Variant{firstValue}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateUDTArrayElementIdentities(first, sameProject, "Record", identity); err != nil {
		t.Fatalf("same-project UDT array assignment: %v", err)
	}

	foreignProject, err := runtime.ArrayWithLowerBound([]runtime.Variant{secondValue}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateUDTArrayElementIdentities(first, foreignProject, "Record", identity); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign-project UDT array assignment = %v, want ErrUDTTypeMismatch", err)
	}
}

func TestUDTArrayFieldAssignmentRejectsForeignProjectThroughLValue(t *testing.T) {
	model, err := project.New("UDTArrayFieldOwner")
	if err != nil {
		t.Fatal(err)
	}
	model.GUID = "{UDT-ARRAY-FIELD-OWNER}"
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ArrayFieldOwner",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "Holder", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{{
				Name: "Items", Type: udtType("Record"), IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	recordIdentity := ctx.userTypeIdentity("Record")
	holder := runtime.UserDefinedValueWithIdentity("Holder", ctx.userTypeIdentity("Holder"), map[string]runtime.Variant{
		"Items": runtime.UnallocatedArrayWithDefault(runtime.UserDefinedValueWithIdentity("Record", recordIdentity, map[string]runtime.Variant{"Value": runtime.Long(0)})),
	})
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	ownRecord := runtime.UserDefinedValueWithIdentity("Record", recordIdentity, map[string]runtime.Variant{"Value": runtime.Long(1)})
	ownArray, err := runtime.ArrayWithLowerBound([]runtime.Variant{ownRecord}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("ownItems", ownArray); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = ownItems")); err != nil {
		t.Fatalf("assign same-project UDT array field: %v", err)
	}

	foreignRecord := runtime.UserDefinedValueWithIdentity("Record", "another-project.record", map[string]runtime.Variant{"Value": runtime.Long(2)})
	foreignArray, err := runtime.ArrayWithLowerBound([]runtime.Variant{foreignRecord}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("foreignItems", foreignArray); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = foreignItems")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("cross-project UDT array field assignment = %v, want ErrUDTTypeMismatch", err)
	}
	foreignEmpty := runtime.UnallocatedArrayWithDefault(foreignRecord)
	if err := ctx.DeclareVariable("foreignEmptyItems", foreignEmpty); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = foreignEmptyItems")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("unallocated cross-project UDT array field assignment = %v, want ErrUDTTypeMismatch", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Items(0).Value"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 1 {
		t.Fatalf("failed assignment modified existing UDT array field: got %v, want 1", got)
	}
}


func TestUDTArrayParameterIdentityValidationChecksEveryElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	model, err := project.New("UDTArrayParameterOwner")
	if err != nil {
		t.Fatal(err)
	}
	model.GUID = "{UDT-ARRAY-PARAMETER-OWNER}"
	if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ArrayParameterOwner",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	own := runtime.UserDefinedValueWithIdentity("Record", ctx.userTypeIdentity("Record"), map[string]runtime.Variant{
		"Value": runtime.Long(1),
	})
	foreign := runtime.UserDefinedValueWithIdentity("Record", "{FOREIGN-UDT-DECLARATION}", map[string]runtime.Variant{
		"Value": runtime.Long(2),
	})
	mixed, err := runtime.ArrayWithLowerBound([]runtime.Variant{own, foreign}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateUDTArrayElementIdentities(ctx, mixed, "Record", ctx.userTypeIdentity("Record")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("mixed-identity UDT array validation = %v, want ErrUDTTypeMismatch", err)
	}
	valid, err := runtime.ArrayWithLowerBound([]runtime.Variant{own, own}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateUDTArrayElementIdentities(ctx, valid, "Record", ctx.userTypeIdentity("Record")); err != nil {
		t.Fatalf("same-identity UDT array validation: %v", err)
	}
}


func TestUDTArrayIdentitySurvivesReDimPreserveAndErase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayLifecycle",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "items", Type: udtType("Record"), IsArray: true}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	initialCell, err := ctx.modules[normalizeIdentifier("UDTArrayLifecycle")].variables.findVariable("items")
	if err != nil {
		t.Fatal(err)
	}
	initialArray, err := initialCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	initialDefault, err := initialArray.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	wantName, err := initialDefault.UserDefinedTypeName()
	if err != nil {
		t.Fatal(err)
	}
	wantIdentity, err := initialDefault.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("UDTArrayLifecycle", parseStatementsForContext(`
ReDim items(0 To 0)
items(0).Value = 41
ReDim Preserve items(0 To 1)
Erase items
`)); err != nil {
		t.Fatalf("execute UDT array lifecycle: %v", err)
	}
	cell, err := ctx.modules[normalizeIdentifier("UDTArrayLifecycle")].variables.findVariable("items")
	if err != nil {
		t.Fatal(err)
	}
	array, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if array.Kind() != runtime.ArrayKind {
		t.Fatalf("Erased array kind = %s, want Array", array.Kind())
	}
	if array.IsArrayAllocated() {
		t.Fatal("Erase should leave the dynamic array unallocated")
	}
	defaultValue, err := array.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	name, nameErr := defaultValue.UserDefinedTypeName()
	identity, identityErr := defaultValue.UserDefinedTypeIdentity()
	if nameErr != nil || identityErr != nil {
		t.Fatalf("read erased array UDT default: name error=%v, identity error=%v", nameErr, identityErr)
	}
	if name != "Record" || identity != ctx.userTypeIdentity("Record") {
		t.Fatalf("erased array default identity = %s (%s), want Record (%s)", name, identity, ctx.userTypeIdentity("Record"))
	}
}


func TestNestedUDTIdentityGraphRejectsForeignProjectFieldAndArrayElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTIdentityGraph",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: udtType("InnerRecord")},
				{Name: "Items", Type: udtType("InnerRecord"), IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	previous := ctx.currentModule
	ctx.currentModule = ctx.modules[normalizeIdentifier("NestedUDTIdentityGraph")]
	defer func() { ctx.currentModule = previous }()

	innerIdentity := ctx.userTypeIdentity("InnerRecord")
	outerIdentity := ctx.userTypeIdentity("OuterRecord")
	ownInner := runtime.UserDefinedValueWithIdentity("InnerRecord", innerIdentity, map[string]runtime.Variant{"Value": runtime.Long(1)})
	foreignInner := runtime.UserDefinedValueWithIdentity("InnerRecord", "{FOREIGN-PROJECT}.innerrecord", map[string]runtime.Variant{"Value": runtime.Long(2)})
	ownItems, err := runtime.ArrayWithLowerBound([]runtime.Variant{ownInner}, 0)
	if err != nil {
		t.Fatal(err)
	}
	foreignItems, err := runtime.ArrayWithLowerBound([]runtime.Variant{foreignInner}, 0)
	if err != nil {
		t.Fatal(err)
	}
	validOuter := runtime.UserDefinedValueWithIdentity("OuterRecord", outerIdentity, map[string]runtime.Variant{
		"Inner": ownInner,
		"Items": ownItems,
	})
	if err := validateUDTValueIdentityGraph(ctx, validOuter, "OuterRecord", outerIdentity); err != nil {
		t.Fatalf("valid nested UDT graph rejected: %v", err)
	}

	foreignFieldOuter := runtime.UserDefinedValueWithIdentity("OuterRecord", outerIdentity, map[string]runtime.Variant{
		"Inner": foreignInner,
		"Items": ownItems,
	})
	if err := validateUDTValueIdentityGraph(ctx, foreignFieldOuter, "OuterRecord", outerIdentity); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign nested UDT field = %v, want ErrUDTTypeMismatch", err)
	}

	foreignArrayOuter := runtime.UserDefinedValueWithIdentity("OuterRecord", outerIdentity, map[string]runtime.Variant{
		"Inner": ownInner,
		"Items": foreignItems,
	})
	if err := validateUDTValueIdentityGraph(ctx, foreignArrayOuter, "OuterRecord", outerIdentity); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("foreign nested UDT array element = %v, want ErrUDTTypeMismatch", err)
	}
}

// A failed cross-project UDT assignment through the language execution path
// must preserve the destination's prior value and declaration identity.
func TestTypedUDTVariableRejectsForeignIdentityWithoutMutation(t *testing.T) {
	newContext := func(t *testing.T, guid string) *EvaluationContext {
		t.Helper()
		model, err := project.New("TypedUDTAssignment")
		if err != nil {
			t.Fatal(err)
		}
		model.GUID = guid
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(model.Identity()); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "Types",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{
					Name: "Record",
					Access: ast.PrivateAccess,
					Fields: []*ast.VariableDeclarator{udtField("Value", "Long")},
				},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "target", Type: udtType("Record")},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		return ctx
	}

	owner := newContext(t, "{TYPED-UDT-ASSIGNMENT-OWNER}")
	foreign := newContext(t, "{TYPED-UDT-ASSIGNMENT-FOREIGN}")
	if err := owner.ExecuteModule("Types", parseStatementsForContext("target.Value = 41")); err != nil {
		t.Fatalf("initialize typed destination: %v", err)
	}
	foreignValue := runtime.UserDefinedValueWithIdentity(
		"Record", foreign.userTypeIdentity("Record"),
		map[string]runtime.Variant{"Value": runtime.Long(99)},
	)
	if err := owner.DeclareVariable("foreignRecord", foreignValue); err != nil {
		t.Fatalf("declare foreign source value: %v", err)
	}

	err := owner.ExecuteModule("Types", parseStatementsForContext("target = foreignRecord"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign foreign-project UDT = %v, want ErrUDTTypeMismatch", err)
	}
	stored, err := owner.modules[normalizeIdentifier("Types")].variables.Get("target")
	if err != nil {
		t.Fatalf("read destination after rejected assignment: %v", err)
	}
	value, err := stored.Field("Value")
	if err != nil {
		t.Fatalf("read retained destination field: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("failed assignment changed target.Value = %v, %v; want 41", value, valueErr)
	}
	identity, err := stored.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatalf("read retained destination identity: %v", err)
	}
	if want := owner.userTypeIdentity("Record"); identity != want {
		t.Fatalf("failed assignment changed target identity = %q, want %q", identity, want)
	}
}
