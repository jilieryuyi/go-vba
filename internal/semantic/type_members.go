package semantic

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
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
	if resolved.Kind == ExternalLibraryType && resolved.ExternalType != nil {
		if resolved.ExternalType.Kind != typelib.KindEnum {
			return nil, fmt.Errorf("%w: %s", ErrNotEnumType, enumName)
		}
		for index := range resolved.ExternalType.Members {
			member := &resolved.ExternalType.Members[index]
			if member.Kind == typelib.MemberConstant && normalizeName(member.Name) == normalizeName(memberName) {
				return &Symbol{
					Name: member.Name, Kind: ExternalMemberSymbol,
					ExternalLibrary: resolved.ExternalLibrary,
					ExternalType: resolved.ExternalType,
					ExternalMember: member,
					ProjectIdentity: resolved.ExternalLibrary.Identity.Key(),
				}, nil
			}
		}
		return nil, fmt.Errorf("%w: %s.%s", ErrUnknownEnumMember, enumName, memberName)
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
			Name:             member.Name,
			Kind:             EnumMemberSymbol,
			Node:             member,
			Access:           resolved.Symbol.Access,
			ModuleName:       resolved.Symbol.ModuleName,
			ContainerName:    resolved.Symbol.Name,
			ProjectIdentity:  resolved.Symbol.ProjectIdentity,
			DeclarationScope: resolved.Symbol.DeclarationScope,
		}, nil
	}
	return nil, fmt.Errorf("%w: %s.%s", ErrUnknownEnumMember, enumName, memberName)
}


// ResolveEnumMemberValue resolves an Enum member and evaluates its compile-time
// value in the declaration's owning scope. This preserves imported-project
// visibility and supports implicit ordinals as well as explicit expressions.
func (p *ProjectScopes) ResolveEnumMemberValue(moduleName, enumName, memberName string) (ConstantValue, error) {
	member, err := p.ResolveEnumMember(moduleName, enumName, memberName)
	if err != nil {
		return ConstantValue{}, err
	}
	return evaluateConstantSymbol(member, nil, make(map[*Symbol]bool))
}


var ErrInvalidUDTFieldPath = errors.New("invalid user-defined Type field path")

// UDTFieldResolution describes a field and its declared semantic type.
type UDTFieldResolution struct {
	Field *Symbol
	Type  ResolvedType
	// Array is non-nil when the field is declared with fixed or dynamic
	// array dimensions. Type always describes the array element type.
	Array *ArrayTypeDescriptor
}

// ResolveUDTFieldPath resolves a finite dotted field path such as
// Order.Customer.Address.PostalCode. Each step is resolved in the module that
// declared the containing UDT, which is essential for imported project types.
func (p *ProjectScopes) ResolveUDTFieldPath(moduleName, typeName string, fields ...string) (UDTFieldResolution, error) {
	if p == nil || len(fields) == 0 {
		return UDTFieldResolution{}, ErrInvalidUDTFieldPath
	}
	currentModule, currentType := moduleName, typeName
	var result UDTFieldResolution
	for index, fieldName := range fields {
		owner, err := p.ResolveTypeReference(currentModule, &ast.TypeReference{Name: currentType})
		if err != nil {
			return UDTFieldResolution{}, fmt.Errorf("%w: %s: %v", ErrInvalidUDTFieldPath, currentType, err)
		}
		if owner.Kind != UserDefinedType || owner.Symbol == nil {
			return UDTFieldResolution{}, fmt.Errorf("%w: %s is not a user-defined Type", ErrInvalidUDTFieldPath, currentType)
		}
		field, err := p.ResolveUDTField(currentModule, currentType, fieldName)
		if err != nil {
			return UDTFieldResolution{}, fmt.Errorf("%w: %s.%s: %v", ErrInvalidUDTFieldPath, currentType, fieldName, err)
		}
		declaration, ok := field.Node.(*ast.VariableDeclarator)
		if !ok || declaration == nil {
			return UDTFieldResolution{}, fmt.Errorf("%w: field %s has no variable declaration", ErrInvalidUDTFieldPath, fieldName)
		}
		resolved := ResolvedType{Name: "Variant", Kind: VariantType}
		if declaration.Type != nil {
			resolved, err = p.ResolveTypeReference(field.ModuleName, declaration.Type)
			if err != nil {
				return UDTFieldResolution{}, fmt.Errorf("%w: field %s: %v", ErrInvalidUDTFieldPath, fieldName, err)
			}
		}
		result = UDTFieldResolution{Field: field, Type: resolved}
		if declaration.IsArray {
			array, arrayErr := p.ResolveArrayTypeDescriptor(field.ModuleName, declaration)
			if arrayErr != nil {
				return UDTFieldResolution{}, fmt.Errorf("%w: array field %s: %v", ErrInvalidUDTFieldPath, fieldName, arrayErr)
			}
			result.Array = &array
		}
		if index < len(fields)-1 {
			if result.Array != nil {
				return UDTFieldResolution{}, fmt.Errorf("%w: array field %s requires an index before traversing nested fields", ErrInvalidUDTFieldPath, fieldName)
			}
			if resolved.Kind != UserDefinedType {
				return UDTFieldResolution{}, fmt.Errorf("%w: intermediate field %s is not a user-defined Type", ErrInvalidUDTFieldPath, fieldName)
			}
			currentModule, currentType = field.ModuleName, resolved.Name
		}
	}
	return result, nil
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
			Name:             field.Name,
			Kind:             VariableSymbol,
			Node:             field,
			ModuleName:       resolved.Symbol.ModuleName,
			ContainerName:    resolved.Symbol.Name,
			ProjectIdentity:  resolved.Symbol.ProjectIdentity,
			DeclarationScope: resolved.Symbol.DeclarationScope,
		}, nil
	}
	return nil, fmt.Errorf("%w: %s.%s", ErrUnknownUDTField, typeName, fieldName)
}
