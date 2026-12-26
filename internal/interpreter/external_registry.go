package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// ExternalTypeIdentityProvider is an optional host capability that
// disambiguates identically named Automation interfaces from different
// Type Libraries. The value must be the canonical typelib.TypeIdentity.Key().
type ExternalTypeIdentityProvider interface {
	VBATypeIdentity() string
}

// RegisterExternalMemberBinding installs one validated Type Library member
// binding for the VBA-visible receiver type. Type name remains the lookup
// entry point for compatibility; when multiple libraries declare that name,
// the host can select its exact declaration through ExternalTypeIdentityProvider.
type externalEnumRuntime struct {
	Identity string
	Members  map[string]runtime.Variant
}

type pendingExternalObjectType struct {
	key              string
	identityKey      string
	name             string
	baseType         string
	sourceInterfaces []string
	interfaceBases  []string
	baseIdentity string
	sourceInterfaceIdentities []string
	interfaceBaseIdentities []string
	definition       typelib.Type
}

func (c *EvaluationContext) RegisterExternalMemberBinding(symbol *semantic.Symbol) error {
	if c == nil {
		return fmt.Errorf("external member registration: nil evaluation context")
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
	bound, err := semantic.BindExternalMember(symbol)
	if err != nil {
		return err
	}
	typeKey := normalizeIdentifier(bound.TypeName)
	memberKey := normalizeIdentifier(bound.Member.Name)
	if typeKey == "" || memberKey == "" {
		return fmt.Errorf("external member registration: empty type or member name")
	}
	if c.externalMembers == nil {
		c.externalMembers = make(map[string]map[string]map[string]*semantic.BoundExternalMember)
	}
	members := c.externalMembers[typeKey]
	if members == nil {
		members = make(map[string]map[string]*semantic.BoundExternalMember)
		c.externalMembers[typeKey] = members
	}
	invocations := members[memberKey]
	if invocations == nil {
		invocations = make(map[string]*semantic.BoundExternalMember)
		members[memberKey] = invocations
	}
	invokeKey := string(bound.Member.InvokeKind)
	identityKey := externalBoundTypeIdentity(bound)
	if identityKey != "" {
		if existing := c.externalMembersByIdentity[identityKey][memberKey][invokeKey]; existing != nil {
			return fmt.Errorf("external member registration: %s.%s (%s) for type identity %q already registered", bound.TypeName, bound.Member.Name, bound.Member.InvokeKind, identityKey)
		}
	} else if invocations[invokeKey] != nil {
		return fmt.Errorf("external member registration: %s.%s (%s) already registered", bound.TypeName, bound.Member.Name, bound.Member.InvokeKind)
	}
	// The name-only graph is a compatibility fallback and remains first-wins;
	// canonical lookups use the identity graph below.
	if invocations[invokeKey] == nil {
		invocations[invokeKey] = bound
	}
	if identityKey != "" {
		if c.externalMembersByIdentity == nil {
			c.externalMembersByIdentity = make(map[string]map[string]map[string]*semantic.BoundExternalMember)
		}
		identityMembers := c.externalMembersByIdentity[identityKey]
		if identityMembers == nil {
			identityMembers = make(map[string]map[string]*semantic.BoundExternalMember)
			c.externalMembersByIdentity[identityKey] = identityMembers
		}
		identityInvocations := identityMembers[memberKey]
		if identityInvocations == nil {
			identityInvocations = make(map[string]*semantic.BoundExternalMember)
			identityMembers[memberKey] = identityInvocations
		}
		identityInvocations[string(bound.Member.InvokeKind)] = bound
	}
	return nil
}

func externalMemberRegistrationKey(bound *semantic.BoundExternalMember) string {
	if bound == nil {
		return ""
	}
	identity := externalBoundTypeIdentity(bound)
	return identity + "|" + string(bound.Member.InvokeKind)
}

func externalBoundTypeIdentity(bound *semantic.BoundExternalMember) string {
	if bound == nil {
		return ""
	}
	if strings.TrimSpace(bound.TypeIdentity.Library.GUID) != "" {
		return bound.TypeIdentity.Key()
	}
	return strings.TrimSpace(bound.LibraryIdentity) + "|" + normalizeIdentifier(bound.TypeName)
}

func (c *EvaluationContext) registeredExternalMember(object runtime.Object, memberName string, invokeKind typelib.InvokeKind) *semantic.BoundExternalMember {
	if c == nil || object == nil {
		return nil
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		return nil
	}
	typeName := strings.TrimSpace(provider.VBATypeName())
	if typeName == "" {
		return nil
	}
	typeKey := normalizeIdentifier(typeName)
	memberKey := normalizeIdentifier(memberName)
	invokeKey := string(invokeKind)
	requestedIdentity := ""
	if identityProvider, ok := object.(ExternalTypeIdentityProvider); ok {
		requestedIdentity = strings.TrimSpace(identityProvider.VBATypeIdentity())
	}
	// When the host supplies a canonical identity, consult the identity
	// index before the legacy name graph. This avoids selecting a same-named
	// binding from a different Type Library.
	if requestedIdentity != "" {
		// Traverse the canonical identity graph. A host that provides an
		// identity must never fall back to a same-named declaration from
		// another Type Library when its exact identity has no matching member.
		queue := []string{requestedIdentity}
		visited := make(map[string]bool)
		for len(queue) > 0 {
			currentIdentity := queue[0]
			queue = queue[1:]
			if currentIdentity == "" || visited[currentIdentity] {
				continue
			}
			visited[currentIdentity] = true
			if invocations := c.externalMembersByIdentity[currentIdentity][memberKey]; invocations != nil {
				if bound := invocations[invokeKey]; bound != nil {
					return bound
				}
			}
			if base := c.externalObjectBasesByIdentity[currentIdentity]; base != "" {
				queue = append(queue, base)
			}
			queue = append(queue, c.externalObjectInterfacesByIdentity[currentIdentity]...)
		}
		return nil
	}
	// Breadth-first traversal gives the directly declared interface priority,
	// then follows implemented interfaces in Type Library declaration order.
	// This supports multiple inherited interfaces without making map iteration
	// order observable in member resolution.
	queue := []string{typeKey}
	visited := make(map[string]bool)
	for len(queue) > 0 {
		currentKey := queue[0]
		queue = queue[1:]
		if currentKey == "" || visited[currentKey] {
			continue
		}
		visited[currentKey] = true
		// A name-only host cannot choose among same-named declarations
		// from different Type Libraries. Inspect canonical bindings before
		// consulting the first-wins compatibility index.
		var identityCandidates []*semantic.BoundExternalMember
		for identity, identityMembers := range c.externalMembersByIdentity {
			definition, hasDefinition := c.externalTypeDefinitionsByIdentity[identity]
			if hasDefinition && normalizeIdentifier(definition.Name) != currentKey {
				continue
			}
			if invocations := identityMembers[memberKey]; invocations != nil {
				if candidate := invocations[invokeKey]; candidate != nil && normalizeIdentifier(candidate.TypeName) == currentKey {
					identityCandidates = append(identityCandidates, candidate)
				}
			}
		}
		if len(identityCandidates) > 0 {
			if identityProvider, ok := object.(ExternalInterfaceTypeIdentityProvider); ok {
				candidateIdentities := make([]string, len(identityCandidates))
				for i, candidate := range identityCandidates {
					candidateIdentities[i] = strings.TrimSpace(identityProvider.VBAInterfaceTypeIdentity(candidate.TypeName))
					if candidateIdentities[i] != "" && externalBoundTypeIdentity(candidate) == candidateIdentities[i] {
						return candidate
					}
				}
				// A projected interface may implement the optional identity
				// provider interface while having no canonical identity to report
				// (for example, QueryExternalInterface by an unambiguous name).
				// Empty is absence of identity evidence, not a negative answer.
				if len(identityCandidates) == 1 && candidateIdentities[0] == "" {
					return identityCandidates[0]
				}
				// Multiple same-named declarations require positive identity
				// evidence; never select one by map iteration order.
				return nil
			}
			if len(identityCandidates) > 1 {
				return nil
			}
			return identityCandidates[0]
		}
		invocations := c.externalMembers[currentKey][memberKey]
		if len(invocations) > 0 {
			var selected *semantic.BoundExternalMember
			ambiguous := false
			for _, candidate := range invocations {
				if string(candidate.Member.InvokeKind) != invokeKey {
					continue
				}
				candidateIdentity := externalBoundTypeIdentity(candidate)
				if requestedIdentity != "" && candidateIdentity == requestedIdentity {
					return candidate
				}
				if identityProvider, ok := object.(ExternalInterfaceTypeIdentityProvider); ok {
					if interfaceIdentity := strings.TrimSpace(identityProvider.VBAInterfaceTypeIdentity(candidate.TypeName)); interfaceIdentity != "" {
						if candidateIdentity == interfaceIdentity {
							return candidate
						}
						continue
					}
				}
				if requestedIdentity != "" {
					continue
				}
				if selected != nil && externalBoundTypeIdentity(selected) != candidateIdentity {
					ambiguous = true
					break
				}
				selected = candidate
			}
			if selected != nil && !ambiguous {
				return selected
			}
			if ambiguous {
				// Do not fall through to a base interface when the current
				// declaration itself is ambiguous for this host.
				return nil
			}
		}
		if base := normalizeIdentifier(c.externalObjectBases[currentKey]); base != "" {
			queue = append(queue, base)
		}
		queue = append(queue, c.externalObjectInterfaces[currentKey]...)
	}
	return nil
}

func (c *EvaluationContext) invokeRegisteredExternalMember(
	object runtime.Object,
	memberName string,
	call *ast.CallExpression,
) (runtime.Variant, bool, error) {
	bound := c.registeredExternalMember(object, memberName, typelib.InvokeMethod)
	if bound == nil {
		bound = c.registeredExternalMember(object, memberName, typelib.InvokePropertyGet)
	}
	if bound == nil {
		return runtime.Variant{}, false, nil
	}
	if _, ok := object.(runtime.DispatchMemberInvoker); !ok {
		return runtime.Variant{}, true, fmt.Errorf("%w: registered external member %s.%s requires DispatchMemberInvoker", ErrUnsupportedMember, bound.TypeName, bound.Member.Name)
	}
	if err := validateHostCallArgumentShape(call.Arguments); err != nil {
		return runtime.Variant{}, true, err
	}
	slots, err := c.evaluateExternalArgumentSlots(call.Arguments, bound)
	if err != nil {
		return runtime.Variant{}, true, err
	}
	return c.invokeBoundExternalSlots(object, bound, slots)
}

func (c *EvaluationContext) evaluateExternalArgumentSlots(arguments []*ast.Argument, bound *semantic.BoundExternalMember) ([]semantic.BoundExternalArgument, error) {
	return c.evaluateExternalArgumentSlotsWithTrailing(arguments, bound, nil)
}

func (c *EvaluationContext) evaluateExternalArgumentSlotsWithTrailing(arguments []*ast.Argument, bound *semantic.BoundExternalMember, trailing []semantic.ExternalArgument) (result []semantic.BoundExternalArgument, resultErr error) {
	if c == nil || bound == nil {
		return nil, fmt.Errorf("%w: invalid external argument binding context", ErrUnsupportedArgument)
	}
	// Trailing Variant values are transferred to this helper by setter paths.
	// Retain their cleanup responsibility even if argument binding fails before
	// the normal slot-cleanup defer can be installed.
	var trailingOwned []runtime.Variant
	for _, item := range trailing {
		if value, ok := item.Value.(runtime.Variant); ok && !item.Missing {
			trailingOwned = append(trailingOwned, value)
		}
	}
	trailingConsumed := false
	trailingOwnedBySlots := false
	defer func() {
		if !trailingConsumed && !trailingOwnedBySlots {
			resultErr = errors.Join(resultErr, c.closeTemporaryVariants(trailingOwned))
		}
	}()
	// Bind once to obtain the source-index -> parameter-slot plan. The same
	// slots are populated below and passed directly to the dispatch builder.
	shape := make([]semantic.ExternalArgument, len(arguments)+len(trailing))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil {
			return nil, fmt.Errorf("%w: invalid external member argument %d", ErrUnsupportedArgument, i+1)
		}
		_, missing := argument.Value.(*ast.MissingExpression)
		shape[i] = semantic.ExternalArgument{Name: argument.Name, Missing: missing}
	}
	copy(shape[len(arguments):], trailing)
	slots, err := bound.BindArguments(shape)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupportedArgument, err)
	}
	// BindArguments leaves an unsupplied Optional slot without a payload so no
	// adapter can write back through a placeholder. Materialize the Missing
	// sentinel here so every consumer of the plan sees a concrete Variant,
	// matching what the dispatch builder publishes for Missing arguments.
	for i := range slots {
		if slots[i].Missing && slots[i].Value == nil {
			slots[i].Value = runtime.Missing()
		}
	}
	trailingOwnedBySlots = true
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = c.closeTemporaryVariants(externalSlotTemporaryValues(slots))
			panic(recovered)
		}
		if resultErr != nil {
			resultErr = errors.Join(resultErr, c.closeTemporaryVariants(externalSlotTemporaryValues(slots)))
		}
	}()
	sourceParameters := make([]int, len(shape))
	for i := range sourceParameters {
		sourceParameters[i] = -1
	}
	for parameterIndex, slot := range slots {
		for _, sourceIndex := range slot.SourceIndices {
			if sourceIndex < 0 || sourceIndex >= len(sourceParameters) || sourceParameters[sourceIndex] != -1 {
				return nil, fmt.Errorf("%w: invalid external argument plan for parameter %s", ErrUnsupportedArgument, slot.Parameter.Name)
			}
			sourceParameters[sourceIndex] = parameterIndex
		}
	}
	// Detach transferred trailing inputs from the bound slots. From this
	// point the outer defer owns those originals, while slot cleanup owns only
	// independently cloned values installed below.
	for sourceIndex := len(arguments); sourceIndex < len(shape); sourceIndex++ {
		parameterIndex := sourceParameters[sourceIndex]
		if parameterIndex >= 0 && parameterIndex < len(slots) {
			slots[parameterIndex].Value = runtime.Empty()
		}
	}
	trailingOwnedBySlots = false
	variadicOffsets := make([]int, len(slots))
	// Evaluate in source order to preserve VBA expression side effects while
	// writing each result directly into its final parameter slot.
	for i, argument := range arguments {
		parameterIndex := sourceParameters[i]
		if parameterIndex < 0 || parameterIndex >= len(bound.Member.Parameters) {
			return nil, fmt.Errorf("%w: external argument %d has no planned parameter", ErrUnsupportedArgument, i+1)
		}
		parameter := bound.Member.Parameters[parameterIndex]
		_, missing := argument.Value.(*ast.MissingExpression)
		if missing {
			slots[parameterIndex].Value = runtime.Missing()
			slots[parameterIndex].Missing = true
			continue
		}
		var value runtime.Variant
		var reference any
		if parameter.ByReference {
			cell, resolveErr := c.resolveLValue(argument.Value)
			if resolveErr != nil {
				if _, forcedByVal := argument.Value.(*ast.ParenthesizedExpression); !forcedByVal {
					return nil, fmt.Errorf("%w: ByRef parameter %s argument %d: %v", ErrUnsupportedArgument, parameter.Name, i+1, resolveErr)
				}
				value, err = c.Evaluate(argument.Value)
				if err != nil {
					return nil, err
				}
				temporary := &variable{name: parameter.Name + " (ByVal temporary)", value: value.Clone()}
				reference = &externalVariableReference{cell: temporary}
			} else {
				if cell.constant {
					return nil, fmt.Errorf("%w: ByRef parameter %s argument %d is constant", ErrUnsupportedArgument, parameter.Name, i+1)
				}
				value, err = cell.currentValue()
				if err != nil {
					return nil, err
				}
				reference = &externalVariableReference{cell: cell}
			}
		} else {
			value, err = c.Evaluate(argument.Value)
			if err != nil {
				return nil, err
			}
		}
		ownedValue, retainErr := runtime.CloneOwnedObjectReferences(value)
		if retainErr != nil {
			return nil, fmt.Errorf("retain external argument %d: %w", i+1, retainErr)
		}
		if sourceCloseErr := c.closeTemporaryVariants([]runtime.Variant{value}); sourceCloseErr != nil {
			return nil, errors.Join(
				fmt.Errorf("release evaluated external argument %d: %w", i+1, sourceCloseErr),
				c.closeTemporaryVariants([]runtime.Variant{ownedValue}),
			)
		}
		value = ownedValue
		if parameter.IsParamArray {
			offset := variadicOffsets[parameterIndex]
			if offset >= len(slots[parameterIndex].Variadic) {
				return nil, errors.Join(
					fmt.Errorf("%w: invalid ParamArray source mapping for %s", ErrUnsupportedArgument, parameter.Name),
					c.closeTemporaryVariants([]runtime.Variant{value}),
				)
			}
			slots[parameterIndex].Variadic[offset] = value.Clone()
			variadicOffsets[parameterIndex]++
		} else {
			slots[parameterIndex].Value = value.Clone()
			slots[parameterIndex].Reference = reference
			slots[parameterIndex].Missing = false
		}
	}
	for sourceIndex := len(arguments); sourceIndex < len(shape); sourceIndex++ {
		parameterIndex := sourceParameters[sourceIndex]
		if parameterIndex < 0 || parameterIndex >= len(slots) {
			return nil, fmt.Errorf("%w: trailing external argument has no planned parameter", ErrUnsupportedArgument)
		}
		if slots[parameterIndex].Parameter.IsParamArray {
			return nil, fmt.Errorf("%w: trailing setter value cannot target ParamArray", ErrUnsupportedArgument)
		}
		trailingValue := trailing[sourceIndex-len(arguments)].Value
		if variant, ok := trailingValue.(runtime.Variant); ok && !trailing[sourceIndex-len(arguments)].Missing {
			ownedValue, retainErr := runtime.CloneOwnedObjectReferences(variant)
			if retainErr != nil {
				return nil, fmt.Errorf("retain trailing external argument %d: %w", sourceIndex-len(arguments)+1, retainErr)
			}
			trailingValue = ownedValue
		}
		slots[parameterIndex].Value = trailingValue
		slots[parameterIndex].Missing = trailing[sourceIndex-len(arguments)].Missing
	}
	// All trailing values have now been snapshotted into their final slots.
	// Release the transferred input owners exactly once; the slots own clones.
	if closeErr := c.closeTemporaryVariants(trailingOwned); closeErr != nil {
		trailingConsumed = true
		return nil, closeErr
	}
	trailingConsumed = true
	return slots, nil
}

