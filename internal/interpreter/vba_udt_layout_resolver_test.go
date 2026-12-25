package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func TestBuildVBAUDTLayoutUsesExplicitABIProfileRecursively(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{
		Name: "LayoutTypes",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Child", Fields: []*ast.VariableDeclarator{
				udtField("Flag", "Byte"), udtField("Code", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "Parent", Fields: []*ast.VariableDeclarator{
				udtField("Prefix", "Byte"), udtField("Nested", "Child"), udtField("Tail", "Integer"),
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	profile := VBAUDTLayoutProfile{
		StructAlignment: 4,
		FieldAlignment: map[runtime.Kind]int{
			runtime.ByteKind: 1, runtime.IntegerKind: 2, runtime.LongKind: 4,
		},
	}
	layout, err := ctx.BuildVBAUDTLayout("LayoutTypes", "Parent", profile)
	if err != nil {
		t.Fatal(err)
	}
	if layout.Size != 16 {
		t.Fatalf("layout size = %d, want 16", layout.Size)
	}
	want := map[string]int{"Prefix": 0, "Nested": 4, "Tail": 12}
	for _, field := range layout.Fields {
		if offset := want[field.Name]; field.Offset != offset {
			t.Errorf("%s offset = %d, want %d", field.Name, field.Offset, offset)
		}
	}
	if layout.Fields[1].Nested == nil || layout.Fields[1].Nested.Size != 8 {
		t.Fatalf("nested layout = %#v, want Child size 8", layout.Fields[1].Nested)
	}
}

func TestBuildVBAUDTLayoutRequiresExplicitAlignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "MissingAlignment",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.BuildVBAUDTLayout("MissingAlignment", "Record", VBAUDTLayoutProfile{
		StructAlignment: 4,
		FieldAlignment: map[runtime.Kind]int{},
	})
	if err == nil || !strings.Contains(err.Error(), "missing alignment") {
		t.Fatalf("error = %v, want missing alignment", err)
	}
}

func TestBuildVBAUDTLayoutRejectsUnsupportedStorageMetadata(t *testing.T) {
	for _, field := range []*ast.VariableDeclarator{
		udtField("Text", "String"),
		{Name: "Values", Type: udtType("Long"), IsArray: true},
		{Name: "Any", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
	} {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		if err := ctx.RegisterModule(&ast.Module{
			Name: "Unsupported",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{field}},
			},
		}); err != nil {
			t.Fatal(err)
		}
		_, err := ctx.BuildVBAUDTLayout("Unsupported", "Record", VBAUDTLayoutProfile{
			StructAlignment: 4,
			FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4},
		})
		if err == nil {
			t.Fatalf("field %s: expected unsupported storage metadata error", field.Name)
		}
	}
}


