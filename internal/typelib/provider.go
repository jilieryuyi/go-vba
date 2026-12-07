package typelib

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Provider loads a type library by its stable registered identity.
// Implementations may use Windows OLE Automation, embedded metadata, or a
// user-supplied Office-kernel adapter; this package makes no OS assumptions.
type Provider interface {
	LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error)
}

 
// ResolveTypeReferenceWithProvider resolves aliases across declared Type Library
// references. Unlike ResolveTypeReference, it can follow BaseTypeLibrary into
// another library. Every loaded library is checked against the requested
// identity, and cycles are detected using library-qualified type identities.
func (l *Library) ResolveTypeReferenceWithProvider(ctx context.Context, provider Provider, name string) (string, *Type, error) {
	if l == nil {
		return "", nil, fmt.Errorf("type library is nil")
	}
	if ctx == nil {
		return "", nil, fmt.Errorf("type library resolution: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if provider == nil {
		return "", nil, fmt.Errorf("type library resolution: provider is nil")
	}
	currentLibrary := l
	currentName := strings.TrimSpace(name)
	if currentName == "" {
		return "", nil, fmt.Errorf("type reference is empty")
	}
	seen := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		typ, ok := currentLibrary.FindType(currentName)
		if !ok {
			return strings.ToLower(currentName), nil, nil
		}
		identity := typ.Identity(currentLibrary.Identity)
		if _, exists := seen[identity.Key()]; exists {
			return "", nil, fmt.Errorf("type alias cycle at %s.%s", currentLibrary.Identity.Key(), typ.Name)
		}
		seen[identity.Key()] = struct{}{}
		if typ.Kind != KindAlias {
			return identity.Key(), typ, nil
		}
		target := strings.TrimSpace(typ.BaseType)
		if target == "" {
			return "", nil, fmt.Errorf("type alias %q has no base type", typ.Name)
		}
		if typ.BaseTypeLibrary == nil {
			currentName = target
			continue
		}
		expected := *typ.BaseTypeLibrary
		declared := false
		for _, reference := range currentLibrary.References {
			if reference.Key() == expected.Key() {
				declared = true
				break
			}
		}
		if !declared {
			return "", nil, fmt.Errorf("resolve alias %q: referenced type library %q is not declared by %q",
				typ.Name, expected.Key(), currentLibrary.Identity.Key())
		}
		loaded, err := provider.LoadTypeLibrary(ctx, expected)
		if err != nil {
			return "", nil, fmt.Errorf("resolve alias %q through type library %q: %w", typ.Name, expected.Key(), err)
		}
		if loaded == nil {
			return "", nil, fmt.Errorf("resolve alias %q: provider returned a nil type library for %q", typ.Name, expected.Key())
		}
		if loaded.Identity.Key() != expected.Key() {
			return "", nil, fmt.Errorf("resolve alias %q: provider returned type library %q, want %q", typ.Name, loaded.Identity.Key(), expected.Key())
		}
		if err := loaded.Validate(); err != nil {
			return "", nil, fmt.Errorf("resolve alias %q: referenced type library %q is invalid: %w", typ.Name, expected.Key(), err)
		}
		if _, exists := loaded.FindType(target); !exists {
			return "", nil, fmt.Errorf("resolve alias %q: type %q does not exist in referenced library %q", typ.Name, target, expected.Key())
		}
		currentLibrary = loaded
		currentName = target
	}
}


