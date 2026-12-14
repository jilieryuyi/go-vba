package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestFixedLengthStringDefaultsAreSpacePadded(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "FixedLengthStringDefaults",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Person", Fields: []*ast.VariableDeclarator{
				{Name: "Code", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("5")}},
				{Name: "Name", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("12")}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "person", Type: &ast.TypeReference{Name: "Person"}},
				{Name: "fixedText", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register fixed-length String declarations: %v", err)
	}
	person, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("person")
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{"Code": "     ", "Name": "            "} {
		value, fieldErr := person.Field(field)
		if fieldErr != nil {
			t.Fatalf("read Person.%s: %v", field, fieldErr)
		}
		got, textErr := value.Text()
		if textErr != nil || got != want {
			t.Fatalf("Person.%s = %q, %v; want %q", field, got, textErr, want)
		}
	}
	fixedText, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("fixedText")
	if err != nil {
		t.Fatal(err)
	}
	textValue, err := fixedText.Text()
	if err != nil || textValue != "   " {
		t.Fatalf("fixedText = %q, %v; want three padding spaces", textValue, err)
	}
}

func TestFixedLengthStringArrayWholeAssignmentNormalizesEveryElement(t *testing.T) {
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	source, err := runtime.ArrayWithBounds(bounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	inputs := map[[2]int64]string{
		{-1, 2}: "ABCDE",
		{-1, 3}: "X",
		{0, 2}: "YZ",
		{0, 3}: "Q",
	}
	for indices, value := range inputs {
		if err := source.SetArrayAt([]int64{indices[0], indices[1]}, runtime.String(value)); err != nil {
			t.Fatal(err)
		}
	}
	cell := &variable{
		name: "fixedCodes",
		arrayDeclared: true,
		arrayElementDefault: runtime.String("  "),
		arrayElementFixedStringLength: 2,
		value: source,
	}
	if err := cell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatalf("assign fixed-length array: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	wants := map[[2]int64]string{
		{-1, 2}: "AB",
		{-1, 3}: "X ",
		{0, 2}: "YZ",
		{0, 3}: "Q ",
	}
	for indices, want := range wants {
		value, readErr := got.ArrayAt([]int64{indices[0], indices[1]})
		if readErr != nil {
			t.Fatal(readErr)
		}
		actual, textErr := value.Text()
		if textErr != nil || actual != want {
			t.Fatalf("element %v = %q, %v; want %q", indices, actual, textErr, want)
		}
	}
}

func TestFixedLengthStringUnallocatedArrayKeepsNormalizedDefault(t *testing.T) {
	cell := &variable{
		name: "fixedCodes",
		arrayDeclared: true,
		arrayElementDefault: runtime.String(""),
		arrayElementFixedStringLength: 3,
		value: runtime.UnallocatedArrayWithDefault(runtime.String("")),
	}
	if err := cell.assignValue(runtime.UnallocatedArrayWithDefault(runtime.String("")), ast.LetAssignment); err != nil {
		t.Fatalf("assign unallocated fixed-length array: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got.IsArrayAllocated() {
		t.Fatal("unallocated dynamic array became allocated")
	}
	defaultValue, err := got.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	actual, err := defaultValue.Text()
	if err != nil || actual != "   " {
		t.Fatalf("unallocated array default = %q, %v; want three spaces", actual, err)
	}
}

func TestFixedLengthStringAssignmentsPadAndTruncateByUTF16Units(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "FixedLengthStringAssignment",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "code", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}},
				{Name: "wide", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register fixed-length String declarations: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(`
code = "ABCDE"
wide = "😀"
code = "xy"
`)); err != nil {
		t.Fatalf("assign fixed-length strings: %v", err)
	}
	for name, want := range map[string]string{"code": "xy ", "wide": "😀"} {
		got, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		textValue, err := got.Text()
		if err != nil || textValue != want {
			t.Fatalf("%s = %q, %v; want %q", name, textValue, err, want)
		}
	}
}

func TestVBAUDTValueLayoutRoundTrip(t *testing.T) {
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.DoubleKind, Offset: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	value := runtime.UserDefinedValue("Point", map[string]runtime.Variant{
		"X": runtime.Long(12),
		"Y": runtime.Double(3.5),
	})
	data, err := EncodeVBAUDTValue(layout, value)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeVBAUDTValue(layout, data)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := decoded.UserDefinedTypeName()
	if name != "Point" {
		t.Fatalf("decoded type = %q, want Point", name)
	}
	x, err := decoded.Field("x")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := x.Int64(); got != 12 {
		t.Fatalf("decoded X = %d, want 12", got)
	}
	y, err := decoded.Field("Y")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := y.Float64(); got != 3.5 {
		t.Fatalf("decoded Y = %v, want 3.5", got)
	}
}

