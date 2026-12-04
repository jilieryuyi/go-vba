package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// CoClassFactory creates an instance of a Type Library CoClass through the
// host's object model. The returned object remains opaque to the VBA runtime.
type CoClassFactory func() (runtime.Object, error)

// CoClassActivation describes the metadata an adapter needs to activate a
// registered CoClass without exposing platform-specific COM implementation.
type CoClassActivation struct {
	LibraryIdentity string
	LibraryName     string
	CoClassName     string
	CLSID           string
	DefaultInterface string
}

// CoClassActivationProvider is optionally implemented by adapter objects that
// want to inspect the activation metadata selected by the interpreter.
type CoClassActivationProvider interface {
	VBACoClassActivation() CoClassActivation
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
	if strings.TrimSpace(coClass.DefaultInterface) == "" {
		return fmt.Errorf("register Type Library CoClass: %s has no default interface", coClass.Name)
	}
	defaultInterface, ok := library.FindType(coClass.DefaultInterface)
	if !ok || (defaultInterface.Kind != typelib.KindInterface && defaultInterface.Kind != typelib.KindDispatch) {
		return fmt.Errorf("register Type Library CoClass: %s default interface %q is missing or not an interface", coClass.Name, coClass.DefaultInterface)
	}

	activation := CoClassActivation{
		LibraryIdentity: library.Identity.Key(),
		LibraryName: library.Name,
		CoClassName: coClass.Name,
		CLSID: coClass.GUID,
		DefaultInterface: defaultInterface.Name,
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
		object, err := factory()
		if err != nil || object == nil {
			return object, err
		}
		typed, ok := object.(runtime.ObjectTypeProvider)
		if !ok {
			return nil, fmt.Errorf("activate %s: host object %T does not expose VBATypeName", activation.CoClassName, object)
		}
		typeName := typed.VBATypeName()
		if !strings.EqualFold(typeName, activation.DefaultInterface) {
			implements, supports := object.(runtime.ObjectInterfaceProvider)
			if !supports || !implements.ImplementsVBAType(activation.DefaultInterface) {
				return nil, fmt.Errorf("activate %s: host object %T does not expose default interface %s", activation.CoClassName, object, activation.DefaultInterface)
			}
		}
		return object, nil
	}
	for _, key := range keys {
		c.objectFactories[key] = boundFactory
	}
	return nil
}