// ResolveInterfaceInheritanceWithProvider returns the interface inheritance
// chain in root-first depth-first order. ImplementedInterfaces on interface
// and dispatch types are treated as their direct base-interface declarations.
// Each identity appears once; a repeated identity on the active path is a cycle.
func (l *Library) ResolveInterfaceInheritanceWithProvider(ctx context.Context, provider Provider, reference TypeReference) ([]TypeIdentity, error) {
	if l == nil {
		return nil, fmt.Errorf("type library is nil")
	}
	if ctx == nil {
		return nil, fmt.Errorf("interface inheritance resolution: context is nil")
	}
	if provider == nil {
		return nil, fmt.Errorf("interface inheritance resolution: provider is nil")
	}
	if strings.TrimSpace(reference.Name) == "" {
		return nil, fmt.Errorf("interface reference is empty")
	}
	rootLibrary := l
	if reference.Library != nil {
		var err error
		rootLibrary, err = loadReferencedLibrary(ctx, provider, l, *reference.Library)
		if err != nil {
			return nil, fmt.Errorf("interface %q: %w", reference.Name, err)
		}
	}
	chain := make([]TypeIdentity, 0)
	visited := make(map[string]bool)
	active := make(map[string]bool)
	var visit func(*Library, string) error
	visit = func(owner *Library, name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		currentLibrary := owner
		currentName := strings.TrimSpace(name)
		aliasPath := make(map[string]bool)
		var typ *Type
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			var ok bool
			typ, ok = currentLibrary.FindType(currentName)
			if !ok {
				return fmt.Errorf("interface %q does not exist in type library %q", currentName, currentLibrary.Identity.Key())
			}
			aliasIdentity := typ.Identity(currentLibrary.Identity)
			if aliasPath[aliasIdentity.Key()] {
				return fmt.Errorf("type alias cycle at %s.%s", currentLibrary.Identity.Key(), typ.Name)
			}
			aliasPath[aliasIdentity.Key()] = true
			if typ.Kind != KindAlias {
				break
			}
			target := strings.TrimSpace(typ.BaseType)
			if target == "" {
				return fmt.Errorf("type alias %q has no base type", typ.Name)
			}
			if typ.BaseTypeLibrary == nil {
				currentName = target
				continue
			}
			loaded, err := loadReferencedLibrary(ctx, provider, currentLibrary, *typ.BaseTypeLibrary)
			if err != nil {
				return fmt.Errorf("resolve interface alias %q: %w", typ.Name, err)
			}
			currentLibrary = loaded
			currentName = target
		}
		owner = currentLibrary
		if typ.Kind != KindInterface && typ.Kind != KindDispatch {
			return fmt.Errorf("type %q in library %q is %s, not an interface or dispatch type", typ.Name, owner.Identity.Key(), typ.Kind)
		}
		identity := typ.Identity(owner.Identity)
		key := identity.Key()
		if active[key] {
			return fmt.Errorf("interface inheritance cycle at %s.%s", owner.Identity.Key(), typ.Name)
		}
		if visited[key] {
			return nil
		}
		active[key] = true
		visited[key] = true
		chain = append(chain, identity)
		for _, implemented := range typ.ImplementedInterfaces {
			base := implemented.Reference
			baseLibrary := owner
			if base.Library != nil {
				var err error
				baseLibrary, err = loadReferencedLibrary(ctx, provider, owner, *base.Library)
				if err != nil {
					return fmt.Errorf("interface %q base %q: %w", typ.Name, base.Name, err)
				}
			}
			if err := visit(baseLibrary, base.Name); err != nil {
				return err
			}
		}
		delete(active, key)
		return nil
	}
	if err := visit(rootLibrary, reference.Name); err != nil {
		return nil, err
	}
	return chain, nil
}


// InterfaceMember is a member declaration together with the interface that
// owns it. Inherited declarations are not collapsed by name or DISPID.
type InterfaceMember struct {
	DeclaringType TypeIdentity
	Member        Member
}

// ResolveInterfaceMembersWithProvider returns all members declared by an
// interface and its ancestors in root-first depth-first order. Each member
// retains its original declaring interface identity; same-named declarations
// from different interfaces remain distinct.
func (l *Library) ResolveInterfaceMembersWithProvider(ctx context.Context, provider Provider, reference TypeReference) ([]InterfaceMember, error) {
	if l == nil {
		return nil, fmt.Errorf("type library is nil")
	}
	chain, err := l.ResolveInterfaceInheritanceWithProvider(ctx, provider, reference)
	if err != nil {
		return nil, err
	}
	members := make([]InterfaceMember, 0)
	for _, identity := range chain {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		owner := l
		if identity.Library.Key() != l.Identity.Key() {
			owner, err = provider.LoadTypeLibrary(ctx, identity.Library)
			if err != nil {
				return nil, fmt.Errorf("load declaring library %q for interface %q: %w", identity.Library.Key(), identity.Name, err)
			}
			if owner == nil {
				return nil, fmt.Errorf("provider returned nil for declaring library %q", identity.Library.Key())
			}
			if owner.Identity.Key() != identity.Library.Key() {
				return nil, fmt.Errorf("provider returned library %q, want %q", owner.Identity.Key(), identity.Library.Key())
			}
			if err := owner.Validate(); err != nil {
				return nil, fmt.Errorf("declaring library %q is invalid: %w", identity.Library.Key(), err)
			}
		}
		typ, ok := owner.FindType(identity.Name)
		if !ok {
			return nil, fmt.Errorf("interface %q disappeared from declaring library %q", identity.Name, identity.Library.Key())
		}
		if typ.Identity(owner.Identity).Key() != identity.Key() {
			return nil, fmt.Errorf("interface identity changed while resolving members for %q", identity.Name)
		}
		for _, member := range typ.Members {
			copied := cloneMembers([]Member{member})[0]
			members = append(members, InterfaceMember{DeclaringType: identity, Member: copied})
		}
	}
	return members, nil
}