// evaluateExternalArguments retains source-order arguments for setter paths
// that append a Property Put/PutRef RHS before their final binding pass.
func (c *EvaluationContext) evaluateExternalArguments(arguments []*ast.Argument, bound *semantic.BoundExternalMember) ([]semantic.ExternalArgument, error) {
	slots, err := c.evaluateExternalArgumentSlots(arguments, bound)
	if err != nil {
		return nil, err
	}
	supplied := make([]semantic.ExternalArgument, len(arguments))
	for _, slot := range slots {
		for offset, sourceIndex := range slot.SourceIndices {
			if sourceIndex < 0 || sourceIndex >= len(supplied) {
				return nil, fmt.Errorf("%w: invalid external argument source index", ErrUnsupportedArgument)
			}
			if slot.Parameter.IsParamArray {
				if offset >= len(slot.Variadic) {
					return nil, fmt.Errorf("%w: invalid ParamArray value mapping", ErrUnsupportedArgument)
				}
				supplied[sourceIndex] = semantic.ExternalArgument{
					Name: arguments[sourceIndex].Name, Value: slot.Variadic[offset],
				}
			} else {
				supplied[sourceIndex] = semantic.ExternalArgument{
					Name: arguments[sourceIndex].Name, Value: slot.Value,
					Missing: slot.Missing, Reference: slot.Reference,
				}
			}
		}
	}
	return supplied, nil
}

type externalVariableReference struct {
	cell *variable
}

func (reference *externalVariableReference) Read() (runtime.Variant, error) {
	if reference == nil || reference.cell == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	return reference.cell.currentValue()
}

func (reference *externalVariableReference) Write(value runtime.Variant) error {
	if reference == nil || reference.cell == nil {
		return ErrUnknownVariable
	}
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind {
		kind = ast.SetAssignment
	}
	if err := reference.cell.assignValue(value, kind); err != nil {
		return fmt.Errorf("%w: variable %s: %w", runtime.ErrDispatchReferenceWrite, reference.cell.name, err)
	}
	return nil
}

// DispatchReferenceIdentity exposes the underlying variable cell rather than
// the wrapper pointer, so repeated arguments that target one VBA variable are
// recognizable as aliases by a host Automation adapter.
func (reference *externalVariableReference) DispatchReferenceIdentity() any {
	if reference == nil || reference.cell == nil {
		return nil
	}
	if reference.cell.referenceIdentity != nil {
		return reference.cell.referenceIdentity
	}
	return reference.cell
}

type externalObjectIdentityKey struct {
	typeOf   reflect.Type
	identity string
}

// externalPointerObjectIdentityKey retains the actual Host pointer instead
// of only its numeric address. The revision registry can outlive an individual
// proxy cell; retaining the receiver prevents allocator address reuse from
// making a later, unrelated Host object inherit the old object's revision.
type externalPointerObjectIdentityKey struct {
	object runtime.Object
}

type externalPropertyReferenceKey struct {
	receiver       runtime.Object
	typeName       string
	typeIdentity   string
	member         string
	dispatch       string
	arguments      string
	indexed        bool
}

type externalPropertyArgumentIdentity struct {
	name    string
	value   any
	missing bool
}

type externalBoundPropertyArgumentIdentity struct {
	name     string
	value    string
	missing  bool
	variadic []string
}

func externalBoundPropertyArgumentsIdentity(bound *semantic.BoundExternalMember, arguments []semantic.ExternalArgument) (string, bool) {
	if bound == nil {
		return "", false
	}
	slots, err := bound.BindArguments(arguments)
	if err != nil {
		return "", false
	}
	identities := make([]externalBoundPropertyArgumentIdentity, 0, len(slots))
	for _, slot := range slots {
		if slot.Parameter.IsLCID || slot.Parameter.IsRetval {
			continue
		}
		identity := externalBoundPropertyArgumentIdentity{
			name: strings.ToLower(slot.Parameter.Name),
			missing: slot.Missing,
		}
		if slot.Parameter.IsParamArray {
			identity.variadic = make([]string, len(slot.Variadic))
			for i, value := range slot.Variadic {
				part, ok := externalPropertyArgumentValueIdentity(value)
				if !ok {
					return "", false
				}
				identity.variadic[i] = part
			}
		} else if !slot.Missing {
			value, ok := externalPropertyArgumentValueIdentity(slot.Value)
			if !ok {
				return "", false
			}
			identity.value = value
		}
		identities = append(identities, identity)
	}
	return fmt.Sprintf("%#v", identities), true
}

func externalPropertyArgumentValueIdentity(value any) (string, bool) {
	variant, ok := value.(runtime.Variant)
	if !ok {
		typeOf := reflect.TypeOf(value)
		if typeOf == nil {
			return "nil", true
		}
		if !typeOf.Comparable() {
			return "", false
		}
		return fmt.Sprintf("%T:%#v", value, value), true
	}
	return externalVariantArgumentIdentity(variant)
}

// externalVariantArgumentIdentity deliberately excludes Variant ownership and
// cleanup bookkeeping. Clone creates fresh cleanup state for arrays and UDTs,
// so formatting a cloned Variant would make equal index values appear distinct.
func externalVariantArgumentIdentity(value runtime.Variant) (string, bool) {
	switch value.Kind() {
	case runtime.ArrayKind:
		bounds, err := value.ArrayBounds()
		if err != nil {
			return "", false
		}
		elements, err := value.Elements()
		if err != nil {
			return "", false
		}
		parts := make([]string, len(elements))
		for i, element := range elements {
			part, ok := externalVariantArgumentIdentity(element)
			if !ok {
				return "", false
			}
			parts[i] = part
		}
		defaultValue, err := value.ArrayElementDefault()
		if err != nil {
			return "", false
		}
		defaultIdentity, ok := externalVariantArgumentIdentity(defaultValue)
		if !ok {
			return "", false
		}
		return fmt.Sprintf("array:%#v:%q:%q", bounds, parts, defaultIdentity), true
	case runtime.UserDefinedKind:
		name, err := value.UserDefinedTypeName()
		if err != nil {
			return "", false
		}
		typeIdentity, err := value.UserDefinedTypeIdentity()
		if err != nil {
			return "", false
		}
		fields, err := value.Fields()
		if err != nil {
			return "", false
		}
		identities := make(map[string]string, len(fields))
		for fieldName, fieldValue := range fields {
			identity, ok := externalVariantArgumentIdentity(fieldValue)
			if !ok {
				return "", false
			}
			identities[strings.ToLower(fieldName)] = identity
		}
		return fmt.Sprintf("udt:%q:%q:%#v", strings.ToLower(name), typeIdentity, identities), true
	case runtime.ObjectKind:
		// Object-valued indices need a host-specific identity contract. Do not
		// guess from the Go value representation.
		return "", false
	default:
		return fmt.Sprintf("variant:%d:%#v", value.Kind(), value), true
	}
}

// externalPropertyReferenceIdentity gives independently-created l-value
// proxies a shared identity when they describe the same Host receiver, member,
// and already-evaluated index arguments. Comparable receivers use their Go
// interface identity; non-comparable receivers may opt in through the explicit
// runtime.HostObjectIdentity contract.
// safeHostObjectIdentity contains panics from host identity providers. Identity
// lookup is an optimization for alias grouping; if a provider is broken, do not
// let its panic unwind the interpreter or invent an identity for that object.
func safeHostObjectIdentity(provider runtime.HostObjectIdentity) (identity string, ok bool) {
	defer func() {
		if recover() != nil {
			identity = ""
			ok = false
		}
	}()
	identity = provider.HostObjectIdentity()
	return identity, identity != ""
}

func externalPropertyReferenceIdentity(object runtime.Object, bound *semantic.BoundExternalMember, memberName string, arguments []semantic.ExternalArgument) any {
	if object == nil {
		return nil
	}
	// Interface projections are transparent views of one Host storage
	// receiver. Canonicalize them before choosing pointer/adapter identity so
	// separately-created views do not split one property into distinct cells.
	canonical, err := unwrapExternalInterfaceViews(object)
	if err != nil || canonical == nil {
		return nil
	}
	object = canonical
	receiver := any(nil)
	value := reflect.ValueOf(object)
	// A Go interface containing a comparable struct is compared by value, not
	// by object identity. Only a non-nil pointer to a non-zero-sized value gives
	// us an unambiguous native receiver identity.
	if value.Kind() == reflect.Ptr && !value.IsNil() && value.Type().Elem().Size() != 0 {
		receiver = externalPointerObjectIdentityKey{object: object}
	} else {
		// Value-backed, non-comparable, nil-pointer, and zero-sized receivers
		// must opt in with a stable identity supplied by the Host adapter.
		identified, ok := object.(runtime.HostObjectIdentity)
		if !ok {
			return nil
		}
		identity, ok := safeHostObjectIdentity(identified)
		if !ok {
			return nil
		}
		receiver = externalObjectIdentityKey{typeOf: value.Type(), identity: identity}
	}
	argumentKey := ""
	if bound != nil {
		var ok bool
		argumentKey, ok = externalBoundPropertyArgumentsIdentity(bound, arguments)
		if !ok {
			return nil
		}
	} else {
		argumentIdentity := make([]externalPropertyArgumentIdentity, len(arguments))
		for i, argument := range arguments {
			valueIdentity, ok := externalPropertyArgumentValueIdentity(argument.Value)
			if !ok {
				return nil
			}
			argumentIdentity[i] = externalPropertyArgumentIdentity{
				name: strings.ToLower(argument.Name), value: valueIdentity, missing: argument.Missing,
			}
		}
		argumentKey = fmt.Sprintf("%#v", argumentIdentity)
	}
	typeName := ""
	typeIdentity := ""
	dispatch := ""
	indexed := len(arguments) != 0
	if bound != nil {
		for _, parameter := range bound.Member.Parameters {
			if !parameter.IsLCID && !parameter.IsRetval {
				indexed = true
				break
			}
		}
		typeName = strings.ToLower(bound.TypeName)
		typeIdentity = bound.TypeIdentity.Key()
		if typeIdentity == "||" || typeIdentity == "" {
			typeIdentity = strings.ToLower(bound.LibraryIdentity) + "|" + typeName
		}
		dispatch = fmt.Sprintf("%t:%d", bound.Member.HasDISPID, bound.Member.DISPID)
	}
	return externalPropertyReferenceKey{
		receiver: receiver, typeName: typeName, typeIdentity: typeIdentity, member: strings.ToLower(memberName),
		dispatch: dispatch, arguments: argumentKey, indexed: indexed,
	}
}

func externalSlotTemporaryValues(slots []semantic.BoundExternalArgument) []runtime.Variant {
	var values []runtime.Variant
	for _, slot := range slots {
		if value, ok := slot.Value.(runtime.Variant); ok && !slot.Missing {
			values = append(values, value)
		}
		for _, raw := range slot.Variadic {
			if value, ok := raw.(runtime.Variant); ok {
				values = append(values, value)
			}
		}
	}
	return values
}

