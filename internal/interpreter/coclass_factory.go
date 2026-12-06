package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// CoClassFactory creates an instance of a Type Library CoClass through the
// host's object model. The returned object remains opaque to the VBA runtime.
type CoClassFactory func(CoClassActivation) (runtime.Object, error)

// CoClassActivation describes the metadata an adapter needs to activate a
// registered CoClass without exposing platform-specific COM implementation.
type CoClassInterfaceIdentity struct {
	Name          string
	Identity      string
	Default       bool
	Source        bool
	Restricted    bool
	DefaultVTable bool
}

type CoClassActivation struct {
	LibraryIdentity          string
	LibraryName              string
	CoClassName              string
	CLSID                    string
	CoClassIdentity          string
	DefaultInterface         string
	DefaultInterfaceIdentity string
	ImplementedInterfaces   []CoClassInterfaceIdentity
	SourceInterfaces        []CoClassInterfaceIdentity
}

// clone returns an activation snapshot whose slices do not alias the
// registry's validation metadata. Host factories are external code and may
// retain or mutate the snapshot they receive.
func (activation CoClassActivation) clone() CoClassActivation {
	clone := activation
	clone.ImplementedInterfaces = append([]CoClassInterfaceIdentity(nil), activation.ImplementedInterfaces...)
	clone.SourceInterfaces = append([]CoClassInterfaceIdentity(nil), activation.SourceInterfaces...)
	return clone
}