func TestRegisterVBAUDTLayoutPreservesProfileTailPadding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{
		Name: "TailPadding",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Byte"),
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTLayout("TailPadding", "Record", VBAUDTLayoutProfile{
		StructAlignment: 8,
		FieldAlignment: map[runtime.Kind]int{runtime.ByteKind: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.Size != 8 {
		t.Fatalf("built size = %d, want 8 bytes including tail padding", layout.Size)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatal(err)
	}
	registered, exists := ctx.udtLayouts["identity:tailpadding.record"]
	if !exists {
		t.Fatal("identity-scoped layout was not registered")
	}
	if registered.Size != 8 || registered.TypeIdentity != "tailpadding.record" {
		t.Fatalf("registered layout = size %d identity %q; want size 8 and tailpadding.record", registered.Size, registered.TypeIdentity)
	}
}

func resolverInteger(value string) ast.Expression {
	return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
}

func TestBuildVBAUDTLayoutSupportsFixedArraysAndASCIIStrings(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{
		Name: "FixedStorage",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				udtField("Tag", "Byte"),
				{Name: "Samples", Type: udtType("Integer"), IsArray: true, Dimensions: []*ast.ArrayBound{
					{Upper: resolverInteger("2")},
					{Lower: resolverInteger("1"), Upper: resolverInteger("3")},
				}},
				{Name: "Label", Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("5")}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	profile := VBAUDTLayoutProfile{
		StructAlignment: 2,
		FixedStringEncoding: "ASCII",
		FieldAlignment: map[runtime.Kind]int{
			runtime.ByteKind: 1, runtime.IntegerKind: 2, runtime.StringKind: 1,
		},
	}
	layout, err := ctx.BuildVBAUDTLayout("FixedStorage", "Record", profile)
	if err != nil {
		t.Fatal(err)
	}
	if layout.Fields[1].Kind != runtime.ArrayKind || layout.Fields[1].Size != 18 {
		t.Fatalf("array field layout = %#v, want 18 bytes for 3x3 Integer values", layout.Fields[1])
	}
	if got := layout.Fields[1].ArrayBounds; len(got) != 2 || got[0] != (runtime.ArrayBound{Lower: 0, Upper: 2}) || got[1] != (runtime.ArrayBound{Lower: 1, Upper: 3}) {
		t.Fatalf("array bounds = %#v", got)
	}
	if layout.Fields[2].Kind != runtime.StringKind || layout.Fields[2].Size != 5 || layout.Fields[2].Encoding != "ASCII" {
		t.Fatalf("fixed String layout = %#v", layout.Fields[2])
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatalf("register resolved layout: %v", err)
	}
}

func TestBuildVBAUDTLayoutSupportsFixedStringArrays(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Name: "FixedStringArrays", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{
				Name: "Labels",
				Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("4")},
				IsArray: true,
				Dimensions: []*ast.ArrayBound{
					{Lower: resolverInteger("-1"), Upper: resolverInteger("1")},
					{Lower: resolverInteger("2"), Upper: resolverInteger("3")},
				},
			},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTLayout("FixedStringArrays", "Record", VBAUDTLayoutProfile{
		StructAlignment: 2,
		FixedStringEncoding: "ASCII",
		FieldAlignment: map[runtime.Kind]int{runtime.StringKind: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := layout.Fields[0]
	if field.Kind != runtime.ArrayKind || field.ElementKind != runtime.StringKind ||
		field.ElementSize != 4 || field.Encoding != "ASCII" || field.Size != 24 {
		t.Fatalf("fixed String array layout = %#v; want six 4-byte String elements", field)
	}
	if len(field.ArrayBounds) != 2 ||
		field.ArrayBounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) ||
		field.ArrayBounds[1] != (runtime.ArrayBound{Lower: 2, Upper: 3}) {
		t.Fatalf("fixed String array bounds = %#v", field.ArrayBounds)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatalf("register resolved fixed String array layout: %v", err)
	}

	array, err := runtime.ArrayWithBounds(field.ArrayBounds, runtime.String(""))
	if err != nil {
		t.Fatal(err)
	}
	values := []string{"A", "BC", "D", "EF", "GHI", "J"}
	flat := 0
	for first := int64(-1); first <= 1; first++ {
		for second := int64(2); second <= 3; second++ {
			if err := array.SetArrayAt([]int64{first, second}, runtime.String(values[flat])); err != nil {
				t.Fatal(err)
			}
			flat++
		}
	}
	encoded, err := layout.Encode(map[string]runtime.Variant{"Labels": array})
	if err != nil {
		t.Fatalf("encode resolved fixed String array: %v", err)
	}
	decoded, err := layout.Decode(encoded)
	if err != nil {
		t.Fatalf("decode resolved fixed String array: %v", err)
	}
	gotArray := decoded["Labels"]
	flat = 0
	for first := int64(-1); first <= 1; first++ {
		for second := int64(2); second <= 3; second++ {
			got, getErr := gotArray.ArrayAt([]int64{first, second})
			if getErr != nil {
				t.Fatal(getErr)
			}
			text, textErr := got.Text()
			want := values[flat] + strings.Repeat(" ", 4-len(values[flat]))
			if textErr != nil || text != want {
				t.Errorf("decoded Labels(%d, %d) = %q, %v; want %q", first, second, text, textErr, want)
			}
			flat++
		}
	}
}

func TestBuildVBAUDTLayoutResolvesParsedFixedStringArrayDeclaration(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("Type Record\n Labels(-1 To 1, 2 To 3) As String * 4\nEnd Type\n").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("ParsedStrings", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTLayout("ParsedStrings", "Record", VBAUDTLayoutProfile{
		StructAlignment: 1,
		FixedStringEncoding: "ASCII",
		FieldAlignment: map[runtime.Kind]int{runtime.StringKind: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := layout.Fields[0]
	if field.Kind != runtime.ArrayKind || field.ElementKind != runtime.StringKind ||
		field.ElementSize != 4 || field.Size != 24 ||
		len(field.ArrayBounds) != 2 ||
		field.ArrayBounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 1}) ||
		field.ArrayBounds[1] != (runtime.ArrayBound{Lower: 2, Upper: 3}) {
		t.Fatalf("parsed fixed String array layout = %#v", field)
	}
}

func TestBuildVBAUDTLayoutRejectsInvalidFixedStringArrayDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		field   *ast.VariableDeclarator
		profile VBAUDTLayoutProfile
	}{
		{
			name:    "missing dimensions",
			field:   &ast.VariableDeclarator{Name: "Labels", Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("4")}, IsArray: true},
			profile: VBAUDTLayoutProfile{StructAlignment: 1, FixedStringEncoding: "ASCII", FieldAlignment: map[runtime.Kind]int{runtime.StringKind: 1}},
		},
		{
			name:    "nonliteral upper bound",
			field:   &ast.VariableDeclarator{Name: "Labels", Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("4")}, IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: &ast.IdentifierExpression{Name: "COUNT"}}}},
			profile: VBAUDTLayoutProfile{StructAlignment: 1, FixedStringEncoding: "ASCII", FieldAlignment: map[runtime.Kind]int{runtime.StringKind: 1}},
		},
		{
			name:    "length exceeds VBA limit",
			field:   &ast.VariableDeclarator{Name: "Labels", Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("65527")}, IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: resolverInteger("1")}}},
			profile: VBAUDTLayoutProfile{StructAlignment: 1, FixedStringEncoding: "ASCII", FieldAlignment: map[runtime.Kind]int{runtime.StringKind: 1}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := ctx.RegisterModule(&ast.Module{Name: "InvalidFixedStringArray", Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{tc.field}},
			}}); err != nil {
				t.Fatal(err)
			}
			if _, err := ctx.BuildVBAUDTLayout("InvalidFixedStringArray", "Record", tc.profile); err == nil {
				t.Fatal("expected invalid fixed String array declaration to be rejected")
			}
		})
	}
}

