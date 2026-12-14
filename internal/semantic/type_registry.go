package semantic

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// TypeDescriptor is the canonical, host-neutral registry entry for a declared
// or imported VBA type. Resolved retains source/library metadata without
// creating a runtime value or Office object.
type TypeDescriptor struct {
	Identity TypeIdentity
	Resolved ResolvedType
	Symbol   *Symbol
	Fields   []UDTFieldDescriptor
}

// UDTFieldDescriptor preserves source order and the semantic type of a UDT field.
// Validate checks descriptor identity and field-index integrity.
func (d TypeDescriptor) Validate() error {
	if err := d.Resolved.Validate(); err != nil {
		return err
	}
	if d.Identity.Key() != d.Resolved.IdentityKey() {
		return fmt.Errorf("%w: descriptor identity does not match resolved type", ErrInvalidTypeIdentity)
	}
	seen := make(map[string]struct{}, len(d.Fields))
	lastIndex := -1
	for _, field := range d.Fields {
		if err := field.Validate(); err != nil {
			return err
		}
		key := normalizeName(field.Name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("%w: duplicate UDT field %q", ErrInvalidTypeIdentity, field.Name)
		}
		seen[key] = struct{}{}
		if field.Index <= lastIndex {
			return fmt.Errorf("%w: UDT field indexes are not strictly increasing", ErrInvalidTypeIdentity)
		}
		lastIndex = field.Index
	}
	return nil
}

// cloneUDTFieldDescriptor copies mutable collection metadata. AST expression
// pointers remain source anchors and are treated as immutable after analysis.
func cloneUDTFieldDescriptor(field UDTFieldDescriptor) UDTFieldDescriptor {
	if field.Array != nil {
		array := *field.Array
		array.Bounds = append([]ArrayDimension(nil), field.Array.Bounds...)
		field.Array = &array
	}
	return field
}

// cloneTypeDescriptor prevents callers from mutating registry-owned field and
// array-shape metadata through slices or pointers returned by lookup.
func cloneTypeDescriptor(descriptor TypeDescriptor) TypeDescriptor {
	if descriptor.Fields != nil {
		fields := make([]UDTFieldDescriptor, len(descriptor.Fields))
		for index, field := range descriptor.Fields {
			fields[index] = cloneUDTFieldDescriptor(field)
		}
		descriptor.Fields = fields
	}
	return descriptor
}

// LookupField finds a UDT field by its case-insensitive VBA name.
func (d TypeDescriptor) LookupField(name string) (UDTFieldDescriptor, bool) {
	key := normalizeName(name)
	for _, field := range d.Fields {
		if normalizeName(field.Name) == key {
			return cloneUDTFieldDescriptor(field), true
		}
	}
	return UDTFieldDescriptor{}, false
}

// FieldAt returns a UDT field by its declaration index.
func (d TypeDescriptor) FieldAt(index int) (UDTFieldDescriptor, bool) {
	for _, field := range d.Fields {
		if field.Index == index {
			return cloneUDTFieldDescriptor(field), true
		}
	}
	return UDTFieldDescriptor{}, false
}

type UDTFieldDescriptor struct {
	Name                  string
	Index                 int
	Type                  ResolvedType
	TypeResolved          bool
	ResolutionError       string
	StorageKind           UDTFieldStorageKind
	Array                 *ArrayTypeDescriptor
	FixedLength           bool
	FixedLengthExpression ast.Expression
}

