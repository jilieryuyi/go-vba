package semantic

import (
	"context"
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
	rootLibrary := resolved.ExternalLibrary
	rootType := resolved.ExternalType
	if rootType.Kind == typelib.KindCoClass {
		reference := rootType.DefaultInterfaceRef
		if reference == nil && strings.TrimSpace(rootType.DefaultInterface) != "" {
			reference = &typelib.TypeReference{Name: rootType.DefaultInterface}
		}
		if reference == nil {
			for _, implemented := range rootType.ImplementedInterfaces {
				if !implemented.Default {
					continue
				}
				if reference != nil {
					return nil, fmt.Errorf("external member resolution: CoClass %s has multiple default interfaces", rootType.Name)
				}
				copy := implemented.Reference
				reference = &copy
			}
		}
		if reference == nil {
			return nil, fmt.Errorf("external member resolution: CoClass %s has no default interface", rootType.Name)
		}
		if reference.Library == nil {
			var ok bool
			rootType, ok = rootLibrary.FindType(reference.Name)
			if !ok {
				return nil, fmt.Errorf("external member resolution: CoClass %s references missing interface %s", resolved.ExternalType.Name, reference.Name)
			}
		} else {
			rootLibrary, rootType, err = p.resolveQualifiedExternalType(reference.Library, reference.Name)
			if err != nil {
				return nil, fmt.Errorf("external member resolution: CoClass %s default interface: %w", resolved.ExternalType.Name, err)
			}
		}
	}
	if rootType.Kind != typelib.KindInterface && rootType.Kind != typelib.KindDispatch {
		return nil, fmt.Errorf("%w: %s is not an interface or dispatch type", ErrInvalidTypeTarget, rootType.Name)
	}
	inherited, err := rootLibrary.ResolveInterfaceMembersWithProvider(
		context.Background(), projectTypeLibraryProvider{libraries: p.ExternalLibraries},
		typelib.TypeReference{Name: rootType.Name},
	)
	if err != nil {
		return nil, fmt.Errorf("external member resolution: resolve interface inheritance for %s: %w", rootType.Name, err)
	}
	matches := make([]*Symbol, 0, 3)
	for _, candidate := range inherited {
		if normalizeName(candidate.Member.Name) != normalizeName(memberName) {
			continue
		}
		declaringLibrary, declaringType, resolveErr := p.resolveQualifiedExternalType(
			&candidate.DeclaringType.Library, candidate.DeclaringType.Name,
		)
		if resolveErr != nil {
			return nil, fmt.Errorf("external member resolution: resolve declaring interface %s: %w", candidate.DeclaringType.Name, resolveErr)
		}
		var member *typelib.Member
		var ok bool
		if candidate.Member.InvokeKind == "" {
			member, ok = declaringType.FindMember(candidate.Member.Name)
		} else {
			member, ok = declaringType.FindMemberByInvokeKind(candidate.Member.Name, candidate.Member.InvokeKind)
		}
		if !ok {
			return nil, fmt.Errorf("external member resolution: declaration %s.%s changed during resolution", candidate.DeclaringType.Name, candidate.Member.Name)
		}
		matches = append(matches, &Symbol{
			Name: member.Name, Kind: ExternalMemberSymbol,
			ExternalLibrary: declaringLibrary, ExternalType: declaringType,
			ExternalMember: member, ProjectIdentity: declaringLibrary.Identity.Key(),
		})
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("unknown external member: %s.%s", typeName, memberName)
	}
	return matches, nil
}

// ResolveExternalMemberByQuery resolves an external interface member using
// any combination of its VBA name, COM DISPID, and Automation invocation kind.
// DISPID lookup deliberately reports duplicate matches across inheritance as
// ambiguous rather than applying name-based derived-interface shadowing.
func (p *ProjectScopes) ResolveExternalMemberByQuery(moduleName, typeName string, query typelib.InterfaceMemberQuery) (*Symbol, error) {
	library, target, err := p.resolveExternalInterface(moduleName, typeName)
	if err != nil {
		return nil, err
	}
	members, err := library.ResolveInterfaceMembersWithProvider(
		context.Background(), projectTypeLibraryProvider{libraries: p.ExternalLibraries},
		typelib.TypeReference{Name: target.Name},
	)
	if err != nil {
		return nil, fmt.Errorf("external member resolution: resolve interface inheritance for %s: %w", target.Name, err)
	}
	candidate, err := typelib.ResolveInterfaceMember(members, query)
	if err != nil {
		return nil, fmt.Errorf("external member resolution: %s (%s): %w", typeName, describeExternalMemberQuery(query), err)
	}
	declaringLibrary, declaringType, err := p.resolveQualifiedExternalType(&candidate.DeclaringType.Library, candidate.DeclaringType.Name)
	if err != nil {
		return nil, fmt.Errorf("external member resolution: resolve declaring interface %s: %w", candidate.DeclaringType.Name, err)
	}
	var member *typelib.Member
	var ok bool
	if candidate.Member.InvokeKind == "" {
		member, ok = declaringType.FindMember(candidate.Member.Name)
	} else {
		member, ok = declaringType.FindMemberByInvokeKind(candidate.Member.Name, candidate.Member.InvokeKind)
	}
	if !ok || (query.DISPID != nil && (!member.HasDISPID || member.DISPID != *query.DISPID)) {
		return nil, fmt.Errorf("external member resolution: declaration %s.%s changed during resolution", candidate.DeclaringType.Name, candidate.Member.Name)
	}
	return &Symbol{
		Name: member.Name, Kind: ExternalMemberSymbol,
		ExternalLibrary: declaringLibrary, ExternalType: declaringType,
		ExternalMember: member, ProjectIdentity: declaringLibrary.Identity.Key(),
	}, nil
}

