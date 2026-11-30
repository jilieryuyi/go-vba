package semantic

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

var (
	ErrNotEnumType        = errors.New("type is not an Enum")
	ErrNotUserDefinedType = errors.New("type is not a user-defined Type")
	ErrUnknownEnumMember  = errors.New("unknown Enum member")
	ErrUnknownUDTField    = errors.New("unknown user-defined Type field")
)

// ResolveEnumMember resolves a member declared by a visible Enum type.
// It works for local and imported Enum declarations and is case-insensitive.
func (p *ProjectScopes) ResolveEnumMember(moduleName, enumName, memberName string) (*Symbol, error) {
	resolved, err := p.ResolveTypeReference(moduleName, &ast.TypeReference{Name: enumName})
	if err != nil {
		return nil, err
	}
	if resolved.Kind != EnumType {
		return nil, fmt.Errorf("%w: %s", ErrNotEnumType, enumName)
	}
	declaration, ok := resolved.Symbol.Node.(*ast.EnumDeclaration)
	if !ok || declaration == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotEnumType, enumName)
	}
	for _, member := range declaration.Members {
		if member == nil || normalizeName(member.Name) != normalizeName(memberName) {
			continue
		}
		return &Symbol{
			Name:       member.Name,
			Kind:       EnumMemberSymbol,
			Node:       member,
			Access:     resolved.Symbol.Access,
			ModuleName: resolved.Symbol.ModuleName,
		}, nil
	}
	return nil, fmt.Errorf("%w: %s.%s", ErrUnknownEnumMember, enumName, memberName)
}

// ResolveUDTField resolves a field declared by a visible user-defined Type.
// Fields are read from the declaration AST so this also works for UDTs imported
// from another loaded project without copying their type scopes.
func (p *ProjectScopes) ResolveUDTField(moduleName, typeName, fieldName string) (*Symbol, error) {
	resolved, err := p.ResolveTypeReference(moduleName, &ast.TypeReference{Name: typeName})
	if err != nil {
		return nil, err
	}
	if resolved.Kind != UserDefinedType {
		return nil, fmt.Errorf("%w: %s", ErrNotUserDefinedType, typeName)
	}
	declaration, ok := resolved.Symbol.Node.(*ast.UserTypeDeclaration)
	if !ok || declaration == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotUserDefinedType, typeName)
	}
	for _, field := range declaration.Fields {
		if field == nil || normalizeName(field.Name) != normalizeName(fieldName) {
			continue
		}
		return &Symbol{
			Name:       field.Name,
			Kind:       VariableSymbol,
			Node:       field,
			ModuleName: resolved.Symbol.ModuleName,
		}, nil
	}
	return nil, fmt.Errorf("%w: %s.%s", ErrUnknownUDTField, typeName, fieldName)
}
