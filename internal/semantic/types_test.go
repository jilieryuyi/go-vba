package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func TestResolveTypeReferenceIntrinsicAndVariantTypes(t *testing.T) {
	model, _ := project.New("Types")
	_, _ = model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Long", "String", "Date", "Currency"} {
		got, err := scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: name})
		if err != nil || got.Kind != IntrinsicType {
			t.Errorf("%s = %#v, %v; want intrinsic", name, got, err)
		}
	}
	got, err := scopes.ResolveTypeReference("Main", &ast.TypeReference{IsVariant: true})
	if err != nil || got.Kind != VariantType {
		t.Fatalf("Variant = %#v, %v", got, err)
	}
	got, err = scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "Object", IsObject: true})
	if err != nil || got.Kind != ObjectType {
		t.Fatalf("Object = %#v, %v", got, err)
	}
}

func TestResolveTypeReferenceProjectDeclarationsAndVisibility(t *testing.T) {
	model, _ := project.New("Types")
	_, _ = model.AddModule(&ast.Module{
		Name: "Definitions", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color"},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "InternalPoint"},
		},
	}, "Definitions.bas")
	_, _ = model.AddModule(&ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}, "Customer.cls")
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		kind TypeKind
	}{
		{"Color", EnumType},
		{"Point", UserDefinedType},
		{"Customer", ClassInstanceType},
	}
	for _, tc := range cases {
		got, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: tc.name})
		if err != nil || got.Kind != tc.kind {
			t.Errorf("%s = %#v, %v; want kind %v", tc.name, got, err, tc.kind)
		}
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "InternalPoint"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("private UDT from another module error = %v, want unknown type", err)
	}
	if _, err := scopes.ResolveTypeReference("Definitions", &ast.TypeReference{Name: "InternalPoint"}); err != nil {
		t.Fatalf("private UDT in declaring module should resolve: %v", err)
	}
}

func TestResolveTypeReferenceRejectsAmbiguousAndNonTypeNames(t *testing.T) {
	model, _ := project.New("Types")
	for _, moduleName := range []string{"First", "Second"} {
		_, _ = model.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "State"},
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "DoWork", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas")
	}
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "State"}); !errors.Is(err, ErrAmbiguousType) {
		t.Fatalf("ambiguous type error = %v, want ErrAmbiguousType", err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "DoWork"}); !errors.Is(err, ErrInvalidTypeTarget) {
		t.Fatalf("procedure as type error = %v, want ErrInvalidTypeTarget", err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "Decimal"}); !errors.Is(err, ErrInvalidTypeTarget) {
		t.Fatalf("Decimal declared type error = %v, want ErrInvalidTypeTarget", err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "MissingType"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("unknown type error = %v, want ErrUnknownType", err)
	}
}

func TestAnalyzeProjectSemanticsReportsUnknownTypeWithoutOptionExplicit(t *testing.T) {
	model, _ := project.New("Consumer")
	unknown := &ast.TypeReference{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "MissingRecord",
	}
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "value", Type: unknown},
			}},
		},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one type diagnostic", analysis.Diagnostics)
	}
	diagnostic := analysis.Diagnostics[0]
	if diagnostic.Code != "SEM014" {
		t.Fatalf("diagnostic code = %q, want SEM014", diagnostic.Code)
	}
	if diagnostic.Span != unknown.GetSpan() {
		t.Fatalf("diagnostic span = %#v, want type reference span %#v", diagnostic.Span, unknown.GetSpan())
	}
}

func TestAnalyzeProjectSemanticsResolvesImportedEnumAndUserType(t *testing.T) {
	library, _ := project.New("Library")
	library.GUID = "{LIBRARY-TYPES-GUID}"
	_, err := library.AddModule(&ast.Module{
		Name: "API", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color"},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
		},
	}, "API.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	colorType := &ast.TypeReference{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Color"}
	pointType := &ast.TypeReference{NodeBase: ast.NodeBase{Span: testSpan()}, Name: "Point"}
	_, err = consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "selectedColor", Type: colorType},
				{Name: "origin", Type: pointType},
			}},
		},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics for imported types: %#v", analysis.Diagnostics)
	}
	for _, reference := range []*ast.TypeReference{colorType, pointType} {
		got, err := analysis.Scopes.ResolveTypeReference("Main", reference)
		if err != nil {
			t.Fatalf("resolve imported type %s: %v", reference.Name, err)
		}
		if got.Symbol == nil || got.Symbol.ModuleName != "API" {
			t.Fatalf("resolved imported type = %#v, want API declaration", got)
		}
		if got.ProjectIdentity != library.Identity() {
			t.Fatalf("resolved imported ProjectIdentity = %q, want %q", got.ProjectIdentity, library.Identity())
		}
	}
}