// describeExternalMemberQuery renders the selectors that participated in a
// failed Type Library lookup. In particular, it keeps an empty name from
// producing an unhelpful "Type." diagnostic for DISPID-only binding.
func describeExternalMemberQuery(query typelib.InterfaceMemberQuery) string {
	parts := make([]string, 0, 3)
	if name := strings.TrimSpace(query.Name); name != "" {
		parts = append(parts, fmt.Sprintf("name=%q", name))
	}
	if query.DISPID != nil {
		parts = append(parts, fmt.Sprintf("DISPID=%d", *query.DISPID))
	}
	if query.InvokeKind != "" {
		parts = append(parts, fmt.Sprintf("invoke=%s", query.InvokeKind))
	}
	return strings.Join(parts, ", ")
}

// ResolveExternalMemberByDISPID resolves a unique declaration by COM DISPID.
// Duplicate DISPIDs on separate interface declarations are reported as ambiguous.
func (p *ProjectScopes) ResolveExternalMemberByDISPID(moduleName, typeName string, dispid int32, invokeKind typelib.InvokeKind) (*Symbol, error) {
	return p.ResolveExternalMemberByQuery(moduleName, typeName, typelib.InterfaceMemberQuery{
		DISPID: &dispid, InvokeKind: invokeKind,
	})
}

// resolveExternalInterface resolves a type to the interface exposed by its
// CoClass default-interface relationship, if the requested type is a CoClass.
func (p *ProjectScopes) resolveExternalInterface(moduleName, typeName string) (*typelib.Library, *typelib.Type, error) {
	resolved, err := p.ResolveTypeReference(moduleName, &ast.TypeReference{Name: typeName})
	if err != nil {
		return nil, nil, err
	}
	if resolved.Kind != ExternalLibraryType || resolved.ExternalType == nil || resolved.ExternalLibrary == nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrInvalidTypeTarget, typeName)
	}
	library, target := resolved.ExternalLibrary, resolved.ExternalType
	if target.Kind == typelib.KindCoClass {
		reference := target.DefaultInterfaceRef
		if reference == nil && strings.TrimSpace(target.DefaultInterface) != "" {
			reference = &typelib.TypeReference{Name: target.DefaultInterface}
		}
		if reference == nil {
			for _, implemented := range target.ImplementedInterfaces {
				if !implemented.Default {
					continue
				}
				if reference != nil {
					return nil, nil, fmt.Errorf("external member resolution: CoClass %s has multiple default interfaces", target.Name)
				}
				copy := implemented.Reference
				reference = &copy
			}
		}
		if reference == nil || strings.TrimSpace(reference.Name) == "" {
			return nil, nil, fmt.Errorf("external member resolution: CoClass %s has no valid default interface", target.Name)
		}
		if reference.Library == nil {
			var ok bool
			target, ok = library.FindType(reference.Name)
			if !ok {
				return nil, nil, fmt.Errorf("external member resolution: CoClass %s references missing interface %s", resolved.ExternalType.Name, reference.Name)
			}
		} else {
			library, target, err = p.resolveQualifiedExternalType(reference.Library, reference.Name)
			if err != nil {
				return nil, nil, fmt.Errorf("external member resolution: CoClass %s default interface: %w", resolved.ExternalType.Name, err)
			}
		}
	}
	if target.Kind != typelib.KindInterface && target.Kind != typelib.KindDispatch {
		return nil, nil, fmt.Errorf("%w: %s is not an interface or dispatch type", ErrInvalidTypeTarget, target.Name)
	}
	return library, target, nil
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
	matches = nearestExternalMemberFamily(matches)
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
	matches = nearestExternalMemberFamily(matches)
	if len(matches) != 1 {
		return nil, fmt.Errorf("%w: %s.%s has %d invocation forms; use ResolveExternalMemberForInvokeKind",
			ErrAmbiguousExternalMember, typeName, memberName, len(matches))
	}
	return matches[0], nil
}