// FindInterfaceMembers returns declarations matching a VBA-style
// case-insensitive name and, when supplied, an exact Automation invocation
// kind. It deliberately returns every matching declaration so callers can
// detect ambiguity rather than silently selecting a base or derived member.
func FindInterfaceMembers(members []InterfaceMember, name string, invokeKind InvokeKind) []InterfaceMember {
	matches := make([]InterfaceMember, 0)
	for _, candidate := range members {
		if !strings.EqualFold(candidate.Member.Name, name) {
			continue
		}
		if invokeKind != "" && candidate.Member.InvokeKind != invokeKind {
			continue
		}
		matches = append(matches, candidate)
	}
	return matches
}


// InterfaceMemberQuery describes the metadata constraints used to bind an
// interface member. Name and DISPID may be combined; InvokeKind narrows a
// method/property accessor when the caller knows the invocation form.
type InterfaceMemberQuery struct {
	Name       string
	DISPID     *int32
	InvokeKind InvokeKind
}

// ResolveInterfaceMemberCandidates returns every declaration matching query.
// It never applies an implicit derived-over-base preference: COM interfaces
// can expose distinct declarations with the same name or DISPID.
func ResolveInterfaceMemberCandidates(members []InterfaceMember, query InterfaceMemberQuery) ([]InterfaceMember, error) {
	name := strings.TrimSpace(query.Name)
	if name == "" && query.DISPID == nil {
		return nil, fmt.Errorf("interface member query requires a name or DISPID")
	}
	switch query.InvokeKind {
	case "", InvokeMethod, InvokePropertyGet, InvokePropertyPut, InvokePropertyPutRef:
	default:
		return nil, fmt.Errorf("interface member query has invalid invocation kind %q", query.InvokeKind)
	}
	matches := make([]InterfaceMember, 0)
	for _, candidate := range members {
		if name != "" && !strings.EqualFold(candidate.Member.Name, name) {
			continue
		}
		if query.DISPID != nil && (!candidate.Member.HasDISPID || candidate.Member.DISPID != *query.DISPID) {
			continue
		}
		if query.InvokeKind != "" && candidate.Member.InvokeKind != query.InvokeKind {
			continue
		}
		matches = append(matches, candidate)
	}
	return matches, nil
}

// ResolveInterfaceMember requires a unique candidate. A missing or ambiguous
// result is an error so the compiler/runtime cannot silently bind the wrong
// declaration.
func ResolveInterfaceMember(members []InterfaceMember, query InterfaceMemberQuery) (InterfaceMember, error) {
	matches, err := ResolveInterfaceMemberCandidates(members, query)
	if err != nil {
		return InterfaceMember{}, err
	}
	if len(matches) == 0 {
		return InterfaceMember{}, fmt.Errorf("interface member was not found")
	}
	if len(matches) > 1 {
		return InterfaceMember{}, fmt.Errorf("interface member query is ambiguous: %d declarations match", len(matches))
	}
	return matches[0], nil
}

// ValidateInterfaceMemberFamilies checks the accessor metadata grouped by
// declaring interface and case-insensitive member name. It intentionally
// validates each declaration family independently, not across inheritance
// boundaries where a derived interface may introduce a separate member.
func ValidateInterfaceMemberFamilies(members []InterfaceMember) error {
	type family struct {
		identity string
		name string
		kind MemberKind
		entries []Member
	}
	families := make(map[string]*family)
	for _, item := range members {
		key := item.DeclaringType.Key() + "|" + strings.ToLower(strings.TrimSpace(item.Member.Name))
		current := families[key]
		if current == nil {
			current = &family{identity: item.DeclaringType.Key(), name: item.Member.Name, kind: item.Member.Kind}
			families[key] = current
		} else if current.kind != item.Member.Kind {
			return fmt.Errorf("member %q on %q mixes declaration kinds %q and %q", current.name, current.identity, current.kind, item.Member.Kind)
		}
		current.entries = append(current.entries, item.Member)
	}
	for _, current := range families {
		var hasDISPID bool
		var dispid int32
		seenInvoke := make(map[InvokeKind]bool)
		for _, member := range current.entries {
			if member.Kind != MemberMethod && member.Kind != MemberProperty && member.Kind != MemberConstant {
				return fmt.Errorf("member %q on %q has invalid declaration kind %q", current.name, current.identity, member.Kind)
			}
			if member.Kind == MemberConstant && member.InvokeKind != "" {
				return fmt.Errorf("constant %q on %q has invocation kind %q", current.name, current.identity, member.InvokeKind)
			}
			if member.Kind == MemberProperty {
				if member.InvokeKind != InvokePropertyGet && member.InvokeKind != InvokePropertyPut && member.InvokeKind != InvokePropertyPutRef {
					return fmt.Errorf("property %q on %q has invalid invocation kind %q", current.name, current.identity, member.InvokeKind)
				}
			} else if member.Kind == MemberMethod && member.InvokeKind != InvokeMethod {
				return fmt.Errorf("method %q on %q has invalid invocation kind %q", current.name, current.identity, member.InvokeKind)
			}
			if member.HasDISPID {
				if hasDISPID && dispid != member.DISPID {
					return fmt.Errorf("accessors for %q on %q have conflicting DISPIDs %d and %d", current.name, current.identity, dispid, member.DISPID)
				}
				hasDISPID = true
				dispid = member.DISPID
			}
			if seenInvoke[member.InvokeKind] {
				return fmt.Errorf("member %q on %q has duplicate %q declarations", current.name, current.identity, member.InvokeKind)
			}
			seenInvoke[member.InvokeKind] = true
		}
	}
	return nil
}