func TestResolveImportedEnumMembersAndUDTFields(t *testing.T) {
	library, _ := project.New("Library")
	_, err := library.AddModule(&ast.Module{
		Name: "API", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color", Members: []*ast.EnumMember{
				{Name: "Red"}, {Name: "Blue"},
			}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point", Fields: []*ast.VariableDeclarator{
				{Name: "X", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "Y", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}, "API.bas")
	if err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	_, err = consumer.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	enumMember, err := analysis.Scopes.ResolveEnumMember("Main", "Color", "red")
	if err != nil || enumMember.Name != "Red" || enumMember.Kind != EnumMemberSymbol {
		t.Fatalf("imported Enum member = %#v, %v", enumMember, err)
	}
	if enumMember.ProjectIdentity != library.Identity() || enumMember.ContainerName != "Color" ||
		enumMember.DeclarationScope == nil || enumMember.DeclarationScope.Name != "API" {
		t.Fatalf("imported Enum member lost declaration provenance: %#v", enumMember)
	}
	field, err := analysis.Scopes.ResolveUDTField("Main", "Point", "x")
	if err != nil || field.Name != "X" || field.Kind != VariableSymbol {
		t.Fatalf("imported UDT field = %#v, %v", field, err)
	}
	if field.ProjectIdentity != library.Identity() || field.ContainerName != "Point" ||
		field.DeclarationScope == nil || field.DeclarationScope.Name != "API" {
		t.Fatalf("imported UDT field lost declaration provenance: %#v", field)
	}
	if _, err := analysis.Scopes.ResolveEnumMember("Main", "Color", "Green"); !errors.Is(err, ErrUnknownEnumMember) {
		t.Fatalf("unknown Enum member error = %v", err)
	}
	if _, err := analysis.Scopes.ResolveUDTField("Main", "Point", "Z"); !errors.Is(err, ErrUnknownUDTField) {
		t.Fatalf("unknown UDT field error = %v", err)
	}
	if _, err := analysis.Scopes.ResolveUDTField("Main", "Color", "Red"); !errors.Is(err, ErrNotUserDefinedType) {
		t.Fatalf("Enum used as UDT error = %v", err)
	}
}


func TestResolvedTypeIdentityKeyUsesDeclarationProvenance(t *testing.T) {
	first := ResolvedType{Name: "Point", Kind: UserDefinedType, ProjectIdentity: "{PROJECT-A}", ModuleName: "Geometry"}
	equivalent := ResolvedType{Name: "point", Kind: UserDefinedType, ProjectIdentity: "{PROJECT-A}", ModuleName: "geometry"}
	otherModule := ResolvedType{Name: "Point", Kind: UserDefinedType, ProjectIdentity: "{PROJECT-A}", ModuleName: "Graphics"}
	otherProject := ResolvedType{Name: "Point", Kind: UserDefinedType, ProjectIdentity: "{PROJECT-B}", ModuleName: "Geometry"}
	otherKind := ResolvedType{Name: "Point", Kind: EnumType, ProjectIdentity: "{PROJECT-A}", ModuleName: "Geometry"}

	if first.IdentityKey() != equivalent.IdentityKey() {
		t.Fatal("case-insensitive equivalent UDT descriptors produced different identities")
	}
	for label, candidate := range map[string]ResolvedType{
		"other module": otherModule,
		"other project": otherProject,
		"other declaration kind": otherKind,
	} {
		if first.IdentityKey() == candidate.IdentityKey() {
			t.Errorf("%s incorrectly shared UDT identity", label)
		}
	}
}

func TestResolvedTypeIdentityKeyCanonicalizesBuiltinsAndSeparatesExternalLibraries(t *testing.T) {
	longUpper := ResolvedType{Name: "Long", Kind: IntrinsicType}
	longLower := ResolvedType{Name: "long", Kind: IntrinsicType}
	if longUpper.IdentityKey() != longLower.IdentityKey() {
		t.Fatal("intrinsic type identity must be case-insensitive")
	}

	firstExternal := ResolvedType{Name: "IRecord", Kind: ExternalLibraryType, ProjectIdentity: "{LIB-A}", ModuleName: "Records"}
	equivalentExternal := ResolvedType{Name: "irecord", Kind: ExternalLibraryType, ProjectIdentity: "{LIB-A}", ModuleName: "records"}
	otherExternal := ResolvedType{Name: "IRecord", Kind: ExternalLibraryType, ProjectIdentity: "{LIB-B}", ModuleName: "Records"}
	if firstExternal.IdentityKey() != equivalentExternal.IdentityKey() {
		t.Fatal("equivalent external type descriptors produced different identities")
	}
	if firstExternal.IdentityKey() == otherExternal.IdentityKey() {
		t.Fatal("same-named external types from different libraries shared identity")
	}
}