func TestVBAUDTValueLayoutRejectsMismatchedTypeAndFields(t *testing.T) {
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EncodeVBAUDTValue(layout, runtime.UserDefinedValue("Other", map[string]runtime.Variant{"X": runtime.Long(1)})); err == nil {
		t.Fatal("expected mismatched UDT type error")
	}
	if _, err := EncodeVBAUDTValue(layout, runtime.UserDefinedValue("Point", map[string]runtime.Variant{"Y": runtime.Long(1)})); err == nil {
		t.Fatal("expected missing field error")
	}
}


func TestDecodeVBAUDTArrayIntoRejectsMismatchedDestinationBounds(t *testing.T) {
	elementLayout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	destination, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.UserDefinedValue("Point", map[string]runtime.Variant{
		"X": runtime.Long(0),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeVBAUDTArrayInto(elementLayout, []runtime.ArrayBound{{Lower: 1, Upper: 2}}, destination, make([]byte, 8)); err == nil {
		t.Fatal("expected mismatched destination bounds to be rejected")
	}
}

func TestDecodeVBAUDTArrayIntoPreservesElementDeclarationIdentities(t *testing.T) {
	pointLayout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	drawingLayout, err := NewVBAUDTLayout("Drawing", []VBAUDTFieldLayout{
		{Name: "Points", Kind: runtime.ArrayKind, Offset: 0, ElementKind: runtime.UserDefinedKind,
			ArrayElementNested: &pointLayout, ArrayBounds: []runtime.ArrayBound{{Lower: 1, Upper: 2}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourcePoints, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, pair := range [][2]int32{{10, 20}, {30, 40}} {
		if err := sourcePoints.SetArrayAt([]int64{int64(i + 1)}, runtime.UserDefinedValue("Point", map[string]runtime.Variant{
			"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
		})); err != nil {
			t.Fatal(err)
		}
	}
	source := runtime.UserDefinedValue("Drawing", map[string]runtime.Variant{"Points": sourcePoints})
	encoded, err := EncodeVBAUDTValue(drawingLayout, source)
	if err != nil {
		t.Fatal(err)
	}

	const identity1 = "project:geometry:point#1"
	const identity2 = "project:geometry:point#2"
	destinationPoints, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	for i, identity := range []string{identity1, identity2} {
		if err := destinationPoints.SetArrayAt([]int64{int64(i + 1)}, runtime.UserDefinedValueWithIdentity("Point", identity, map[string]runtime.Variant{
			"X": runtime.Long(0), "Y": runtime.Long(0),
		})); err != nil {
			t.Fatal(err)
		}
	}
	destination := runtime.UserDefinedValueWithIdentity("Drawing", "project:geometry:drawing", map[string]runtime.Variant{
		"Points": destinationPoints,
	})
	decoded, err := decodeVBAUDTInto(drawingLayout, destination, encoded)
	if err != nil {
		t.Fatal(err)
	}
	drawingIdentity, _ := decoded.UserDefinedTypeIdentity()
	if drawingIdentity != "project:geometry:drawing" {
		t.Fatalf("drawing identity = %q", drawingIdentity)
	}
	gotPoints, err := decoded.Field("Points")
	if err != nil {
		t.Fatal(err)
	}
	for i, wantIdentity := range []string{identity1, identity2} {
		point, err := gotPoints.ArrayAt([]int64{int64(i + 1)})
		if err != nil {
			t.Fatal(err)
		}
		identity, _ := point.UserDefinedTypeIdentity()
		x, err := point.Field("X")
		if err != nil {
			t.Fatal(err)
		}
		y, err := point.Field("Y")
		if err != nil {
			t.Fatal(err)
		}
		xv, _ := x.Int64()
		yv, _ := y.Int64()
		if identity != wantIdentity || xv != int64((i+1)*20-10) || yv != int64((i+1)*20) {
			t.Fatalf("element %d: identity=%q X=%d Y=%d", i+1, identity, xv, yv)
		}
	}
}


func TestDynamicVBAUDTArrayCodecPreservesMultidimensionalBoundsAndOrder(t *testing.T) {
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
		{Name: "Y", Kind: runtime.LongKind, Offset: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	const identity = "project:geometry:Point"
	defaultPoint := runtime.UserDefinedValueWithIdentity("Point", identity, map[string]runtime.Variant{
		"X": runtime.Long(0), "Y": runtime.Long(0),
	})
	bounds := []runtime.ArrayBound{{Lower: -1, Upper: 0}, {Lower: 2, Upper: 3}}
	source, err := runtime.ArrayWithBounds(bounds, defaultPoint)
	if err != nil {
		t.Fatal(err)
	}
	values := map[[2]int64][2]int64{
		{-1, 2}: {12, 102},
		{-1, 3}: {13, 103},
		{0, 2}:  {22, 202},
		{0, 3}:  {23, 203},
	}
	for indices, pair := range values {
		value := runtime.UserDefinedValueWithIdentity("Point", identity, map[string]runtime.Variant{
			"X": runtime.Long(int32(pair[0])), "Y": runtime.Long(int32(pair[1])),
		})
		if err := source.SetArrayAt([]int64{indices[0], indices[1]}, value); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := encodeVBAFileDynamicUDTArray(layout, source)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeVBAFileDynamicUDTArray(layout, defaultPoint, encoded)
	if err != nil {
		t.Fatal(err)
	}
	gotBounds, err := decoded.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(gotBounds) != len(bounds) || gotBounds[0] != bounds[0] || gotBounds[1] != bounds[1] {
		t.Fatalf("decoded bounds = %#v, want %#v", gotBounds, bounds)
	}
	for indices, pair := range values {
		item, err := decoded.ArrayAt([]int64{indices[0], indices[1]})
		if err != nil {
			t.Fatal(err)
		}
		x, err := item.Field("X")
		if err != nil {
			t.Fatal(err)
		}
		y, err := item.Field("Y")
		if err != nil {
			t.Fatal(err)
		}
		xv, _ := x.Int64()
		yv, _ := y.Int64()
		gotIdentity, identityErr := item.UserDefinedTypeIdentity()
		if xv != pair[0] || yv != pair[1] || identityErr != nil || gotIdentity != identity {
			t.Fatalf("element %v = (%d,%d), identity=%q err=%v; want (%d,%d), identity=%q", indices, xv, yv, gotIdentity, identityErr, pair[0], pair[1], identity)
		}
	}
}

func TestDecodeDynamicVBAUDTArrayRejectsTruncatedPayload(t *testing.T) {
	layout, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	defaultPoint := runtime.UserDefinedValue("Point", map[string]runtime.Variant{"X": runtime.Long(0)})
	encoded, err := encodeVBAFileDynamicUDTArray(layout, mustDynamicPointArray(t, defaultPoint))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeVBAFileDynamicUDTArray(layout, defaultPoint, encoded[:len(encoded)-1]); err == nil {
		t.Fatal("expected truncated dynamic UDT array payload to be rejected")
	}
}

func mustDynamicPointArray(t *testing.T, element runtime.Variant) runtime.Variant {
	t.Helper()
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, element)
	if err != nil {
		t.Fatal(err)
	}
	return array
}


func TestVBAUDTLayoutEnforcesAndRestoresDeclarationIdentity(t *testing.T) {
	layout, err := NewVBAUDTLayout("Record", []VBAUDTFieldLayout{
		{Name: "Value", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	layout.TypeIdentity = "modulea.record"
	foreign := runtime.UserDefinedValueWithIdentity("Record", "moduleb.record", map[string]runtime.Variant{
		"Value": runtime.Long(7),
	})
	if _, err := EncodeVBAUDTValue(layout, foreign); err == nil {
		t.Fatal("same-named UDT from a different declaration was accepted")
	}
	foreignDestination := runtime.UserDefinedValueWithIdentity("Record", "moduleb.record", map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	if _, err := decodeVBAUDTInto(layout, foreignDestination, make([]byte, 4)); err == nil {
		t.Fatal("same-named foreign UDT destination was accepted by decode")
	}
	local := runtime.UserDefinedValueWithIdentity("Record", "modulea.record", map[string]runtime.Variant{
		"Value": runtime.Long(9),
	})
	data, err := EncodeVBAUDTValue(layout, local)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeVBAUDTValue(layout, data)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := decoded.UserDefinedTypeIdentity()
	if err != nil || identity != "modulea.record" {
		t.Fatalf("decoded identity = %q, %v; want modulea.record", identity, err)
	}
}

func TestVBAUDTNestedDecodeRestoresChildDeclarationIdentity(t *testing.T) {
	child, err := NewVBAUDTLayout("Point", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	child.TypeIdentity = "geometry.point"
	parent, err := NewVBAUDTLayout("Drawing", []VBAUDTFieldLayout{
		{Name: "Origin", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &child},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent.TypeIdentity = "geometry.drawing"
	value := runtime.UserDefinedValueWithIdentity("Drawing", "geometry.drawing", map[string]runtime.Variant{
		"Origin": runtime.UserDefinedValueWithIdentity("Point", "geometry.point", map[string]runtime.Variant{
			"X": runtime.Long(12),
		}),
	})
	data, err := EncodeVBAUDTValue(parent, value)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeVBAUDTValue(parent, data)
	if err != nil {
		t.Fatal(err)
	}
	parentIdentity, _ := decoded.UserDefinedTypeIdentity()
	origin, err := decoded.Field("Origin")
	if err != nil {
		t.Fatal(err)
	}
	childIdentity, _ := origin.UserDefinedTypeIdentity()
	x, err := origin.Field("X")
	if err != nil {
		t.Fatal(err)
	}
	xValue, _ := x.Int64()
	if parentIdentity != "geometry.drawing" || childIdentity != "geometry.point" || xValue != 12 {
		t.Fatalf("decoded identities/value = %q/%q/%d", parentIdentity, childIdentity, xValue)
	}
}


func TestLSetVBAUDTValueReinterpretsSourceBytesUsingDestinationLayout(t *testing.T) {
	sourceLayout, err := NewVBAUDTLayout("Packed", []VBAUDTFieldLayout{
		{Name: "Bits", Kind: runtime.LongKind, Offset: 0},
	})
	if err != nil { t.Fatal(err) }
	destinationLayout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Low", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "High", Kind: runtime.IntegerKind, Offset: 2},
	})
	if err != nil { t.Fatal(err) }
	source := runtime.UserDefinedValue("Packed", map[string]runtime.Variant{"Bits": runtime.Long(int32(0x00020001))})
	destination := runtime.UserDefinedValueWithIdentity("Pair", "project:module:Pair", map[string]runtime.Variant{
		"Low": runtime.Integer(0), "High": runtime.Integer(0),
	})
	got, err := LSetVBAUDTValue(destinationLayout, destination, sourceLayout, source)
	if err != nil { t.Fatalf("LSet: %v", err) }
	name, err := got.UserDefinedTypeName()
	if err != nil || name != "Pair" { t.Fatalf("destination type = %q, %v; want Pair", name, err) }
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "project:module:Pair" { t.Fatalf("destination identity = %q, %v", identity, err) }
	low, err := got.Field("Low")
	if err != nil { t.Fatal(err) }
	if value, _ := low.Int64(); value != 1 { t.Fatalf("Low = %d, want 1", value) }
	high, err := got.Field("High")
	if err != nil { t.Fatal(err) }
	if value, _ := high.Int64(); value != 2 { t.Fatalf("High = %d, want 2", value) }
}

func TestLSetVBAUDTValueRejectsDifferentStorageSizesAndDeclarations(t *testing.T) {
	sourceLayout, err := NewVBAUDTLayout("Source", []VBAUDTFieldLayout{{Name: "Value", Kind: runtime.LongKind, Offset: 0}})
	if err != nil { t.Fatal(err) }
	destinationLayout, err := NewVBAUDTLayout("Destination", []VBAUDTFieldLayout{{Name: "Value", Kind: runtime.DoubleKind, Offset: 0}})
	if err != nil { t.Fatal(err) }
	source := runtime.UserDefinedValue("Source", map[string]runtime.Variant{"Value": runtime.Long(1)})
	destination := runtime.UserDefinedValue("Destination", map[string]runtime.Variant{"Value": runtime.Double(0)})
	if _, err := LSetVBAUDTValue(destinationLayout, destination, sourceLayout, source); err == nil {
		t.Fatal("LSet accepted layouts with different byte sizes")
	}
	wrongSource := runtime.UserDefinedValue("Other", map[string]runtime.Variant{"Value": runtime.Long(1)})
	if _, err := LSetVBAUDTValue(sourceLayout, source, sourceLayout, wrongSource); err == nil {
		t.Fatal("LSet accepted a source value from a different UDT declaration")
	}
}


func TestLSetVBAUDTValuePreservesNestedDestinationDeclarationIdentity(t *testing.T) {
	sourceLayout, err := NewVBAUDTLayout("SourceRecord", []VBAUDTFieldLayout{{Name: "Raw", Kind: runtime.LongKind, Offset: 0}})
	if err != nil { t.Fatal(err) }
	sourceLayout.TypeIdentity = "project:module:SourceRecord"
	nestedLayout, err := NewVBAUDTLayout("Coordinates", []VBAUDTFieldLayout{
		{Name: "X", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "Y", Kind: runtime.IntegerKind, Offset: 2},
	})
	if err != nil { t.Fatal(err) }
	nestedLayout.TypeIdentity = "project:module:Coordinates"
	destinationLayout, err := NewVBAUDTLayout("DestinationRecord", []VBAUDTFieldLayout{
		{Name: "Point", Kind: runtime.UserDefinedKind, Offset: 0, Nested: &nestedLayout},
	})
	if err != nil { t.Fatal(err) }
	destinationLayout.TypeIdentity = "project:module:DestinationRecord"
	source := runtime.UserDefinedValueWithIdentity("SourceRecord", sourceLayout.TypeIdentity, map[string]runtime.Variant{"Raw": runtime.Long(int32(0x00020001))})
	point := runtime.UserDefinedValueWithIdentity("Coordinates", nestedLayout.TypeIdentity, map[string]runtime.Variant{"X": runtime.Integer(0), "Y": runtime.Integer(0)})
	destination := runtime.UserDefinedValueWithIdentity("DestinationRecord", destinationLayout.TypeIdentity, map[string]runtime.Variant{"Point": point})
	got, err := LSetVBAUDTValue(destinationLayout, destination, sourceLayout, source)
	if err != nil { t.Fatalf("LSet nested destination: %v", err) }
	parentIdentity, err := got.UserDefinedTypeIdentity()
	if err != nil || parentIdentity != destinationLayout.TypeIdentity { t.Fatalf("parent identity = %q, %v", parentIdentity, err) }
	gotPoint, err := got.Field("Point")
	if err != nil { t.Fatal(err) }
	pointIdentity, err := gotPoint.UserDefinedTypeIdentity()
	if err != nil || pointIdentity != nestedLayout.TypeIdentity { t.Fatalf("nested identity = %q, %v", pointIdentity, err) }
	for field, want := range map[string]int64{"X": 1, "Y": 2} {
		value, fieldErr := gotPoint.Field(field)
		if fieldErr != nil { t.Fatal(fieldErr) }
		actual, intErr := value.Int64()
		if intErr != nil || actual != want { t.Fatalf("Point.%s = %d, %v; want %d", field, actual, intErr, want) }
	}
}


func TestLSetVBAStringValueLeftAlignsPadsAndTruncates(t *testing.T) {
	for _, tc := range []struct{name, source, want string; length int}{
		{name:"pads", source:"ab", want:"ab   ", length:5},
		{name:"truncates", source:"abcdef", want:"abc", length:3},
		{name:"utf16 length", source:"A😀B", want:"A😀", length:3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := LSetVBAStringValue(runtime.String("old"), runtime.String(tc.source), tc.length)
			if err != nil { t.Fatal(err) }
			text, err := got.Text()
			if err != nil || text != tc.want { t.Fatalf("got %q, %v; want %q", text, err, tc.want) }
		})
	}
}

func TestLSetVBAStringValueRejectsInvalidOperands(t *testing.T) {
	if _, err := LSetVBAStringValue(runtime.String(""), runtime.Long(1), 4); err == nil {
		t.Fatal("expected non-string source rejection")
	}
	if _, err := LSetVBAStringValue(runtime.String(""), runtime.String("x"), 0); err == nil {
		t.Fatal("expected invalid fixed length rejection")
	}
}


func TestRSetVBAStringValueRightAlignsPadsAndTruncates(t *testing.T) {
	for _, tc := range []struct{name, source, want string; length int}{
		{name:"pads on left", source:"ab", want:"   ab", length:5},
		{name:"keeps rightmost characters", source:"abcdef", want:"def", length:3},
		{name:"utf16 width", source:"A😀B", want:"😀B", length:3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RSetVBAStringValue(runtime.String("old"), runtime.String(tc.source), tc.length)
			if err != nil { t.Fatal(err) }
			actual, err := got.Text()
			if err != nil || actual != tc.want { t.Fatalf("got %q, %v; want %q", actual, err, tc.want) }
		})
	}
}

func TestRSetVBAStringValueRejectsInvalidOperands(t *testing.T) {
	if _, err := RSetVBAStringValue(runtime.String(""), runtime.Long(1), 4); err == nil {
		t.Fatal("expected non-string source rejection")
	}
	if _, err := RSetVBAStringValue(runtime.String(""), runtime.String("x"), 0); err == nil {
		t.Fatal("expected invalid fixed length rejection")
	}
}