// RegisterTypeLibraryCoClassFactory registers a validated CoClass under its
// VBA type name, CLSID, and optional ProgID. New expressions can use the type
// name or CLSID; CreateObject-style adapters can resolve a ProgID using the
// same factory registry. The host is responsible for actual activation.
func (c *EvaluationContext) RegisterTypeLibraryCoClassFactory(
	library *typelib.Library,
	coClassName, progID string,
	factory CoClassFactory,
) error {
	if c == nil || factory == nil || strings.TrimSpace(coClassName) == "" {
		return ErrInvalidObjectFactory
	}
	coordinator := c.projectExecution
	if coordinator == nil {
		return ErrProjectReferencesFrozen
	}
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if coordinator.depthValue != 0 || coordinator.frozen {
		return ErrProjectReferencesFrozen
	}
	if c.callDepth != 0 || c.executeDepth != 0 {
		return ErrResetDuringExecution
	}
	if err := library.Validate(); err != nil {
		return fmt.Errorf("register Type Library CoClass: %w", err)
	}
	coClass, ok := library.FindType(coClassName)
	if !ok || coClass.Kind != typelib.KindCoClass {
		return fmt.Errorf("register Type Library CoClass: %q is not a CoClass in library %q", coClassName, library.Name)
	}
	if strings.TrimSpace(coClass.GUID) == "" {
		return fmt.Errorf("register Type Library CoClass: %s has no CLSID", coClass.Name)
	}
	resolveInterface := func(reference typelib.TypeReference) (typelib.Type, string, error) {
		libraryIdentity := library.Identity
		if reference.Library != nil {
			libraryIdentity = *reference.Library
		}
		var target typelib.Type
		found := false
		if libraryIdentity.Key() == library.Identity.Key() {
			target, found = library.FindType(reference.Name)
		} else {
			prefix := libraryIdentity.Key() + "|"
			for identity, candidate := range c.externalTypeDefinitionsByIdentity {
				if strings.HasPrefix(identity, prefix) &&
					strings.EqualFold(strings.TrimSpace(candidate.Name), strings.TrimSpace(reference.Name)) &&
					(candidate.Kind == typelib.KindInterface || candidate.Kind == typelib.KindDispatch) {
					if found {
						return typelib.Type{}, "", fmt.Errorf("register Type Library CoClass: interface reference %q is ambiguous in library %q", reference.Name, libraryIdentity.Key())
					}
					target, found = candidate, true
				}
			}
		}
		if !found || (target.Kind != typelib.KindInterface && target.Kind != typelib.KindDispatch) {
			return typelib.Type{}, "", fmt.Errorf("register Type Library CoClass: interface %q is missing or not an interface in library %q", reference.Name, libraryIdentity.Key())
		}
		identity := (typelib.TypeIdentity{
			Library: libraryIdentity, GUID: target.GUID, Name: target.Name, Kind: target.Kind,
		}).Key()
		return target, identity, nil
	}

	defaultReference := coClass.DefaultInterfaceRef
	if defaultReference == nil && strings.TrimSpace(coClass.DefaultInterface) != "" {
		defaultReference = &typelib.TypeReference{Name: coClass.DefaultInterface}
	}
	referenceLibraryKey := func(reference typelib.TypeReference) string {
		if reference.Library == nil {
			return library.Identity.Key()
		}
		return reference.Library.Key()
	}
	for _, implemented := range coClass.ImplementedInterfaces {
		if !implemented.Default {
			continue
		}
		if defaultReference != nil &&
			(!strings.EqualFold(defaultReference.Name, implemented.Reference.Name) ||
				referenceLibraryKey(*defaultReference) != referenceLibraryKey(implemented.Reference)) {
			return fmt.Errorf("register Type Library CoClass: %s has conflicting default interface declarations", coClass.Name)
		}
		reference := implemented.Reference
		defaultReference = &reference
	}
	if defaultReference == nil || strings.TrimSpace(defaultReference.Name) == "" {
		return fmt.Errorf("register Type Library CoClass: %s has no default interface", coClass.Name)
	}
	defaultInterface, defaultInterfaceIdentity, err := resolveInterface(*defaultReference)
	if err != nil {
		return err
	}
	if defaultInterface.SourceInterface {
		return fmt.Errorf("register Type Library CoClass: %s cannot use source interface %q as its default interface", coClass.Name, defaultInterface.Name)
	}

	activation := CoClassActivation{
		LibraryIdentity:          library.Identity.Key(),
		LibraryName:              library.Name,
		CoClassName:              coClass.Name,
		CLSID:                    coClass.GUID,
		CoClassIdentity:          (typelib.TypeIdentity{Library: library.Identity, GUID: coClass.GUID, Name: coClass.Name, Kind: typelib.KindCoClass}).Key(),
		DefaultInterface:         defaultInterface.Name,
		DefaultInterfaceIdentity: defaultInterfaceIdentity,
	}
	seenImplemented := make(map[string]bool)
	seenSources := make(map[string]bool)
	addImplemented := func(reference typelib.TypeReference, flags typelib.ImplementedInterface) error {
		target, identity, err := resolveInterface(reference)
		if err != nil {
			return err
		}
		if flags.Source {
			if !target.SourceInterface {
				return fmt.Errorf("register Type Library CoClass: %s references non-source interface %q as a source interface", coClass.Name, target.Name)
			}
			if seenImplemented[identity] {
				return fmt.Errorf("register Type Library CoClass: %s declares interface %q as both an ordinary and source interface", coClass.Name, target.Name)
			}
			if !seenSources[identity] {
				seenSources[identity] = true
				activation.SourceInterfaces = append(activation.SourceInterfaces, CoClassInterfaceIdentity{
					Name: target.Name, Identity: identity, Source: true, Restricted: flags.Restricted,
				})
			}
			return nil
		}
		if target.SourceInterface {
			return fmt.Errorf("register Type Library CoClass: %s references source interface %q as an ordinary implemented interface", coClass.Name, target.Name)
		}
		if seenSources[identity] {
			return fmt.Errorf("register Type Library CoClass: %s declares interface %q as both an ordinary and source interface", coClass.Name, target.Name)
		}
		if !seenImplemented[identity] {
			seenImplemented[identity] = true
			activation.ImplementedInterfaces = append(activation.ImplementedInterfaces, CoClassInterfaceIdentity{
				Name: target.Name, Identity: identity, Default: identity == defaultInterfaceIdentity,
				Restricted: flags.Restricted, DefaultVTable: flags.DefaultVTable,
			})
		}
		return nil
	}
	for _, implemented := range coClass.ImplementedInterfaces {
		if err := addImplemented(implemented.Reference, implemented); err != nil {
			return err
		}
	}
	if !seenImplemented[defaultInterfaceIdentity] {
		activation.ImplementedInterfaces = append([]CoClassInterfaceIdentity{{
			Name: defaultInterface.Name, Identity: defaultInterfaceIdentity, Default: true,
		}}, activation.ImplementedInterfaces...)
	}
	for _, reference := range coClass.SourceInterfaceRefs {
		if err := addImplemented(reference, typelib.ImplementedInterface{Reference: reference, Source: true}); err != nil {
			return err
		}
	}
	for _, sourceName := range coClass.SourceInterfaces {
		reference := typelib.TypeReference{Name: sourceName}
		if err := addImplemented(reference, typelib.ImplementedInterface{Reference: reference, Source: true}); err != nil {
			return err
		}
	}
	aliases := []string{coClass.Name, coClass.GUID}
	if strings.TrimSpace(progID) != "" {
		aliases = append(aliases, strings.TrimSpace(progID))
	}
	keys := make([]string, 0, len(aliases))
	seen := make(map[string]bool, len(aliases))
	for _, alias := range aliases {
		key := normalizeIdentifier(alias)
		if key == "" {
			return ErrInvalidObjectFactory
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, exists := c.objectFactories[key]; exists {
			return fmt.Errorf("%w: %s", ErrDuplicateObjectFactory, alias)
		}
		keys = append(keys, key)
	}

	boundFactory := func() (runtime.Object, error) {
		object, err := factory(activation.clone())
		if err != nil || object == nil {
			return object, err
		}
		typed, ok := object.(runtime.ObjectTypeProvider)
		if !ok {
			return nil, fmt.Errorf("activate %s: host object %T does not expose VBATypeName", activation.CoClassName, object)
		}
		typeName := typed.VBATypeName()
		ambiguousInterfaceName := func(name, identity string) bool {
			for _, registeredIdentity := range c.ExternalTypeDefinitionIdentitiesByName(name) {
				if registeredIdentity != identity {
					return true
				}
			}
			return false
		}
		for _, implemented := range activation.ImplementedInterfaces {
			if membership, ok := object.(ExternalInterfaceIdentityMembershipProvider); ok {
				if !membership.ImplementsVBAInterfaceIdentity(implemented.Identity) {
					return nil, fmt.Errorf("activate %s: host object %T does not implement interface identity %q (%s)", activation.CoClassName, object, implemented.Identity, implemented.Name)
				}
				continue
			}
			if identityProvider, ok := object.(ExternalInterfaceTypeIdentityProvider); ok {
				actual := strings.TrimSpace(identityProvider.VBAInterfaceTypeIdentity(implemented.Name))
				if actual != "" && actual != implemented.Identity {
					return nil, fmt.Errorf("activate %s: host object %T reports interface identity %q for %s, want %q", activation.CoClassName, object, actual, implemented.Name, implemented.Identity)
				}
				if actual == "" && ambiguousInterfaceName(implemented.Name, implemented.Identity) {
					return nil, fmt.Errorf("activate %s: host object %T does not disambiguate interface %s by identity", activation.CoClassName, object, implemented.Name)
				}
				if actual != "" {
					continue
				}
			}
			if ambiguousInterfaceName(implemented.Name, implemented.Identity) {
				return nil, fmt.Errorf("activate %s: host object %T cannot prove ambiguous interface identity %q", activation.CoClassName, object, implemented.Identity)
			}
			if implemented.Default && strings.EqualFold(typeName, implemented.Name) {
				continue
			}
			interfaces, supports := object.(runtime.ObjectInterfaceProvider)
			if !supports || !interfaces.ImplementsVBAType(implemented.Name) {
				return nil, fmt.Errorf("activate %s: host object %T does not expose implemented interface %s", activation.CoClassName, object, implemented.Name)
			}
		}
		return object, nil
	}
	for _, key := range keys {
		c.objectFactories[key] = boundFactory
	}
	return nil
}
