package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// ErrAmbiguousExternalMember indicates that a name identifies multiple
// Automation invocation forms and the caller did not select one.
var ErrAmbiguousExternalMember = fmt.Errorf("ambiguous external member invocation")

// ResolveExternalMembers returns every declaration with the requested name.
// This is important for Automation properties: one VBA property may be
// represented by distinct Property Get, Property Put, and Property PutRef
// entries. Results preserve the provider's declaration order.
func (p *ProjectScopes) ResolveExternalMembers(moduleName, typeName, memberName string) ([]*Symbol, error) {
	resolved, err := p.ResolveTypeReference(moduleName, &ast.TypeReference{Name: typeName})
	if err != nil {
		return nil, err
	}
	if resolved.Kind != ExternalLibraryType || resolved.ExternalType == nil || resolved.ExternalLibrary == nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, typeName)
	}
	matches := make([]*Symbol, 0, 3)
	for index := range resolved.ExternalType.Members {
		member := &resolved.ExternalType.Members[index]
		if normalizeName(member.Name) != normalizeName(memberName) {
			continue
		}
		matches = append(matches, &Symbol{
			Name: member.Name, Kind: ExternalMemberSymbol,
			ExternalLibrary: resolved.ExternalLibrary,
			ExternalType: resolved.ExternalType,
			ExternalMember: member,
			ProjectIdentity: resolved.ExternalLibrary.Identity.Key(),
		})
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("unknown external member: %s.%s", typeName, memberName)
	}
	return matches, nil
}

// ResolveExternalMemberForInvokeKind resolves one exact Automation invocation
// form. It never substitutes a getter for a setter or vice versa.
func (p *ProjectScopes) ResolveExternalMemberForInvokeKind(
	moduleName, typeName, memberName string,
	invokeKind typelib.InvokeKind,
) (*Symbol, error) {
	if invokeKind == "" {
		return nil, fmt.Errorf("external member resolution: invocation kind is required")
	}
	matches, err := p.ResolveExternalMembers(moduleName, typeName, memberName)
	if err != nil {
		return nil, err
	}
	var selected *Symbol
	for _, candidate := range matches {
		if candidate.ExternalMember.InvokeKind != invokeKind {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("%w: %s.%s (%s)", ErrAmbiguousExternalMember, typeName, memberName, invokeKind)
		}
		selected = candidate
	}
	if selected == nil {
		return nil, fmt.Errorf("unknown external member invocation: %s.%s (%s)", typeName, memberName, invokeKind)
	}
	return selected, nil
}

// ResolveExternalMember is the unqualified compatibility form. It succeeds
// only when the name denotes one declaration; callers resolving an Automation
// property family must select its invocation kind explicitly.
func (p *ProjectScopes) ResolveExternalMember(moduleName, typeName, memberName string) (*Symbol, error) {
	matches, err := p.ResolveExternalMembers(moduleName, typeName, memberName)
	if err != nil {
		return nil, err
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("%w: %s.%s has %d invocation forms; use ResolveExternalMemberForInvokeKind",
			ErrAmbiguousExternalMember, typeName, memberName, len(matches))
	}
	return matches[0], nil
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


// ResolveExternalDefaultMember resolves a type's explicitly marked
// Automation default member. For a CoClass, lookup starts at its declared
// DefaultInterface rather than at the class name. The invocation kind is
// mandatory so a default property's Get/Put/PutRef accessors cannot be
// interchanged accidentally.
func (p *ProjectScopes) ResolveExternalDefaultMember(
	moduleName, typeName string,
	invokeKind typelib.InvokeKind,
) (*Symbol, error) {
	if invokeKind == "" {
		return nil, fmt.Errorf("external default member resolution: invocation kind is required")
	}
	resolved, err := p.ResolveTypeReference(moduleName, &ast.TypeReference{Name: typeName})
	if err != nil {
		return nil, err
	}
	if resolved.Kind != ExternalLibraryType || resolved.ExternalType == nil || resolved.ExternalLibrary == nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, typeName)
	}
	targetLibrary := resolved.ExternalLibrary
	target := resolved.ExternalType
	if target.Kind == typelib.KindCoClass {
		defaultReference := target.DefaultInterfaceRef
		if defaultReference == nil && strings.TrimSpace(target.DefaultInterface) != "" {
			defaultReference = &typelib.TypeReference{Name: target.DefaultInterface}
		}
		// Directly constructed Library snapshots may preserve IMPLTYPEFLAGS
		// only in ImplementedInterfaces, without projecting convenience fields.
		if defaultReference == nil {
			for _, implemented := range target.ImplementedInterfaces {
				if !implemented.Default {
					continue
				}
				if defaultReference != nil {
					return nil, fmt.Errorf("external default member resolution: CoClass %s has multiple default implemented interfaces", target.Name)
				}
				reference := implemented.Reference
				defaultReference = &reference
			}
		}
		if defaultReference == nil {
			return nil, fmt.Errorf("external default member resolution: CoClass %s does not declare a default interface", target.Name)
		}
		if strings.TrimSpace(defaultReference.Name) == "" {
			return nil, fmt.Errorf("external default member resolution: CoClass %s has an empty default interface reference", target.Name)
		}
		if defaultReference.Library == nil {
			var ok bool
			target, ok = resolved.ExternalLibrary.FindType(defaultReference.Name)
			if !ok {
				return nil, fmt.Errorf("external default member resolution: CoClass %s references missing default interface %s in library %s",
					resolved.ExternalType.Name, defaultReference.Name, resolved.ExternalLibrary.Name)
			}
		} else {
			targetLibrary, target, err = p.resolveQualifiedExternalType(defaultReference.Library, defaultReference.Name)
			if err != nil {
				return nil, fmt.Errorf("external default member resolution: CoClass %s default interface %s: %w",
					resolved.ExternalType.Name, defaultReference.Name, err)
			}
		}
	}
	member, ok := target.FindDefaultMember(invokeKind)
	if !ok {
		return nil, fmt.Errorf("external default member resolution: %s has no default member for %s", target.Name, invokeKind)
	}
	return &Symbol{
		Name: member.Name, Kind: ExternalMemberSymbol,
		ExternalLibrary: targetLibrary,
		ExternalType: target,
		ExternalMember: member,
		ProjectIdentity: targetLibrary.Identity.Key(),
	}, nil
}


// resolveQualifiedExternalType resolves a TypeLib-qualified type identity
// from the complete set of loaded library snapshots. Ordinary scope indexing
// intentionally hides colliding names, so it must not be used for this lookup.
func (p *ProjectScopes) resolveQualifiedExternalType(identity *typelib.Identity, name string) (*typelib.Library, *typelib.Type, error) {
	if p == nil || identity == nil || strings.TrimSpace(name) == "" {
		return nil, nil, fmt.Errorf("%w: incomplete qualified external type reference", ErrInvalidTypeTarget)
	}
	var selectedLibrary *typelib.Library
	var selected *typelib.Type
	for _, library := range p.ExternalLibraries {
		if library == nil || library.Identity.Key() != identity.Key() {
			continue
		}
		externalType, ok := library.FindType(name)
		if !ok {
			continue
		}
		if selected != nil {
			return nil, nil, fmt.Errorf("%w: %s in Type Library %s", ErrAmbiguousType, name, identity.Key())
		}
		selectedLibrary, selected = library, externalType
	}
	if selected == nil {
		return nil, nil, fmt.Errorf("%w: %s in Type Library %s is not loaded", ErrUnknownType, name, identity.Key())
	}
	return selectedLibrary, selected, nil
}
