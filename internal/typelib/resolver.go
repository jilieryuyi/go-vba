package typelib

import (
	"context"
	"fmt"
	"strings"
)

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
	return resolveTypeReference(ctx, provider, l, name, visited)
}

func resolveTypeReference(ctx context.Context, provider Provider, library *Library, name string, visited map[string]bool) (TypeIdentity, error) {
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
		return resolveTypeReference(ctx, provider, library, target, visited)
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
	targetLibrary, err := provider.LoadTypeLibrary(ctx, *typ.BaseTypeLibrary)
	if err != nil {
		return TypeIdentity{}, fmt.Errorf("load referenced type library for alias %q: %w", typ.Name, err)
	}
	if _, exists := targetLibrary.FindType(target); !exists {
		return TypeIdentity{}, fmt.Errorf("type alias %q target %q is missing from referenced library %q", typ.Name, target, typ.BaseTypeLibrary.Key())
	}
	return resolveTypeReference(ctx, provider, targetLibrary, target, visited)
}


// ValidateWithProvider performs structural validation and then resolves every
// explicitly external alias. It also rechecks Property Get/Let value types
// using canonical identities across Type Libraries. Property Set is validated
// as an object-reference assignment: when its value type is known, it must
// resolve to an interface, dispatch, or CoClass. Unknown intrinsic/object
// descriptors remain permissible because providers may omit referenced
// metadata or expose Automation's generic Object/Variant types.
func (l *Library) ValidateWithProvider(ctx context.Context, provider Provider) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if ctx == nil {
		return fmt.Errorf("type library validator: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for typeIndex := range l.Types {
		typ := &l.Types[typeIndex]
		if typ.Kind == KindAlias && typ.BaseTypeLibrary != nil {
			if _, err := l.ResolveTypeReferenceWithProvider(ctx, provider, typ.Name); err != nil {
				return fmt.Errorf("type alias %q: %w", typ.Name, err)
			}
		}
		for _, member := range typ.Members {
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
						left, leftErr := l.ResolveTypeReferenceWithProvider(ctx, provider, getterType)
						right, rightErr := l.ResolveTypeReferenceWithProvider(ctx, provider, valueType)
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
				resolved, err := l.ResolveTypeReferenceWithProvider(ctx, provider, valueType)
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