func TestArrayTypeDescriptorValidatesRankAndBounds(t *testing.T) {
	longType := ResolvedType{Name: "Long", Kind: IntrinsicType}
	cases := []struct {
		name string
		array ArrayTypeDescriptor
	}{
		{"fixed array requires rank", ArrayTypeDescriptor{Element: longType}},
		{"negative rank", ArrayTypeDescriptor{Element: longType, Rank: -1, Dynamic: true}},
		{"bound count must match rank", ArrayTypeDescriptor{Element: longType, Rank: 2, Bounds: []ArrayDimension{{Lower: 0, Upper: 2}}}},
		{"invalid inclusive bounds", ArrayTypeDescriptor{Element: longType, Rank: 1, Bounds: []ArrayDimension{{Lower: 3, Upper: 2}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.array.Validate(); !errors.Is(err, ErrInvalidArrayType) {
				t.Fatalf("Validate() = %v, want ErrInvalidArrayType", err)
			}
		})
	}
	if err := (ArrayTypeDescriptor{Element: longType, Dynamic: true}).Validate(); err != nil {
		t.Fatalf("unranked dynamic array should be valid: %v", err)
	}
}

func TestArrayTypeDescriptorCompatibilityUsesElementIdentityRankAndBounds(t *testing.T) {
	long := ResolvedType{Name: "Long", Kind: IntrinsicType}
	otherLong := ResolvedType{Name: "long", Kind: IntrinsicType}
	foreignRecord := ResolvedType{Name: "Record", Kind: UserDefinedType, ProjectIdentity: "ProjectB", ModuleName: "Types"}
	localRecord := ResolvedType{Name: "Record", Kind: UserDefinedType, ProjectIdentity: "ProjectA", ModuleName: "Types"}

	base := ArrayTypeDescriptor{Element: long, Rank: 2, Bounds: []ArrayDimension{{Lower: 1, Upper: 3}, {Lower: -2, Upper: 2}}}
	equivalent := ArrayTypeDescriptor{Element: otherLong, Rank: 2, Bounds: []ArrayDimension{{Lower: 1, Upper: 3}, {Lower: -2, Upper: 2}}}
	if !base.CompatibleWith(equivalent) {
		t.Fatal("case-insensitive intrinsic element type and identical shape should be compatible")
	}
	mismatch := []struct {
		name string
		array ArrayTypeDescriptor
	}{
		{"rank", ArrayTypeDescriptor{Element: long, Rank: 1, Bounds: []ArrayDimension{{Lower: 1, Upper: 3}}}},
		{"first lower bound", ArrayTypeDescriptor{Element: long, Rank: 2, Bounds: []ArrayDimension{{Lower: 0, Upper: 3}, {Lower: -2, Upper: 2}}}},
		{"second upper bound", ArrayTypeDescriptor{Element: long, Rank: 2, Bounds: []ArrayDimension{{Lower: 1, Upper: 3}, {Lower: -2, Upper: 3}}}},
		{"different UDT project", ArrayTypeDescriptor{Element: foreignRecord, Rank: 2, Bounds: base.Bounds}},
	}
	for _, tc := range mismatch {
		if base.CompatibleWith(tc.array) {
			t.Errorf("%s mismatch was accepted", tc.name)
		}
	}
	if (ArrayTypeDescriptor{Element: localRecord, Rank: 1, Dynamic: true}).CompatibleWith(
		ArrayTypeDescriptor{Element: foreignRecord, Rank: 1, Dynamic: true},
	) {
		t.Fatal("same-named UDTs from different projects must not share array element identity")
	}
}

func TestDynamicArrayShapeCanBeCompletedWithoutChangingElementType(t *testing.T) {
	element := ResolvedType{Name: "String", Kind: IntrinsicType}
	unranked := ArrayTypeDescriptor{Element: element, Dynamic: true}
	ranked := ArrayTypeDescriptor{Element: element, Rank: 3, Dynamic: true}
	if !unranked.CompatibleWith(ranked) {
		t.Fatal("unranked dynamic declaration should accept a later known rank")
	}
	if ranked.CompatibleWith(ArrayTypeDescriptor{Element: element, Rank: 2, Dynamic: true}) {
		t.Fatal("two different known dynamic ranks must not be compatible")
	}
}


func TestFixedAndDynamicArrayDeclarationsAreNotInterchangeable(t *testing.T) {
	element := ResolvedType{Name: "Long", Kind: IntrinsicType}
	fixed := ArrayTypeDescriptor{Element: element, Rank: 1, Bounds: []ArrayDimension{{Lower: 0, Upper: 4}}}
	dynamic := ArrayTypeDescriptor{Element: element, Rank: 1, Dynamic: true}
	if fixed.CompatibleWith(dynamic) || dynamic.CompatibleWith(fixed) {
		t.Fatal("fixed and dynamic array declarations must remain distinct")
	}
	if err := (ArrayTypeDescriptor{Element: element, Rank: 1}).Validate(); !errors.Is(err, ErrInvalidArrayType) {
		t.Fatalf("fixed array without bounds = %v, want ErrInvalidArrayType", err)
	}
}


func TestResolveArrayTypeDescriptorUsesModuleOptionBaseAndResolvedElementType(t *testing.T) {
	model, _ := project.New("ArraySemantics")
	_, err := model.AddModule(&ast.Module{
		Name: "OneBased", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "base", Value: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}}}},
		Declarations: []ast.Declaration{&ast.EnumDeclaration{Name: "Mode"}},
	}, "OneBased.bas")
	if err != nil { t.Fatal(err) }
	_, err = model.AddModule(&ast.Module{Name: "ZeroBased", Kind: ast.StandardModule}, "ZeroBased.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	literal := func(value string) ast.Expression { return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}} }
	declaration := &ast.VariableDeclarator{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{Upper: literal("9")}, {Lower: literal("-2"), Upper: literal("2")}}}
	one, err := scopes.ResolveArrayTypeDescriptor("OneBased", declaration)
	if err != nil { t.Fatal(err) }
	if one.Element.Kind != IntrinsicType || one.Rank != 2 || one.Bounds[0] != (ArrayDimension{Lower: 1, Upper: 9}) || one.Bounds[1] != (ArrayDimension{Lower: -2, Upper: 2}) {
		t.Fatalf("one-based descriptor = %#v", one)
	}
	zero, err := scopes.ResolveArrayTypeDescriptor("ZeroBased", declaration)
	if err != nil { t.Fatal(err) }
	if zero.Bounds[0].Lower != 0 { t.Fatalf("default lower bound = %d, want 0", zero.Bounds[0].Lower) }
}

