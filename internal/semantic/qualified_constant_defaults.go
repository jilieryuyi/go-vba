package semantic

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// resolveQualifiedConstantExpression resolves only explicit
// ProjectAlias.ModuleName.Member and ProjectAlias.ModuleName.Enum.Member
// chains. ProjectReferenceResolver consults the target export view, so this
// path cannot expose Private or Option Private Module declarations.
func resolveQualifiedConstantExpression(expression ast.Expression, references *ProjectReferenceResolver) (*Symbol, bool) {
	if references == nil {
		return nil, false
	}
	parts := memberExpressionPath(expression)
	if len(parts) != 3 && len(parts) != 4 {
		return nil, false
	}
	symbol, err := references.ResolveQualified(parts[0], parts[1], parts[2])
	if err != nil || symbol == nil {
		return nil, false
	}
	if len(parts) == 3 {
		return symbol, symbol.Kind == ConstantSymbol
	}
	if symbol.Kind != EnumSymbol {
		return nil, false
	}
	declaration, ok := symbol.Node.(*ast.EnumDeclaration)
	if !ok || declaration == nil {
		return nil, false
	}
	for _, candidate := range declaration.Members {
		if candidate == nil || normalizeName(candidate.Name) != normalizeName(parts[3]) {
			continue
		}
		return &Symbol{
			Name: candidate.Name, Kind: EnumMemberSymbol, Node: candidate,
			ContainerName: declaration.Name, ModuleName: symbol.ModuleName,
			ProjectIdentity: symbol.ProjectIdentity, DeclarationScope: symbol.DeclarationScope,
		}, true
	}
	return nil, false
}

func memberExpressionPath(expression ast.Expression) []string {
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		return []string{node.Name}
	case *ast.MemberExpression:
		prefix := memberExpressionPath(node.Receiver)
		if len(prefix) == 0 {
			return nil
		}
		return append(prefix, node.Name)
	default:
		return nil
	}
}

func isConstantDefaultExpressionWithReferences(expression ast.Expression, scope *Scope, visiting map[*Symbol]bool, references *ProjectReferenceResolver) bool {
	if symbol, ok := resolveQualifiedConstantExpression(expression, references); ok {
		return isConstantDefaultSymbol(symbol, scope, visiting)
	}
	switch node := expression.(type) {
	case *ast.ParenthesizedExpression:
		return isConstantDefaultExpressionWithReferences(node.Inner, scope, visiting, references)
	case *ast.UnaryExpression:
		return isConstantDefaultExpressionWithReferences(node.Operand, scope, visiting, references)
	case *ast.BinaryExpression:
		return isConstantDefaultExpressionWithReferences(node.Left, scope, visiting, references) &&
			isConstantDefaultExpressionWithReferences(node.Right, scope, visiting, references)
	case *ast.MemberExpression:
		// Preserve the existing local Enum.Member path.
		return isConstantDefaultExpression(expression, scope, visiting)
	default:
		return isConstantDefaultExpression(expression, scope, visiting)
	}
}

func evaluateConstantExpressionWithReferences(expression ast.Expression, scope *Scope, references *ProjectReferenceResolver) (ConstantValue, error) {
	if symbol, ok := resolveQualifiedConstantExpression(expression, references); ok {
		return evaluateConstantSymbol(symbol, scope, make(map[*Symbol]bool))
	}
	switch node := expression.(type) {
	case *ast.ParenthesizedExpression:
		return evaluateConstantExpressionWithReferences(node.Inner, scope, references)
	case *ast.UnaryExpression:
		value, err := evaluateConstantExpressionWithReferences(node.Operand, scope, references)
		if err != nil {
			return ConstantValue{}, err
		}
		switch normalizeName(node.Operator.Lexeme) {
		case "+":
			if _, ok := value.numeric(); ok { return value, nil }
		case "-":
			if value.Kind == ConstantInteger {
				if value.Int == -1<<63 { return ConstantValue{}, ErrConstantOverflow }
				return ConstantValue{Kind: ConstantInteger, Int: -value.Int}, nil
			}
			if number, ok := value.numeric(); ok { return ConstantValue{Kind: ConstantFloat, Float: -number}, nil }
		case "not":
			if value.Kind == ConstantBoolean { return ConstantValue{Kind: ConstantBoolean, Bool: !value.Bool}, nil }
			if value.Kind == ConstantInteger { return ConstantValue{Kind: ConstantInteger, Int: ^value.Int}, nil }
		}
		return ConstantValue{}, ErrNotConstantExpression
	case *ast.BinaryExpression:
		left, err := evaluateConstantExpressionWithReferences(node.Left, scope, references)
		if err != nil { return ConstantValue{}, err }
		right, err := evaluateConstantExpressionWithReferences(node.Right, scope, references)
		if err != nil { return ConstantValue{}, err }
		return evaluateConstantBinary(left, right, node.Operator)
	case *ast.MemberExpression:
		return EvaluateConstantExpression(expression, scope)
	default:
		return EvaluateConstantExpression(expression, scope)
	}
}

var _ = token.Token{}
