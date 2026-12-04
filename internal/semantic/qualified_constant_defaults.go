package semantic

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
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
		memberSymbol := findEnumMemberSymbol(symbol.DeclarationScope, declaration.Name, candidate)
		if memberSymbol == nil {
			memberSymbol = &Symbol{
				Name: candidate.Name, Kind: EnumMemberSymbol, Node: candidate,
				ContainerName: declaration.Name, ModuleName: symbol.ModuleName,
				ProjectIdentity: symbol.ProjectIdentity, DeclarationScope: symbol.DeclarationScope,
			}
		}
		return memberSymbol, true
	}
	return nil, false
}

// resolveQualifiedConstantExpressionContext also returns a resolver rooted
// at the referenced project. Nested constants must use that project's aliases,
// not the original consumer project's aliases.
func resolveQualifiedConstantExpressionContext(expression ast.Expression, references *ProjectReferenceResolver) (*Symbol, *ProjectReferenceResolver, bool) {
	symbol, ok := resolveQualifiedConstantExpression(expression, references)
	if !ok {
		return nil, nil, false
	}
	parts := memberExpressionPath(expression)
	sourceReferences, err := references.ReferencedResolver(parts[0])
	if err != nil {
		return nil, nil, false
	}
	return symbol, sourceReferences, true
}

// evaluateConstantSymbolWithReferences evaluates an imported declaration
// in its declaring scope while following that project's own reference aliases.
func evaluateConstantSymbolWithReferences(symbol *Symbol, scope *Scope, visiting map[*Symbol]bool, references *ProjectReferenceResolver) (ConstantValue, error) {
	if symbol == nil || visiting[symbol] {
		return ConstantValue{}, ErrNotConstantExpression
	}
	if symbol.DeclarationScope != nil {
		scope = symbol.DeclarationScope
	}
	switch symbol.Kind {
	case ExternalMemberSymbol:
		if symbol.ExternalMember == nil || symbol.ExternalMember.Kind != typelib.MemberConstant {
			return ConstantValue{}, ErrNotConstantExpression
		}
		return externalConstantValue(symbol.ExternalMember.Value)
	case ConstantSymbol:
		declaration, ok := symbol.Node.(*ast.ConstantDeclaration)
		if !ok || declaration == nil || declaration.Value == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		visiting[symbol] = true
		value, err := evaluateConstantExpressionWithReferencesAndVisiting(declaration.Value, scope, references, visiting)
		delete(visiting, symbol)
		return value, err
	case EnumMemberSymbol:
		member, ok := symbol.Node.(*ast.EnumMember)
		if !ok || member == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		visiting[symbol] = true
		defer delete(visiting, symbol)
		if member.Value != nil {
			return evaluateConstantExpressionWithReferencesAndVisiting(member.Value, scope, references, visiting)
		}
		enumSymbol, ok := scope.Lookup(symbol.ContainerName)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		enum, ok := enumSymbol.Node.(*ast.EnumDeclaration)
		if !ok || enum == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		ordinal := int64(0)
		for _, candidate := range enum.Members {
			if candidate == nil {
				continue
			}
			if candidate == member {
				return ConstantValue{Kind: ConstantInteger, Int: ordinal}, nil
			}
			if candidate.Value != nil {
				value, err := evaluateConstantExpressionWithReferencesAndVisiting(candidate.Value, scope, references, visiting)
				if err != nil || value.Kind != ConstantInteger {
					return ConstantValue{}, ErrNotConstantExpression
				}
				ordinal = value.Int
			}
			if ordinal == int64(^uint64(0)>>1) {
				return ConstantValue{}, ErrConstantOverflow
			}
			ordinal++
		}
		return ConstantValue{}, ErrNotConstantExpression
	default:
		return evaluateBuiltinConstant(symbol)
	}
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
	if symbol, sourceReferences, ok := resolveQualifiedConstantExpressionContext(expression, references); ok {
		return isConstantDefaultSymbolWithReferences(symbol, scope, visiting, sourceReferences)
	}
	switch node := expression.(type) {
	case *ast.ParenthesizedExpression:
		return isConstantDefaultExpressionWithReferences(node.Inner, scope, visiting, references)
	case *ast.UnaryExpression:
		return isConstantDefaultExpressionWithReferences(node.Operand, scope, visiting, references)
	case *ast.BinaryExpression:
		return isConstantDefaultExpressionWithReferences(node.Left, scope, visiting, references) &&
			isConstantDefaultExpressionWithReferences(node.Right, scope, visiting, references)
	case *ast.LiteralExpression:
		return true
	case *ast.IdentifierExpression:
		if scope == nil {
			return false
		}
		symbol, ok := scope.Lookup(node.Name)
		return ok && isConstantDefaultSymbolWithReferences(symbol, scope, visiting, references)
	case *ast.MemberExpression:
		receiver, ok := node.Receiver.(*ast.IdentifierExpression)
		if !ok || scope == nil {
			return false
		}
		enumSymbol, enumOK := scope.Lookup(receiver.Name)
		if !enumOK {
			return false
		}
		if enumSymbol.Kind == ExternalTypeSymbol && enumSymbol.ExternalType != nil && enumSymbol.ExternalType.Kind == typelib.KindEnum {
			for index := range enumSymbol.ExternalType.Members {
				member := &enumSymbol.ExternalType.Members[index]
				if member.Kind == typelib.MemberConstant && normalizeName(member.Name) == normalizeName(node.Name) {
					return true
				}
			}
			return false
		}
		memberSymbol, memberOK := scope.Lookup(node.Name)
		if enumSymbol.Kind != EnumSymbol || !memberOK ||
			memberSymbol.Kind != EnumMemberSymbol ||
			normalizeName(memberSymbol.ContainerName) != normalizeName(enumSymbol.Name) {
			return false
		}
		return isConstantDefaultSymbolWithReferences(memberSymbol, scope, visiting, references)
	default:
		return false
	}
}

