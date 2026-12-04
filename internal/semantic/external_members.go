package semantic

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// ResolveExternalMember resolves a method, property, or constant declared by
// an imported type-library type. The returned Symbol keeps the original
// metadata pointers so adapters can inspect signatures without copying them.
func (p *ProjectScopes) ResolveExternalMember(moduleName, typeName, memberName string) (*Symbol, error) {
	resolved, err := p.ResolveTypeReference(moduleName, &ast.TypeReference{Name: typeName})
	if err != nil {
		return nil, err
	}
	if resolved.Kind != ExternalLibraryType || resolved.ExternalType == nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, typeName)
	}
	for index := range resolved.ExternalType.Members {
		member := &resolved.ExternalType.Members[index]
		if normalizeName(member.Name) != normalizeName(memberName) {
			continue
		}
		return &Symbol{
			Name: member.Name, Kind: ExternalMemberSymbol,
			ExternalLibrary: resolved.ExternalLibrary,
			ExternalType: resolved.ExternalType,
			ExternalMember: member,
			ProjectIdentity: resolved.ExternalLibrary.Identity.Key(),
		}, nil
	}
	return nil, fmt.Errorf("unknown external member: %s.%s", typeName, memberName)
}

// ResolveExternalConstant resolves a library-level constant imported from a
// type library, using the same case-insensitive and shadowing rules as Scope.
func (p *ProjectScopes) ResolveExternalConstant(moduleName, name string) (*Symbol, bool) {
	moduleScope, ok := p.ModuleScope(moduleName)
	if !ok {
		return nil, false
	}
	symbol, ok := moduleScope.Lookup(name)
	if !ok || symbol == nil || symbol.Kind != ExternalMemberSymbol || symbol.ExternalMember == nil {
		return nil, false
	}
	if symbol.ExternalMember.Kind != typelib.MemberConstant {
		return nil, false
	}
	return symbol, true
}