// Validate checks field metadata consistency without deciding VBA layout ABI.
func (f UDTFieldDescriptor) Validate() error {
	if normalizeName(f.Name) == "" {
		return fmt.Errorf("%w: UDT field name is empty", ErrInvalidTypeIdentity)
	}
	if f.TypeResolved {
		if err := f.Type.Validate(); err != nil {
			return fmt.Errorf("UDT field %q: %w", f.Name, err)
		}
	} else if f.ResolutionError == "" {
		return fmt.Errorf("%w: UDT field %q has neither a resolved type nor a resolution error", ErrInvalidTypeIdentity, f.Name)
	}
	if f.StorageKind > UDTFieldStorageDynamicArray {
		return fmt.Errorf("%w: UDT field %q has unknown storage kind", ErrInvalidTypeIdentity, f.Name)
	}
	if f.Array != nil {
		if f.StorageKind != UDTFieldStorageFixedArray && f.StorageKind != UDTFieldStorageDynamicArray {
			return fmt.Errorf("%w: UDT array field %q has non-array storage kind", ErrInvalidTypeIdentity, f.Name)
		}
		if err := f.Array.Validate(); err != nil {
			return fmt.Errorf("UDT field %q array: %w", f.Name, err)
		}
	}
	return nil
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

// sameResolvedTypeMetadata compares semantic identity without recursively
// traversing Symbol scopes or external-library object graphs.
func sameResolvedTypeMetadata(left, right ResolvedType) bool {
	return left.Name == right.Name &&
		left.Kind == right.Kind &&
		left.Symbol == right.Symbol &&
		left.ProjectIdentity == right.ProjectIdentity &&
		left.ModuleName == right.ModuleName &&
		left.ExternalLibrary == right.ExternalLibrary &&
		left.ExternalType == right.ExternalType
}

func sameArrayTypeMetadata(left, right *ArrayTypeDescriptor) bool {
	if left == nil || right == nil {
		return left == right
	}
	if left.Rank != right.Rank || left.Dynamic != right.Dynamic ||
		!sameResolvedTypeMetadata(left.Element, right.Element) ||
		len(left.Bounds) != len(right.Bounds) {
		return false
	}
	for index := range left.Bounds {
		if left.Bounds[index] != right.Bounds[index] {
			return false
		}
	}
	return true
}

// sameTypeDescriptorMetadata defines registry idempotence over stable semantic
// metadata. AST expression anchors are compared structurally; Symbol and
// typelib references are compared by identity, not by traversing their graphs.
func sameTypeDescriptorMetadata(left, right TypeDescriptor) bool {
	if left.Identity != right.Identity ||
		!sameResolvedTypeMetadata(left.Resolved, right.Resolved) ||
		left.Symbol != right.Symbol ||
		len(left.Fields) != len(right.Fields) {
		return false
	}
	for index := range left.Fields {
		a, b := left.Fields[index], right.Fields[index]
		if a.Name != b.Name || a.Index != b.Index ||
			!sameResolvedTypeMetadata(a.Type, b.Type) ||
			a.TypeResolved != b.TypeResolved ||
			a.ResolutionError != b.ResolutionError ||
			a.StorageKind != b.StorageKind ||
			!sameArrayTypeMetadata(a.Array, b.Array) ||
			a.FixedLength != b.FixedLength ||
			!reflect.DeepEqual(a.FixedLengthExpression, b.FixedLengthExpression) {
			return false
		}
	}
	return true
}

// Register adds a descriptor. Re-registering identical semantic metadata is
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
	if err := descriptor.Validate(); err != nil {
		return err
	}
	if existing, ok := r.byIdentity[key]; ok {
		if sameTypeDescriptorMetadata(existing, descriptor) {
			return nil
		}
		return fmt.Errorf("%w: identity collision for %s", ErrInvalidTypeIdentity, descriptor.Resolved.Name)
	}
	r.byIdentity[key] = cloneTypeDescriptor(descriptor)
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
	if !ok {
		return TypeDescriptor{}, false
	}
	return cloneTypeDescriptor(descriptor), true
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
			result = append(result, cloneTypeDescriptor(descriptor))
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
func buildTypeRegistry(scopes *ProjectScopes, references ...*ProjectReferenceResolver) (*TypeRegistry, error) {
	registry := NewTypeRegistry()
	if scopes == nil {
		return registry, nil
	}
	register := func(ownerScopes *ProjectScopes, symbol *Symbol) error {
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
		descriptor := TypeDescriptor{
			Identity: resolved.Identity(), Resolved: resolved, Symbol: symbol,
		}
		if declaration, ok := symbol.Node.(*ast.UserTypeDeclaration); ok {
			fields, fieldErr := buildUDTFieldDescriptors(ownerScopes, symbol.ModuleName, declaration, resolverForProjectScopes(ownerScopes, references...))
			if fieldErr != nil {
				return fmt.Errorf("UDT %q fields: %w", symbol.Name, fieldErr)
			}
			descriptor.Fields = fields
		}
		return registry.Register(descriptor)
	}
	for _, symbol := range scopes.Project.LocalSymbols() {
		if err := register(scopes, symbol); err != nil {
			return nil, fmt.Errorf("register project type %q: %w", symbol.Name, err)
		}
	}
	for _, moduleScope := range scopes.Modules {
		for _, symbol := range moduleScope.LocalSymbols() {
			if err := register(scopes, symbol); err != nil {
				return nil, fmt.Errorf("register module type %q: %w", symbol.Name, err)
			}
		}
	}
	for _, symbol := range scopes.TypeLibraries.LocalSymbols() {
		if err := register(scopes, symbol); err != nil {
			return nil, fmt.Errorf("register external type %q: %w", symbol.Name, err)
		}
	}
	// Imported descriptors retain their original project identity. Resolve
	// each UDT's fields in its declaring project's scopes, not the consumer's.
	for _, resolver := range references {
		if resolver == nil {
			continue
		}
		// Include transitive views as well: a directly imported UDT may
		// contain fields whose declared types come from a dependency of that
		// project. These descriptors are addressable by identity, but their
		// names are not added to the consumer's import-resolution scope.
		identities := make([]string, 0, len(resolver.nestedViews))
		for identity := range resolver.nestedViews {
			identities = append(identities, identity)
		}
		sort.Strings(identities)
		for _, identity := range identities {
			view := resolver.nestedViews[identity]
			if view == nil || view.scopes == nil || view.scopes.ProjectIdentity == scopes.ProjectIdentity {
				continue
			}
			for _, symbols := range view.Symbols {
				for _, symbol := range symbols {
					if symbol == nil {
						continue
					}
					switch symbol.Kind {
					case EnumSymbol, UserTypeSymbol, ClassSymbol:
					default:
						continue
					}
					if err := register(view.scopes, symbol); err != nil {
						return nil, fmt.Errorf("register referenced project type %q from %s: %w", symbol.Name, view.ProjectName, err)
					}
				}
			}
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


// resolverForProjectScopes returns the resolver snapshot belonging to the
// project that owns the supplied scopes. Registry construction may include
// imported projects, so using the consumer resolver directly would resolve
// aliases in the wrong namespace.
func resolverForProjectScopes(scopes *ProjectScopes, candidates ...*ProjectReferenceResolver) *ProjectReferenceResolver {
	if scopes == nil {
		return nil
	}
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		if candidate.owner != nil && candidate.owner.Identity() == scopes.ProjectIdentity {
			return candidate
		}
		if nested := candidate.nestedResolvers[scopes.ProjectIdentity]; nested != nil {
			return nested
		}
	}
	return nil
}

// buildUDTFieldDescriptors resolves each field in declaration context while
// preserving source order. Qualified fields are resolved through the owning
// project's reference graph; array bounds are validated separately so a
// qualified element type is never collapsed to its short name.
func buildUDTFieldDescriptors(scopes *ProjectScopes, moduleName string, declaration *ast.UserTypeDeclaration, references ...*ProjectReferenceResolver) ([]UDTFieldDescriptor, error) {
	if scopes == nil || declaration == nil {
		return nil, fmt.Errorf("%w: missing UDT declaration context", ErrInvalidTypeIdentity)
	}
	fields := make([]UDTFieldDescriptor, 0, len(declaration.Fields))
	for index, field := range declaration.Fields {
		if field == nil {
			continue
		}
		resolved := ResolvedType{Name: "Variant", Kind: VariantType}
		typeResolved := true
		var resolutionError string
		if field.Type != nil {
			var resolveErr error
			if len(field.Type.ProjectAliases) > 0 {
				if len(references) == 0 || references[0] == nil {
					resolveErr = ErrUnknownProjectReference
				} else {
					resolved, resolveErr = references[0].ResolveQualifiedTypeReference(field.Type)
				}
			} else {
				resolved, resolveErr = scopes.ResolveTypeReference(moduleName, field.Type)
			}
			if resolveErr != nil {
				typeResolved = false
				resolutionError = resolveErr.Error()
			}
		}
		descriptor := UDTFieldDescriptor{
			Name: field.Name, Index: index, Type: resolved, TypeResolved: typeResolved,
			ResolutionError: resolutionError, StorageKind: UDTFieldStorageInline,
			FixedLength: field.Type != nil && field.Type.FixedLength != nil,
		}
		if field.Type != nil {
			descriptor.FixedLengthExpression = field.Type.FixedLength
		}
		if field.IsArray {
			// Array shape is independent of element-type resolution: a dynamic
			// array whose element cannot be resolved still has a known shape,
			// and losing it would reclassify the field as a Variant scalar.
			shapeOnly := *field
			shapeOnly.Type = nil
			arrayType, arrayErr := scopes.ResolveArrayTypeDescriptor(moduleName, &shapeOnly)
			if arrayErr == nil && typeResolved {
				arrayType.Element = resolved
				arrayErr = arrayType.Validate()
			}
			if arrayErr != nil {
				descriptor.StorageKind = UDTFieldStorageUnknown
				if descriptor.ResolutionError == "" {
					descriptor.ResolutionError = arrayErr.Error()
				}
			} else {
				descriptor.Array = &arrayType
				if typeResolved {
					descriptor.Type = arrayType.Element
				}
				// A valid array shape does not make an unresolved qualified
				// element type valid. Keep the element-resolution failure
				// visible instead of silently reclassifying it as Variant.
				if arrayType.Dynamic {
					descriptor.StorageKind = UDTFieldStorageDynamicArray
				} else {
					descriptor.StorageKind = UDTFieldStorageFixedArray
				}
			}
		}
		if err := descriptor.Validate(); err != nil {
			return nil, err
		}
		fields = append(fields, descriptor)
	}
	return fields, nil
}
