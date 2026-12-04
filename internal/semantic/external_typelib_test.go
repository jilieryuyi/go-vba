package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestSemanticScopeImportsTypeLibraryTypesAndMembers(t *testing.T) {
	model, _ := project.New("Consumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{LIB}", Version: "1.0", LCID: "0"},
		Name: "Automation",
		Types: []typelib.Type{
			{Name: "Color", Kind: typelib.KindEnum, Members: []typelib.Member{
				{Name: "Red", Kind: typelib.MemberConstant, Value: int64(1)},
				{Name: "Blue", Kind: typelib.MemberConstant, Value: int64(2)},
			}},
			{Name: "IWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long",
					Parameters: []typelib.Parameter{{Name: "fileName", Type: "String", Optional: true, ByReference: true}}},
			}},
		},
		Constants: []typelib.Member{{Name: "vbAutomationFlag", Kind: typelib.MemberConstant, Value: int64(7)}},
	}
	if err := library.Validate(); err != nil { t.Fatal(err) }
	model.TypeLibraries = []*typelib.Library{library}
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "selected", Type: &ast.TypeReference{Name: "Color"}}}},
		},
	}, "Main.bas")
	if err != nil { t.Fatal(err) }

	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil { t.Fatal(err) }
	if len(analysis.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %#v", analysis.Diagnostics)
	}
	resolved, err := analysis.Scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "iwidget"})
	if err != nil || resolved.Kind != ExternalLibraryType || resolved.ExternalLibrary != library || resolved.ExternalType == nil || resolved.ExternalType.Name != "IWidget" {
		t.Fatalf("external type = %#v, %v", resolved, err)
	}
	enumMember, err := analysis.Scopes.ResolveEnumMember("Main", "Color", "red")
	if err != nil || enumMember.Kind != ExternalMemberSymbol || enumMember.ExternalMember == nil || enumMember.ExternalMember.Value != int64(1) {
		t.Fatalf("external enum member = %#v, %v", enumMember, err)
	}
	method, err := analysis.Scopes.ResolveExternalMember("Main", "IWidget", "OPEN")
	if err != nil || method.ExternalMember == nil || method.ExternalMember.ReturnType != "Long" || len(method.ExternalMember.Parameters) != 1 {
		t.Fatalf("external method = %#v, %v", method, err)
	}
	constant, ok := analysis.Scopes.ResolveExternalConstant("Main", "VBAUTOMATIONFLAG")
	if !ok || constant.ExternalMember.Value != int64(7) {
		t.Fatalf("external library constant = %#v, %v", constant, ok)
	}
}

func TestSemanticTypeLibraryReferenceOrderAndLocalShadowing(t *testing.T) {
	model, _ := project.New("Consumer")
	first := &typelib.Library{
		Identity: typelib.Identity{GUID: "{FIRST}"}, Name: "First",
		Types: []typelib.Type{{Name: "SharedType", Kind: typelib.KindInterface}},
	}
	second := &typelib.Library{
		Identity: typelib.Identity{GUID: "{SECOND}"}, Name: "Second",
		Types: []typelib.Type{{Name: "sharedtype", Kind: typelib.KindDispatch}},
	}
	model.TypeLibraries = []*typelib.Library{first, second}
	_, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	resolved, err := scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "SHAREDTYPE"})
	if err != nil || resolved.ExternalLibrary != first || resolved.ExternalType.Kind != typelib.KindInterface {
		t.Fatalf("reference priority = %#v, %v", resolved, err)
	}
}

 
func TestExternalEnumMembersAreIndexedAndEvaluatedAsConstants(t *testing.T) {
	model, _ := project.New("Consumer")
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{ENUM-EVAL}", Version: "1.0", LCID: "0"},
		Name: "EnumAutomation",
		Types: []typelib.Type{{
			Name: "WidgetMode", Kind: typelib.KindEnum,
			Members: []typelib.Member{
				{Name: "WidgetFast", Kind: typelib.MemberConstant, Value: int32(3)},
				{Name: "WidgetSafe", Kind: typelib.MemberConstant, Value: int64(9)},
			},
		}},
	}
	model.TypeLibraries = []*typelib.Library{library}
	_, err := model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	moduleScope, _ := scopes.ModuleScope("Main")

	unqualified, ok := moduleScope.Lookup("widgetfast")
	if !ok || unqualified.Kind != ExternalMemberSymbol || unqualified.ContainerName != "WidgetMode" {
		t.Fatalf("unqualified enum member = %#v, %v", unqualified, ok)
	}
	value, err := EvaluateConstantExpression(&ast.IdentifierExpression{Name: "WidgetFast"}, moduleScope)
	if err != nil || value.Kind != ConstantInteger || value.Int != 3 {
		t.Fatalf("unqualified enum constant = %#v, %v", value, err)
	}

	qualified := &ast.MemberExpression{
		Receiver: &ast.IdentifierExpression{Name: "WidgetMode"},
		Name: "WidgetSafe",
	}
	value, err = EvaluateConstantExpression(qualified, moduleScope)
	if err != nil || value.Kind != ConstantInteger || value.Int != 9 {
		t.Fatalf("qualified enum constant = %#v, %v", value, err)
	}
	if !isConstantDefaultExpressionWithReferences(qualified, moduleScope, make(map[*Symbol]bool), nil) {
		t.Fatal("qualified external enum member should be a valid constant default")
	}
	value, err = evaluateConstantExpressionWithReferences(qualified, moduleScope, nil)
	if err != nil || value.Kind != ConstantInteger || value.Int != 9 {
		t.Fatalf("qualified enum default constant = %#v, %v", value, err)
	}
}

func TestExternalEnumConstantRejectsUnsupportedPayload(t *testing.T) {
	if _, err := externalConstantValue(struct{ Value int }{Value: 1}); err == nil {
		t.Fatal("unsupported external constant payload must not be guessed")
	}
}