// validateExternalPropertyAssignmentValue enforces the language-level object
// requirement for Property Set at the last boundary before host dispatch.
// Nothing is valid because VBA permits "Set member = Nothing".
func (c *EvaluationContext) validateExternalPropertyAssignmentValue(bound *semantic.BoundExternalMember, slots []semantic.BoundExternalArgument) error {
	if bound == nil || bound.Member.InvokeKind != typelib.InvokePropertyPutRef {
		return nil
	}
	valueParameterName, err := externalPropertyValueParameter(bound)
	if err != nil {
		return err
	}
	for _, slot := range slots {
		if !strings.EqualFold(slot.Parameter.Name, valueParameterName) {
			continue
		}
		if slot.Missing {
			return fmt.Errorf("%w: Property Set %s.%s cannot omit its assigned object",
				ErrUnsupportedArgument, bound.TypeName, bound.Member.Name)
		}
		value, ok := slot.Value.(runtime.Variant)
		if !ok {
			return fmt.Errorf("%w: Property Set %s.%s assigned value is not a VBA Variant",
				ErrUnsupportedArgument, bound.TypeName, bound.Member.Name)
		}
		if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
			return fmt.Errorf("%w: Property Set %s.%s requires an object or Nothing, got %v",
				ErrUnsupportedArgument, bound.TypeName, bound.Member.Name, value.Kind())
		}
		if value.Kind() == runtime.NothingKind {
			return nil
		}
		declaredType := strings.TrimSpace(slot.Parameter.Type)
		if declaredType == "" || strings.EqualFold(declaredType, "Object") ||
			strings.EqualFold(declaredType, "IDispatch") || strings.EqualFold(declaredType, "IUnknown") ||
			strings.EqualFold(declaredType, "Variant") {
			return nil
		}
		identity, found, resolveErr := c.externalPropertyInterfaceIdentity(bound, slot.Parameter)
		if resolveErr != nil {
			return resolveErr
		}
		if !found {
			// Intrinsic, provider-specific, and unresolved aliases are left to
			// the adapter; only a registered interface declaration is enforceable
			// by the portable interpreter.
			return nil
		}
		if _, err := c.QueryExternalInterfaceByIdentity(value, identity); err != nil {
			return fmt.Errorf("%w: Property Set %s.%s requires interface %s: %v",
				ErrInvalidInterfaceImplementation, bound.TypeName, bound.Member.Name, declaredType, err)
		}
		return nil
	}
	return fmt.Errorf("%w: Property Set %s.%s has no bound assigned-object slot",
		ErrUnsupportedArgument, bound.TypeName, bound.Member.Name)
}

// externalPropertyInterfaceIdentity resolves a setter's declared object type,
// following Type Library aliases until the canonical interface declaration.
func (c *EvaluationContext) externalPropertyInterfaceIdentity(
	bound *semantic.BoundExternalMember, parameter typelib.Parameter,
) (string, bool, error) {
	if c == nil || bound == nil || strings.TrimSpace(parameter.Type) == "" {
		return "", false, nil
	}
	library := parameter.TypeLibrary
	if library == nil && strings.TrimSpace(bound.TypeIdentity.Library.GUID) != "" {
		identity := bound.TypeIdentity.Library
		library = &identity
	}
	if library == nil {
		return "", false, nil
	}

	// All imported Type Library declarations live in the reference index.
	// The definitions index contains only declarations promoted to runtime
	// object types, so aliases must be resolved from the reference index too.
	name := strings.TrimSpace(parameter.Type)
	seen := make(map[string]struct{})
	for {
		nameKey := strings.ToLower(strings.TrimSpace(name))
		cycleKey := library.Key() + "|" + nameKey
		if _, exists := seen[cycleKey]; exists {
			return "", false, fmt.Errorf("%w: cyclic setter type alias %q",
				ErrInvalidInterfaceImplementation, name)
		}
		seen[cycleKey] = struct{}{}

		// The registration-time index narrows lookup to one library/name pair.
		// Merge the reference and promoted-definition indexes by canonical key:
		// an Interface may appear in both, but it must count as one declaration.
		nameIndex, indexedLibrary := c.externalTypeNamesByLibrary[library.Key()]
		candidateKeys := nameIndex[nameKey]
		definitions := make(map[string]typelib.Type, len(candidateKeys))
		for _, candidateKey := range candidateKeys {
			if definition, ok := c.externalTypeReferencesByIdentity[candidateKey]; ok {
				definitions[candidateKey] = definition
			}
			if definition, ok := c.externalTypeDefinitionsByIdentity[candidateKey]; ok {
				definitions[candidateKey] = definition
			}
		}
		// Compatibility for hand-built EvaluationContexts used by embedders
		// and focused tests: normal registration always creates the index.
		if !indexedLibrary {
			for candidateKey, candidate := range c.externalTypeReferencesByIdentity {
				if strings.HasPrefix(candidateKey, library.Key()+"|") &&
					strings.EqualFold(strings.TrimSpace(candidate.Name), name) {
					definitions[candidateKey] = candidate
				}
			}
			for candidateKey, candidate := range c.externalTypeDefinitionsByIdentity {
				if strings.HasPrefix(candidateKey, library.Key()+"|") &&
					strings.EqualFold(strings.TrimSpace(candidate.Name), name) {
					definitions[candidateKey] = candidate
				}
			}
		}
		if len(definitions) == 0 {
			return "", false, nil
		}
		if len(definitions) > 1 {
			return "", false, fmt.Errorf("%w: setter type %q is ambiguous in library %q",
				ErrInvalidInterfaceImplementation, name, library.Key())
		}
		var matchKey string
		var definition typelib.Type
		for candidateKey, candidate := range definitions {
			matchKey, definition = candidateKey, candidate
		}
		switch definition.Kind {
		case typelib.KindInterface, typelib.KindDispatch:
			return matchKey, true, nil
		case typelib.KindAlias:
			name = strings.TrimSpace(definition.BaseType)
			if name == "" {
				return "", false, fmt.Errorf("%w: setter alias %q has no target type",
					ErrInvalidInterfaceImplementation, definition.Name)
			}
			if definition.BaseTypeLibrary != nil {
				library = definition.BaseTypeLibrary
			}
		default:
			return "", false, nil
		}
	}
}

func (c *EvaluationContext) invokeBoundExternalSlots(object runtime.Object, bound *semantic.BoundExternalMember, slots []semantic.BoundExternalArgument) (runtime.Variant, bool, error) {
	invoker, ok := object.(runtime.DispatchMemberInvoker)
	if !ok {
		return runtime.Variant{}, true, fmt.Errorf("%w: registered external member %s.%s requires DispatchMemberInvoker", ErrUnsupportedMember, bound.TypeName, bound.Member.Name)
	}
	temporaryArguments := make([]runtime.Variant, 0, len(slots)*2)
	for _, slot := range slots {
		if !slot.Missing {
			if value, ok := slot.Value.(runtime.Variant); ok {
				temporaryArguments = append(temporaryArguments, value)
			}
		}
		for _, raw := range slot.Variadic {
			if value, ok := raw.(runtime.Variant); ok {
				temporaryArguments = append(temporaryArguments, value)
			}
		}
	}
	value, err := c.invokeHostMemberCall(temporaryArguments, func() (runtime.Variant, error) {
		if validationErr := c.validateExternalPropertyAssignmentValue(bound, slots); validationErr != nil {
			return runtime.Variant{}, validationErr
		}
		request, buildErr := BuildExternalDispatchRequest(bound, slots)
		if buildErr != nil {
			return runtime.Variant{}, buildErr
		}
		result, invokeErr := invokeExternalDispatchSafely(invoker, request)
		if invokeErr == nil && (request.InvokeKind == runtime.DispatchInvokeMethod || request.InvokeKind == runtime.DispatchInvokePropertyGet) {
			result, invokeErr = c.projectExternalDispatchResult(result, bound)
		}
		if errors.Is(invokeErr, ErrExternalDispatchPanic) {
			if request.HasDISPID {
				invokeErr = fmt.Errorf("external dispatch %s.%s (DISPID %d, %s): %w", request.TypeName, request.MemberName, request.DISPID, request.InvokeKind, invokeErr)
			} else {
				invokeErr = fmt.Errorf("external dispatch %s.%s (%s): %w", request.TypeName, request.MemberName, request.InvokeKind, invokeErr)
			}
		}
		return result, invokeErr
	})
	return value, true, err
}

// projectExternalDispatchResult applies the declared Type Library interface
// to an object-valued Automation result. The host remains responsible for
// returning an object that actually implements the interface; QueryExternalInterface
// verifies that capability before exposing the typed VBA reference.
func (c *EvaluationContext) projectExternalDispatchResult(value runtime.Variant, bound *semantic.BoundExternalMember) (runtime.Variant, error) {
	if c == nil || bound == nil || value.Kind() != runtime.ObjectKind {
		return value, nil
	}
	returnType := strings.TrimSpace(bound.Member.ReturnType)
	if returnType == "" {
		return value, nil
	}
	// Object and Variant declare no interface contract at all, so there is
	// nothing to project regardless of which library owns the member.
	switch normalizeIdentifier(returnType) {
	case "object", "variant":
		return value, nil
	}

	// A return type without an explicit library is declared in the library
	// that owns the member. Resolve it through the canonical identity index;
	// the legacy name index is only a compatibility fallback for hand-built
	// bindings that do not carry a declaring TypeIdentity.
	libraryIdentity := bound.Member.ReturnTypeLibrary
	if libraryIdentity == nil && strings.TrimSpace(bound.TypeIdentity.Library.GUID) != "" {
		identity := bound.TypeIdentity.Library
		libraryIdentity = &identity
	}
	var definition typelib.Type
	var identityKey string
	if libraryIdentity != nil {
		prefix := libraryIdentity.Key() + "|"
		for candidateKey, candidate := range c.externalTypeDefinitionsByIdentity {
			if !strings.HasPrefix(candidateKey, prefix) ||
				!strings.EqualFold(strings.TrimSpace(candidate.Name), returnType) ||
				(candidate.Kind != typelib.KindInterface && candidate.Kind != typelib.KindDispatch) {
				continue
			}
			if identityKey != "" && identityKey != candidateKey {
				return value, fmt.Errorf("%w: declared return type %q is ambiguous in library %q",
					ErrInvalidInterfaceImplementation, returnType, libraryIdentity.Key())
			}
			definition = candidate
			identityKey = candidateKey
		}
		if identityKey == "" {
			return value, fmt.Errorf("%w: declared return interface %q was not registered from library %q",
				ErrInvalidInterfaceImplementation, returnType, libraryIdentity.Key())
		}
	} else {
		key := normalizeIdentifier(returnType)
		var exists bool
		definition, exists = c.externalTypeDefinitions[key]
		if !exists || (definition.Kind != typelib.KindInterface && definition.Kind != typelib.KindDispatch) {
			return value, nil
		}
	}

	object, err := value.Object()
	if err != nil {
		return runtime.Variant{}, err
	}
	if libraryIdentity != nil && libraryIdentity.Key() != bound.TypeIdentity.Library.Key() {
		// Cross-library projection must be confirmed by the host for this
		// particular interface. Prefer exact identity membership because
		// name-only providers cannot distinguish same-named interfaces.
		if provider, ok := object.(ExternalInterfaceIdentityMembershipProvider); ok {
			if !provider.ImplementsVBAInterfaceIdentity(identityKey) {
				return value, fmt.Errorf("%w: host object %T does not implement returned interface identity %q",
					ErrInvalidInterfaceImplementation, object, identityKey)
				}
		} else if provider, ok := object.(ExternalInterfaceTypeIdentityProvider); ok {
			if actual := strings.TrimSpace(provider.VBAInterfaceTypeIdentity(definition.Name)); actual != identityKey {
				return value, fmt.Errorf("%w: host object %T reports interface identity %q for %s, want %q",
					ErrInvalidInterfaceImplementation, object, actual, definition.Name, identityKey)
			}
		} else {
			return value, fmt.Errorf("%w: host object %T does not expose the identity of returned interface %s",
				ErrInvalidInterfaceImplementation, object, definition.Name)
		}
	}
	if identityKey != "" {
		return c.QueryExternalInterfaceByIdentity(value, identityKey)
	}
	return c.QueryExternalInterface(value, definition.Name)
}

// ErrExternalDispatchPanic identifies a panic raised by a host-provided
// external member invoker. Error-valued panic payloads remain discoverable
// through errors.Is/errors.As.
var ErrExternalDispatchPanic = errors.New("external dispatch: host invoker panicked")

func invokeExternalDispatchSafely(invoker runtime.DispatchMemberInvoker, request runtime.DispatchRequest) (value runtime.Variant, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			value = runtime.Variant{}
			if panicErr, ok := recovered.(error); ok {
				err = fmt.Errorf("%w: %w", ErrExternalDispatchPanic, panicErr)
				return
			}
			err = fmt.Errorf("%w: %v", ErrExternalDispatchPanic, recovered)
		}
	}()
	return invoker.InvokeDispatch(request)
}

func (c *EvaluationContext) invokeBoundExternalMember(object runtime.Object, bound *semantic.BoundExternalMember, supplied []semantic.ExternalArgument) (runtime.Variant, bool, error) {
	// Indexed external Property Get l-values retain their evaluated index
	// arguments between reads and writes. Clone those values for this dispatch
	// so invocation cleanup cannot consume the property's persistent snapshot.
	ownedSupplied := append([]semantic.ExternalArgument(nil), supplied...)
	var temporaryValues []runtime.Variant
	for i := range ownedSupplied {
		value, ok := ownedSupplied[i].Value.(runtime.Variant)
		if !ok {
			continue
		}
		clone, cloneErr := runtime.CloneOwnedObjectReferences(value)
		if cloneErr != nil {
			return runtime.Variant{}, true, errors.Join(
				fmt.Errorf("retain external argument %d: %w", i+1, cloneErr),
				c.closeTemporaryVariants(temporaryValues),
			)
		}
		ownedSupplied[i].Value = clone
		temporaryValues = append(temporaryValues, clone)
	}
	slots, err := bound.BindArguments(ownedSupplied)
	if err != nil {
		return runtime.Variant{}, true, errors.Join(err, c.closeTemporaryVariants(temporaryValues))
	}
	// BindArguments carries the cloned Variant values into the slots; the
	// dispatch boundary now owns and closes those values.
	return c.invokeBoundExternalSlots(object, bound, slots)
}


type externalPropertyReadSnapshot struct {
	mu               sync.Mutex
	value            runtime.Variant
	cached           bool
	revision         uint64
	generation       uint64
	ownerEnvironment *Environment
}

type externalPropertyReadSnapshotGroup struct {
	mu        sync.Mutex
	owner     *EvaluationContext
	snapshots map[*externalPropertyReadSnapshot]struct{}
	ordered   []*externalPropertyReadSnapshot
}

func (g *externalPropertyReadSnapshotGroup) add(snapshot *externalPropertyReadSnapshot) {
	if g == nil || snapshot == nil {
		return
	}
	g.mu.Lock()
	if g.snapshots == nil {
		g.snapshots = make(map[*externalPropertyReadSnapshot]struct{})
	}
	if _, exists := g.snapshots[snapshot]; !exists {
		g.snapshots[snapshot] = struct{}{}
		g.ordered = append(g.ordered, snapshot)
	}
	g.mu.Unlock()
}

// publish propagates a committed value to every captured occurrence. Owned
// object graphs receive a distinct Environment-owned clone per snapshot;
// readers clone again when borrowing a value from the persistent snapshot.
func (g *externalPropertyReadSnapshotGroup) publish(value runtime.Variant, revision uint64, shared *atomic.Uint64) error {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	snapshots := append([]*externalPropertyReadSnapshot(nil), g.ordered...)
	g.mu.Unlock()
	var result error
	for _, snapshot := range snapshots {
		retained := value
		if runtime.HasOwnedObjectReferences(value) {
			if g.owner == nil {
				result = errors.Join(result, errors.New("cannot retain owned proxy snapshot without an EvaluationContext"))
				continue
			}
			clones, err := g.owner.retainLValueVariantSnapshotsForEnvironment(snapshot.ownerEnvironment, []runtime.Variant{value})
			if err != nil {
				result = errors.Join(result, err)
				continue
			}
			retained = clones[0]
		}
		snapshot.replace(retained, revision, shared)
	}
	return result
}