func TestBuildVBAUDTLayoutSupportsFixedArraysOfNestedUDTs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{
		Name: "NestedArrays",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{
				udtField("X", "Long"), udtField("Y", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "Drawing", Fields: []*ast.VariableDeclarator{
				{Name: "Points", Type: udtType("Point"), IsArray: true, Dimensions: []*ast.ArrayBound{
					{Lower: resolverInteger("1"), Upper: resolverInteger("2")},
				}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTLayout("NestedArrays", "Drawing", VBAUDTLayoutProfile{
		StructAlignment: 4,
		FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	field := layout.Fields[0]
	if field.Kind != runtime.ArrayKind || field.ElementKind != runtime.UserDefinedKind {
		t.Fatalf("field layout = %#v, want array of UDT", field)
	}
	if field.ArrayElementNested == nil || field.ArrayElementNested.Name != "Point" || field.ArrayElementNested.Size != 8 {
		t.Fatalf("nested array element layout = %#v, want Point size 8", field.ArrayElementNested)
	}
	if field.Size != 16 || len(field.ArrayBounds) != 1 || field.ArrayBounds[0] != (runtime.ArrayBound{Lower: 1, Upper: 2}) {
		t.Fatalf("array layout size/bounds = %d/%#v, want 16 bytes and 1 To 2", field.Size, field.ArrayBounds)
	}
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil {
		t.Fatalf("register nested UDT array layout: %v", err)
	}
}

func TestBuildVBAUDTLayoutRejectsNonLiteralArrayBoundsAndUnprofiledStrings(t *testing.T) {
	for _, tc := range []struct {
		name string
		field *ast.VariableDeclarator
		profile VBAUDTLayoutProfile
	}{
		{
			name: "symbolic array bound",
			field: &ast.VariableDeclarator{Name: "Items", Type: udtType("Long"), IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: &ast.IdentifierExpression{Name: "MAX_ITEMS"}}}},
			profile: VBAUDTLayoutProfile{StructAlignment: 4, FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4}},
		},
		{
			name: "missing string encoding",
			field: &ast.VariableDeclarator{Name: "Text", Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("8")}},
			profile: VBAUDTLayoutProfile{StructAlignment: 4, FieldAlignment: map[runtime.Kind]int{runtime.StringKind: 1}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := ctx.RegisterModule(&ast.Module{Name: "InvalidStorage", Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{tc.field}},
			}}); err != nil {
				t.Fatal(err)
			}
			if _, err := ctx.BuildVBAUDTLayout("InvalidStorage", "Record", tc.profile); err == nil {
				t.Fatal("expected explicit unsupported metadata error")
			}
		})
	}
}


