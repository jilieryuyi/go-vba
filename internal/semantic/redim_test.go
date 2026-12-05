package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func redimInteger(value string) ast.Expression {
	return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
}

func TestResolveReDimTargetAndOptionBaseBounds(t *testing.T) {
	model, _ := project.New("ReDimSemantics")
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "base", Value: redimInteger("1")}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				{Name: "fixedItems", Type: &ast.TypeReference{Name: "Long"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: redimInteger("4")}}},
				{Name: "count", Type: &ast.TypeReference{Name: "Long"}},
			}},
		},
	}, "Main.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	moduleScope, ok := scopes.ModuleScope("Main")
	if !ok { t.Fatal("missing module scope") }
	target := &ast.RedimTarget{Name: "ITEMS"}
	descriptor, err := scopes.ResolveReDimTarget(moduleScope, "Main", target)
	if err != nil { t.Fatal(err) }
	if !descriptor.Dynamic || descriptor.Rank != 0 || descriptor.Element.Kind != IntrinsicType {
		t.Fatalf("resolved dynamic array = %#v", descriptor)
	}
	bounds, err := scopes.ResolveReDimBounds("Main", []*ast.ArrayBound{
		{Upper: redimInteger("8")},
		{Lower: redimInteger("-2"), Upper: redimInteger("2")},
	})
	if err != nil { t.Fatal(err) }
	want := []ArrayDimension{{Lower: 1, Upper: 8}, {Lower: -2, Upper: 2}}
	if len(bounds) != len(want) || bounds[0] != want[0] || bounds[1] != want[1] {
		t.Fatalf("ReDim bounds = %#v, want %#v", bounds, want)
	}
	shape, err := descriptor.ReDim(bounds, false)
	if err != nil { t.Fatal(err) }
	if shape.Rank != 2 || shape.Bounds[0].Lower != 1 {
		t.Fatalf("ReDim shape = %#v", shape)
	}
}


func TestResolveReDimBoundsEvaluatesDeclaredConstants(t *testing.T) {
	model, _ := project.New("ReDimConstants")
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "UpperLimit", Value: redimInteger("12")},
			&ast.ConstantDeclaration{Name: "LowerLimit", Value: redimInteger("-3")},
		},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := scopes.ModuleScope("Main")
	if !ok {
		t.Fatal("missing module scope")
	}
	bounds, err := scopes.ResolveReDimBoundsInScope(scope, "Main", []*ast.ArrayBound{{
		Lower: &ast.IdentifierExpression{Name: "LowerLimit"},
		Upper: &ast.BinaryExpression{Left: &ast.IdentifierExpression{Name: "UpperLimit"}, Operator: token.Token{Kind: token.Operator, Lexeme: "+"}, Right: redimInteger("2")},
	}})
	if err != nil {
		t.Fatalf("resolve constant bounds: %v", err)
	}
	if len(bounds) != 1 || bounds[0] != (ArrayDimension{Lower: -3, Upper: 14}) {
		t.Fatalf("resolved bounds = %#v, want [-3 To 14]", bounds)
	}
}

func TestResolveReDimTargetRejectsInvalidDeclarations(t *testing.T) {
	model, _ := project.New("ReDimSemantics")
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "fixedItems", Type: &ast.TypeReference{Name: "Long"}, IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: redimInteger("4")}}},
			{Name: "count", Type: &ast.TypeReference{Name: "Long"}},
		}}},
	}, "Main.bas")
	if err != nil { t.Fatal(err) }
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	scope, _ := scopes.ModuleScope("Main")
	cases := []struct {
		name string
		want error
	}{
		{"fixedItems", ErrNotDynamicArray},
		{"count", ErrInvalidReDimTarget},
		{"missing", ErrInvalidReDimTarget},
	}
	for _, tc := range cases {
		_, err := scopes.ResolveReDimTarget(scope, "Main", &ast.RedimTarget{Name: tc.name})
		if !errors.Is(err, tc.want) { t.Errorf("%s: error = %v, want %v", tc.name, err, tc.want) }
	}
}

func TestResolveReDimBoundsRejectsInvalidExpressions(t *testing.T) {
	model, _ := project.New("ReDimSemantics")
	_, _ = model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil { t.Fatal(err) }
	cases := [][]*ast.ArrayBound{
		nil,
		{{Upper: nil}},
		{{Lower: redimInteger("5"), Upper: redimInteger("2")}},
		{{Upper: &ast.IdentifierExpression{Name: "limit"}}},
	}
	for index, dimensions := range cases {
		if _, err := scopes.ResolveReDimBounds("Main", dimensions); !errors.Is(err, ErrInvalidReDim) {
			t.Errorf("case %d: error = %v, want ErrInvalidReDim", index, err)
		}
	}
}