func TestResolveArrayTypeDescriptorDistinguishesDynamicAndEnumArrays(t *testing.T) {
	model, _ := project.New("ArraySemantics")
	_, _ = model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule, Declarations: []ast.Declaration{&ast.EnumDeclaration{Name: "Mode"}}}, "Main.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	dynamic, err := scopes.ResolveArrayTypeDescriptor("Main", &ast.VariableDeclarator{Name: "items", IsArray: true, Type: &ast.TypeReference{Name: "Mode"}})
	if err != nil { t.Fatal(err) }
	if !dynamic.Dynamic || dynamic.Rank != 0 || dynamic.Element.Kind != EnumType {
		t.Fatalf("dynamic enum array descriptor = %#v", dynamic)
	}
}

func TestResolveArrayTypeDescriptorRejectsNonConstantAndInvalidBounds(t *testing.T) {
	model, _ := project.New("ArraySemantics")
	_, _ = model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	literal := func(value string) ast.Expression { return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}} }
	cases := []*ast.VariableDeclarator{
		{Name: "unknown", IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: &ast.IdentifierExpression{Name: "Limit"}}}},
		{Name: "inverted", IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: literal("5"), Upper: literal("2")}}},
		{Name: "unknown type", IsArray: true, Type: &ast.TypeReference{Name: "Missing"}, Dimensions: []*ast.ArrayBound{{Upper: literal("3")}}},
	}
	for _, declaration := range cases {
		if _, err := scopes.ResolveArrayTypeDescriptor("Main", declaration); !errors.Is(err, ErrInvalidArrayType) {
			t.Errorf("%s: got %v, want ErrInvalidArrayType", declaration.Name, err)
		}
	}
}


