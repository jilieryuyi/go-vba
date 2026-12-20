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
			if field.DeclarationScope != nil {
				resolved, err = p.resolveTypeReferenceInScope(field.DeclarationScope, field.ModuleName, declaration.Type)
			} else {
				resolved, err = p.ResolveTypeReference(field.ModuleName, declaration.Type)
			}
			if err != nil {
				return UDTFieldResolution{}, fmt.Errorf("%w: field %s: %v", ErrInvalidUDTFieldPath, fieldName, err)
			}
		}
		result = UDTFieldResolution{Field: field, Type: resolved}
		if declaration.IsArray {
			var array ArrayTypeDescriptor
			var arrayErr error
			if field.DeclarationScope != nil {
				// Imported UDT fields must resolve bounds in the scope that owns
				// the type declaration, not in the consuming project's modules.
				array, arrayErr = p.ResolveArrayTypeDescriptorInScope(field.DeclarationScope, field.ModuleName, declaration)
			} else {
				array, arrayErr = p.ResolveArrayTypeDescriptor(field.ModuleName, declaration)
			}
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

// ErrInvalidUDTArrayIndex indicates that an indexed UDT array field access
// does not satisfy the array declaration's rank or statically known bounds.
var ErrInvalidUDTArrayIndex = errors.New("invalid user-defined Type array index")

// ResolveUDTArrayFieldPath resolves an indexed array field followed by optional
// nested UDT fields, for example Order.Lines(0).Product.Code. The index
// expressions are not evaluated; literal integer indices are checked against
// fixed bounds while non-constant expressions are left for runtime evaluation.
func (p *ProjectScopes) ResolveUDTArrayFieldPath(moduleName, typeName, arrayFieldName string, indices []ast.Expression, nestedFields ...string) (UDTFieldResolution, error) {
	if p == nil || len(indices) == 0 {
		return UDTFieldResolution{}, fmt.Errorf("%w: at least one index is required", ErrInvalidUDTArrayIndex)
	}
	arrayField, err := p.ResolveUDTFieldPath(moduleName, typeName, arrayFieldName)
	if err != nil {
		return UDTFieldResolution{}, err
	}
	if arrayField.Array == nil {
		return UDTFieldResolution{}, fmt.Errorf("%w: %s is not an array field", ErrInvalidUDTArrayIndex, arrayFieldName)
	}
	shape := arrayField.Array
	if !shape.Dynamic && len(indices) != shape.Rank {
		return UDTFieldResolution{}, fmt.Errorf("%w: %s expects %d indices, got %d", ErrInvalidUDTArrayIndex, arrayFieldName, shape.Rank, len(indices))
	}
	if shape.Dynamic && shape.Rank > 0 && len(indices) != shape.Rank {
		return UDTFieldResolution{}, fmt.Errorf("%w: %s expects %d indices, got %d", ErrInvalidUDTArrayIndex, arrayFieldName, shape.Rank, len(indices))
	}
	for dimension, expression := range indices {
		if expression == nil {
			return UDTFieldResolution{}, fmt.Errorf("%w: index %d is nil", ErrInvalidUDTArrayIndex, dimension+1)
		}
		if dimension >= len(shape.Bounds) {
			continue
		}
		var scope *Scope
		if arrayField.Field != nil {
			scope = arrayField.Field.DeclarationScope
		}
		value, evalErr := evaluateReDimInteger(expression, scope)
		if evalErr != nil {
			if errors.Is(evalErr, ErrNotConstantExpression) {
				// Runtime-dependent indices are validated by the interpreter.
				continue
			}
			return UDTFieldResolution{}, fmt.Errorf("%w: index %d: %v", ErrInvalidUDTArrayIndex, dimension+1, evalErr)
		}
		bounds := shape.Bounds[dimension]
		if value < bounds.Lower || value > bounds.Upper {
			return UDTFieldResolution{}, fmt.Errorf("%w: index %d value %d is outside %d To %d", ErrInvalidUDTArrayIndex, dimension+1, value, bounds.Lower, bounds.Upper)
		}
	}
	if len(nestedFields) == 0 {
		return arrayField, nil
	}
	if arrayField.Type.Kind != UserDefinedType {
		return UDTFieldResolution{}, fmt.Errorf("%w: array element type %s is not a user-defined Type", ErrInvalidUDTArrayIndex, arrayField.Type.Name)
	}
	return p.ResolveUDTFieldPath(arrayField.Field.ModuleName, arrayField.Type.Name, nestedFields...)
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

// DefaultMemberForType returns the default member only for a concrete class
// type owned by this project. Variant, Object, UDT, external and foreign
// project types intentionally remain unresolved for late-bound dispatch.
func (p *ProjectScopes) DefaultMemberForType(resolved ResolvedType) (*DefaultMember, bool) {
	if p == nil || resolved.Kind != ClassInstanceType || resolved.Symbol == nil {
		return nil, false
	}
	if resolved.Symbol.Kind != ClassSymbol ||
		resolved.ProjectIdentity == "" ||
		resolved.ProjectIdentity != p.ProjectIdentity ||
		normalizeName(resolved.Symbol.ModuleName) != normalizeName(resolved.Name) {
		return nil, false
	}
	member := p.DefaultMembers[normalizeName(resolved.Name)]
	if member == nil || normalizeName(member.ModuleName) != normalizeName(resolved.Name) {
		return nil, false
	}
	return member, true
}

// CanInvokeDefaultMember reports whether a concrete project class's default
// member can accept the supplied positional argument count. It does not
// rewrite expressions or consume explicit call arguments.
func (p *ProjectScopes) CanInvokeDefaultMember(resolved ResolvedType, argumentCount int) bool {
	member, ok := p.DefaultMemberForType(resolved)
	return ok && member.AcceptsArgumentCount(argumentCount)
}

// CanInvokeDefaultMemberArguments validates an actual AST argument list for a
// concrete project class. The argument nodes are inspected but never mutated.
func (p *ProjectScopes) CanInvokeDefaultMemberArguments(resolved ResolvedType, arguments []*ast.Argument) bool {
	member, ok := p.DefaultMemberForType(resolved)
	return ok && member.AcceptsArguments(arguments)
}

