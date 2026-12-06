package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPropertyGetUDTTransfersNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Record",
				ReturnType: variantType,
				Body: parseStatementsForContext("Record = mRecord"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyLetProcedure,
				Name: "Record",
				Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("mRecord = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}

	state := &environmentOwnedObjectState{}
	nested := runtime.UserDefinedValueWithIdentity("NestedRecord", "property-get-nested-udt-ownership", map[string]runtime.Variant{
		"Grandchild": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	item := runtime.UserDefinedValueWithIdentity("OwnershipItem", "property-get-array-item-ownership", map[string]runtime.Variant{
		"ItemObject": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	items := runtime.ArrayWithLowerBound([]runtime.Variant{item}, 1)
	record := runtime.UserDefinedValueWithIdentity("OwnershipRecord", "property-get-udt-ownership", map[string]runtime.Variant{
		"Marker": runtime.Long(23),
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: state}),
		"Nested": nested,
		"Items": items,
	})
	if err := ctx.DeclareVariable("sourceRecord", record); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("assign UDT through Property Let: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("holder.Record"))
	if err != nil {
		t.Fatalf("evaluate UDT-valued Property Get: %v", err)
	}
	fields, err := returned.Fields()
	if err != nil {
		t.Fatalf("read returned UDT fields: %v", err)
	}
	if marker, err := fields["Marker"].Int64(); err != nil || marker != 23 {
		t.Fatalf("returned UDT marker = %d, err=%v; want 23", marker, err)
	}
	object, err := fields["Child"].Object()
	if err != nil {
		t.Fatalf("read nested object from returned UDT: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("returned UDT child has type %T, want environment-owned object", object)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read nested UDT: %v", err)
	}
	if _, err := nestedFields["Grandchild"].Object(); err != nil {
		t.Fatalf("read object from nested UDT: %v", err)
	}
	arrayItem, err := fields["Items"].ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read UDT array item at its non-zero lower bound: %v", err)
	}
	arrayItemFields, err := arrayItem.Fields()
	if err != nil {
		t.Fatalf("read UDT array item fields: %v", err)
	}
	if _, err := arrayItemFields["ItemObject"].Object(); err != nil {
		t.Fatalf("read object from UDT array item: %v", err)
	}

	// The returned UDT owns its nested object reference independently of the
	// source variable and the class field.
	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release returned UDT: %v", err)
	}
	again, err := ctx.Evaluate(parseExpressionForContext("holder.Record"))
	if err != nil {
		t.Fatalf("read Property Get after releasing previous UDT: %v", err)
	}
	againFields, err := again.Fields()
	if err != nil {
		t.Fatalf("read subsequent UDT fields: %v", err)
	}
	if _, err := againFields["Child"].Object(); err != nil {
		t.Fatalf("subsequent UDT object reference is invalid: %v", err)
	}
	againNested, err := againFields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read subsequent nested UDT: %v", err)
	}
	if _, err := againNested["Grandchild"].Object(); err != nil {
		t.Fatalf("subsequent nested UDT object reference is invalid: %v", err)
	}
	againItem, err := againFields["Items"].ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("read subsequent UDT array item: %v", err)
	}
	againItemFields, err := againItem.Fields()
	if err != nil {
		t.Fatalf("read subsequent UDT array item fields: %v", err)
	}
	if _, err := againItemFields["ItemObject"].Object(); err != nil {
		t.Fatalf("subsequent UDT array object reference is invalid: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(again); err != nil {
		t.Fatalf("release subsequent UDT: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("nested UDT object references unbalanced after teardown: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Assigning a UDT-valued Property Get directly into a local Variant must
// retain every nested object reference independently of the getter temporary.
func TestPropertyGetUDTAssignmentRetainsNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTAssignmentOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Record", ReturnType: variantType, Body: parseStatementsForContext("Record = mRecord")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Record", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mRecord = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &environmentOwnedObjectState{}
	nested := runtime.UserDefinedValueWithIdentity("AssignmentNested", "property-get-assignment-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	record := runtime.UserDefinedValueWithIdentity("AssignmentRecord", "property-get-assignment-record", map[string]runtime.Variant{
		"Marker": runtime.Long(31),
		"Nested": nested,
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	if err := ctx.DeclareVariable("sourceRecord", record); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	if err := ctx.DeclareVariable("copied", runtime.Empty()); err != nil {
		t.Fatalf("declare destination Variant: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTAssignmentOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("initialize holder UDT property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("copied = holder.Record")); err != nil {
		t.Fatalf("assign Property Get result to local Variant: %v", err)
	}
	if live := state.clones - state.releases; live != 6 {
		t.Fatalf("live nested references after direct UDT assignment = %d (AddRef=%d Release=%d); want source + property + local Variant ownership for two object leaves", live, state.clones, state.releases)
	}
	copied, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read assigned local Variant after getter temporary cleanup: %v", err)
	}
	fields, err := copied.Fields()
	if err != nil {
		t.Fatalf("read assigned UDT fields: %v", err)
	}
	if _, err := fields["Direct"].Object(); err != nil {
		t.Fatalf("read direct object field: %v", err)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read nested UDT field: %v", err)
	}
	if _, err := nestedFields["Child"].Object(); err != nil {
		t.Fatalf("read nested object field: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(copied); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("direct UDT Property Get assignment left unbalanced references: AddRef=%d Release=%d", state.clones, state.releases)
	}
}

// Replacing a local Variant containing a UDT must release all displaced
// nested object leaves before the Property Get result becomes its new value.
func TestPropertyGetUDTAssignmentReleasesDisplacedNestedObjectOwnership(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTReplaceOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Record", ReturnType: variantType, Body: parseStatementsForContext("Record = mRecord")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Record", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mRecord = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	oldState := &environmentOwnedObjectState{}
	newState := &environmentOwnedObjectState{}
	oldNested := runtime.UserDefinedValueWithIdentity("OldNested", "property-get-udt-replace-old-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: oldState}),
	})
	oldRecord := runtime.UserDefinedValueWithIdentity("OldRecord", "property-get-udt-replace-old", map[string]runtime.Variant{
		"Nested": oldNested,
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: oldState}),
	})
	newNested := runtime.UserDefinedValueWithIdentity("NewNested", "property-get-udt-replace-new-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: newState}),
	})
	newRecord := runtime.UserDefinedValueWithIdentity("NewRecord", "property-get-udt-replace-new", map[string]runtime.Variant{
		"Nested": newNested,
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: newState}),
	})
	if err := ctx.DeclareVariable("sourceRecord", newRecord); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	if err := ctx.DeclareVariable("copied", oldRecord); err != nil {
		t.Fatalf("declare pre-existing destination UDT: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTReplaceOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("initialize holder UDT property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("copied = holder.Record")); err != nil {
		t.Fatalf("replace destination UDT from Property Get: %v", err)
	}
	if live := oldState.clones - oldState.releases; live != 0 {
		t.Fatalf("displaced UDT object references remain live = %d (AddRef=%d Release=%d); want 0", live, oldState.clones, oldState.releases)
	}
	if live := newState.clones - newState.releases; live != 6 {
		t.Fatalf("replacement UDT object references = %d (AddRef=%d Release=%d); want source + property + destination for two leaves", live, newState.clones, newState.releases)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read replacement UDT: %v", err)
	}
	fields, err := result.Fields()
	if err != nil {
		t.Fatalf("read replacement UDT fields: %v", err)
	}
	if _, err := fields["Direct"].Object(); err != nil {
		t.Fatalf("read replacement direct object: %v", err)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read replacement nested UDT: %v", err)
	}
	if _, err := nestedFields["Child"].Object(); err != nil {
		t.Fatalf("read replacement nested object: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if oldState.clones != oldState.releases {
		t.Fatalf("displaced UDT references unbalanced: AddRef=%d Release=%d", oldState.clones, oldState.releases)
	}
	if newState.clones != newState.releases {
		t.Fatalf("replacement UDT references unbalanced: AddRef=%d Release=%d", newState.clones, newState.releases)
	}
}

// A handled VBA error after assignment must not release the destination's
// newly retained object graph or restore the displaced value.
func TestPropertyGetUDTAssignmentSurvivesSubsequentResumeNextError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	holderModule := &ast.Module{
		Name: "PropertyGetUDTResumeNextOwnershipHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mRecord", Type: variantType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Record", ReturnType: variantType, Body: parseStatementsForContext("Record = mRecord")},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Record", Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Passing: ast.ByVal}}, Body: parseStatementsForContext("mRecord = value")},
		},
	}
	if err := ctx.RegisterClassModule(holderModule); err != nil {
		t.Fatalf("register holder class: %v", err)
	}
	state := &environmentOwnedObjectState{}
	nested := runtime.UserDefinedValueWithIdentity("ResumeNextNested", "property-get-resume-next-nested", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(&environmentOwnedObject{state: state}),
	})
	record := runtime.UserDefinedValueWithIdentity("ResumeNextRecord", "property-get-resume-next-record", map[string]runtime.Variant{
		"Direct": runtime.ObjectValue(&environmentOwnedObject{state: state}),
		"Nested": nested,
	})
	if err := ctx.DeclareVariable("sourceRecord", record); err != nil {
		t.Fatalf("declare source UDT: %v", err)
	}
	if err := ctx.DeclareVariable("copied", runtime.Empty()); err != nil {
		t.Fatalf("declare destination Variant: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyGetUDTResumeNextOwnershipHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatalf("declare holder: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Record = sourceRecord")); err != nil {
		t.Fatalf("initialize holder UDT property: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\ncopied = holder.Record\nErr.Raise 778")); err != nil {
		t.Fatalf("execute assignment and handled follow-up error: %v", err)
	}
	if live := state.clones - state.releases; live != 6 {
		t.Fatalf("live UDT object references after handled error = %d (AddRef=%d Release=%d); want source + property + destination for two leaves", live, state.clones, state.releases)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("copied"))
	if err != nil {
		t.Fatalf("read destination after handled error: %v", err)
	}
	fields, err := result.Fields()
	if err != nil {
		t.Fatalf("read destination UDT fields: %v", err)
	}
	if _, err := fields["Direct"].Object(); err != nil {
		t.Fatalf("read direct destination object after handled error: %v", err)
	}
	nestedFields, err := fields["Nested"].Fields()
	if err != nil {
		t.Fatalf("read nested destination UDT after handled error: %v", err)
	}
	if _, err := nestedFields["Child"].Object(); err != nil {
		t.Fatalf("read nested destination object after handled error: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release inspection copy: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("UDT assignment/error recovery references unbalanced: AddRef=%d Release=%d", state.clones, state.releases)
	}
}
