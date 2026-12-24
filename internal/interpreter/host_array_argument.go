package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// validateHostArrayArgumentMetadata checks a host array's declaration contract
// against a VBA array parameter without reading the host-owned storage.
func (c *EvaluationContext) validateHostArrayArgumentMetadata(parameter *ast.Parameter, metadata runtime.ArrayArgumentMetadata) error {
	if parameter == nil || (!parameter.IsArray && len(parameter.Dimensions) == 0) {
		return fmt.Errorf("%w: parameter is not declared as an array", ErrUnsupportedArgument)
	}
	if err := metadata.Validate(); err != nil {
		return fmt.Errorf("%w: invalid Host array metadata: %v", ErrUnsupportedArgument, err)
	}
	// An unallocated dynamic array has no bounds yet, so its current rank
	// cannot be inferred from Bounds. Its parameter declaration still
	// establishes the rank that a later ReDim must provide.
	declaredRank := parameter.ArrayRank
	if declaredRank == 0 {
		declaredRank = len(parameter.Dimensions)
	}
	if len(metadata.Bounds) > 0 && declaredRank > 0 && len(metadata.Bounds) != declaredRank {
		return fmt.Errorf("%w: Host array %s has rank %d, parameter requires rank %d", ErrUnsupportedArgument, parameter.Name, len(metadata.Bounds), declaredRank)
	}
	if declaredRank == 0 && len(parameter.Dimensions) == 0 && metadata.Fixed {
		return fmt.Errorf("%w: Host fixed array %s cannot bind to an unbounded VBA array parameter", ErrUnsupportedArgument, parameter.Name)
	}
	if parameter.Type == nil || isVariantParameter(parameter) {
		return nil
	}
	expectedDefault, expectedKind, typed, err := c.variableDefault(parameter.Type)
	if err != nil {
		return fmt.Errorf("resolve array element declaration %s: %w", parameter.Name, err)
	}
	if typed && metadata.ElementDefault.Kind() != expectedKind {
		return fmt.Errorf("%w: Host array %s element type is %s; VBA parameter requires %s", ErrUnsupportedArgument, parameter.Name, metadata.ElementDefault.Kind(), expectedKind)
	}
	expectedObject := c.declaredObjectType(parameter.Type)
	if expectedObject != "" {
		if metadata.ObjectTypeName == "" || normalizeIdentifier(metadata.ObjectTypeName) != normalizeIdentifier(expectedObject) {
			return fmt.Errorf("%w: Host array %s object element type is %q; VBA parameter requires %q", ErrUnsupportedArgument, parameter.Name, metadata.ObjectTypeName, expectedObject)
		}
		expectedIdentity := c.declaredObjectIdentity(parameter.Type)
		if expectedIdentity != "" && metadata.ObjectTypeIdentity != expectedIdentity {
			return fmt.Errorf("%w: Host array %s object element declaration identity does not match", ErrUnsupportedArgument, parameter.Name)
		}
	}
	// Enum and UDT names are not sufficient to identify a declaration: two
	// referenced VBA projects may legally contain same-named declarations.
	// Host metadata therefore carries the declaration identity separately
	// from the element's Variant subtype.
	if enumName, enumIdentity := c.declaredEnumType(parameter.Type); enumName != "" && enumIdentity != "" {
		if metadata.ElementTypeIdentity != enumIdentity {
			return fmt.Errorf("%w: Host array %s enum element declaration identity does not match", ErrUnsupportedArgument, parameter.Name)
		}
		actualName, actualIdentity, annotated := metadata.ElementDefault.EnumType()
		if !annotated || !strings.EqualFold(actualName, enumName) || actualIdentity != enumIdentity {
			return fmt.Errorf("%w: Host array %s element default Enum identity mismatch (got name %q, identity %q, annotated %t; want name %q, identity %q)", ErrUnsupportedArgument, parameter.Name, actualName, actualIdentity, annotated, enumName, enumIdentity)
		}
	}
	if udtName := c.declaredUDTType(parameter.Type); udtName != "" {
		expectedIdentity := c.userTypeIdentity(udtName)
		if expectedIdentity != "" && metadata.ElementTypeIdentity != expectedIdentity {
			return fmt.Errorf("%w: Host array %s UDT element declaration identity does not match", ErrUnsupportedArgument, parameter.Name)
		}
		actualName, nameErr := metadata.ElementDefault.UserDefinedTypeName()
		actualIdentity, identityErr := metadata.ElementDefault.UserDefinedTypeIdentity()
		if nameErr != nil || !strings.EqualFold(actualName, udtName) || identityErr != nil || actualIdentity != expectedIdentity {
			return fmt.Errorf("%w: Host array %s element default does not carry the declared UDT identity", ErrUnsupportedArgument, parameter.Name)
		}
		if !equalHostUDTDeclarationShape(expectedDefault, metadata.ElementDefault) {
			return fmt.Errorf("%w: Host array %s element default does not match the declared UDT field structure", ErrUnsupportedArgument, parameter.Name)
		}
	}
	return nil
}


// equalHostUDTDeclarationShape verifies the structural contract of a UDT
// array element default after its declaration identity has been checked.
// Identity distinguishes projects; field validation prevents a Host adapter
// from supplying a truncated or differently typed default for that identity.
func equalHostUDTDeclarationShape(expected, actual runtime.Variant) bool {
	return runtime.EqualUDTDeclarationShape(expected, actual)
}

// hostArrayMetadataRequest is one Host ByRef array argument selected for the
// declaration preflight. The index remains the caller's supplied-argument
// index so the returned snapshots can be consumed by the staging pass.
type hostArrayMetadataRequest struct {
	inputIndex int
	parameter  *ast.Parameter
	reference  runtime.ArrayArgumentReference
}