func evaluateConstantExpressionWithReferences(expression ast.Expression, scope *Scope, references *ProjectReferenceResolver) (ConstantValue, error) {
	return evaluateConstantExpressionWithReferencesAndVisiting(expression, scope, references, make(map[*Symbol]bool))
}

func evaluateConstantExpressionWithReferencesAndVisiting(expression ast.Expression, scope *Scope, references *ProjectReferenceResolver, visiting map[*Symbol]bool) (ConstantValue, error) {
	if symbol, sourceReferences, ok := resolveQualifiedConstantExpressionContext(expression, references); ok {
		return evaluateConstantSymbolWithReferences(symbol, scope, visiting, sourceReferences)
	}
	switch node := expression.(type) {
	case *ast.LiteralExpression:
		return evaluateLiteral(node.Token)
	case *ast.ParenthesizedExpression:
		return evaluateConstantExpressionWithReferencesAndVisiting(node.Inner, scope, references, visiting)
	case *ast.UnaryExpression:
		value, err := evaluateConstantExpressionWithReferencesAndVisiting(node.Operand, scope, references, visiting)
		if err != nil {
			return ConstantValue{}, err
		}
		switch normalizeName(node.Operator.Lexeme) {
		case "+":
			if _, ok := value.numeric(); ok {
				return value, nil
			}
		case "-":
			if value.Kind == ConstantInteger {
				if value.Int == -1<<63 {
					return ConstantValue{}, ErrConstantOverflow
				}
				return ConstantValue{Kind: ConstantInteger, Int: -value.Int}, nil
			}
			if number, ok := value.numeric(); ok {
				return ConstantValue{Kind: ConstantFloat, Float: -number}, nil
			}
		case "not":
			if value.Kind == ConstantBoolean {
				return ConstantValue{Kind: ConstantBoolean, Bool: !value.Bool}, nil
			}
			if value.Kind == ConstantInteger {
				return ConstantValue{Kind: ConstantInteger, Int: ^value.Int}, nil
			}
		}
		return ConstantValue{}, ErrNotConstantExpression
	case *ast.BinaryExpression:
		left, err := evaluateConstantExpressionWithReferencesAndVisiting(node.Left, scope, references, visiting)
		if err != nil {
			return ConstantValue{}, err
		}
		right, err := evaluateConstantExpressionWithReferencesAndVisiting(node.Right, scope, references, visiting)
		if err != nil {
			return ConstantValue{}, err
		}
		return evaluateConstantBinary(left, right, node.Operator)
	case *ast.IdentifierExpression:
		if scope == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		symbol, ok := scope.Lookup(node.Name)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		return evaluateConstantSymbolWithReferences(symbol, scope, visiting, references)
	case *ast.MemberExpression:
		receiver, ok := node.Receiver.(*ast.IdentifierExpression)
		if !ok || scope == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		enumSymbol, ok := scope.Lookup(receiver.Name)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		if enumSymbol.Kind == ExternalTypeSymbol && enumSymbol.ExternalType != nil && enumSymbol.ExternalType.Kind == typelib.KindEnum {
			for index := range enumSymbol.ExternalType.Members {
				member := &enumSymbol.ExternalType.Members[index]
				if member.Kind == typelib.MemberConstant && normalizeName(member.Name) == normalizeName(node.Name) {
					return externalConstantValue(member.Value)
				}
			}
			return ConstantValue{}, ErrNotConstantExpression
		}
		if enumSymbol.Kind != EnumSymbol {
			return ConstantValue{}, ErrNotConstantExpression
		}
		declaration, ok := enumSymbol.Node.(*ast.EnumDeclaration)
		if !ok || declaration == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		for _, candidate := range declaration.Members {
			if candidate != nil && normalizeName(candidate.Name) == normalizeName(node.Name) {
				member := findEnumMemberSymbol(scope, declaration.Name, candidate)
				if member == nil {
					member = &Symbol{Name: candidate.Name, Kind: EnumMemberSymbol, Node: candidate, ContainerName: declaration.Name}
				}
				return evaluateConstantSymbolWithReferences(member, scope, visiting, references)
			}
		}
		return ConstantValue{}, ErrNotConstantExpression
	default:
		return ConstantValue{}, ErrNotConstantExpression
	}
}