func TestResolveNestedUDTFieldPath(t *testing.T) {
	model, _ := project.New("NestedTypes")
	_, err := model.AddModule(&ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Address", Fields: []*ast.VariableDeclarator{
				{Name: "PostalCode", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Customer", Fields: []*ast.VariableDeclarator{
				{Name: "Home", Type: &ast.TypeReference{Name: "Address"}},
			}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Order", Fields: []*ast.VariableDeclarator{
				{Name: "Buyer", Type: &ast.TypeReference{Name: "Customer"}},
			}},
		},
	}, "Records.bas")
	if err != nil { t.Fatal(err) }
	_, err = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	got, err := scopes.ResolveUDTFieldPath("Consumer", "Order", "Buyer", "Home", "PostalCode")
	if err != nil { t.Fatal(err) }
	if got.Field == nil || got.Field.Name != "PostalCode" || got.Type.Kind != IntrinsicType || normalizeName(got.Type.Name) != "long" {
		t.Fatalf("nested field resolution = %#v, want PostalCode As Long", got)
	}
}

func TestResolveNestedUDTFieldPathRejectsNonUDTIntermediate(t *testing.T) {
	model, _ := project.New("InvalidNestedTypes")
	_, err := model.AddModule(&ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{
				{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}, "Records.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	if _, err := scopes.ResolveUDTFieldPath("Records", "Record", "Count", "Value"); !errors.Is(err, ErrInvalidUDTFieldPath) {
		t.Fatalf("error = %v, want ErrInvalidUDTFieldPath", err)
	}
}


func TestResolveUDTArrayFieldDescriptor(t *testing.T) {
	model, _ := project.New("UDTArrays")
	_, err := model.AddModule(&ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Matrix", Fields: []*ast.VariableDeclarator{
				{Name: "Cells", Type: &ast.TypeReference{Name: "Long"}, IsArray: true, Dimensions: []*ast.ArrayBound{
					{Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "3"}}},
					{Lower: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "-1"}}, Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "2"}}},
				}},
				{Name: "Names", Type: &ast.TypeReference{Name: "String"}, IsArray: true},
			}},
		},
	}, "Records.bas")
	if err != nil { t.Fatal(err) }
	_, err = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }

	fixed, err := scopes.ResolveUDTFieldPath("Consumer", "Matrix", "Cells")
	if err != nil { t.Fatal(err) }
	if fixed.Array == nil || fixed.Array.Dynamic || fixed.Array.Rank != 2 || len(fixed.Array.Bounds) != 2 {
		t.Fatalf("fixed array metadata = %#v", fixed.Array)
	}
	if fixed.Type.Kind != IntrinsicType || normalizeName(fixed.Type.Name) != "long" {
		t.Fatalf("fixed array element type = %#v, want Long", fixed.Type)
	}
	if fixed.Array.Bounds[0] != (ArrayDimension{Lower: 0, Upper: 3}) ||
		fixed.Array.Bounds[1] != (ArrayDimension{Lower: -1, Upper: 2}) {
		t.Fatalf("fixed array bounds = %#v", fixed.Array.Bounds)
	}
	dynamic, err := scopes.ResolveUDTFieldPath("Consumer", "Matrix", "Names")
	if err != nil { t.Fatal(err) }
	if dynamic.Array == nil || !dynamic.Array.Dynamic || dynamic.Array.Rank != 0 || dynamic.Type.Kind != IntrinsicType {
		t.Fatalf("dynamic array metadata = %#v, element = %#v", dynamic.Array, dynamic.Type)
	}
	if _, err := scopes.ResolveUDTFieldPath("Consumer", "Matrix", "Cells", "Nested"); !errors.Is(err, ErrInvalidUDTFieldPath) {
		t.Fatalf("array intermediate path error = %v, want ErrInvalidUDTFieldPath", err)
	}
}