// nearestExternalMemberFamily keeps declarations from the first (most-derived)
// interface in the root-first inheritance result. A derived declaration
// replaces the inherited member family as a unit; accessors are never mixed.
func nearestExternalMemberFamily(matches []*Symbol) []*Symbol {
	if len(matches) == 0 || matches[0] == nil ||
		matches[0].ExternalLibrary == nil || matches[0].ExternalType == nil {
		return matches
	}
	identity := matches[0].ExternalType.Identity(matches[0].ExternalLibrary.Identity).Key()
	selected := make([]*Symbol, 0, len(matches))
	for _, candidate := range matches {
		if candidate == nil || candidate.ExternalLibrary == nil || candidate.ExternalType == nil {
			continue
		}
		if candidate.ExternalType.Identity(candidate.ExternalLibrary.Identity).Key() == identity {
			selected = append(selected, candidate)
		}
	}
	return selected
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
	if target.Kind != typelib.KindInterface && target.Kind != typelib.KindDispatch {
		return nil, fmt.Errorf("external default member resolution: %s resolves to %s, want interface or dispatch", target.Name, target.Kind)
	}
	members, err := targetLibrary.ResolveInterfaceMembersWithProvider(
		context.Background(), projectTypeLibraryProvider{libraries: p.ExternalLibraries},
		typelib.TypeReference{Name: target.Name},
	)
	if err != nil {
		return nil, fmt.Errorf("external default member resolution: resolve interface inheritance for %s: %w", target.Name, err)
	}
	// Select the nearest interface that declares any default accessor first.
	// Do not fall through to a base interface for a missing accessor: doing so
	// could combine a derived Property Get with a base Property Put.
	var declaringIdentity *typelib.TypeIdentity
	for index := range members {
		candidate := &members[index]
		if !candidate.Member.DefaultMember {
			continue
		}
		identity := candidate.DeclaringType
		declaringIdentity = &identity
		break
	}
	if declaringIdentity == nil {
		return nil, fmt.Errorf("external default member resolution: %s and its base interfaces declare no default member", target.Name)
	}
	var selected *typelib.InterfaceMember
	for index := range members {
		candidate := &members[index]
		if candidate.DeclaringType.Key() != declaringIdentity.Key() ||
			!candidate.Member.DefaultMember || candidate.Member.InvokeKind != invokeKind {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("%w: interface %s declares multiple default members for %s",
				ErrAmbiguousExternalMember, candidate.DeclaringType.Name, invokeKind)
		}
		selected = candidate
	}
	if selected == nil {
		return nil, fmt.Errorf("external default member resolution: most-derived default interface %s has no default accessor for %s",
			declaringIdentity.Name, invokeKind)
	}
	declaringLibrary, declaringType, err := p.resolveQualifiedExternalType(&selected.DeclaringType.Library, selected.DeclaringType.Name)
	if err != nil {
		return nil, fmt.Errorf("external default member resolution: resolve declaring interface %s: %w", selected.DeclaringType.Name, err)
	}
	member, ok := declaringType.FindMemberByInvokeKind(selected.Member.Name, invokeKind)
	if !ok || !member.DefaultMember {
		return nil, fmt.Errorf("external default member resolution: declaration %s.%s changed during resolution",
			selected.DeclaringType.Name, selected.Member.Name)
	}
	return &Symbol{
		Name: member.Name, Kind: ExternalMemberSymbol,
		ExternalLibrary: declaringLibrary,
		ExternalType: declaringType,
		ExternalMember: member,
		ProjectIdentity: declaringLibrary.Identity.Key(),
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


// projectTypeLibraryProvider exposes the immutable snapshots already loaded
// into ProjectScopes to the TypeLib inheritance resolver.
type projectTypeLibraryProvider struct {
	libraries []*typelib.Library
}

func (provider projectTypeLibraryProvider) LoadTypeLibrary(ctx context.Context, identity typelib.Identity) (*typelib.Library, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var selected *typelib.Library
	for _, library := range provider.libraries {
		if library == nil || library.Identity.Key() != identity.Key() {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("%w: duplicate loaded Type Library identity %s", ErrAmbiguousType, identity.Key())
		}
		selected = library
	}
	if selected == nil {
		return nil, fmt.Errorf("%w: Type Library %s is not loaded", ErrUnknownType, identity.Key())
	}
	return selected.Clone(), nil
}