func TestBuildVBAUDTLayoutRejectsNonStorageKindsInABIProfile(t *testing.T) {
	for _, kind := range []runtime.Kind{runtime.EmptyKind, runtime.ArrayKind, runtime.UserDefinedKind} {
		t.Run(kind.String(), func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := ctx.RegisterModule(&ast.Module{
				Name: "InvalidProfileKind",
				Declarations: []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
						udtField("Value", "Long"),
					}},
				},
			}); err != nil {
				t.Fatal(err)
			}
			_, err := ctx.BuildVBAUDTLayout("InvalidProfileKind", "Record", VBAUDTLayoutProfile{
				StructAlignment: 4,
				FieldAlignment: map[runtime.Kind]int{
					runtime.LongKind: 4,
					kind:             4,
				},
			})
			if err == nil || !strings.Contains(err.Error(), "not a supported scalar or fixed String") {
				t.Fatalf("error = %v, want unsupported profile kind rejection", err)
			}
		})
	}
}

func TestIsVBAUDTProfileFieldKindMatchesFixedRecordCodec(t *testing.T) {
	for _, kind := range []runtime.Kind{
		runtime.ByteKind, runtime.IntegerKind, runtime.BooleanKind,
		runtime.LongKind, runtime.SingleKind, runtime.ErrorKind,
		runtime.DecimalKind, runtime.LongLongKind, runtime.CurrencyKind,
		runtime.DoubleKind, runtime.DateKind, runtime.StringKind,
	} {
		if !isVBAUDTProfileFieldKind(kind) {
			t.Errorf("kind %s should be accepted by the explicit layout profile", kind)
		}
	}
	for _, kind := range []runtime.Kind{runtime.EmptyKind, runtime.ArrayKind, runtime.UserDefinedKind} {
		if isVBAUDTProfileFieldKind(kind) {
			t.Errorf("kind %s should not be accepted as a profile key", kind)
		}
	}
}