func loadReferencedLibrary(ctx context.Context, provider Provider, owner *Library, identity Identity) (*Library, error) {
	if owner == nil {
		return nil, fmt.Errorf("declaring type library is nil")
	}
	declared := false
	for _, reference := range owner.References {
		if reference.Key() == identity.Key() {
			declared = true
			break
		}
	}
	if !declared {
		return nil, fmt.Errorf("referenced type library %q is not declared by %q", identity.Key(), owner.Identity.Key())
	}
	loaded, err := provider.LoadTypeLibrary(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("load type library %q: %w", identity.Key(), err)
	}
	if loaded == nil {
		return nil, fmt.Errorf("provider returned nil for type library %q", identity.Key())
	}
	if loaded.Identity.Key() != identity.Key() {
		return nil, fmt.Errorf("provider returned type library %q, want %q", loaded.Identity.Key(), identity.Key())
	}
	if err := loaded.Validate(); err != nil {
		return nil, fmt.Errorf("type library %q is invalid: %w", identity.Key(), err)
	}
	return loaded, nil
}


// CoClassInterfaceSet is the resolved interface view of a CoClass. All
// entries carry library-qualified identities so callers can safely compare
// interfaces originating in different referenced libraries.
type CoClassInterfaceSet struct {
	Default *TypeIdentity
	Implemented []TypeIdentity
	Sources []TypeIdentity
	DefaultSources []TypeIdentity
}