// rebase keeps each occurrence's last-known value after a rejected write.
func (g *externalPropertyReadSnapshotGroup) rebase(revision uint64, shared *atomic.Uint64) {
	if g == nil {
		return
	}
	g.mu.Lock()
	snapshots := append([]*externalPropertyReadSnapshot(nil), g.ordered...)
	g.mu.Unlock()
	for _, snapshot := range snapshots {
		snapshot.rebase(revision, shared)
	}
}

func (s *externalPropertyReadSnapshot) load(revision uint64) (runtime.Variant, bool, uint64) {
	if s == nil {
		return runtime.Variant{}, false, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cached || s.revision != revision {
		return runtime.Variant{}, false, s.generation
	}
	return s.value.Clone(), true, s.generation
}

// store takes ownership of value when it contains owned object references.
// Callers must first retain such values with retainLValueVariantSnapshots.
func (s *externalPropertyReadSnapshot) store(value runtime.Variant, revision, generation uint64, shared *atomic.Uint64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation || (shared != nil && shared.Load() != revision) {
		return
	}
	if runtime.HasOwnedObjectReferences(value) {
		s.value = value
	} else {
		s.value = value.Clone()
	}
	s.revision, s.cached = revision, true
}

func (s *externalPropertyReadSnapshot) replace(value runtime.Variant, revision uint64, shared *atomic.Uint64) {
	if s == nil || (shared != nil && shared.Load() != revision) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	if runtime.HasOwnedObjectReferences(value) {
		s.value = value
	} else {
		s.value = value.Clone()
	}
	s.revision, s.cached = revision, true
}

func (s *externalPropertyReadSnapshot) rebase(revision uint64, shared *atomic.Uint64) {
	if s == nil || (shared != nil && shared.Load() != revision) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached {
		s.revision = revision
	}
}

func (s *externalPropertyReadSnapshot) invalidate() (runtime.Variant, bool, uint64) {
	if s == nil {
		return runtime.Variant{}, false, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, hadPrevious := s.value, s.cached
	if !runtime.HasOwnedObjectReferences(previous) {
		previous = previous.Clone()
	}
	s.generation++
	s.value, s.cached = runtime.Variant{}, false
	return previous, hadPrevious, s.generation
}

func (s *externalPropertyReadSnapshot) restoreAfterRejectedWrite(previous runtime.Variant, hadPrevious bool, generation, revision uint64, shared *atomic.Uint64) {
	if s == nil || !hadPrevious {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation || s.cached || (shared != nil && shared.Load() != revision) {
		return
	}
	if runtime.HasOwnedObjectReferences(previous) {
		s.value = previous
	} else {
		s.value = previous.Clone()
	}
	s.revision, s.cached = revision, true
}

// retainProxyReadSnapshotValue creates a persistent Environment-owned copy for
// the cache. Scalars and borrowed graphs need no separate ownership record.
func (c *EvaluationContext) retainProxyReadSnapshotValue(owner *Environment, value runtime.Variant) (runtime.Variant, error) {
	if !runtime.HasOwnedObjectReferences(value) {
		return value.Clone(), nil
	}
	clones, err := c.retainLValueVariantSnapshotsForEnvironment(owner, []runtime.Variant{value})
	if err != nil {
		return runtime.Variant{}, err
	}
	return clones[0], nil
}

// cloneProxyReadSnapshotValue returns a fresh owned graph to the caller. The
// snapshot itself remains owned by the Environment until deterministic teardown.
func (c *EvaluationContext) cloneProxyReadSnapshotValue(value runtime.Variant) (runtime.Variant, error) {
	if !runtime.HasOwnedObjectReferences(value) {
		return value, nil
	}
	return c.cloneOwnedObjectReferences(value)
}

func (c *EvaluationContext) registeredExternalPropertyCell(
	object runtime.Object, memberName string, arguments []*ast.Argument, caches ...*lvalueResolutionCache,
) (*variable, bool, error) {
	getBound := c.registeredExternalMember(object, memberName, typelib.InvokePropertyGet)
	if getBound == nil {
		return nil, false, nil
	}
	putBound := c.registeredExternalMember(object, memberName, typelib.InvokePropertyPut)
	putRefBound := c.registeredExternalMember(object, memberName, typelib.InvokePropertyPutRef)
	if putBound == nil && putRefBound == nil {
		return nil, false, nil
	}
	if arguments != nil {
		if err := validateHostCallArgumentShape(arguments); err != nil {
			return nil, true, err
		}
	}

	// Resolve indexed arguments once when the l-value is created. A ByRef
	// property proxy must keep referring to the same indexed location for its
	// entire lifetime; re-evaluating expressions during each read/write can
	// redirect the proxy when an index expression has side effects.
	supplied, err := c.evaluateExternalArguments(arguments, getBound)
	if err != nil {
		return nil, true, err
	}
	// Derive the shared storage key before retaining index object references.
	// Retention creates a private owned clone for each proxy; keying on those
	// clones would give repeated captures of the same source location different
	// identities and cause redundant Property Get calls during ByRef forwarding.
	referenceIdentity := externalPropertyReferenceIdentity(object, getBound, memberName, supplied)
	var traversalCache *lvalueResolutionCache
	if len(caches) > 0 {
		traversalCache = caches[0]
	}
	if traversalCache != nil && traversalCache.active && isComparableStorageIdentity(referenceIdentity) {
		if cached := traversalCache.proxies[referenceIdentity]; cached != nil {
			return cached, true, nil
		}
	}
	sharedRevision := c.sharedProxyRevision(referenceIdentity)
	snapshotOwner := c.Variables
	// Keep one read snapshot per captured ByRef occurrence. Two explicit
	// source occurrences that address the same Host property each perform
	// their own initial Get; forwarding either captured reference through
	// nested procedures reuses that occurrence's cell and snapshot. The shared
	// revision still invalidates sibling snapshots after writes.
	snapshot := &externalPropertyReadSnapshot{}
	snapshotGroup := c.registerProxyReadSnapshot(referenceIdentity, snapshot)
	// The property proxy outlives the dispatch that created it. Retain a
	// private object-reference snapshot of every evaluated index argument and
	// keep it attached to the EvaluationContext until deterministic teardown.
	valueIndices := make([]int, 0, len(supplied))
	indexValues := make([]runtime.Variant, 0, len(supplied))
	for i, argument := range supplied {
		if argument.Missing {
			continue
		}
		if value, ok := argument.Value.(runtime.Variant); ok {
			valueIndices = append(valueIndices, i)
			indexValues = append(indexValues, value)
		}
	}
	ownedIndices, err := c.retainLValueVariantSnapshots(indexValues)
	if err != nil {
		return nil, true, err
	}
	for i, index := range valueIndices {
		supplied[index].Value = ownedIndices[i]
	}
	// A ByRef indexed property is one captured storage location. Its Get
	// supplies the initial value once; subsequent reads in the callee must see
	// that snapshot rather than repeatedly invoking external code. Owned
	// Automation graphs are retained by the capture Environment and cloned
	// for each read so every consumer keeps an independent ownership lease.
	if snapshot == nil { snapshot = &externalPropertyReadSnapshot{} }
	read := func() (runtime.Variant, error) {
		revision := uint64(0)
		if sharedRevision != nil { revision = sharedRevision.Load() }
		cachedValue, cached, generation := snapshot.load(revision)
		if cached {
			return c.cloneProxyReadSnapshotValue(cachedValue)
		}
		value, _, err := c.invokeBoundExternalMember(object, getBound, supplied)
		if err == nil {
			retained, retainErr := c.retainProxyReadSnapshotValue(snapshotOwner, value)
			if retainErr != nil {
				return runtime.Variant{}, errors.Join(retainErr, c.closeTemporaryVariants([]runtime.Variant{value}))
			}
			snapshot.store(retained, revision, generation, sharedRevision)
		}
		return value, err
	}
	write := func(value runtime.Variant, kind ast.AssignmentKind) error {
		previous, hadPrevious, generation := snapshot.invalidate()
		writeRevision := uint64(0)
		if sharedRevision != nil { writeRevision = sharedRevision.Load() }
		cacheSuccessfulWrite := func() error {
			// Cache against the post-dispatch revision: setter dispatch may
			// advance the shared counter while committing the Host write.
			committedRevision := writeRevision
			if sharedRevision != nil {
				committedRevision = sharedRevision.Load()
			}
			if snapshotGroup != nil {
				return snapshotGroup.publish(value, committedRevision, sharedRevision)
			}
			retained, retainErr := c.retainProxyReadSnapshotValue(snapshotOwner, value)
			if retainErr != nil {
				return retainErr
			}
			snapshot.store(retained, committedRevision, generation, sharedRevision)
			return nil
		}
		restoreRejectedWrite := func(err error) {
			if err != nil && !errors.Is(err, errAssignmentCommitted) {
				snapshot.restoreAfterRejectedWrite(previous, hadPrevious, generation, writeRevision, sharedRevision)
				if snapshotGroup != nil {
					revision := writeRevision
					if sharedRevision != nil {
						revision = sharedRevision.Load()
					}
					snapshotGroup.rebase(revision, sharedRevision)
				}
			}
		}
		if arguments == nil {
			handled, err := c.assignRegisteredExternalMember(object, memberName, value, kind)
			if !handled && err == nil { return fmt.Errorf("%w: external property %s has no matching setter", ErrUnsupportedMember, memberName) }
			if handled && (err == nil || errors.Is(err, errAssignmentCommitted)) {
				if cacheErr := cacheSuccessfulWrite(); cacheErr != nil {
					if err == nil { err = markAssignmentCommitted(cacheErr) } else { err = errors.Join(err, cacheErr) }
				}
			} else { restoreRejectedWrite(err) }
			return err
		}
		expected := typelib.InvokePropertyPut
		bound := putBound
		if kind == ast.SetAssignment { expected, bound = typelib.InvokePropertyPutRef, putRefBound }
		if bound == nil {
			err := fmt.Errorf("%w: external indexed property %s has no %s accessor", ErrUnsupportedMember, memberName, expected)
			restoreRejectedWrite(err)
			return err
		}
		if _, err := externalPropertyValueParameter(bound); err != nil { restoreRejectedWrite(err); return err }
		indexArguments, err := externalPropertySetterIndexArguments(getBound, bound, supplied)
		if err != nil { restoreRejectedWrite(err); return err }
		setterArguments := append(indexArguments, semantic.ExternalArgument{Value: value.Clone()})
		_, handled, err := c.invokeBoundExternalMember(object, bound, setterArguments)
		if !handled && err == nil { err = fmt.Errorf("%w: external indexed property %s has no matching setter", ErrUnsupportedMember, memberName) }
		if handled && (err == nil || errors.Is(err, errAssignmentCommitted)) {
			if cacheErr := cacheSuccessfulWrite(); cacheErr != nil {
				if err == nil {
					err = markAssignmentCommitted(cacheErr)
				} else {
					err = errors.Join(err, cacheErr)
				}
			}
		} else {
			restoreRejectedWrite(err)
		}
		return err
	}
	cell := c.attachProxyRevision(&variable{name: memberName, readValue: read, writeValue: write, referenceIdentity: referenceIdentity})
	cell = bindHostMemberLocationRevision(object, memberName, externalRevisionArguments(supplied), cell)
	if traversalCache != nil && traversalCache.active && isComparableStorageIdentity(referenceIdentity) {
		if traversalCache.proxies == nil {
			traversalCache.proxies = make(map[any]*variable)
		}
		traversalCache.proxies[referenceIdentity] = cell
	}
	return cell, true, nil
}

func (c *EvaluationContext) readRegisteredExternalMember(object runtime.Object, memberName string) (runtime.Variant, bool, error) {
	bound := c.registeredExternalMember(object, memberName, typelib.InvokePropertyGet)
	if bound == nil {
		return runtime.Variant{}, false, nil
	}
	return c.invokeBoundExternalMember(object, bound, nil)
}

func externalPropertySetterIndexArguments(
	getBound, setterBound *semantic.BoundExternalMember,
	supplied []semantic.ExternalArgument,
) ([]semantic.ExternalArgument, error) {
	if getBound == nil || setterBound == nil {
		return nil, fmt.Errorf("%w: property accessor signature is unavailable", ErrUnsupportedArgument)
	}
	if getBound.Member.Kind != typelib.MemberProperty ||
		getBound.Member.InvokeKind != typelib.InvokePropertyGet {
		return nil, fmt.Errorf("%w: getter descriptor %s.%s is not a Property Get accessor",
			ErrUnsupportedArgument, getBound.TypeName, getBound.Member.Name)
	}
	if setterBound.Member.Kind != typelib.MemberProperty ||
		(setterBound.Member.InvokeKind != typelib.InvokePropertyPut &&
			setterBound.Member.InvokeKind != typelib.InvokePropertyPutRef) {
		return nil, fmt.Errorf("%w: setter descriptor %s.%s is not a Property Let/Set accessor",
			ErrUnsupportedArgument, setterBound.TypeName, setterBound.Member.Name)
	}
	if getBound.Member.HasDISPID && setterBound.Member.HasDISPID &&
		getBound.Member.DISPID != setterBound.Member.DISPID {
		return nil, fmt.Errorf("%w: Property Get %s.%s DISPID %d does not match setter %s.%s DISPID %d",
			ErrUnsupportedArgument, getBound.TypeName, getBound.Member.Name, getBound.Member.DISPID,
			setterBound.TypeName, setterBound.Member.Name, setterBound.Member.DISPID)
	}
	getSlots, err := getBound.BindArguments(supplied)
	if err != nil {
		return nil, err
	}
	getIndices := make([]semantic.BoundExternalArgument, 0, len(getSlots))
	for _, slot := range getSlots {
		if slot.Parameter.IsLCID || slot.Parameter.IsRetval {
			continue
		}
		getIndices = append(getIndices, slot)
	}
	setterParameters := make([]typelib.Parameter, 0, len(setterBound.Member.Parameters))
	for _, parameter := range setterBound.Member.Parameters {
		if parameter.IsLCID || parameter.IsRetval {
			continue
		}
		setterParameters = append(setterParameters, parameter)
	}
	if len(setterParameters) == 0 {
		return nil, fmt.Errorf("%w: property setter %s.%s has no value parameter", ErrUnsupportedArgument, setterBound.TypeName, setterBound.Member.Name)
	}
	setterIndices := setterParameters[:len(setterParameters)-1]
	if len(getIndices) != len(setterIndices) {
		return nil, fmt.Errorf("%w: Property Get %s.%s exposes %d index parameters but setter exposes %d",
			ErrUnsupportedArgument, getBound.TypeName, getBound.Member.Name, len(getIndices), len(setterIndices))
	}
	result := make([]semantic.ExternalArgument, 0, len(supplied)+1)
	for i, source := range getIndices {
		target := setterIndices[i]
		if source.Parameter.IsParamArray != target.IsParamArray {
			return nil, fmt.Errorf("%w: property accessor index parameter %d has incompatible ParamArray shape", ErrUnsupportedArgument, i+1)
		}
		if source.Missing && !target.Optional {
			return nil, fmt.Errorf("%w: setter index parameter %q is required but the getter index was omitted", ErrUnsupportedArgument, target.Name)
		}
		if source.Missing && (source.Parameter.HasDefault != target.HasDefault ||
			(source.Parameter.HasDefault && !reflect.DeepEqual(source.Parameter.Default, target.Default))) {
			return nil, fmt.Errorf("%w: omitted property index parameter %d has incompatible getter/setter defaults",
				ErrUnsupportedArgument, i+1)
		}
		if source.Parameter.IsParamArray {
			for _, value := range source.Variadic {
				result = append(result, semantic.ExternalArgument{Value: value})
			}
			continue
		}
		result = append(result, semantic.ExternalArgument{Value: source.Value, Missing: source.Missing})
	}
	return result, nil
}

func externalPropertyValueParameter(bound *semantic.BoundExternalMember) (string, error) {
	if bound == nil {
		return "", fmt.Errorf("%w: property setter signature is unavailable", ErrUnsupportedArgument)
	}
	if bound.Member.Kind != typelib.MemberProperty ||
		(bound.Member.InvokeKind != typelib.InvokePropertyPut &&
			bound.Member.InvokeKind != typelib.InvokePropertyPutRef) {
		return "", fmt.Errorf("%w: %s.%s is not a Property Let/Set accessor",
			ErrUnsupportedArgument, bound.TypeName, bound.Member.Name)
	}
	for i := len(bound.Member.Parameters) - 1; i >= 0; i-- {
		parameter := bound.Member.Parameters[i]
		if parameter.IsLCID || parameter.IsRetval {
			continue
		}
		if parameter.IsParamArray {
			return "", fmt.Errorf("%w: Property Put/PutRef %s.%s cannot use its final ParamArray parameter %s as the assigned value slot", ErrUnsupportedArgument, bound.TypeName, bound.Member.Name, parameter.Name)
		}
		if parameter.Optional || parameter.HasDefault {
			return "", fmt.Errorf("%w: Property Put/PutRef %s.%s assigned value parameter %s cannot be Optional or have a default", ErrUnsupportedArgument, bound.TypeName, bound.Member.Name, parameter.Name)
		}
		if parameter.ByReference || parameter.Direction == typelib.DirectionOut ||
			parameter.Direction == typelib.DirectionInOut {
			return "", fmt.Errorf("%w: Property Put/PutRef %s.%s assigned value parameter %s must be an input value, not ByRef or output", ErrUnsupportedArgument, bound.TypeName, bound.Member.Name, parameter.Name)
		}
		return parameter.Name, nil
	}
	return "", fmt.Errorf("%w: Property Put/PutRef %s.%s has no value parameter",
		ErrUnsupportedArgument, bound.TypeName, bound.Member.Name)
}

func (c *EvaluationContext) tryAssignRegisteredExternalExpression(
	target ast.Expression, valueExpression ast.Expression, kind ast.AssignmentKind,
) (bool, error) {
	call, ok := target.(*ast.CallExpression)
	if !ok || call == nil || valueExpression == nil { return false, nil }
	var receiverExpression ast.Expression
	var memberName string
	isDefault := false
	switch callee := call.Callee.(type) {
	case *ast.MemberExpression:
		if callee == nil { return false, nil }
		receiverExpression, memberName = callee.Receiver, callee.Name
	case *ast.IdentifierExpression:
		if callee == nil { return false, nil }
		receiverExpression, isDefault = callee, true
	default:
		return false, nil
	}
	// The receiver may itself be an external property expression (for
	// example, application.Document.Item(1)). Evaluate it exactly once so
	// chained Automation objects participate in the same setter dispatch path.
	receiver, err := c.Evaluate(receiverExpression)
	if err != nil {
		return false, err
	}
	if receiver.Kind() != runtime.ObjectKind {
		return false, nil
	}
	object, err := receiver.Object()
	if err != nil {
		return false, err
	}
	invokeKind := typelib.InvokePropertyPut
	if kind == ast.SetAssignment { invokeKind = typelib.InvokePropertyPutRef }
	var bound *semantic.BoundExternalMember
	if isDefault {
		bound = c.registeredExternalDefaultMember(object, invokeKind)
	} else {
		bound = c.registeredExternalMember(object, memberName, invokeKind)
	}
	if bound == nil { return false, nil }
	handled, err := c.assignRegisteredExternalExpression(object, bound, call.Arguments, valueExpression)
	return handled, err
}

func (c *EvaluationContext) assignRegisteredExternalExpression(
	object runtime.Object, bound *semantic.BoundExternalMember, arguments []*ast.Argument,
	valueExpression ast.Expression,
) (bool, error) {
	valueParameter, err := externalPropertyValueParameter(bound)
	if err != nil { return true, err }
	// Validate the complete signature before evaluating either index expressions
	// or the RHS. The placeholder is replaced only after source-order indices run.
	slots, err := c.evaluateExternalArgumentSlotsWithTrailing(arguments, bound, []semantic.ExternalArgument{{
		Name: valueParameter, Value: runtime.Empty(),
	}})
	if err != nil { return true, err }
	value, err := c.Evaluate(valueExpression)
	if err != nil {
		return true, errors.Join(err, c.closeTemporaryVariants(externalSlotTemporaryValues(slots)))
	}
	for i := range slots {
		if strings.EqualFold(slots[i].Parameter.Name, valueParameter) {
			ownedValue, retainErr := runtime.CloneOwnedObjectReferences(value)
			if retainErr != nil {
				return true, errors.Join(
					fmt.Errorf("retain external setter value: %w", retainErr),
					c.closeTemporaryVariants(externalSlotTemporaryValues(slots)),
				)
			}
			sourceCloseErr := c.closeTemporaryVariants([]runtime.Variant{value})
			if sourceCloseErr != nil {
				return true, errors.Join(
					sourceCloseErr,
					c.closeTemporaryVariants([]runtime.Variant{ownedValue}),
					c.closeTemporaryVariants(externalSlotTemporaryValues(slots)),
				)
			}
			slots[i].Value = ownedValue
			slots[i].Missing = false
			_, handled, dispatchErr := c.invokeBoundExternalSlots(object, bound, slots)
			return handled, dispatchErr
		}
	}
	return true, errors.Join(
		fmt.Errorf("%w: setter value parameter %q has no bound slot", ErrUnsupportedArgument, valueParameter),
		c.closeTemporaryVariants(externalSlotTemporaryValues(slots)),
	)
}

func (c *EvaluationContext) assignRegisteredExternalSlots(
	object runtime.Object, bound *semantic.BoundExternalMember, arguments []*ast.Argument,
	value runtime.Variant,
) (bool, error) {
	valueParameter, err := externalPropertyValueParameter(bound)
	if err != nil {
		return true, err
	}
	// writeValue may pass a borrowed Environment value. Give the trailing
	// setter slot an independent owner before the binding helper snapshots it.
	ownedValue, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil {
		return true, fmt.Errorf("retain external setter value: %w", err)
	}
	// The trailing-argument binder takes ownership of this independent clone
	// and releases it on both binding failure and successful slot creation.
	slots, err := c.evaluateExternalArgumentSlotsWithTrailing(arguments, bound, []semantic.ExternalArgument{{
		Name: valueParameter, Value: ownedValue,
	}})
	if err != nil {
		return true, err
	}
	_, handled, err := c.invokeBoundExternalSlots(object, bound, slots)
	return handled, err
}

func (c *EvaluationContext) assignRegisteredExternalMember(
	object runtime.Object, memberName string, value runtime.Variant, kind ast.AssignmentKind,
) (bool, error) {
	expected := typelib.InvokePropertyPut
	if kind == ast.SetAssignment { expected = typelib.InvokePropertyPutRef }
	bound := c.registeredExternalMember(object, memberName, expected)
	if bound == nil { return false, nil }
	if bound.Member.InvokeKind != expected {
		return true, fmt.Errorf("%w: %s.%s is %s, assignment requires %s", ErrUnsupportedMember, bound.TypeName, bound.Member.Name, bound.Member.InvokeKind, expected)
	}
	return c.assignRegisteredExternalSlots(object, bound, nil, value)
}

func (c *EvaluationContext) assignRegisteredExternalIndexedMember(
	object runtime.Object, memberName string, arguments []*ast.Argument,
	value runtime.Variant, kind ast.AssignmentKind,
) (error, bool) {
	expected := typelib.InvokePropertyPut
	if kind == ast.SetAssignment {
		expected = typelib.InvokePropertyPutRef
	}
	bound := c.registeredExternalMember(object, memberName, expected)
	if bound == nil {
		return nil, false
	}
	if err := validateHostCallArgumentShape(arguments); err != nil {
		return err, true
	}
	handled, err := c.assignRegisteredExternalSlots(object, bound, arguments, value)
	return err, handled
}

// RegisterExternalTypeLibrary binds every callable member in a type library
// to every EvaluationContext reachable through this project's reference graph.
// Validation and collision checks complete for the whole graph before any
// context is mutated. Registration is only allowed before execution freezes
// the graph. Existing single-member registration remains available.
func (c *EvaluationContext) RegisterExternalTypeLibrary(library *typelib.Library) error {
	return c.registerExternalTypeLibraries([]*typelib.Library{library})
}

// RegisterProjectTypeLibraries installs the resolved type libraries owned by
// a project and all of its loaded project references. Cyclic project graphs
// are visited once. All libraries are validated and bound as one transaction.
func (c *EvaluationContext) RegisterProjectTypeLibraries(root *project.Project) error {
	if root == nil {
		return fmt.Errorf("external type library registration: nil VBA project")
	}
	libraries := make([]*typelib.Library, 0)
	seenLibraries := make(map[string]bool)
	visited := make(map[*project.Project]bool)
	var collect func(*project.Project)
	collect = func(current *project.Project) {
		if current == nil || visited[current] {
			return
		}
		visited[current] = true
		for _, library := range current.TypeLibraries {
			if library == nil {
				libraries = append(libraries, nil)
				continue
			}
			key := library.Identity.Key()
			if !seenLibraries[key] {
				seenLibraries[key] = true
				libraries = append(libraries, library)
			}
		}
		for _, reference := range current.References {
			collect(reference.Target)
		}
	}
	collect(root)
	return c.registerExternalTypeLibraries(libraries)
}

func (c *EvaluationContext) registerExternalTypeLibraries(libraries []*typelib.Library) error {
	if c == nil {
		return fmt.Errorf("external type library registration: nil evaluation context")
	}
	for libraryIndex, library := range libraries {
		if library == nil {
			return fmt.Errorf("external type library registration: nil Type Library")
		}
		// Report unsupported setter ParamArray signatures through the
		// interpreter's argument-validation contract before the generic
		// typelib validator reports the broader accessor-shape violation.
		for _, externalType := range library.Types {
			for _, member := range externalType.Members {
				if member.Kind != typelib.MemberProperty ||
					(member.InvokeKind != typelib.InvokePropertyPut && member.InvokeKind != typelib.InvokePropertyPutRef) {
					continue
				}
				for i := len(member.Parameters) - 1; i >= 0; i-- {
					parameter := member.Parameters[i]
					if parameter.IsLCID || parameter.IsRetval {
						continue
					}
					if parameter.IsParamArray {
						return fmt.Errorf("%w: external type library registration: type %q: property %q cannot use its final ParamArray parameter %q as the assigned value",
							ErrUnsupportedArgument, externalType.Name, member.Name, parameter.Name)
					}
					break
				}
			}
		}
		// Source-interface [out]/[in,out] direction is itself the writable
		// contract used by WithEvents handlers. Some Type Library producers omit
		// the redundant ByReference bit for these event parameters. Normalize a
		// private snapshot so the generic typelib model can retain its stricter
		// invariant for ordinary dispatch members and callers' metadata is not
		// mutated.
		var normalized *typelib.Library
		for typeIndex, externalType := range library.Types {
			if !externalType.SourceInterface {
				continue
			}
			for _, member := range externalType.Members {
				for _, parameter := range member.Parameters {
					if (parameter.Direction == typelib.DirectionOut || parameter.Direction == typelib.DirectionInOut) && !parameter.ByReference && !parameter.IsRetval && !parameter.IsLCID {
						if normalized == nil {
							copy := *library
						copy.Types = make([]typelib.Type, len(library.Types))
						for i := range library.Types {
							copy.Types[i] = *library.Types[i].Clone()
						}
						normalized = &copy
						}
						target := &normalized.Types[typeIndex]
						for memberIndex := range target.Members {
							if normalizeIdentifier(target.Members[memberIndex].Name) != normalizeIdentifier(member.Name) || target.Members[memberIndex].InvokeKind != member.InvokeKind {
								continue
							}
						for parameterIndex := range target.Members[memberIndex].Parameters {
							candidate := &target.Members[memberIndex].Parameters[parameterIndex]
							if normalizeIdentifier(candidate.Name) == normalizeIdentifier(parameter.Name) && (candidate.Direction == typelib.DirectionOut || candidate.Direction == typelib.DirectionInOut) && !candidate.ByReference && !candidate.IsRetval && !candidate.IsLCID {
								candidate.ByReference = true
							}
						}
						}
					}
				}
			}
		}
		if normalized != nil {
			libraries[libraryIndex] = normalized
			library = normalized
		}
		if err := library.Validate(); err != nil {
			return fmt.Errorf("external type library registration: %w", err)
		}
	}
	coordinator := c.projectExecution
	if coordinator == nil {
		return ErrProjectReferencesFrozen
	}
	// Serialize registration with procedure entry so the graph cannot freeze
	// between the mutability check and the atomic registry commit.
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if coordinator.depthValue != 0 || coordinator.frozen {
		return ErrProjectReferencesFrozen
	}

	contexts := make([]*EvaluationContext, 0, 4)
	visited := make(map[*EvaluationContext]bool)
	var collect func(*EvaluationContext) error
	collect = func(current *EvaluationContext) error {
		if current == nil || visited[current] {
			return nil
		}
		visited[current] = true
		if current.projectExecution != coordinator || current.callDepth != 0 || current.executeDepth != 0 {
			return ErrResetDuringExecution
		}
		contexts = append(contexts, current)
		for _, referenced := range current.projectReferences {
			if err := collect(referenced); err != nil {
				return err
			}
		}
		return nil
	}
	if err := collect(c); err != nil {
		return fmt.Errorf("external type library registration: project graph is not mutable: %w", err)
	}

	type pendingBinding struct {
		typeKey string
		identityKey string
		memberKey string
		invokeKey string
		bound *semantic.BoundExternalMember
	}
	pendingObjectTypes := make([]pendingExternalObjectType, 0)
	type seenExternalObjectType struct { definition typelib.Type; identity string }
	seenObjectTypes := make(map[string]seenExternalObjectType)
	seenObjectTypeIdentities := make(map[string]typelib.Type)
	pending := make([]pendingBinding, 0)
	seen := make(map[string]struct{})
	registeredLibraries := make(map[string]*typelib.Library)
	registeredTypeDefinitions := make(map[string]typelib.Type, len(c.externalTypeReferencesByIdentity)+len(c.externalTypeDefinitionsByIdentity))
	for identity, definition := range c.externalTypeReferencesByIdentity {
		registeredTypeDefinitions[identity] = *definition.Clone()
	}
	for identity, definition := range c.externalTypeDefinitionsByIdentity {
		registeredTypeDefinitions[identity] = *definition.Clone()
	}
	for _, library := range libraries {
		registeredLibraries[library.Identity.Key()] = library
		for typeIndex := range library.Types {
			externalType := &library.Types[typeIndex]
			identity := (typelib.TypeIdentity{Library: library.Identity, GUID: externalType.GUID, Name: externalType.Name, Kind: externalType.Kind}).Key()
			if _, exists := registeredTypeDefinitions[identity]; exists {
				return fmt.Errorf("external type library registration: type identity %s is already registered", identity)
			}
			registeredTypeDefinitions[identity] = *externalType.Clone()
		}
	}
	typeIdentityFor := func(target *typelib.Type) string {
		if target == nil {
			return ""
		}
		for _, candidateLibrary := range libraries {
			for typeIndex := range candidateLibrary.Types {
				if &candidateLibrary.Types[typeIndex] == target {
					return (typelib.TypeIdentity{
						Library: candidateLibrary.Identity, GUID: target.GUID,
						Name: target.Name, Kind: target.Kind,
					}).Key()
				}
			}
		}
		return ""
	}
	resolveInterfaceReference := func(declaring *typelib.Library, reference typelib.TypeReference, ownerName string) (*typelib.Type, error) {
		if reference.Library == nil {
			if _, exists := declaring.FindType(reference.Name); !exists {
				return nil, fmt.Errorf("external type library registration: missing local interface %q in Type Library %q",
					reference.Name, declaring.Identity.Key())
			}
		}
		resolved, identity, err := resolveRegisteredTypeReference(declaring, reference, registeredTypeDefinitions)
		if err != nil {
			return nil, fmt.Errorf("external type library registration: %s: %w", ownerName, err)
		}
		if resolved.Kind != typelib.KindInterface && resolved.Kind != typelib.KindDispatch {
			return nil, fmt.Errorf("external type library registration: %s references non-interface type %q", ownerName, reference.Name)
		}
		libraryIdentity := declaring.Identity
		if reference.Library != nil {
			libraryIdentity = *reference.Library
		}
		targetLibrary := registeredLibraries[libraryIdentity.Key()]
		if targetLibrary == nil {
			return nil, fmt.Errorf("external type library registration: %s references unregistered library %q", ownerName, libraryIdentity.Key())
		}
		for typeIndex := range targetLibrary.Types {
			candidate := &targetLibrary.Types[typeIndex]
			candidateIdentity := (typelib.TypeIdentity{Library: libraryIdentity, GUID: candidate.GUID, Name: candidate.Name, Kind: candidate.Kind}).Key()
			if candidateIdentity == identity {
				return candidate, nil
			}
		}
		return nil, fmt.Errorf("external type library registration: %s resolved %q but its declaration is unavailable", ownerName, reference.Name)
	}
	validateDeclaredTypeReference := func(declaring *typelib.Library, reference typelib.TypeReference, owner string) error {
		if reference.Library == nil {
			return nil
		}
		if _, _, err := resolveRegisteredTypeReference(declaring, reference, registeredTypeDefinitions); err != nil {
			return fmt.Errorf("external type library registration: %s: %w", owner, err)
		}
		return nil
	}
	// Qualified alias targets must be declared dependencies and present in the
	// transaction (or already registered). Do not silently accept a dangling
	// cross-library reference that would later be mistaken for an adapter type.
	for _, library := range libraries {
		for typeIndex := range library.Types {
			externalType := &library.Types[typeIndex]
			if externalType.Kind != typelib.KindAlias || externalType.BaseTypeLibrary == nil {
				continue
			}
			reference := typelib.TypeReference{Name: externalType.BaseType, Library: externalType.BaseTypeLibrary}
			if _, _, err := resolveRegisteredTypeReference(library, reference, registeredTypeDefinitions); err != nil {
				return fmt.Errorf("external type library registration: alias %s.%s target: %w",
					library.Name, externalType.Name, err)
			}
		}
	}

	// Validate the complete Alias graph before publishing any declaration.
	// Intrinsic aliases (for example, aliases to Long) intentionally have no
	// graph edge; registered type targets are resolved within their declaring
	// Type Library unless the Alias explicitly names another library.
	typeAliasTargets := make(map[string]string)
	typeNames := make(map[string]map[string][]string, len(registeredLibraries))
	for libraryKey, registeredLibrary := range registeredLibraries {
		if registeredLibrary == nil {
			continue
		}
		byName := make(map[string][]string, len(registeredLibrary.Types))
		for typeIndex := range registeredLibrary.Types {
			definition := &registeredLibrary.Types[typeIndex]
			identity := (typelib.TypeIdentity{Library: registeredLibrary.Identity, GUID: definition.GUID, Name: definition.Name, Kind: definition.Kind}).Key()
			byName[strings.ToLower(strings.TrimSpace(definition.Name))] = append(byName[strings.ToLower(strings.TrimSpace(definition.Name))], identity)
		}
		for name := range byName {
			sort.Strings(byName[name])
		}
		typeNames[libraryKey] = byName
	}
	for libraryKey, registeredLibrary := range registeredLibraries {
		if registeredLibrary == nil {
			continue
		}
		for typeIndex := range registeredLibrary.Types {
			alias := &registeredLibrary.Types[typeIndex]
			if alias.Kind != typelib.KindAlias || strings.TrimSpace(alias.BaseType) == "" {
				continue
			}
			targetLibraryKey := libraryKey
			if alias.BaseTypeLibrary != nil {
				targetLibraryKey = alias.BaseTypeLibrary.Key()
			}
			candidates := typeNames[targetLibraryKey][strings.ToLower(strings.TrimSpace(alias.BaseType))]
			if len(candidates) > 1 {
				return fmt.Errorf("external type library registration: alias %s.%s target %q is ambiguous in library %q",
					registeredLibrary.Name, alias.Name, alias.BaseType, targetLibraryKey)
			}
			if len(candidates) == 1 {
				identity := (typelib.TypeIdentity{Library: registeredLibrary.Identity, GUID: alias.GUID, Name: alias.Name, Kind: alias.Kind}).Key()
				typeAliasTargets[identity] = candidates[0]
			}
		}
	}
	aliasState := make(map[string]uint8, len(typeAliasTargets))
	var visitAlias func(string) error
	visitAlias = func(identity string) error {
		switch aliasState[identity] {
		case 1:
			return fmt.Errorf("external type library registration: cyclic Type Library Alias involving identity %s", identity)
		case 2:
			return nil
		}
		aliasState[identity] = 1
		if target := typeAliasTargets[identity]; target != "" {
			if _, isAlias := typeAliasTargets[target]; isAlias {
				if err := visitAlias(target); err != nil {
					return err
				}
			}
		}
		aliasState[identity] = 2
		return nil
	}
	for identity := range typeAliasTargets {
		if err := visitAlias(identity); err != nil {
			return err
		}
	}
	for _, library := range libraries {
		for typeIndex := range library.Types {
			externalType := &library.Types[typeIndex]
			if externalType.Kind == typelib.KindInterface || externalType.Kind == typelib.KindDispatch || externalType.Kind == typelib.KindCoClass {
				key := normalizeIdentifier(externalType.Name)
				identityKey := (typelib.TypeIdentity{
					Library: library.Identity, GUID: externalType.GUID, Name: externalType.Name, Kind: externalType.Kind,
				}).Key()
				if previous, exists := seenObjectTypeIdentities[identityKey]; exists {
					return fmt.Errorf("external type library registration: duplicate canonical type identity %s for %s and %s",
						identityKey, previous.Name, externalType.Name)
				}
				seenObjectTypeIdentities[identityKey] = *externalType.Clone()
				if previous, exists := seenObjectTypes[key]; exists {
					// Interface names are scoped by their Type Library identity.
					// Keep allowing distinct identities with the same VBA-visible
					// name; CoClass names remain globally unambiguous.
					if previous.definition.Kind == typelib.KindCoClass || externalType.Kind == typelib.KindCoClass {
						return fmt.Errorf("external type library registration: duplicate CoClass/object type name %s across registered libraries", externalType.Name)
					}
					if previous.identity == identityKey {
						return fmt.Errorf("external type library registration: duplicate interface identity %s", identityKey)
					}
				} else {
					seenObjectTypes[key] = seenExternalObjectType{definition: *externalType.Clone(), identity: identityKey}
				}
				baseType := externalType.BaseType
				baseIdentity := ""
				if strings.TrimSpace(baseType) != "" && (externalType.Kind == typelib.KindInterface || externalType.Kind == typelib.KindDispatch) {
					baseReference := typelib.TypeReference{Name: baseType, Library: externalType.BaseTypeLibrary}
					baseDefinition, err := resolveInterfaceReference(library, baseReference, "interface "+externalType.Name+" base")
					if err != nil {
						return err
					}
					// Preserve the spelling supplied by the declaring
					// Type Library; canonical identity handles disambiguation.
					baseType = strings.TrimSpace(baseReference.Name)
					baseIdentity = typeIdentityFor(baseDefinition)
				}
				if externalType.Kind == typelib.KindCoClass {
					defaultReference := externalType.DefaultInterfaceRef
					if defaultReference == nil && strings.TrimSpace(externalType.DefaultInterface) != "" {
						defaultReference = &typelib.TypeReference{Name: externalType.DefaultInterface}
					}
					defaultFlagCount := 0
					for _, implemented := range externalType.ImplementedInterfaces {
						if !implemented.Default {
							continue
						}
						defaultFlagCount++
						if implemented.Source {
							return fmt.Errorf("external type library registration: CoClass %s marks source interface %q as its default interface", externalType.Name, implemented.Reference.Name)
						}
						if defaultFlagCount > 1 {
							return fmt.Errorf("external type library registration: CoClass %s declares more than one default implemented interface", externalType.Name)
						}
						reference := implemented.Reference
						if defaultReference != nil && normalizeIdentifier(defaultReference.Name) != normalizeIdentifier(reference.Name) {
							return fmt.Errorf("external type library registration: CoClass %s has conflicting default interface declarations", externalType.Name)
						}
						defaultReference = &reference
					}
					if defaultReference != nil {
						target, err := resolveInterfaceReference(library, *defaultReference, "CoClass "+externalType.Name)
						if err != nil { return err }
						if target.SourceInterface {
							return fmt.Errorf("external type library registration: CoClass %s cannot use source interface %q as its default interface", externalType.Name, target.Name)
						}
						baseType = target.Name
						baseIdentity = typeIdentityFor(target)
					}
				}
				interfaceBases := make([]string, 0, len(externalType.ImplementedInterfaces))
				interfaceBaseIdentities := make([]string, 0, len(externalType.ImplementedInterfaces))
				seenBases := make(map[string]bool)
				seenBaseNames := make(map[string]bool)
				sourceInterfaces := make([]string, 0, len(externalType.SourceInterfaces)+len(externalType.SourceInterfaceRefs))
				sourceInterfaceIdentities := make([]string, 0, len(externalType.SourceInterfaces)+len(externalType.SourceInterfaceRefs))
				seenSources := make(map[string]bool)
				seenSourceNames := make(map[string]bool)
				addSource := func(reference typelib.TypeReference) error {
					target, err := resolveInterfaceReference(library, reference, "CoClass "+externalType.Name)
					if err != nil { return err }
					if !target.SourceInterface {
						return fmt.Errorf("external type library registration: CoClass %s references non-source interface %q as a source interface", externalType.Name, reference.Name)
					}
					identityKey := typeIdentityFor(target)
					if identityKey == "" {
						return fmt.Errorf("external type library registration: unable to identify source interface %q", target.Name)
					}
					if seenSources[identityKey] {
						return fmt.Errorf("external type library registration: CoClass %s repeats source interface %s", externalType.Name, target.Name)
					}
					seenSources[identityKey] = true
					nameKey := normalizeIdentifier(target.Name)
					if !seenSourceNames[nameKey] {
						seenSourceNames[nameKey] = true
						sourceInterfaces = append(sourceInterfaces, target.Name)
					}
					sourceInterfaceIdentities = append(sourceInterfaceIdentities, identityKey)
					return nil
				}
				for _, implemented := range externalType.ImplementedInterfaces {
					reference := implemented.Reference
					target, err := resolveInterfaceReference(library, reference, externalType.Name)
					if err != nil { return err }
					if implemented.Source {
						if err := addSource(reference); err != nil { return err }
						continue
					}
					baseKey := normalizeIdentifier(target.Name)
					targetIdentity := typeIdentityFor(target)
					if targetIdentity == "" {
						return fmt.Errorf("external type library registration: unable to identify implemented interface %q", target.Name)
					}
					if targetIdentity == baseIdentity && externalType.Kind == typelib.KindCoClass { continue }
					if seenBases[targetIdentity] {
						return fmt.Errorf("external type library registration: %s repeats implemented interface %s", externalType.Name, target.Name)
					}
					seenBases[targetIdentity] = true
					if !seenBaseNames[baseKey] {
						seenBaseNames[baseKey] = true
						interfaceBases = append(interfaceBases, baseKey)
					}
					interfaceBaseIdentities = append(interfaceBaseIdentities, targetIdentity)
				}
				for _, reference := range externalType.SourceInterfaceRefs {
					if err := addSource(reference); err != nil { return err }
				}
				for _, sourceName := range externalType.SourceInterfaces {
					if err := addSource(typelib.TypeReference{Name: sourceName}); err != nil { return err }
				}
				definition := externalType.Clone()
				if definition == nil {
					return fmt.Errorf("external type library registration: unable to clone type %s", externalType.Name)
				}
				typeIdentity := typelib.TypeIdentity{Library: library.Identity, GUID: externalType.GUID, Name: externalType.Name, Kind: externalType.Kind}
				pendingObjectTypes = append(pendingObjectTypes, pendingExternalObjectType{
					key: key, identityKey: typeIdentity.Key(), name: externalType.Name, baseType: strings.TrimSpace(baseType),
					sourceInterfaces: sourceInterfaces, interfaceBases: interfaceBases, baseIdentity: baseIdentity,
					sourceInterfaceIdentities: sourceInterfaceIdentities, interfaceBaseIdentities: interfaceBaseIdentities, definition: *definition,
				})
			}
			for memberIndex := range externalType.Members {
				member := &externalType.Members[memberIndex]
				if member.ReturnTypeLibrary != nil {
					if err := validateDeclaredTypeReference(library, typelib.TypeReference{Name: member.ReturnType, Library: member.ReturnTypeLibrary}, externalType.Name+"."+member.Name+" return type"); err != nil {
						return err
					}
				}
				for _, parameter := range member.Parameters {
					if parameter.TypeLibrary == nil {
						continue
					}
					if err := validateDeclaredTypeReference(library, typelib.TypeReference{Name: parameter.Type, Library: parameter.TypeLibrary}, externalType.Name+"."+member.Name+" parameter "+parameter.Name); err != nil {
						return err
					}
				}
				if member.Kind == typelib.MemberConstant {
					continue
				}
				symbol := &semantic.Symbol{
					Name: member.Name,
					Kind: semantic.ExternalMemberSymbol,
					ExternalLibrary: library,
					ExternalType: externalType,
					ExternalMember: member,
					ProjectIdentity: library.Identity.Key(),
				}
				bound, err := semantic.BindExternalMember(symbol)
				if err != nil {
					return fmt.Errorf("%w: external type library registration: %s.%s: %w", ErrUnsupportedArgument, externalType.Name, member.Name, err)
				}
				typeKey := normalizeIdentifier(bound.TypeName)
				memberKey := normalizeIdentifier(bound.Member.Name)
				invokeKey := string(bound.Member.InvokeKind)
				identityKey := externalBoundTypeIdentity(bound)
				registryTypeKey := typeKey
				if identityKey != "" {
					registryTypeKey = identityKey
				}
				registryKey := registryTypeKey + "|" + memberKey + "|" + invokeKey
				if _, exists := seen[registryKey]; exists {
					return fmt.Errorf("external type library registration: duplicate binding %s.%s (%s)", bound.TypeName, bound.Member.Name, bound.Member.InvokeKind)
				}
				seen[registryKey] = struct{}{}
				pending = append(pending, pendingBinding{typeKey: typeKey, identityKey: identityKey, memberKey: memberKey, invokeKey: invokeKey, bound: bound})
			}
		}
	}
	// Stage library constants and Enum values alongside callable bindings.
	// First declaration wins, matching ProjectScopes reference-order lookup.
	type pendingConstant struct {
		name  string
		value runtime.Variant
	}
	type pendingEnum struct {
		name string
		enum externalEnumRuntime
	}
	constants := make([]pendingConstant, 0)
	enums := make([]pendingEnum, 0)
	seenConstants := make(map[string]bool)
	seenEnums := make(map[string]bool)
	for _, library := range libraries {
		for typeIndex := range library.Types {
			externalType := &library.Types[typeIndex]
			if externalType.Kind != typelib.KindEnum {
				continue
			}
			enum := externalEnumRuntime{Identity: library.Identity.Key(), Members: make(map[string]runtime.Variant)}
			for memberIndex := range externalType.Members {
				member := &externalType.Members[memberIndex]
				if member.Kind != typelib.MemberConstant {
					continue
				}
				value, err := externalRuntimeEnumValue(member.Value, externalType.Name, library.Identity.Key())
				if err != nil {
					return fmt.Errorf("external type library registration: Enum %s.%s: %w", externalType.Name, member.Name, err)
				}
				memberKey := normalizeIdentifier(member.Name)
				enum.Members[memberKey] = value
				if !seenConstants[memberKey] {
					seenConstants[memberKey] = true
					constants = append(constants, pendingConstant{name: member.Name, value: value})
				}
			}
			enumKey := normalizeIdentifier(externalType.Name)
			if len(enum.Members) > 0 && !seenEnums[enumKey] {
				seenEnums[enumKey] = true
				enums = append(enums, pendingEnum{name: externalType.Name, enum: enum})
			}
		}
		for memberIndex := range library.Constants {
			member := &library.Constants[memberIndex]
			key := normalizeIdentifier(member.Name)
			if seenConstants[key] {
				continue
			}
			value, err := externalRuntimeConstantValue(member.Value)
			if err != nil {
				return fmt.Errorf("external type library registration: constant %s.%s: %w", library.Name, member.Name, err)
			}
			seenConstants[key] = true
			constants = append(constants, pendingConstant{name: member.Name, value: value})
		}
	}
	// Preflight every target context. No writes occur until all contexts pass.
	for _, current := range contexts {
		for _, library := range libraries {
			for typeIndex := range library.Types {
				typ := &library.Types[typeIndex]
				identity := (typelib.TypeIdentity{Library: library.Identity, GUID: typ.GUID, Name: typ.Name, Kind: typ.Kind}).Key()
				if _, exists := current.externalTypeReferencesByIdentity[identity]; exists {
					return fmt.Errorf("external type library registration: type identity %q is already registered", identity)
				}
			}
		}
	}
	for _, current := range contexts {
		if err := validateExternalObjectBaseGraph(current.externalObjectBases, pendingObjectTypes); err != nil {
			return fmt.Errorf("external type library registration: %w", err)
		}
		if err := validateExternalObjectBaseIdentityGraph(current.externalObjectBasesByIdentity, pendingObjectTypes); err != nil {
			return fmt.Errorf("external type library registration: %w", err)
		}
		for _, item := range pendingObjectTypes {
			if _, exists := current.externalTypeDefinitionsByIdentity[item.identityKey]; exists {
				return fmt.Errorf("external type library registration: canonical type identity %q is already registered", item.identityKey)
			}
			if current.classes[item.key] != nil || current.lookupUserType(item.name) != nil {
				return fmt.Errorf("external type library registration: object type %s conflicts with a VBA class or UDT", item.name)
			}
			if existing, exists := current.externalObjectTypes[item.key]; exists {
				existingDefinition, known := current.externalTypeDefinitions[item.key]
				if !known || existingDefinition.Kind == typelib.KindCoClass || item.definition.Kind == typelib.KindCoClass {
					return fmt.Errorf("external type library registration: object type %s is already registered", item.name)
				}
				_ = existing
			}
			if enum, _ := current.lookupEnumType(item.name); enum != nil {
				return fmt.Errorf("external type library registration: object type %s conflicts with an Enum", item.name)
			}
			if _, exists := current.externalEnums[item.key]; exists {
				return fmt.Errorf("external type library registration: object type %s conflicts with a registered external Enum", item.name)
			}
		}
		for _, item := range pending {
			if item.identityKey != "" && current.externalMembersByIdentity[item.identityKey] != nil &&
				current.externalMembersByIdentity[item.identityKey][item.memberKey] != nil &&
				current.externalMembersByIdentity[item.identityKey][item.memberKey][string(item.bound.Member.InvokeKind)] != nil {
				return fmt.Errorf("external type library registration: %s.%s (%s) already registered for type identity %q",
					item.bound.TypeName, item.bound.Member.Name, item.bound.Member.InvokeKind, item.identityKey)
			}
			// The legacy name index is only a compatibility fallback. A
			// canonical identity allows same-named interfaces from distinct
			// Type Libraries to register independently.
			if item.identityKey == "" && current.externalMembers[item.typeKey] != nil &&
				current.externalMembers[item.typeKey][item.memberKey] != nil &&
				current.externalMembers[item.typeKey][item.memberKey][item.invokeKey] != nil {
				return fmt.Errorf("external type library registration: %s.%s (%s) already registered in project context",
					item.bound.TypeName, item.bound.Member.Name, item.bound.Member.InvokeKind)
			}
		}
	}
	for _, current := range contexts {
		for _, item := range enums {
			if existing, ok := current.externalEnums[normalizeIdentifier(item.name)]; ok && existing.Identity != item.enum.Identity {
				return fmt.Errorf("external type library registration: Enum %s already registered from another type library", item.name)
			}
		}
	}

	for _, current := range contexts {
		if current.externalObjectTypes == nil {
			current.externalObjectTypes = make(map[string]string)
		}
		if current.externalTypeDefinitions == nil {
			current.externalTypeDefinitions = make(map[string]typelib.Type)
		}
		if current.externalTypeDefinitionsByIdentity == nil {
			current.externalTypeDefinitionsByIdentity = make(map[string]typelib.Type)
		}
		if current.externalTypeReferencesByIdentity == nil {
			current.externalTypeReferencesByIdentity = make(map[string]typelib.Type)
		}
		if current.externalTypeNamesByLibrary == nil {
			current.externalTypeNamesByLibrary = make(map[string]map[string][]string)
		}
		if current.externalMembersByIdentity == nil {
			current.externalMembersByIdentity = make(map[string]map[string]map[string]*semantic.BoundExternalMember)
		}
		if current.externalObjectBases == nil {
			current.externalObjectBases = make(map[string]string)
		}
		if current.externalObjectInterfaces == nil {
			current.externalObjectInterfaces = make(map[string][]string)
		}
		if current.externalSourceInterfaces == nil {
			current.externalSourceInterfaces = make(map[string][]string)
		}
		if current.externalObjectBasesByIdentity == nil {
			current.externalObjectBasesByIdentity = make(map[string]string)
		}
		if current.externalObjectInterfacesByIdentity == nil {
			current.externalObjectInterfacesByIdentity = make(map[string][]string)
		}
		if current.externalSourceInterfacesByIdentity == nil {
			current.externalSourceInterfacesByIdentity = make(map[string][]string)
		}
		for _, library := range libraries {
			for typeIndex := range library.Types {
				typ := &library.Types[typeIndex]
				identity := (typelib.TypeIdentity{Library: library.Identity, GUID: typ.GUID, Name: typ.Name, Kind: typ.Kind}).Key()
				current.externalTypeReferencesByIdentity[identity] = *typ.Clone()
				libraryNames := current.externalTypeNamesByLibrary[library.Identity.Key()]
				if libraryNames == nil {
					libraryNames = make(map[string][]string)
					current.externalTypeNamesByLibrary[library.Identity.Key()] = libraryNames
				}
				nameKey := strings.ToLower(strings.TrimSpace(typ.Name))
				alreadyIndexed := false
				for _, indexedIdentity := range libraryNames[nameKey] {
					if indexedIdentity == identity {
						alreadyIndexed = true
						break
					}
				}
				if !alreadyIndexed {
					libraryNames[nameKey] = append(libraryNames[nameKey], identity)
					 sort.Strings(libraryNames[nameKey])
				}
			}
		}
		for _, item := range pendingObjectTypes {
			// Name indexes are compatibility conveniences only. Preserve the
			// first declaration; all identity-sensitive paths use the canonical
			// identity indexes and therefore remain unambiguous.
			_, nameExists := current.externalObjectTypes[item.key]
			if !nameExists {
				current.externalObjectTypes[item.key] = item.name
				current.externalTypeDefinitions[item.key] = *item.definition.Clone()
				if item.baseType != "" {
					current.externalObjectBases[item.key] = item.baseType
				}
				if len(item.interfaceBases) > 0 {
					current.externalObjectInterfaces[item.key] = append([]string(nil), item.interfaceBases...)
				}
				if len(item.sourceInterfaces) > 0 {
					current.externalSourceInterfaces[item.key] = append([]string(nil), item.sourceInterfaces...)
				}
			}
			if item.identityKey != "" {
				current.externalTypeDefinitionsByIdentity[item.identityKey] = *item.definition.Clone()
				if item.baseIdentity != "" {
					current.externalObjectBasesByIdentity[item.identityKey] = item.baseIdentity
				}
				if len(item.interfaceBaseIdentities) > 0 {
					current.externalObjectInterfacesByIdentity[item.identityKey] = append([]string(nil), item.interfaceBaseIdentities...)
				}
				if len(item.sourceInterfaceIdentities) > 0 {
					current.externalSourceInterfacesByIdentity[item.identityKey] = append([]string(nil), item.sourceInterfaceIdentities...)
				}
			}
		}
		if current.externalMembers == nil {
			current.externalMembers = make(map[string]map[string]map[string]*semantic.BoundExternalMember)
		}
		for _, item := range pending {
			// Derive the compatibility key from the validated binding at the
			// publication boundary. This keeps the name graph aligned with the
			// exact key shape consumed by registeredExternalMember, even when a
			// pending batch was assembled from multiple library identities.
			typeKey := normalizeIdentifier(item.bound.TypeName)
			memberKey := normalizeIdentifier(item.bound.Member.Name)
			invokeKey := string(item.bound.Member.InvokeKind)
			members := current.externalMembers[typeKey]
			if members == nil {
				members = make(map[string]map[string]*semantic.BoundExternalMember)
				current.externalMembers[typeKey] = members
			}
			invocations := members[memberKey]
			if invocations == nil {
				invocations = make(map[string]*semantic.BoundExternalMember)
				members[memberKey] = invocations
			}
			// Preserve the first name-only binding as a deterministic legacy
			// fallback. Identity-aware dispatch below stores every declaration.
			if invocations[invokeKey] == nil {
				invocations[invokeKey] = item.bound
			}
			if item.identityKey != "" {
				identityMembers := current.externalMembersByIdentity[item.identityKey]
				if identityMembers == nil {
					identityMembers = make(map[string]map[string]*semantic.BoundExternalMember)
					current.externalMembersByIdentity[item.identityKey] = identityMembers
				}
				identityInvocations := identityMembers[memberKey]
				if identityInvocations == nil {
					identityInvocations = make(map[string]*semantic.BoundExternalMember)
					identityMembers[memberKey] = identityInvocations
				}
				identityInvocations[invokeKey] = item.bound
			}
		}
		if current.externalEnums == nil {
			current.externalEnums = make(map[string]externalEnumRuntime)
		}
		root := current.projectEnvironment()
		for _, item := range enums {
			if _, exists := current.externalEnums[normalizeIdentifier(item.name)]; !exists {
				current.externalEnums[normalizeIdentifier(item.name)] = item.enum
			}
		}
		for _, item := range constants {
			key := normalizeIdentifier(item.name)
			if root != nil && root.values[key] == nil {
				if err := root.Declare(item.name, item.value, true); err != nil {
					return fmt.Errorf("external type library registration: declare constant %s: %w", item.name, err)
				}
			}
		}
	}
	return nil
}

 
func externalRuntimeConstantValue(value any) (runtime.Variant, error) {
	switch item := value.(type) {
	case int:
		return externalRuntimeConstantValue(int64(item))
	case int8:
		return runtime.Integer(int16(item)), nil
	case int16:
		return runtime.Integer(item), nil
	case int32:
		return runtime.Long(int32(item)), nil
	case int64:
		if item >= -2147483648 && item <= 2147483647 { return runtime.Long(int32(item)), nil }
		return runtime.LongLong(item), nil
	case uint8:
		return runtime.Byte(item), nil
	case uint16:
		if item <= 32767 { return runtime.Integer(int16(item)), nil }
		return runtime.Long(int32(item)), nil
	case uint32:
		if item <= 2147483647 { return runtime.Long(int32(item)), nil }
		return runtime.LongLong(int64(item)), nil
	case uint:
		return externalRuntimeConstantValue(uint64(item))
	case uint64:
		if item > uint64(^uint64(0)>>1) { return runtime.Variant{}, fmt.Errorf("unsigned constant exceeds LongLong range") }
		return externalRuntimeConstantValue(int64(item))
	case float32:
		return runtime.Single(item), nil
	case float64:
		return runtime.Double(item), nil
	case string:
		return runtime.String(item), nil
	case bool:
		return runtime.Boolean(item), nil
	default:
		return runtime.Variant{}, fmt.Errorf("unsupported constant payload %T", value)
	}
}

func externalRuntimeEnumValue(value any, enumName, identity string) (runtime.Variant, error) {
	converted, err := externalRuntimeConstantValue(value)
	if err != nil { return runtime.Variant{}, err }
	var number int64
	if converted.Kind() == runtime.ByteKind {
		unsigned, byteErr := converted.Uint64()
		if byteErr != nil || unsigned > 2147483647 {
			return runtime.Variant{}, fmt.Errorf("Enum value must be a signed 32-bit integer")
		}
		number = int64(unsigned)
	} else {
		var numberErr error
		number, numberErr = converted.Int64()
		if numberErr != nil || number < -2147483648 || number > 2147483647 {
			return runtime.Variant{}, fmt.Errorf("Enum value must be a signed 32-bit integer")
		}
	}
	return runtime.Long(int32(number)).WithEnumType(enumName, identity)
}

func (c *EvaluationContext) evaluateExternalEnumMember(enumName, memberName string) (runtime.Variant, bool, error) {
	if c == nil { return runtime.Variant{}, false, nil }
	enum, ok := c.externalEnums[normalizeIdentifier(enumName)]
	if !ok { return runtime.Variant{}, false, nil }
	value, ok := enum.Members[normalizeIdentifier(memberName)]
	if !ok { return runtime.Variant{}, true, fmt.Errorf("%w: %s.%s", ErrUnknownIdentifier, enumName, memberName) }
	return value.Clone(), true, nil
}


func validateExternalObjectBaseGraph(existing map[string]string, pending []pendingExternalObjectType) error {
	bases := make(map[string]string, len(existing)+len(pending))
	for key, base := range existing {
		bases[key] = base
	}
	for _, item := range pending {
		// The name graph is a compatibility view. For same-named interfaces,
		// preserve the first edge and validate every declaration separately in
		// the identity graph below.
		if item.baseType != "" {
			if _, exists := bases[item.key]; !exists {
				bases[item.key] = normalizeIdentifier(item.baseType)
			}
		}
	}
	state := make(map[string]uint8, len(bases))
	var visit func(string) error
	visit = func(key string) error {
		switch state[key] {
		case 1:
			return fmt.Errorf("cyclic external object type inheritance involving %s", key)
		case 2:
			return nil
		}
		state[key] = 1
		if parent := bases[key]; parent != "" {
			if _, known := bases[parent]; known {
				if err := visit(parent); err != nil {
					return err
				}
			}
		}
		state[key] = 2
		return nil
	}
	for key := range bases {
		if err := visit(key); err != nil {
			return err
		}
	}
	return nil
}


func validateExternalObjectBaseIdentityGraph(existing map[string]string, pending []pendingExternalObjectType) error {
	bases := make(map[string]string, len(existing)+len(pending))
	for identity, base := range existing {
		bases[identity] = base
	}
	for _, item := range pending {
		if item.identityKey != "" && item.baseIdentity != "" {
			bases[item.identityKey] = item.baseIdentity
		}
	}
	state := make(map[string]uint8, len(bases))
	var visit func(string) error
	visit = func(identity string) error {
		switch state[identity] {
		case 1:
			return fmt.Errorf("cyclic external object type inheritance involving identity %s", identity)
		case 2:
			return nil
		}
		state[identity] = 1
		if parent := bases[identity]; parent != "" {
			if _, known := bases[parent]; known {
				if err := visit(parent); err != nil {
					return err
				}
			}
		}
		state[identity] = 2
		return nil
	}
	for identity := range bases {
		if err := visit(identity); err != nil {
			return err
		}
	}
	return nil
}

// ExternalSourceInterfaces returns the source interfaces declared by a
// registered CoClass. The result is detached from registry storage.
func (c *EvaluationContext) ExternalSourceInterfaces(coClassName string) []string {
	if c == nil {
		return nil
	}
	names := c.externalSourceInterfaces[normalizeIdentifier(coClassName)]
	return append([]string(nil), names...)
}


// ExternalSourceInterfaceIdentities returns the canonical identities of a
// CoClass's source interfaces. Source interfaces are deliberately kept out of
// the ordinary inherited-member graph.
func (c *EvaluationContext) ExternalSourceInterfaceIdentities(coClassIdentity string) []string {
	if c == nil || strings.TrimSpace(coClassIdentity) == "" {
		return nil
	}
	return append([]string(nil), c.externalSourceInterfacesByIdentity[strings.TrimSpace(coClassIdentity)]...)
}

// ExternalDefaultInterfaceIdentity returns the canonical identity of a
// CoClass's default non-source interface. The empty string is returned when
// the identity is unknown or the type is not a CoClass.
func (c *EvaluationContext) ExternalDefaultInterfaceIdentity(coClassIdentity string) string {
	if c == nil || strings.TrimSpace(coClassIdentity) == "" {
		return ""
	}
	identity := strings.TrimSpace(coClassIdentity)
	definition, exists := c.externalTypeDefinitionsByIdentity[identity]
	if !exists || definition.Kind != typelib.KindCoClass {
		return ""
	}
	return c.externalObjectBasesByIdentity[identity]
}

// ExternalImplementedInterfaceIdentities returns the canonical identities of
// a CoClass's non-source interfaces. The default interface is always first,
// followed by additional implemented interfaces in Type Library declaration
// order. Source interfaces are available separately through
// ExternalSourceInterfaceIdentities.
func (c *EvaluationContext) ExternalImplementedInterfaceIdentities(coClassIdentity string) []string {
	if c == nil || strings.TrimSpace(coClassIdentity) == "" {
		return nil
	}
	identity := strings.TrimSpace(coClassIdentity)
	definition, exists := c.externalTypeDefinitionsByIdentity[identity]
	if !exists || definition.Kind != typelib.KindCoClass {
		return nil
	}
	result := make([]string, 0, 1+len(c.externalObjectInterfacesByIdentity[identity]))
	seen := make(map[string]bool)
	if defaultIdentity := c.externalObjectBasesByIdentity[identity]; defaultIdentity != "" {
		result = append(result, defaultIdentity)
		seen[defaultIdentity] = true
	}
	for _, implementedIdentity := range c.externalObjectInterfacesByIdentity[identity] {
		if implementedIdentity == "" || seen[implementedIdentity] {
			continue
		}
		seen[implementedIdentity] = true
		result = append(result, implementedIdentity)
	}
	return result
}

// ExternalTypeDefinitionByIdentity returns a defensive snapshot selected
// by the canonical typelib.TypeIdentity.Key(). Unlike the legacy name-based
// accessor, this method is safe when callers need to distinguish declarations
// that share a VBA-visible type name.
func (c *EvaluationContext) ExternalTypeDefinitionByIdentity(identity string) (typelib.Type, bool) {
	if c == nil || strings.TrimSpace(identity) == "" {
		return typelib.Type{}, false
	}
	definition, exists := c.externalTypeDefinitionsByIdentity[strings.TrimSpace(identity)]
	if !exists {
		return typelib.Type{}, false
	}
	clone := definition.Clone()
	if clone == nil {
		return typelib.Type{}, false
	}
	return *clone, true
}

// ExternalTypeDefinitionIdentitiesByName returns all canonical identities
// registered under a VBA-visible type name. Results are sorted to make
// ambiguity handling deterministic across runs.
func (c *EvaluationContext) ExternalTypeDefinitionIdentitiesByName(typeName string) []string {
	if c == nil || strings.TrimSpace(typeName) == "" {
		return nil
	}
	nameKey := normalizeIdentifier(typeName)
	identities := make([]string, 0)
	for identity, definition := range c.externalTypeDefinitionsByIdentity {
		if normalizeIdentifier(definition.Name) == nameKey {
			identities = append(identities, identity)
		}
	}
	sort.Strings(identities)
	return identities
}

// ExternalTypeDefinitionsByName returns defensive snapshots of every
// declaration sharing a VBA-visible name. Callers should use the canonical
// identities returned by ExternalTypeDefinitionIdentitiesByName when they
// need to retain an unambiguous reference to a declaration.
func (c *EvaluationContext) ExternalTypeDefinitionsByName(typeName string) []typelib.Type {
	identities := c.ExternalTypeDefinitionIdentitiesByName(typeName)
	definitions := make([]typelib.Type, 0, len(identities))
	for _, identity := range identities {
		if definition, exists := c.ExternalTypeDefinitionByIdentity(identity); exists {
			definitions = append(definitions, definition)
		}
	}
	return definitions
}

// ExternalTypeDefinitionByName succeeds only when a VBA-visible name maps to
// exactly one registered declaration. It deliberately fails closed for
// same-named interfaces from different Type Libraries.
func (c *EvaluationContext) ExternalTypeDefinitionByName(typeName string) (typelib.Type, bool) {
	identities := c.ExternalTypeDefinitionIdentitiesByName(typeName)
	if len(identities) != 1 {
		return typelib.Type{}, false
	}
	return c.ExternalTypeDefinitionByIdentity(identities[0])
}

// ExternalTypeDefinition returns the first compatibility name-index snapshot.
// New code should use ExternalTypeDefinitionByIdentity or the ambiguity-aware
// ExternalTypeDefinitionByName / ExternalTypeDefinitionsByName APIs.
func (c *EvaluationContext) ExternalTypeDefinition(typeName string) (typelib.Type, bool) {
	if c == nil {
		return typelib.Type{}, false
	}
	definition, ok := c.externalTypeDefinitions[normalizeIdentifier(typeName)]
	if !ok {
		return typelib.Type{}, false
	}
	clone := definition.Clone()
	if clone == nil {
		return typelib.Type{}, false
	}
	return *clone, true
}


// registeredExternalDefaultMember finds the explicitly declared default
// accessor on the object's Type Library type or its default/base interface.
// Invocation kind is selected by the operation; no accessor fallback occurs.
func (c *EvaluationContext) registeredExternalDefaultMember(
	object runtime.Object, invokeKind typelib.InvokeKind,
) *semantic.BoundExternalMember {
	if c == nil || object == nil || invokeKind == "" {
		return nil
	}
	provider, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		return nil
	}
	if identityProvider, ok := object.(ExternalTypeIdentityProvider); ok {
		identity := strings.TrimSpace(identityProvider.VBATypeIdentity())
		if identity != "" {
			queue := []string{identity}
			visited := make(map[string]bool)
			for len(queue) > 0 {
				currentIdentity := queue[0]
				queue = queue[1:]
				if currentIdentity == "" || visited[currentIdentity] {
					continue
				}
				visited[currentIdentity] = true
				definition, exists := c.externalTypeDefinitionsByIdentity[currentIdentity]
				if exists {
					if member, found := definition.FindDefaultMember(invokeKind); found {
						if bound := c.registeredExternalMember(object, member.Name, invokeKind); bound != nil {
							return bound
						}
					}
				}
				if base := c.externalObjectBasesByIdentity[currentIdentity]; base != "" {
					queue = append(queue, base)
				}
				queue = append(queue, c.externalObjectInterfacesByIdentity[currentIdentity]...)
			}
			// An explicit host identity must never fall back to an unrelated
			// same-named type's default member.
			return nil
		}
	}
	typeKey := normalizeIdentifier(provider.VBATypeName())
	visited := make(map[string]bool)
	for typeKey != "" && !visited[typeKey] {
		visited[typeKey] = true
		definition, exists := c.externalTypeDefinitions[typeKey]
		if exists {
			if member, found := definition.FindDefaultMember(invokeKind); found {
				if bound := c.registeredExternalMember(object, member.Name, invokeKind); bound != nil {
					return bound
				}
			}
		}
		typeKey = normalizeIdentifier(c.externalObjectBases[typeKey])
	}
	return nil
}

// invokeRegisteredExternalDefaultMember dispatches object(args) through the
// Type Library's explicit default member metadata.
func (c *EvaluationContext) invokeRegisteredExternalDefaultMember(
	object runtime.Object, call *ast.CallExpression,
) (runtime.Variant, bool, error) {
	bound := c.registeredExternalDefaultMember(object, typelib.InvokePropertyGet)
	if bound == nil {
		bound = c.registeredExternalDefaultMember(object, typelib.InvokeMethod)
	}
	if bound == nil {
		return runtime.Variant{}, false, nil
	}
	if err := validateHostCallArgumentShape(call.Arguments); err != nil {
		return runtime.Variant{}, true, err
	}
	supplied, err := c.evaluateExternalArguments(call.Arguments, bound)
	if err != nil {
		return runtime.Variant{}, true, err
	}
	value, handled, err := c.invokeBoundExternalMember(object, bound, supplied)
	return value, handled, err
}

// registeredExternalDefaultPropertyCell creates an assignable lvalue for
// object(args) when the default member is a property. Get, Put and PutRef
// are independently resolved from the same default logical member.
func (c *EvaluationContext) registeredExternalDefaultPropertyCell(
	object runtime.Object, arguments []*ast.Argument,
) (*variable, bool, error) {
	getBound := c.registeredExternalDefaultMember(object, typelib.InvokePropertyGet)
	putBound := c.registeredExternalDefaultMember(object, typelib.InvokePropertyPut)
	putRefBound := c.registeredExternalDefaultMember(object, typelib.InvokePropertyPutRef)
	if getBound == nil && putBound == nil && putRefBound == nil {
		return nil, false, nil
	}
	memberName := ""
	for _, candidate := range []*semantic.BoundExternalMember{getBound, putBound, putRefBound} {
		if candidate != nil {
			memberName = candidate.Member.Name
			break
		}
	}
	if err := validateHostCallArgumentShape(arguments); err != nil {
		return nil, true, err
	}
	var supplied []semantic.ExternalArgument
	if getBound != nil {
		var err error
		supplied, err = c.evaluateExternalArguments(arguments, getBound)
		if err != nil {
			return nil, true, err
		}
		// Default-property proxies have the same persistent index lifetime as
		// named Property Get proxies. Keep independent snapshots until Close.
		valueIndices := make([]int, 0, len(supplied))
		indexValues := make([]runtime.Variant, 0, len(supplied))
		for i, argument := range supplied {
			if argument.Missing {
				continue
			}
			if value, ok := argument.Value.(runtime.Variant); ok {
				valueIndices = append(valueIndices, i)
				indexValues = append(indexValues, value)
			}
		}
		ownedIndices, retainErr := c.retainLValueVariantSnapshots(indexValues)
		if retainErr != nil {
			return nil, true, retainErr
		}
		for i, index := range valueIndices {
			supplied[index].Value = ownedIndices[i]
		}
	}
	read := func() (runtime.Variant, error) {
		if getBound == nil {
			return runtime.Variant{}, fmt.Errorf("%w: default external property %s has no Property Get accessor", ErrUnsupportedMember, memberName)
		}
		value, _, err := c.invokeBoundExternalMember(object, getBound, supplied)
		return value, err
	}
	write := func(value runtime.Variant, kind ast.AssignmentKind) error {
		expected := typelib.InvokePropertyPut
		bound := putBound
		if kind == ast.SetAssignment {
			expected = typelib.InvokePropertyPutRef
			bound = putRefBound
		}
		if bound == nil {
			return fmt.Errorf("%w: default external property %s has no %s accessor", ErrUnsupportedMember, memberName, expected)
		}
		_, err := externalPropertyValueParameter(bound)
		if err != nil {
			return err
		}
		indexArguments, err := externalPropertySetterIndexArguments(getBound, bound, supplied)
		if err != nil {
			return err
		}
		setterArguments := append(indexArguments, semantic.ExternalArgument{Value: value.Clone()})
		_, handled, err := c.invokeBoundExternalMember(object, bound, setterArguments)
		if !handled && err == nil {
			return fmt.Errorf("%w: default external property %s has no matching setter", ErrUnsupportedMember, memberName)
		}
		return err
	}
	identityBound := getBound
	if identityBound == nil {
		identityBound = putBound
	}
	if identityBound == nil {
		identityBound = putRefBound
	}
	var referenceIdentity any
	if identityBound != nil {
		referenceIdentity = externalPropertyReferenceIdentity(object, identityBound, memberName, supplied)
	}
	return c.attachProxyRevision(&variable{
		name: memberName + " (default member)", readValue: read, writeValue: write,
		referenceIdentity: referenceIdentity,
	}), true, nil
}