func TestResolveIndexedUDTArrayFieldPath(t *testing.T) {
	intLiteral := func(value string) ast.Expression {
		return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
	}
	model, _ := project.New("IndexedUDTArray")
	_, err := model.AddModule(&ast.Module{
		Name: "Records", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Product", Fields: []*ast.VariableDeclarator{
				{Name: "Code", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Order", Fields: []*ast.VariableDeclarator{
				{Name: "Products", Type: &ast.TypeReference{Name: "Product"}, IsArray: true, Dimensions: []*ast.ArrayBound{
					{Lower: intLiteral("1"), Upper: intLiteral("4")},
				}},
			}},
		},
	}, "Records.bas")
	if err != nil { t.Fatal(err) }
	_, err = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }

	got, err := scopes.ResolveUDTArrayFieldPath("Consumer", "Order", "Products", []ast.Expression{intLiteral("2")}, "Code")
	if err != nil { t.Fatal(err) }
	if got.Field == nil || got.Field.Name != "Code" || got.Type.Kind != IntrinsicType || normalizeName(got.Type.Name) != "long" {
		t.Fatalf("indexed nested field = %#v, want Product.Code As Long", got)
	}
	if _, err := scopes.ResolveUDTArrayFieldPath("Consumer", "Order", "Products", []ast.Expression{intLiteral("0")}, "Code"); !errors.Is(err, ErrInvalidUDTArrayIndex) {
		t.Fatalf("out-of-bounds index error = %v, want ErrInvalidUDTArrayIndex", err)
	}
	if _, err := scopes.ResolveUDTArrayFieldPath("Consumer", "Order", "Products", []ast.Expression{intLiteral("1"), intLiteral("2")}); !errors.Is(err, ErrInvalidUDTArrayIndex) {
		t.Fatalf("wrong-rank index error = %v, want ErrInvalidUDTArrayIndex", err)
	}
	if _, err := scopes.ResolveUDTArrayFieldPath("Consumer", "Order", "Products", nil); !errors.Is(err, ErrInvalidUDTArrayIndex) {
		t.Fatalf("missing index error = %v, want ErrInvalidUDTArrayIndex", err)
	}
}


func TestDynamicArrayReDimPreserveAndEraseTransitions(t *testing.T) {
	initial := ArrayTypeDescriptor{Element: ResolvedType{Name: "Long", Kind: IntrinsicType}, Dynamic: true}
	if err := initial.Validate(); err != nil { t.Fatal(err) }
	first, err := initial.ReDim([]ArrayDimension{{Lower: 0, Upper: 4}, {Lower: 1, Upper: 3}}, false)
	if err != nil { t.Fatalf("initial ReDim: %v", err) }
	grown, err := first.ReDim([]ArrayDimension{{Lower: 0, Upper: 4}, {Lower: 1, Upper: 8}}, true)
	if err != nil { t.Fatalf("Preserve last upper bound: %v", err) }
	if grown.Bounds[1].Upper != 8 || first.Bounds[1].Upper != 3 { t.Fatalf("ReDim mutated source or wrong shape: old=%#v new=%#v", first, grown) }
	if _, err := first.ReDim([]ArrayDimension{{Lower: 0, Upper: 5}, {Lower: 1, Upper: 8}}, true); !errors.Is(err, ErrInvalidReDim) { t.Fatalf("Preserve non-last bound: %v", err) }
	if _, err := first.ReDim([]ArrayDimension{{Lower: 0, Upper: 4}}, true); !errors.Is(err, ErrInvalidReDim) { t.Fatalf("Preserve rank change: %v", err) }
	if _, err := initial.ReDim([]ArrayDimension{{Lower: 0, Upper: 2}}, true); !errors.Is(err, ErrInvalidReDim) { t.Fatalf("Preserve before allocation: %v", err) }
	erased, err := grown.Erase()
	if err != nil { t.Fatal(err) }
	if !erased.Dynamic || erased.Rank != 0 || len(erased.Bounds) != 0 || grown.Rank != 2 { t.Fatalf("dynamic Erase shape/source: erased=%#v original=%#v", erased, grown) }
}

func TestFixedArrayEraseRetainsDeclaredShape(t *testing.T) {
	fixed := ArrayTypeDescriptor{Element: ResolvedType{Name: "Byte", Kind: IntrinsicType}, Rank: 1, Bounds: []ArrayDimension{{Lower: 1, Upper: 10}}}
	erased, err := fixed.Erase()
	if err != nil { t.Fatal(err) }
	if erased.Rank != 1 || len(erased.Bounds) != 1 || erased.Bounds[0] != fixed.Bounds[0] { t.Fatalf("fixed array Erase changed declaration shape: %#v", erased) }
	if _, err := fixed.ReDim([]ArrayDimension{{Lower: 1, Upper: 20}}, false); !errors.Is(err, ErrInvalidReDim) { t.Fatalf("fixed array ReDim error = %v", err) }
}



