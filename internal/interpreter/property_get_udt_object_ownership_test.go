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