func TestBuildVBAUDTLayoutCarriesOwningDeclarationIdentityRecursively(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Name: "IdentityLayouts", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Point", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("X", "Long")}},
		&ast.UserTypeDeclaration{Name: "Drawing", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Origin", "Point")}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTLayout("IdentityLayouts", "Drawing", VBAUDTLayoutProfile{
		StructAlignment: 4,
		FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.TypeIdentity != "identitylayouts.drawing" {
		t.Fatalf("parent identity = %q", layout.TypeIdentity)
	}
	if len(layout.Fields) != 1 || layout.Fields[0].Nested == nil || layout.Fields[0].Nested.TypeIdentity != "identitylayouts.point" {
		t.Fatalf("nested layout identity = %#v", layout.Fields)
	}
}

func TestRegisterAndResolveSameNamedPrivateUDTLayoutsByIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, module := range []*ast.Module{
		{Name: "FirstOwner", Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("First", "Long")}},
		}},
		{Name: "SecondOwner", Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PrivateAccess, Fields: []*ast.VariableDeclarator{udtField("Second", "Long")}},
		}},
	} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
	}
	profile := VBAUDTLayoutProfile{StructAlignment: 4, FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4}}
	first, err := ctx.BuildVBAUDTLayout("FirstOwner", "Record", profile)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.BuildVBAUDTLayout("SecondOwner", "Record", profile)
	if err != nil {
		t.Fatal(err)
	}
	if first.TypeIdentity == second.TypeIdentity {
		t.Fatalf("same-named private layouts share identity %q", first.TypeIdentity)
	}
	if err := ctx.RegisterVBAUDTLayout(first); err != nil {
		t.Fatalf("register first layout: %v", err)
	}
	if err := ctx.RegisterVBAUDTLayout(second); err != nil {
		t.Fatalf("register second layout: %v", err)
	}
	firstValue := runtime.UserDefinedValueWithIdentity("Record", first.TypeIdentity, map[string]runtime.Variant{"First": runtime.Long(1)})
	secondValue := runtime.UserDefinedValueWithIdentity("Record", second.TypeIdentity, map[string]runtime.Variant{"Second": runtime.Long(2)})
	gotFirst, ok := ctx.registeredVBAUDTLayout(firstValue)
	if !ok || gotFirst.TypeIdentity != first.TypeIdentity || gotFirst.Fields[0].Name != "First" {
		t.Fatalf("first identity lookup = %#v, %v", gotFirst, ok)
	}
	gotSecond, ok := ctx.registeredVBAUDTLayout(secondValue)
	if !ok || gotSecond.TypeIdentity != second.TypeIdentity || gotSecond.Fields[0].Name != "Second" {
		t.Fatalf("second identity lookup = %#v, %v", gotSecond, ok)
	}
	foreign := runtime.UserDefinedValueWithIdentity("Record", "othermodule.record", map[string]runtime.Variant{"First": runtime.Long(1)})
	if _, ok := ctx.registeredVBAUDTLayout(foreign); ok {
		t.Fatal("layout lookup accepted an unregistered declaration identity")
	}
}
func TestBuildVBAUDTLayoutUsesLongStorageForEnumFieldsAndArrays(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Name: "EnumStorage", Declarations: []ast.Declaration{
		&ast.EnumDeclaration{Name: "Status", Access: ast.PrivateAccess, Members: []*ast.EnumMember{{Name: "Ready"}, {Name: "Done"}}},
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("Current", "Status"),
			{Name: "History", Type: udtType("Status"), IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: resolverInteger("2")}}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	profile := VBAUDTLayoutProfile{StructAlignment: 4, FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4}}
	layout, err := ctx.BuildVBAUDTLayout("EnumStorage", "Record", profile)
	if err != nil { t.Fatal(err) }
	if layout.Fields[0].Kind != runtime.LongKind || layout.Fields[0].Size != 4 {
		t.Fatalf("Enum scalar storage = %s/%d, want Long/4", layout.Fields[0].Kind, layout.Fields[0].Size)
	}
	if layout.Fields[1].Kind != runtime.ArrayKind || layout.Fields[1].ElementKind != runtime.LongKind || layout.Fields[1].Size != 12 {
		t.Fatalf("Enum array storage = %#v, want three Long elements (12 bytes)", layout.Fields[1])
	}
	if layout.Size != 16 { t.Fatalf("record size = %d, want 16", layout.Size) }
}
func TestVBAUDTEnumFieldRoundTripPreservesDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Name: "EnumRoundTrip", Declarations: []ast.Declaration{
		&ast.EnumDeclaration{Name: "State", Access: ast.PrivateAccess, Members: []*ast.EnumMember{{Name: "Ready"}, {Name: "Done"}}},
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			udtField("Current", "State"),
			{Name: "History", Type: udtType("State"), IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: resolverInteger("1")}}},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTLayout("EnumRoundTrip", "Record", VBAUDTLayoutProfile{StructAlignment: 4, FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4}})
	if err != nil { t.Fatal(err) }
	identity := layout.Fields[0].EnumTypeIdentity
	if identity == "" || identity != layout.Fields[1].ElementEnumTypeIdentity { t.Fatalf("Enum identities are missing or inconsistent: %#v", layout.Fields) }
	current, err := runtime.Long(1).WithEnumType("State", identity)
	if err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, current)
	if err != nil { t.Fatal(err) }
	second, err := runtime.Long(2).WithEnumType("State", identity)
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{1}, second); err != nil { t.Fatal(err) }
	value := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{"Current": current, "History": array})
	encoded, err := EncodeVBAUDTValue(layout, value)
	if err != nil { t.Fatal(err) }
	decoded, err := DecodeVBAUDTValue(layout, encoded)
	if err != nil { t.Fatal(err) }
	gotCurrent, err := decoded.Field("Current")
	if err != nil { t.Fatal(err) }
	name, gotIdentity, ok := gotCurrent.EnumType()
	if !ok || name != "State" || gotIdentity != identity { t.Fatalf("decoded scalar Enum = %q/%q/%v", name, gotIdentity, ok) }
	gotArray, err := decoded.Field("History")
	if err != nil { t.Fatal(err) }
	gotElement, err := gotArray.ArrayAt([]int64{1})
	if err != nil { t.Fatal(err) }
	name, gotIdentity, ok = gotElement.EnumType()
	if !ok || name != "State" || gotIdentity != identity { t.Fatalf("decoded array Enum = %q/%q/%v", name, gotIdentity, ok) }
	if _, err := EncodeVBAUDTValue(layout, runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{"Current": runtime.Long(1), "History": array})); err == nil { t.Fatal("encoder accepted untagged Long for Enum field") }
	foreign, _ := runtime.Long(1).WithEnumType("State", "foreign.state")
	if _, err := EncodeVBAUDTValue(layout, runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{"Current": foreign, "History": array})); err == nil { t.Fatal("encoder accepted foreign Enum declaration identity") }
}