func TestResolvedTypeIdentityIsStableAndProjectQualified(t *testing.T) {
	first, _ := project.New("First")
	second, _ := project.New("Second")
	for _, item := range []struct {
		model *project.Project
	}{
		{first}, {second},
	} {
		_, err := item.model.AddModule(&ast.Module{
			Name: "Definitions", Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record"},
			},
		}, "Definitions.bas")
		if err != nil {
			t.Fatal(err)
		}
	}
	firstScopes, err := BuildProjectScopes(first)
	if err != nil {
		t.Fatal(err)
	}
	secondScopes, err := BuildProjectScopes(second)
	if err != nil {
		t.Fatal(err)
	}
	firstType, err := firstScopes.ResolveTypeReference("Definitions", &ast.TypeReference{Name: "Record"})
	if err != nil {
		t.Fatal(err)
	}
	secondType, err := secondScopes.ResolveTypeReference("Definitions", &ast.TypeReference{Name: "Record"})
	if err != nil {
		t.Fatal(err)
	}
	if firstType.IdentityKey() == secondType.IdentityKey() {
		t.Fatal("same-named UDTs in different projects must have different identities")
	}
	if firstType.IdentityKey() != firstType.Identity().Key() {
		t.Fatal("IdentityKey and Identity.Key disagree")
	}
	if err := firstType.Validate(); err != nil {
		t.Fatalf("resolved UDT identity is invalid: %v", err)
	}
}

func TestResolvedTypeIdentityNormalizesIntrinsicNames(t *testing.T) {
	longType := ResolvedType{Name: "Long", Kind: IntrinsicType}
	otherCase := ResolvedType{Name: "LONG", Kind: IntrinsicType}
	if longType.IdentityKey() != otherCase.IdentityKey() {
		t.Fatalf("intrinsic identities differ by case: %q != %q", longType.IdentityKey(), otherCase.IdentityKey())
	}
	if err := longType.Validate(); err != nil {
		t.Fatalf("intrinsic type identity is invalid: %v", err)
	}
}

func TestResolvedTypeValidateRejectsIncompleteProjectIdentity(t *testing.T) {
	typeDescriptor := ResolvedType{
		Name: "Record", Kind: UserDefinedType, ModuleName: "Definitions",
	}
	if err := typeDescriptor.Validate(); !errors.Is(err, ErrInvalidTypeIdentity) {
		t.Fatalf("Validate error = %v, want ErrInvalidTypeIdentity", err)
	}
}


func TestProjectScopesBuildCanonicalTypeRegistry(t *testing.T) {
	model, _ := project.New("Registry")
	_, err := model.AddModule(&ast.Module{
		Name: "Definitions", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color"},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
		},
	}, "Definitions.bas")
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.AddModule(&ast.Module{Name: "Customer", Kind: ast.ClassModule}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if scopes.TypeRegistry == nil {
		t.Fatal("ProjectScopes.TypeRegistry is nil")
	}
	if got, want := scopes.TypeRegistry.Len(), 3; got != want {
		t.Fatalf("registry length = %d, want %d", got, want)
	}
	for _, name := range []string{"Color", "Point", "Customer"} {
		descriptors := scopes.TypeRegistry.LookupByName(name)
		if len(descriptors) != 1 {
			t.Fatalf("LookupByName(%q) returned %d descriptors, want 1", name, len(descriptors))
		}
		got, ok := scopes.TypeRegistry.Lookup(descriptors[0].Identity)
		if !ok || got.Resolved.IdentityKey() != descriptors[0].Identity.Key() {
			t.Fatalf("identity lookup for %q failed: %#v, %v", name, got, ok)
		}
	}
}

func TestTypeRegistryPreservesSameNamedTypesAsDistinctIdentities(t *testing.T) {
	model, _ := project.New("Registry")
	for _, moduleName := range []string{"First", "Second"} {
		_, err := model.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record"},
			},
		}, moduleName+".bas")
		if err != nil {
			t.Fatal(err)
		}
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	descriptors := scopes.TypeRegistry.LookupByName("record")
	if len(descriptors) != 2 {
		t.Fatalf("LookupByName returned %d descriptors, want 2", len(descriptors))
	}
	if descriptors[0].Identity.Key() == descriptors[1].Identity.Key() {
		t.Fatal("same-named declarations in different modules share an identity")
	}
	if _, err := scopes.ResolveTypeReference("First", &ast.TypeReference{Name: "Record"}); err != nil {
		t.Fatalf("local declaration should resolve despite registry name multiplicity: %v", err)
	}
}