// snapshotHostArrayArgumentMetadata samples each explicitly identified Host
// array storage location once, then validates the shared immutable snapshot
// against every aliased parameter declaration. It never calls Read or Write.
func sampleHostArrayStorageIdentity(reference runtime.ArrayArgumentReferenceIdentity) (identity string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &HostArgumentCapabilityPanicError{Capability: "array storage identity", Value: recovered}
		}
	}()
	return reference.ArrayStorageIdentity(), nil
}

func (c *EvaluationContext) snapshotHostArrayArgumentMetadata(requests []hostArrayMetadataRequest, sampledIdentities ...map[int]string) (map[int]runtime.ArrayArgumentMetadata, map[int]string, error) {
	metadataByInput := make(map[int]runtime.ArrayArgumentMetadata, len(requests))
	identityByInput := make(map[int]string, len(requests))
	metadataByStorage := make(map[string]runtime.ArrayArgumentMetadata)
	for _, request := range requests {
		if request.parameter == nil || request.reference == nil {
			return nil, nil, fmt.Errorf("%w: invalid Host array metadata request", ErrUnsupportedArgument)
		}
		identity := ""
		// Prefer the invocation-wide identity snapshot sampled before Lease
		// acquisition. The fallback preserves compatibility for internal
		// callers that invoke this helper without a supplied snapshot.
		byRefIdentitySampled := false
		if len(sampledIdentities) > 0 && sampledIdentities[0] != nil {
			if sampled, exists := sampledIdentities[0][request.inputIndex]; exists {
				byRefIdentitySampled = true
				if sampled != "" {
					identityByInput[request.inputIndex] = sampled
				}
			}
		}
		if !byRefIdentitySampled {
			byRefIdentity, identityErr := sampleHostArgumentIdentity(request.reference)
			if identityErr != nil {
				return nil, nil, fmt.Errorf("sample Host ByRef identity for %s: %w", request.parameter.Name, identityErr)
			}
			// An empty identity is absence of alias information, not an
			// alias key. Keep it out of the returned map so callers cannot
			// mistake an identity-less reference for a grouped location.
			if byRefIdentity != "" {
				identityByInput[request.inputIndex] = byRefIdentity
			}
		}
		if identified, ok := request.reference.(runtime.ArrayArgumentReferenceIdentity); ok {
			arrayIdentitySampled := false
			if len(sampledIdentities) > 1 && sampledIdentities[1] != nil {
				if sampled, exists := sampledIdentities[1][request.inputIndex]; exists {
					arrayIdentitySampled = true
					identity = sampled
				}
			}
			if !arrayIdentitySampled {
				var identityErr error
				identity, identityErr = sampleHostArrayStorageIdentity(identified)
				if identityErr != nil {
					return nil, nil, fmt.Errorf("sample Host array storage identity for %s: %w", request.parameter.Name, identityErr)
				}
			}
			byRefIdentity := identityByInput[request.inputIndex]
			// Implementing ArrayArgumentReferenceIdentity is an explicit
			// opt-in to cross-wrapper metadata caching. An empty identity
			// cannot safely identify shared storage, so reject it rather
			// than silently treating the adapter as identity-less.
			if identity == "" || byRefIdentity == "" || identity != byRefIdentity {
				return nil, nil, fmt.Errorf("%w: Host array storage identity for %s must be non-empty and match its ByRef storage identity", ErrUnsupportedArgument, request.parameter.Name)
			}
		}
		metadata, cached := metadataByStorage[identity]
		if identity == "" {
			cached = false
		}
		if !cached {
			var err error
			metadata, err = request.reference.ArrayMetadata()
			if err != nil {
				return nil, nil, fmt.Errorf("read Host array metadata for %s: %w", request.parameter.Name, err)
			}
			metadata = metadata.Clone()
			if identity != "" {
				metadataByStorage[identity] = metadata.Clone()
			}
		}
		if err := c.validateHostArrayArgumentMetadata(request.parameter, metadata); err != nil {
			return nil, nil, err
		}
		metadataByInput[request.inputIndex] = metadata.Clone()
	}
	// Keep the returned alias map canonical even if a caller supplied a
	// partially populated snapshot containing explicit empty entries. Empty
	// identities are absence of alias information, never alias keys.
	for inputIndex, identity := range identityByInput {
		if identity == "" {
			delete(identityByInput, inputIndex)
		}
	}
	return metadataByInput, identityByInput, nil
}


// validateHostArgumentAliasShapes prevents one Host storage identity from
// entering the same VBA call frame through incompatible scalar/array views.
// The interpreter allocates different cell representations for arrays and
// scalars, so accepting such an alias would make write-back order-dependent.
func validateHostArgumentAliasShapes(parameters []*ast.Parameter, positions []int, identities map[int]string) error {
	type aliasShape struct {
		inputIndex int
		isArray    bool
		name       string
	}
	seen := make(map[string]aliasShape)
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameterIndex >= len(parameters) || parameters[parameterIndex] == nil {
			continue
		}
		identity := identities[inputIndex]
		if identity == "" {
			continue
		}
		parameter := parameters[parameterIndex]
		shape := aliasShape{
			inputIndex: inputIndex,
			isArray:    parameter.IsArray || len(parameter.Dimensions) > 0,
			name:       parameter.Name,
		}
		if previous, exists := seen[identity]; exists && previous.isArray != shape.isArray {
			return fmt.Errorf("%w: Host ByRef arguments %d (%s) and %d (%s) alias storage %q through incompatible scalar/array views",
				ErrUnsupportedArgument, previous.inputIndex+1, previous.name, inputIndex+1, shape.name, identity)
		}
		if _, exists := seen[identity]; !exists {
			seen[identity] = shape
		}
	}
	return nil
}