func TestBuildVBAUDTStreamLayoutResolvesDeclarationOrderAndArrays(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Name: "StreamTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Child", Fields: []*ast.VariableDeclarator{
			{Name: "Code", Type: &ast.TypeReference{Name: "Long"}},
		}},
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Prefix", Type: &ast.TypeReference{Name: "Byte"}},
			{Name: "Label", Type: &ast.TypeReference{Name: "String", FixedLength: resolverInteger("8")}},
			{Name: "AnyValue", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			{Name: "Samples", Type: &ast.TypeReference{Name: "Long"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: resolverInteger("1"), Upper: resolverInteger("2")}}},
			{Name: "LiveValues", Type: &ast.TypeReference{Name: "Integer"}, IsArray: true},
			{Name: "Nested", Type: &ast.TypeReference{Name: "Child"}},
			{Name: "NestedItems", Type: &ast.TypeReference{Name: "Child"}, IsArray: true},
		}},
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTStreamLayout("StreamTypes", "Record")
	if err != nil {
		t.Fatal(err)
	}
	if layout.TypeIdentity == "" || len(layout.Fields) != 7 {
		t.Fatalf("layout identity/field count = %q/%d", layout.TypeIdentity, len(layout.Fields))
	}
	if got := layout.Fields[0].Name; got != "Prefix" {
		t.Fatalf("first member = %q, want declaration order Prefix", got)
	}
	if field := layout.Fields[1]; field.Kind != runtime.StringKind || field.FixedStringSize != 8 || field.Encoding != "ANSI" {
		t.Fatalf("fixed String field = %#v", field)
	}
	if field := layout.Fields[2]; !field.Variant {
		t.Fatalf("Variant field = %#v", field)
	}
	if field := layout.Fields[3]; !field.FixedArray || field.ElementKind != runtime.LongKind || len(field.ArrayBounds) != 1 || field.ArrayBounds[0] != (runtime.ArrayBound{Lower: 1, Upper: 2}) {
		t.Fatalf("fixed array field = %#v", field)
	}
	if field := layout.Fields[4]; !field.DynamicArray || field.ElementKind != runtime.IntegerKind {
		t.Fatalf("dynamic array field = %#v", field)
	}
	if field := layout.Fields[5]; field.Kind != runtime.UserDefinedKind || field.Nested == nil || field.Nested.TypeIdentity == "" {
		t.Fatalf("nested UDT field = %#v", field)
	}
	if field := layout.Fields[6]; !field.DynamicArray || field.ElementKind != runtime.UserDefinedKind || field.ElementNested == nil {
		t.Fatalf("dynamic nested UDT array field = %#v", field)
	}
}