// ResolveCoClassInterfacesWithProvider resolves the CoClass default,
// implemented, and source interfaces using the Type Library Provider.
func (l *Library) ResolveCoClassInterfacesWithProvider(ctx context.Context, provider Provider, name string) (CoClassInterfaceSet, error) {
	var result CoClassInterfaceSet
	if l == nil { return result, fmt.Errorf("type library is nil") }
	if ctx == nil { return result, fmt.Errorf("CoClass resolution: context is nil") }
	if provider == nil { return result, fmt.Errorf("CoClass resolution: provider is nil") }
	coclass, ok := l.FindType(name)
	if !ok { return result, fmt.Errorf("CoClass %q does not exist in type library %q", name, l.Identity.Key()) }
	if coclass.Kind != KindCoClass { return result, fmt.Errorf("type %q is %s, not a CoClass", coclass.Name, coclass.Kind) }

	resolve := func(reference TypeReference) (TypeIdentity, error) {
		owner := l
		if reference.Library != nil {
			var err error
			owner, err = loadReferencedLibrary(ctx, provider, l, *reference.Library)
			if err != nil { return TypeIdentity{}, err }
		}
		currentLibrary := owner
		currentName := strings.TrimSpace(reference.Name)
		seen := make(map[string]bool)
		for {
			if err := ctx.Err(); err != nil { return TypeIdentity{}, err }
			typ, found := currentLibrary.FindType(currentName)
			if !found { return TypeIdentity{}, fmt.Errorf("interface %q was not found in library %q", currentName, currentLibrary.Identity.Key()) }
			identity := typ.Identity(currentLibrary.Identity)
			if seen[identity.Key()] { return TypeIdentity{}, fmt.Errorf("type alias cycle at %s.%s", currentLibrary.Identity.Key(), typ.Name) }
			seen[identity.Key()] = true
			if typ.Kind != KindAlias {
				if typ.Kind != KindInterface && typ.Kind != KindDispatch {
					return TypeIdentity{}, fmt.Errorf("CoClass interface %q resolves to %s, not an interface or dispatch type", reference.Name, typ.Kind)
				}
				return identity, nil
			}
			target := strings.TrimSpace(typ.BaseType)
			if target == "" { return TypeIdentity{}, fmt.Errorf("type alias %q has no base type", typ.Name) }
			if typ.BaseTypeLibrary == nil { currentName = target; continue }
			loaded, loadErr := loadReferencedLibrary(ctx, provider, currentLibrary, *typ.BaseTypeLibrary)
			if loadErr != nil { return TypeIdentity{}, loadErr }
			currentLibrary = loaded
			currentName = target
		}
	}

	implementedSeen := make(map[string]bool)
	sourceSeen := make(map[string]bool)
	for _, implemented := range coclass.ImplementedInterfaces {
		identity, err := resolve(implemented.Reference)
		if err != nil { return result, fmt.Errorf("CoClass %q implemented interface %q: %w", coclass.Name, implemented.Reference.Name, err) }
		if !implementedSeen[identity.Key()] {
			result.Implemented = append(result.Implemented, identity)
			implementedSeen[identity.Key()] = true
		}
		if implemented.Default {
			if result.Default != nil { return result, fmt.Errorf("CoClass %q has multiple default interfaces", coclass.Name) }
			copy := identity
			result.Default = &copy
		}
		if implemented.Source {
			if !sourceSeen[identity.Key()] {
				result.Sources = append(result.Sources, identity)
				sourceSeen[identity.Key()] = true
			}
			if implemented.Default {
				result.DefaultSources = append(result.DefaultSources, identity)
			}
		}
	}
	defaultReference := coclass.DefaultInterfaceRef
	if defaultReference == nil && strings.TrimSpace(coclass.DefaultInterface) != "" {
		defaultReference = &TypeReference{Name: coclass.DefaultInterface}
	}
	if defaultReference != nil {
		identity, err := resolve(*defaultReference)
		if err != nil { return result, fmt.Errorf("CoClass %q default interface: %w", coclass.Name, err) }
		if result.Default != nil && result.Default.Key() != identity.Key() {
			return result, fmt.Errorf("CoClass %q default interface identity conflicts with default implemented interface", coclass.Name)
		}
		if result.Default == nil { result.Default = &identity }
	}
	for _, reference := range coclass.SourceInterfaceRefs {
		identity, err := resolve(reference)
		if err != nil { return result, fmt.Errorf("CoClass %q source interface %q: %w", coclass.Name, reference.Name, err) }
		if !sourceSeen[identity.Key()] {
			result.Sources = append(result.Sources, identity)
			sourceSeen[identity.Key()] = true
		}
	}
	for _, sourceName := range coclass.SourceInterfaces {
		identity, err := resolve(TypeReference{Name: sourceName})
		if err != nil { return result, fmt.Errorf("CoClass %q source interface %q: %w", coclass.Name, sourceName, err) }
		if !sourceSeen[identity.Key()] {
			result.Sources = append(result.Sources, identity)
			sourceSeen[identity.Key()] = true
		}
	}
	return result, nil
}

// Registry is an in-memory Provider useful for tests, embedded libraries,
// and adapters that populate metadata from another source.
type Registry struct {
	mu        sync.RWMutex
	libraries map[string]*Library
}

// NewRegistry creates an empty type-library registry.
func NewRegistry() *Registry {
	return &Registry{libraries: make(map[string]*Library)}
}

// Register validates and registers an isolated structural snapshot.
// Re-registering the same identity replaces the previous snapshot.
func (r *Registry) Register(library *Library) error {
	if r == nil {
		return fmt.Errorf("type library registry is nil")
	}
	if err := library.Validate(); err != nil {
		return err
	}
	key := library.Identity.Key()
	if strings.Trim(key, "|") == "" {
		return fmt.Errorf("type library identity is empty")
	}
	snapshot := library.Clone()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.libraries == nil {
		r.libraries = make(map[string]*Library)
	}
	r.libraries[key] = snapshot
	return nil
}

// LoadTypeLibrary implements Provider. Each caller receives an independent
// structural snapshot so mutations cannot affect the registry or other callers.
func (r *Registry) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	if ctx == nil {
		return nil, fmt.Errorf("type library registry: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, fmt.Errorf("type library registry is nil")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	library, ok := r.libraries[identity.Key()]
	if !ok {
		return nil, fmt.Errorf("type library %q version %q LCID %q is not registered", identity.GUID, identity.Version, identity.LCID)
	}
	return library.Clone(), nil
}
