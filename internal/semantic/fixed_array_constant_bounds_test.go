package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func fixedArrayBoundInteger(value string) ast.Expression {
	return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
}

func fixedArrayBoundIdentifier(name string) ast.Expression {
	return &ast.IdentifierExpression{Name: name}
}

func fixedArrayBoundBinary(left ast.Expression, operator string, right ast.Expression) ast.Expression {
	return &ast.BinaryExpression{
		Left: left,
		Operator: token.Token{Lexeme: operator},
		Right: right,
	}
}

func TestResolveArrayTypeDescriptorEvaluatesConstantBounds(t *testing.T) {
	model, err := project.New("FixedArrayConstantBounds")
	if err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "base", Value: fixedArrayBoundInteger("1")}},
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "First", Value: fixedArrayBoundInteger("2")},
			&ast.ConstantDeclaration{Name: "Last", Value: fixedArrayBoundInteger("5")},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{
					Name: "items",
					Type: &ast.TypeReference{Name: "Long"},
					IsArray: true,
					Dimensions: []*ast.ArrayBound{
						{
							Lower: fixedArrayBoundBinary(fixedArrayBoundIdentifier("First"), "-", fixedArrayBoundInteger("1")),
							Upper: fixedArrayBoundBinary(fixedArrayBoundIdentifier("Last"), "*", fixedArrayBoundInteger("2")),
						},
						{Upper: fixedArrayBoundInteger("3")},
					},
				},
			}},
		},
	}
	if _, err := model.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	var declaration *ast.VariableDeclarator
	for _, item := range module.Declarations {
		variables, ok := item.(*ast.VariableDeclaration)
		if !ok {
			continue
		}
		for _, candidate := range variables.Variables {
			if candidate != nil && candidate.Name == "items" {
				declaration = candidate
			}
		}
	}
	if declaration == nil {
		t.Fatal("items declaration not found")
	}
	descriptor, err := scopes.ResolveArrayTypeDescriptor("Main", declaration)
	if err != nil {
		t.Fatal(err)
	}
	want := []ArrayDimension{{Lower: 1, Upper: 10}, {Lower: 1, Upper: 3}}
	if len(descriptor.Bounds) != len(want) {
		t.Fatalf("bounds = %#v, want %#v", descriptor.Bounds, want)
	}
	for index := range want {
		if descriptor.Bounds[index] != want[index] {
			t.Errorf("dimension %d = %#v, want %#v", index+1, descriptor.Bounds[index], want[index])
		}
	}
}

func TestResolveArrayTypeDescriptorRejectsNonIntegerConstantBounds(t *testing.T) {
	model, err := project.New("InvalidFixedArrayConstantBounds")
	if err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "Fraction", Value: &ast.LiteralExpression{Token: token.Token{Kind: token.FloatingLiteral, Lexeme: "2.5"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "items",
				Type: &ast.TypeReference{Name: "Long"},
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{Upper: fixedArrayBoundIdentifier("Fraction")}},
			}}},
		},
	}
	if _, err := model.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	var declaration *ast.VariableDeclarator
	for _, item := range module.Declarations {
		if variables, ok := item.(*ast.VariableDeclaration); ok && len(variables.Variables) > 0 {
			declaration = variables.Variables[0]
		}
	}
	if declaration == nil {
		t.Fatal("items declaration not found")
	}
	if _, err := scopes.ResolveArrayTypeDescriptor("Main", declaration); err == nil {
		t.Fatal("expected non-integer constant bound to be rejected")
	}
}


func TestResolveArrayTypeDescriptorEvaluatesEnumMemberBounds(t *testing.T) {
	model, err := project.New("FixedArrayEnumBounds")
	if err != nil {
		t.Fatal(err)
	}
	enumMember := &ast.EnumMember{Name: "First", Value: fixedArrayBoundInteger("4")}
	module := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Bounds", Members: []*ast.EnumMember{enumMember}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "items",
				Type: &ast.TypeReference{Name: "Long"},
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Upper: fixedArrayBoundBinary(
						&ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "Bounds"}, Name: "First"},
						"+",
						fixedArrayBoundInteger("2"),
					),
				}},
			}}},
		},
	}
	if _, err := model.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	var declaration *ast.VariableDeclarator
	for _, item := range module.Declarations {
		if variables, ok := item.(*ast.VariableDeclaration); ok && len(variables.Variables) > 0 {
			declaration = variables.Variables[0]
		}
	}
	if declaration == nil {
		t.Fatal("items declaration not found")
	}
	descriptor, err := scopes.ResolveArrayTypeDescriptor("Main", declaration)
	if err != nil {
		t.Fatal(err)
	}
	if got := descriptor.Bounds[0]; got != (ArrayDimension{Lower: 0, Upper: 6}) {
		t.Fatalf("array bounds = %#v, want 0 To 6", got)
	}
}


func TestResolveArrayTypeDescriptorUsesProcedureLocalConstantScope(t *testing.T) {
	model, err := project.New("FixedArrayLocalConstantBounds")
	if err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "Main",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "base", Value: fixedArrayBoundInteger("1")}},
	}
	if _, err := model.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	moduleScope, ok := scopes.ModuleScope("Main")
	if !ok {
		t.Fatal("module scope not found")
	}
	procedureScope := moduleScope.Child("LocalProcedure", ProcedureScope)
	localConstant := &ast.ConstantDeclaration{Name: "LocalLimit", Value: fixedArrayBoundInteger("8")}
	if err := procedureScope.Declare(&Symbol{
		Name: "LocalLimit", Kind: ConstantSymbol, Node: localConstant,
		ModuleName: "Main", DeclarationScope: procedureScope,
	}); err != nil {
		t.Fatal(err)
	}
	declaration := &ast.VariableDeclarator{
		Name: "items",
		Type: &ast.TypeReference{Name: "Long"},
		IsArray: true,
		Dimensions: []*ast.ArrayBound{{
			Upper: fixedArrayBoundBinary(fixedArrayBoundIdentifier("LocalLimit"), "+", fixedArrayBoundInteger("2")),
		}},
	}
	descriptor, err := scopes.ResolveArrayTypeDescriptorInScope(procedureScope, "Main", declaration)
	if err != nil {
		t.Fatal(err)
	}
	if got := descriptor.Bounds[0]; got != (ArrayDimension{Lower: 1, Upper: 10}) {
		t.Fatalf("array bounds = %#v, want 1 To 10", got)
	}
}
