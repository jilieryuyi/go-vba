package semantic

import (
	"fmt"
	"sort"
)

// TypeDescriptor is the canonical, host-neutral registry entry for a declared
// or imported VBA type. Resolved retains source/library metadata without
// creating a runtime value or Office object.
type TypeDescriptor struct {
	Identity TypeIdentity
	Resolved ResolvedType
	Symbol   *Symbol
}

// TypeRegistry indexes type descriptors by canonical identity and maintains a
// secondary name index for ambiguity-aware lookup.
type TypeRegistry struct {
	byIdentity map[string]TypeDescriptor
	byName     map[string][]string
}

// NewTypeRegistry creates an empty type registry.
func NewTypeRegistry() *TypeRegistry {
	return &TypeRegistry{
		byIdentity: make(map[string]TypeDescriptor),
		byName:     make(map[string][]string),
	}
}

// Register adds a descriptor. Re-registering the same symbol identity is
// idempotent; a conflicting descriptor with the same identity is rejected.
func (r *TypeRegistry) Register(descriptor TypeDescriptor) error {
	if r == nil {
		return fmt.Errorf("%w: nil registry", ErrInvalidTypeIdentity)
	}
	if err := descriptor.Resolved.Validate(); err != nil {
		return err
	}
	identity := descriptor.Resolved.Identity()
	key := identity.Key()
	if key == "" {
		return fmt.Errorf("%w: empty canonical key", ErrInvalidTypeIdentity)
	}
	if descriptor.Identity != (TypeIdentity{}) && descriptor.Identity.Key() != key {
		return fmt.Errorf("%w: descriptor and resolved identities disagree", ErrInvalidTypeIdentity)
	}
	descriptor.Identity = identity
	if existing, ok := r.byIdentity[key]; ok {
		if existing.Resolved.Name == descriptor.Resolved.Name &&
			existing.Resolved.Kind == descriptor.Resolved.Kind &&
			existing.Symbol == descriptor.Symbol {
			return nil
		}
		return fmt.Errorf("%w: identity collision for %s", ErrInvalidTypeIdentity, descriptor.Resolved.Name)
	}
	r.byIdentity[key] = descriptor
	nameKey := normalizeName(descriptor.Resolved.Name)
	r.byName[nameKey] = append(r.byName[nameKey], key)
	sort.Strings(r.byName[nameKey])
	return nil
}

// Lookup returns the descriptor for an exact canonical identity.
func (r *TypeRegistry) Lookup(identity TypeIdentity) (TypeDescriptor, bool) {
	if r == nil {
		return TypeDescriptor{}, false
	}
	descriptor, ok := r.byIdentity[identity.Key()]
	return descriptor, ok
}

// LookupByName returns all matching descriptors in deterministic identity
// order. Callers must treat multiple results as ambiguous rather than choosing
// an arbitrary declaration.
func (r *TypeRegistry) LookupByName(name string) []TypeDescriptor {
	if r == nil {
		return nil
	}
	keys := r.byName[normalizeName(name)]
	result := make([]TypeDescriptor, 0, len(keys))
	for _, key := range keys {
		if descriptor, ok := r.byIdentity[key]; ok {
			result = append(result, descriptor)
		}
	}
	return result
}

// Len reports the number of registered type descriptors.
func (r *TypeRegistry) Len() int {
	if r == nil {
		return 0
	}
	return len(r.byIdentity)
}

// buildTypeRegistry indexes project-declared Enum, UDT, Class and imported
// Automation types. Visibility is intentionally not applied here: visibility
// is a resolution concern, while the registry is a complete declaration index.
func buildTypeRegistry(scopes *ProjectScopes) (*TypeRegistry, error) {
	registry := NewTypeRegistry()
	if scopes == nil {
		return registry, nil
	}
	register := func(symbol *Symbol) error {
		if symbol == nil {
			return nil
		}
		var resolved ResolvedType
		var err error
		switch symbol.Kind {
		case EnumSymbol, UserTypeSymbol, ClassSymbol:
			resolved, err = resolvedDeclaredType(symbol.Name, []*Symbol{symbol})
		case ExternalTypeSymbol:
			resolved, err = resolvedExternalType(symbol)
		default:
			return nil
		}
		if err != nil {
			return err
		}
		return registry.Register(TypeDescriptor{
			Identity: resolved.Identity(), Resolved: resolved, Symbol: symbol,
		})
	}
	for _, symbol := range scopes.Project.LocalSymbols() {
		if err := register(symbol); err != nil {
			return nil, fmt.Errorf("register project type %q: %w", symbol.Name, err)
		}
	}
	for _, moduleScope := range scopes.Modules {
		for _, symbol := range moduleScope.LocalSymbols() {
			if err := register(symbol); err != nil {
				return nil, fmt.Errorf("register module type %q: %w", symbol.Name, err)
			}
		}
	}
	for _, symbol := range scopes.TypeLibraries.LocalSymbols() {
		if err := register(symbol); err != nil {
			return nil, fmt.Errorf("register external type %q: %w", symbol.Name, err)
		}
	}
	return registry, nil
}


// LookupType resolves a project type by its exact canonical identity.
func (p *ProjectScopes) LookupType(identity TypeIdentity) (TypeDescriptor, bool) {
	if p == nil || p.TypeRegistry == nil {
		return TypeDescriptor{}, false
	}
	return p.TypeRegistry.Lookup(identity)
}

// LookupTypesByName returns every indexed declaration with this name. A
// caller requiring a unique result must check that exactly one descriptor
// was returned and apply normal VBA visibility rules separately.
func (p *ProjectScopes) LookupTypesByName(name string) []TypeDescriptor {
	if p == nil || p.TypeRegistry == nil {
		return nil
	}
	return p.TypeRegistry.LookupByName(name)
}