func TestProjectScopesBuildResolvedUDTFieldDescriptors(t *testing.T) {
	model, _ := project.New("FieldDescriptors")
	_, err := model.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Node",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Children", Type: &ast.TypeReference{Name: "Node"}, IsArray: true},
				},
			},
		},
	}, "Types.bas")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	descriptors := scopes.LookupTypesByName("Node")
	if len(descriptors) != 1 {
		t.Fatalf("Node descriptors = %d, want 1", len(descriptors))
	}
	fields := descriptors[0].Fields
	if len(fields) != 2 {
		t.Fatalf("UDT fields = %d, want 2", len(fields))
	}
	if fields[0].Name != "Value" || fields[0].Index != 0 || fields[0].Type.Kind != IntrinsicType || fields[0].StorageKind != UDTFieldStorageInline {
		t.Fatalf("unexpected scalar field descriptor: %#v", fields[0])
	}
	if fields[1].Name != "Children" || fields[1].Index != 1 || fields[1].Type.Kind != UserDefinedType {
		t.Fatalf("unexpected array element descriptor: %#v", fields[1])
	}
	if fields[1].StorageKind != UDTFieldStorageDynamicArray || fields[1].Array == nil || !fields[1].Array.Dynamic {
		t.Fatalf("dynamic array metadata missing: %#v", fields[1])
	}
	if fields[1].Array.Element.IdentityKey() != fields[1].Type.IdentityKey() {
		t.Fatal("array element identity differs from field type identity")
	}
	field, ok := descriptors[0].LookupField("children")
	if !ok || field.Index != 1 {
		t.Fatalf("case-insensitive field lookup failed: %#v, %v", field, ok)
	}
	field, ok = descriptors[0].FieldAt(0)
	if !ok || field.Name != "Value" {
		t.Fatalf("field index lookup failed: %#v, %v", field, ok)
	}
	if err := descriptors[0].Validate(); err != nil {
		t.Fatalf("UDT descriptor failed validation: %v", err)
	}
}

func TestUDTFieldDescriptorRejectsInvalidArrayStorageMetadata(t *testing.T) {
	field := UDTFieldDescriptor{
		Name: "Items", Type: ResolvedType{Name: "Long", Kind: IntrinsicType}, TypeResolved: true,
		StorageKind: UDTFieldStorageInline,
		Array: &ArrayTypeDescriptor{
			Element: ResolvedType{Name: "Long", Kind: IntrinsicType},
			Dynamic: true,
		},
	}
	if err := field.Validate(); !errors.Is(err, ErrInvalidTypeIdentity) {
		t.Fatalf("Validate error = %v, want ErrInvalidTypeIdentity", err)
	}
}


func TestProjectScopesRetainsUDTFieldsWithUnresolvedTypes(t *testing.T) {
	model, _ := project.New("UnresolvedField")
	_, err := model.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Access: ast.PublicAccess, Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Missing", Type: &ast.TypeReference{Name: "NoSuchType"}},
				},
			},
		},
	}, "Types.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatalf("scope construction must retain unresolved declarations for diagnostics: %v", err)
	}
	descriptors := scopes.LookupTypesByName("Record")
	if len(descriptors) != 1 || len(descriptors[0].Fields) != 1 {
		t.Fatalf("unexpected UDT descriptor: %#v", descriptors)
	}
	field := descriptors[0].Fields[0]
	if field.TypeResolved || field.ResolutionError == "" {
		t.Fatalf("unresolved field state was not preserved: %#v", field)
	}
}

func TestAnalyzeProjectSemanticsPreservesAmbiguousImportedTypeOverLocalFallback(t *testing.T) {
	library, err := project.New("AmbiguousLibrary")
	if err != nil {
		t.Fatal(err)
	}
	for _, moduleName := range []string{"Geometry", "Graphics"} {
		if _, err := library.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Shared"},
			},
		}, moduleName+".bas"); err != nil {
			t.Fatal(err)
		}
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	for _, moduleName := range []string{"LocalTypes", "Main"} {
		declarations := []ast.Declaration(nil)
		if moduleName == "LocalTypes" {
			declarations = []ast.Declaration{
				&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Shared"},
			}
		}
		if _, err := consumer.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule, Declarations: declarations,
		}, moduleName+".bas"); err != nil {
			t.Fatal(err)
		}
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = analysis.Scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "Shared"})
	if !errors.Is(err, ErrAmbiguousType) {
		t.Fatalf("ambiguous imported type resolved by falling back to consumer declaration: %v", err)
	}
}

func TestAnalyzeProjectSemanticsRejectsImportedTypeAndValueNameCollision(t *testing.T) {
	library, err := project.New("CollisionLibrary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Shared"},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "Values", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "Shared", Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}, "Values.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("CollisionConsumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
	}, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = analysis.Scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "Shared"})
	if !errors.Is(err, ErrAmbiguousType) {
		t.Fatalf("type/value collision resolved as a type instead of ambiguity: %v", err)
	}
}