func TestBuildVBAUDTStreamLayoutRejectsVariableStringAndRecursiveUDT(t *testing.T) {
	for _, tc := range []struct {
		name         string
		decls        []ast.Declaration
		wantRegister string
		wantLayout   string
	}{
		{
			name: "variable string",
			decls: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
					{Name: "Text", Type: &ast.TypeReference{Name: "String"}},
				}},
			},
			wantLayout: "fixed integer width",
		},
		{
			name: "recursive",
			decls: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
					{Name: "Next", Type: &ast.TypeReference{Name: "Record"}},
				}},
			},
			// RegisterModule now rejects recursive by-value UDT declarations
			// globally, before a stream layout can be requested.
			wantRegister: "recursive VBA UDT",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			err := ctx.RegisterModule(&ast.Module{Name: "InvalidStream", Declarations: tc.decls})
			if tc.wantRegister != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantRegister) {
					t.Fatalf("RegisterModule error = %v, want substring %q", err, tc.wantRegister)
				}
				return
			}
			if err != nil {
				t.Fatalf("RegisterModule: %v", err)
			}
			_, err = ctx.BuildVBAUDTStreamLayout("InvalidStream", "Record")
			if err == nil || !strings.Contains(err.Error(), tc.wantLayout) {
				t.Fatalf("BuildVBAUDTStreamLayout error = %v, want substring %q", err, tc.wantLayout)
			}
		})
	}
}


func TestRegisterVBAUDTStreamLayoutScopesByDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{Name: "StreamRegistry", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "First", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Second", Type: &ast.TypeReference{Name: "Byte"}},
		}},
	}}); err != nil {
		t.Fatal(err)
	}
	layout, err := ctx.BuildVBAUDTStreamLayout("StreamRegistry", "Record")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterVBAUDTStreamLayout(layout); err != nil {
		t.Fatal(err)
	}
	layout.Fields[0].Name = "Mutated"
	stored, ok := ctx.registeredVBAUDTStreamLayout(layout.TypeIdentity)
	if !ok || stored.Fields[0].Name != "First" {
		t.Fatalf("registered snapshot = %#v, found=%v", stored, ok)
	}
	if _, ok := ctx.registeredVBAUDTStreamLayout("foreign.record"); ok {
		t.Fatal("lookup accepted a foreign declaration identity")
	}
	wrongOrder := stored
	wrongOrder.Fields = append([]VBAUDTStreamField(nil), stored.Fields...)
	wrongOrder.Fields[0].Name, wrongOrder.Fields[1].Name = "Second", "First"
	if err := ctx.RegisterVBAUDTStreamLayout(wrongOrder); err == nil {
		t.Fatal("registration accepted fields in a different declaration order")
	}
	wrongShape := stored
	wrongShape.Fields = append([]VBAUDTStreamField(nil), stored.Fields...)
	wrongShape.Fields[0].Kind = runtime.IntegerKind
	if err := ctx.RegisterVBAUDTStreamLayout(wrongShape); err == nil {
		t.Fatal("registration accepted a field with a different declared type")
	}
	if err := ctx.RegisterVBAUDTStreamLayout(VBAUDTStreamLayout{Name: "Record", Fields: stored.Fields}); err == nil {
		t.Fatal("registration accepted a layout without declaration identity")
	}
}
