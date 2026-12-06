package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// resolveRegisteredTypeReference resolves a TypeReference in the declaring
// library or in the exact referenced library identity. It deliberately does
// not perform a global name-only fallback: duplicate names across libraries
// are normal in COM and must not select an arbitrary declaration.
func resolveRegisteredTypeReference(
	declaring *typelib.Library,
	reference typelib.TypeReference,
	registered map[string]typelib.Type,
) (typelib.Type, string, error) {
	if declaring == nil {
		return typelib.Type{}, "", fmt.Errorf("type reference %q has no declaring Type Library", reference.Name)
	}
	name := strings.TrimSpace(reference.Name)
	if name == "" {
		return typelib.Type{}, "", fmt.Errorf("type reference has an empty name")
	}
	libraryIdentity := declaring.Identity
	if reference.Library != nil {
		libraryIdentity = *reference.Library
	}

	if libraryIdentity.Key() == declaring.Identity.Key() {
		target, ok := declaring.FindType(name)
		if !ok {
			return typelib.Type{}, "", fmt.Errorf("type %q is not declared in Type Library %q", name, libraryIdentity.Key())
		}
		identity := target.Identity(libraryIdentity).Key()
		return *target.Clone(), identity, nil
	}

	declaredReference := false
	for _, candidate := range declaring.References {
		if candidate.Key() == libraryIdentity.Key() {
			declaredReference = true
			break
		}
	}
	if !declaredReference {
		return typelib.Type{}, "", fmt.Errorf("Type Library %q is not referenced by declaring library %q", libraryIdentity.Key(), declaring.Identity.Key())
	}

	prefix := libraryIdentity.Key() + "|"
	var target typelib.Type
	var targetIdentity string
	for identity, candidate := range registered {
		if !strings.HasPrefix(identity, prefix) || !strings.EqualFold(strings.TrimSpace(candidate.Name), name) {
			continue
		}
		if targetIdentity != "" {
			return typelib.Type{}, "", fmt.Errorf("type reference %q is ambiguous in Type Library %q", name, libraryIdentity.Key())
		}
		target = *candidate.Clone()
		targetIdentity = identity
	}
	if targetIdentity == "" {
		return typelib.Type{}, "", fmt.Errorf("type %q is not registered in referenced Type Library %q", name, libraryIdentity.Key())
	}
	// Recompute and compare the canonical key to guard against stale or
	// malformed registry entries whose map key does not match their payload.
	expected := target.Identity(libraryIdentity).Key()
	if expected != targetIdentity {
		return typelib.Type{}, "", fmt.Errorf("registered type %q has inconsistent canonical identity", name)
	}
	return target, targetIdentity, nil
}
