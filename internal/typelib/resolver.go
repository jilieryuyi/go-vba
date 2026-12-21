package typelib

import (
	"context"
	"fmt"
	"strings"
)


// loadResolvedTypeLibrary treats Provider as an untrusted extension boundary:
// a successful call must return a non-nil snapshot for the exact requested
// identity. Without these checks, malformed providers can cause nil dereferences
 // or silently bind a type against a different library.
func loadResolvedTypeLibrary(ctx context.Context, provider Provider, identity Identity) (*Library, error) {
	if provider == nil {
		return nil, fmt.Errorf("type library provider is nil")
	}
	library, err := provider.LoadTypeLibrary(ctx, identity)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if library == nil {
		return nil, fmt.Errorf("provider returned a nil type library for %q", identity.Key())
	}
	if library.Identity.Key() != identity.Key() {
		return nil, fmt.Errorf("provider returned mismatched identity %q for requested library %q", library.Identity.Key(), identity.Key())
	}
	if err := library.Validate(); err != nil {
		return nil, fmt.Errorf("provider returned invalid type library %q: %w", identity.Key(), err)
	}
	return library, nil
}

// ResolveTypeReferenceWithProvider resolves a type reference across the
// declaring library and its explicitly declared references. Alias targets
// marked with BaseTypeLibrary are loaded through provider. Every hop is
// checked against the current library's References list; arbitrary library
// loading is never inferred from a type name.
func (l *Library) ResolveTypeReferenceWithProvider(ctx context.Context, provider Provider, name string) (TypeIdentity, error) {
	if l == nil {
		return TypeIdentity{}, fmt.Errorf("type library is nil")
	}
	if ctx == nil {
		return TypeIdentity{}, fmt.Errorf("type library resolver: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return TypeIdentity{}, err
	}
	visited := make(map[string]bool)
	return resolveTypeReference(ctx, provider, l, name, visited, 0)
}

const maxTypeAliasResolutionDepth = 128

func resolveTypeReference(ctx context.Context, provider Provider, library *Library, name string, visited map[string]bool, depth int) (TypeIdentity, error) {
	if depth > maxTypeAliasResolutionDepth {
		return TypeIdentity{}, fmt.Errorf("type alias resolution exceeds maximum depth %d", maxTypeAliasResolutionDepth)
	}
	if err := ctx.Err(); err != nil {
		return TypeIdentity{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return TypeIdentity{}, fmt.Errorf("type reference is empty")
	}
	typ, ok := library.FindType(name)
	if !ok {
		// An unqualified name absent from the declaring library is not enough
		// evidence to choose among referenced libraries with duplicate names.
		return TypeIdentity{Name: name}, nil
	}
	identity := typ.Identity(library.Identity)
	key := identity.Key()
	if visited[key] {
		return TypeIdentity{}, fmt.Errorf("cross-library type alias cycle at %q", typ.Name)
	}
	if typ.Kind != KindAlias {
		return identity, nil
	}
	target := strings.TrimSpace(typ.BaseType)
	if target == "" {
		return TypeIdentity{}, fmt.Errorf("type alias %q has no base type", typ.Name)
	}
	visited[key] = true
	defer delete(visited, key)
	if typ.BaseTypeLibrary == nil {
		return resolveTypeReference(ctx, provider, library, target, visited, depth+1)
	}
	if provider == nil {
		return TypeIdentity{}, fmt.Errorf("type alias %q requires referenced library %q but no provider is configured", typ.Name, typ.BaseTypeLibrary.Key())
	}
	declared := false
	for _, reference := range library.References {
		if reference.Key() == typ.BaseTypeLibrary.Key() {
			declared = true
			break
		}
	}
	if !declared {
		return TypeIdentity{}, fmt.Errorf("type alias %q references undeclared type library %q", typ.Name, typ.BaseTypeLibrary.Key())
	}
	targetLibrary, err := loadResolvedTypeLibrary(ctx, provider, *typ.BaseTypeLibrary)
	if err != nil {
		return TypeIdentity{}, fmt.Errorf("load referenced type library for alias %q: %w", typ.Name, err)
	}
	if _, exists := targetLibrary.FindType(target); !exists {
		return TypeIdentity{}, fmt.Errorf("type alias %q target %q is missing from referenced library %q", typ.Name, target, typ.BaseTypeLibrary.Key())
	}
	return resolveTypeReference(ctx, provider, targetLibrary, target, visited, depth+1)
}



// ResolveEnumValueWithProvider resolves an enum constant when the enum name
// may pass through aliases into an explicitly referenced Type Library.
func (l *Library) ResolveEnumValueWithProvider(ctx context.Context, provider Provider, enumName, memberName string) (any, error) {
	if l == nil {
		return nil, fmt.Errorf("enum resolver: type library is nil")
	}
	if ctx == nil {
		return nil, fmt.Errorf("enum resolver: context is nil")
	}
	if strings.TrimSpace(memberName) == "" {
		return nil, fmt.Errorf("enum resolver: member name is empty")
	}
	identity, err := l.ResolveTypeReferenceWithProvider(ctx, provider, enumName)
	if err != nil {
		return nil, fmt.Errorf("resolve enum %q: %w", enumName, err)
	}
	if identity.Kind != KindEnum {
		return nil, fmt.Errorf("type %q resolves to %s, not an enum", enumName, identity.Kind)
	}
	owner := l
	if identity.Library.Key() != l.Identity.Key() {
		if provider == nil {
			return nil, fmt.Errorf("enum %q requires referenced type library %q", enumName, identity.Library.Key())
		}
		owner, err = loadResolvedTypeLibrary(ctx, provider, identity.Library)
		if err != nil {
			return nil, fmt.Errorf("load enum type library %q: %w", identity.Library.Key(), err)
		}
	}
	enumType, ok := owner.FindType(identity.Name)
	if !ok || enumType.Identity(owner.Identity).Key() != identity.Key() {
		return nil, fmt.Errorf("enum type identity %q is not present in its declaring library", identity.Key())
	}
	return resolveEnumMemberValue(enumType, memberName)
}

// ResolveTypeReferenceInLibrary resolves a named type whose declaring library
// is explicitly supplied by member metadata. A nil reference means the
// current library; a non-nil reference must appear in Library.References.
func (l *Library) ResolveTypeReferenceInLibrary(ctx context.Context, provider Provider, reference *Identity, name string) (TypeIdentity, error) {
	if l == nil {
		return TypeIdentity{}, fmt.Errorf("type library is nil")
	}
	if reference == nil {
		return l.ResolveTypeReferenceWithProvider(ctx, provider, name)
	}
	if ctx == nil {
		return TypeIdentity{}, fmt.Errorf("type reference resolver: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return TypeIdentity{}, err
	}
	declared := false
	for _, candidate := range l.References {
		if candidate.Key() == reference.Key() {
			declared = true
			break
		}
	}
	if !declared {
		return TypeIdentity{}, fmt.Errorf("type reference %q uses undeclared type library %q", name, reference.Key())
	}
	if provider == nil {
		return TypeIdentity{}, fmt.Errorf("type reference %q requires type library provider for %q", name, reference.Key())
	}
	targetLibrary, err := loadResolvedTypeLibrary(ctx, provider, *reference)
	if err != nil {
		return TypeIdentity{}, fmt.Errorf("load type library %q for type %q: %w", reference.Key(), name, err)
	}
	if _, exists := targetLibrary.FindType(name); !exists {
		return TypeIdentity{}, fmt.Errorf("type %q is missing from referenced library %q", name, reference.Key())
	}
	return resolveTypeReference(ctx, provider, targetLibrary, name, make(map[string]bool), 0)
}

// ResolveTypeReferenceDescriptor resolves a reusable, optionally qualified
// type reference and returns its canonical library-qualified identity.
func (l *Library) ResolveTypeReferenceDescriptor(ctx context.Context, provider Provider, reference TypeReference) (TypeIdentity, error) {
	if strings.TrimSpace(reference.Name) == "" {
		return TypeIdentity{}, fmt.Errorf("type reference name is empty")
	}
	return l.ResolveTypeReferenceInLibrary(ctx, provider, reference.Library, reference.Name)
}

func validateInterfaceReference(identity TypeIdentity, reference TypeReference, owner, role string) error {
	if identity.Kind != KindInterface && identity.Kind != KindDispatch {
		return fmt.Errorf("%s %q on CoClass %q resolves to %s, want interface or dispatch", role, reference.Name, owner, identity.Kind)
	}
	return nil
}

// ValidateWithProvider performs structural validation and then resolves every
// explicitly external alias. It also rechecks Property Get/Let value types
// using canonical identities across Type Libraries. Property Set is validated
// as an object-reference assignment: when its value type is known, it must
// resolve to an interface, dispatch, or CoClass. Unknown intrinsic/object
// descriptors remain permissible because providers may omit referenced
// metadata or expose Automation's generic Object/Variant types.
func (l *Library) validateWithProvider(ctx context.Context, provider Provider) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if ctx == nil {
		return fmt.Errorf("type library validator: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	validateVariables := func(owner string, variables []Variable) error {
		for _, variable := range variables {
			if variable.TypeLibrary == nil {
				continue
			}
			if _, err := l.ResolveTypeReferenceInLibrary(ctx, provider, variable.TypeLibrary, variable.Type); err != nil {
				return fmt.Errorf("%s variable %q type: %w", owner, variable.Name, err)
			}
		}
		return nil
	}
	if err := validateVariables("type library", l.Variables); err != nil {
		return err
	}
	for typeIndex := range l.Types {
		typ := &l.Types[typeIndex]
		if err := validateVariables("type "+typ.Name, typ.Variables); err != nil {
			return err
		}
		if err := validatePropertyAccessorIndexTypeIdentities(ctx, provider, l, typ); err != nil {
			return err
		}
		if typ.DefaultInterfaceRef != nil {
			identity, err := l.ResolveTypeReferenceDescriptor(ctx, provider, *typ.DefaultInterfaceRef)
			if err != nil {
				return fmt.Errorf("CoClass %q default interface: %w", typ.Name, err)
			}
			if err := validateInterfaceReference(identity, *typ.DefaultInterfaceRef, typ.Name, "default interface"); err != nil {
				return err
			}
		}
		for _, implemented := range typ.ImplementedInterfaces {
			identity, err := l.ResolveTypeReferenceDescriptor(ctx, provider, implemented.Reference)
			if err != nil {
				return fmt.Errorf("CoClass %q implemented interface: %w", typ.Name, err)
			}
			if identity.Kind != KindInterface && identity.Kind != KindDispatch {
				return fmt.Errorf("implemented type %q on CoClass %q resolves to %s, want interface or dispatch", implemented.Reference.Name, typ.Name, identity.Kind)
			}
		}
		for _, source := range typ.SourceInterfaceRefs {
			identity, err := l.ResolveTypeReferenceDescriptor(ctx, provider, source)
			if err != nil {
				return fmt.Errorf("CoClass %q source interface: %w", typ.Name, err)
			}
			if err := validateInterfaceReference(identity, source, typ.Name, "source interface"); err != nil {
				return err
			}
		}
		if typ.Kind == KindAlias && typ.BaseTypeLibrary != nil {
			if _, err := l.ResolveTypeReferenceWithProvider(ctx, provider, typ.Name); err != nil {
				return fmt.Errorf("type alias %q: %w", typ.Name, err)
			}
		}
		for _, member := range typ.Members {
			if member.ReturnTypeLibrary != nil && strings.TrimSpace(member.ReturnType) != "" {
				if _, err := l.ResolveTypeReferenceInLibrary(ctx, provider, member.ReturnTypeLibrary, member.ReturnType); err != nil {
					return fmt.Errorf("type %q member %q return type: %w", typ.Name, member.Name, err)
				}
			}
			for _, parameter := range member.Parameters {
				if parameter.TypeLibrary != nil && strings.TrimSpace(parameter.Type) != "" {
					if _, err := l.ResolveTypeReferenceInLibrary(ctx, provider, parameter.TypeLibrary, parameter.Type); err != nil {
						return fmt.Errorf("type %q member %q parameter %q: %w", typ.Name, member.Name, parameter.Name, err)
					}
				}
			}
			if member.InvokeKind != InvokePropertyGet && member.InvokeKind != InvokePropertyPut &&
				member.InvokeKind != InvokePropertyPutRef {
				continue
			}
			_, put, putRef := typ.FindPropertyAccessors(member.Name)
			get, _, _ := typ.FindPropertyAccessors(member.Name)
			if get != nil && put != nil {
				getterType := strings.TrimSpace(get.ReturnType)
				parameters := visibleAutomationPropertyParameters(put)
				if getterType != "" && len(parameters) > 0 {
					valueType := strings.TrimSpace(parameters[len(parameters)-1].Type)
					if valueType != "" {
						left, leftErr := l.ResolveTypeReferenceInLibrary(ctx, provider, get.ReturnTypeLibrary, getterType)
						right, rightErr := l.ResolveTypeReferenceInLibrary(ctx, provider, parameters[len(parameters)-1].TypeLibrary, valueType)
						if leftErr != nil || rightErr != nil {
							return fmt.Errorf("type %q property %q cannot resolve Property Get/Let types %q and %q: %v %v",
								typ.Name, member.Name, getterType, valueType, leftErr, rightErr)
						}
						if left.Key() != right.Key() {
							return fmt.Errorf("type %q property %q Property Get type %q differs from Property Let value type %q",
								typ.Name, member.Name, getterType, valueType)
						}
					}
				}
			}
			if putRef != nil {
				parameters := visibleAutomationPropertyParameters(putRef)
				if len(parameters) == 0 {
					continue // Structural validation already reports this.
				}
				valueType := strings.TrimSpace(parameters[len(parameters)-1].Type)
				if valueType == "" {
					continue
				}
				resolved, err := l.ResolveTypeReferenceInLibrary(ctx, provider, parameters[len(parameters)-1].TypeLibrary, valueType)
				if err != nil {
					return fmt.Errorf("type %q property %q Property Set value type %q: %w", typ.Name, member.Name, valueType, err)
				}
				if resolved.Kind == "" {
					continue // Unresolved intrinsic/generic Automation type.
				}
				if resolved.Kind != KindInterface && resolved.Kind != KindDispatch && resolved.Kind != KindCoClass {
					return fmt.Errorf("type %q property %q Property Set value type %q resolves to non-object type %s",
						typ.Name, member.Name, valueType, resolved.Kind)
				}
			}
		}
	}
	return nil
}


func validatePropertyAccessorIndexTypeIdentities(ctx context.Context, provider Provider, library *Library, typ *Type) error {
	if typ == nil {
		return nil
	}
	seen := make(map[string]bool)
	for _, member := range typ.Members {
		if member.InvokeKind != InvokePropertyGet && member.InvokeKind != InvokePropertyPut &&
			member.InvokeKind != InvokePropertyPutRef {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(member.Name))
		if seen[key] {
			continue
		}
		seen[key] = true
		get, put, putRef := typ.FindPropertyAccessors(member.Name)
		var accessors []*Member
		for _, accessor := range []*Member{get, put, putRef} {
			if accessor != nil {
				accessors = append(accessors, accessor)
			}
		}
		if len(accessors) < 2 {
			continue
		}
		indexParameters := func(accessor *Member) []Parameter {
			parameters := visibleAutomationPropertyParameters(accessor)
			if accessor.InvokeKind == InvokePropertyPut || accessor.InvokeKind == InvokePropertyPutRef {
				if len(parameters) == 0 {
					return nil
				}
				parameters = parameters[:len(parameters)-1]
			}
			return parameters
		}
		canonical := indexParameters(accessors[0])
		for _, accessor := range accessors[1:] {
			candidate := indexParameters(accessor)
			if len(canonical) != len(candidate) {
				continue // Structural validation reports the arity mismatch.
			}
			for i := range canonical {
				left, right := canonical[i], candidate[i]
				if strings.TrimSpace(left.Type) == "" || strings.TrimSpace(right.Type) == "" {
					continue
				}
				leftIdentity, err := library.ResolveTypeReferenceInLibrary(ctx, provider, left.TypeLibrary, left.Type)
				if err != nil {
					return fmt.Errorf("type %q property %q index parameter %q: %w", typ.Name, member.Name, left.Name, err)
				}
				rightIdentity, err := library.ResolveTypeReferenceInLibrary(ctx, provider, right.TypeLibrary, right.Type)
				if err != nil {
					return fmt.Errorf("type %q property %q index parameter %q: %w", typ.Name, member.Name, right.Name, err)
				}
				if leftIdentity.Key() != rightIdentity.Key() {
					return fmt.Errorf("type %q property %q has incompatible resolved index parameter %q types %q and %q",
						typ.Name, member.Name, left.Name, left.Type, right.Type)
				}
			}
		}
	}
	return nil
}

