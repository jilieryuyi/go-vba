package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// ExternalArgument is one source-level argument supplied to an imported
// Automation member. An empty Name denotes a positional argument.
type ExternalArgument struct {
	Name    string
	Value   any
	Missing bool
	Reference any
}

// BoundExternalArgument is one parameter slot after signature binding.
// Missing distinguishes an omitted Optional argument from an explicit Empty
// value. Values are opaque; the interpreter/adapter owns Variant conversion.
type BoundExternalArgument struct {
	Parameter typelib.Parameter
	Value     any
	Missing   bool
	Variadic  []any
	Reference any
	Named bool
	// SourceIndices identifies the source-order arguments assigned to this
	// parameter. It is populated by BindArguments and is the reusable mapping
	// consumed by the interpreter during expression evaluation.
	SourceIndices []int
}

// BoundExternalMember is the immutable call descriptor produced from a
// resolved type-library member. It carries dispatch identity and a copied
// signature so later provider mutations cannot silently change a call.
type BoundExternalMember struct {
	LibraryIdentity string
	LibraryName     string
	TypeName        string
	// TypeIdentity is the canonical identity of the interface or dispatch
	// type that declares Member. TypeName alone is not globally unique.
	TypeIdentity typelib.TypeIdentity
	Member       typelib.Member
}

// BindExternalMember creates a stable call descriptor from a semantic symbol.
func BindExternalMember(symbol *Symbol) (*BoundExternalMember, error) {
	if symbol == nil || symbol.Kind != ExternalMemberSymbol ||
		symbol.ExternalLibrary == nil || symbol.ExternalType == nil || symbol.ExternalMember == nil {
		return nil, fmt.Errorf("external member binding: incomplete semantic symbol")
	}
	member := *symbol.ExternalMember
	if member.Parameters != nil {
		member.Parameters = append([]typelib.Parameter(nil), member.Parameters...)
	}
	if member.Kind == typelib.MemberConstant {
		return nil, fmt.Errorf("external member binding: %q is a constant, not callable", member.Name)
	}
	if member.Kind != typelib.MemberMethod && member.Kind != typelib.MemberProperty {
		return nil, fmt.Errorf("external member binding: %q has unsupported member kind %q", member.Name, member.Kind)
	}
	if member.InvokeKind == "" {
		return nil, fmt.Errorf("external member binding: %q has no invocation kind", member.Name)
	}
	if member.Kind == typelib.MemberMethod && member.InvokeKind != typelib.InvokeMethod {
		return nil, fmt.Errorf("external member binding: method %q has incompatible invoke kind %q", member.Name, member.InvokeKind)
	}
	// valueParameterIndex is the index of a property setter's assigned value
	// slot, or -1 for every other member. Automation type libraries routinely
	// declare `Item([index], [locale], rhs)` shapes, so that slot is exempt
	// from the required-parameter-after-Optional rule.
	valueParameterIndex := -1
	if member.Kind == typelib.MemberProperty {
		switch member.InvokeKind {
		case typelib.InvokePropertyGet:
		case typelib.InvokePropertyPut, typelib.InvokePropertyPutRef:
			// The final visible parameter is the assigned value. Hidden LCID
			// and retval slots do not participate in source-level assignment.
			for i := len(member.Parameters) - 1; i >= 0; i-- {
				parameter := member.Parameters[i]
				if parameter.IsLCID || parameter.IsRetval {
					continue
				}
				if parameter.IsParamArray {
					return nil, fmt.Errorf("external member binding: property setter %q cannot use its final ParamArray parameter %q as the assigned value slot", member.Name, parameter.Name)
				}
				if parameter.Optional || parameter.HasDefault {
					return nil, fmt.Errorf("external member binding: property setter %q assigned value parameter %q cannot be Optional or have a default", member.Name, parameter.Name)
				}
				if parameter.ByReference || parameter.Direction == typelib.DirectionOut || parameter.Direction == typelib.DirectionInOut {
					return nil, fmt.Errorf("external member binding: property setter %q assigned value parameter %q must be an input value, not ByRef or output", member.Name, parameter.Name)
				}
				valueParameterIndex = i
				break
			}
			if valueParameterIndex < 0 {
				return nil, fmt.Errorf("external member binding: property setter %q has no assigned value parameter", member.Name)
			}
		default:
			return nil, fmt.Errorf("external member binding: property %q has unsupported invoke kind %q", member.Name, member.InvokeKind)
		}
	}
	seen := make(map[string]struct{}, len(member.Parameters))
	optionalSeen := false
	paramArraySeen := false
	retvalCount := 0
	for i, parameter := range member.Parameters {
		if parameter.Direction != "" && parameter.Direction != typelib.DirectionIn && parameter.Direction != typelib.DirectionOut && parameter.Direction != typelib.DirectionInOut {
			return nil, fmt.Errorf("external member binding: %q parameter %q has invalid direction %q", member.Name, parameter.Name, parameter.Direction)
		}
		if parameter.IsRetval {
			retvalCount++
			if parameter.Direction != typelib.DirectionOut || parameter.Optional || parameter.HasDefault || parameter.IsParamArray {
				return nil, fmt.Errorf("external member binding: %q retval parameter %q must be a required [out] parameter and cannot be LCID or ParamArray", member.Name, parameter.Name)
			}
		}
		if !symbol.ExternalType.SourceInterface && (parameter.Direction == typelib.DirectionOut || parameter.Direction == typelib.DirectionInOut) && !parameter.ByReference && !parameter.IsRetval && !parameter.IsLCID {
			return nil, fmt.Errorf("external member binding: %q parameter %q has direction %q but is not ByRef", member.Name, parameter.Name, parameter.Direction)
		}
		key := normalizeName(parameter.Name)
		if key == "" {
			return nil, fmt.Errorf("external member binding: %q parameter %d has an empty name", member.Name, i+1)
		}
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("external member binding: %q has duplicate parameter %q", member.Name, parameter.Name)
		}
		seen[key] = struct{}{}
		if parameter.IsRetval && parameter.IsLCID {
			return nil, fmt.Errorf("external member binding: %q parameter %q cannot be retval and LCID", member.Name, parameter.Name)
		}
		if parameter.IsParamArray {
			if paramArraySeen || i != len(member.Parameters)-1 || parameter.Optional || parameter.HasDefault ||
				!strings.EqualFold(strings.TrimSpace(parameter.Type), "Variant") {
				return nil, fmt.Errorf("external member binding: %q has invalid ParamArray parameter %q", member.Name, parameter.Name)
			}
			paramArraySeen = true
		}
		if parameter.HasDefault && !parameter.Optional {
			return nil, fmt.Errorf("external member binding: %q parameter %q has a default but is not Optional", member.Name, parameter.Name)
		}
		if parameter.Optional {
			optionalSeen = true
		} else if optionalSeen && i != valueParameterIndex && !parameter.IsLCID && !parameter.IsRetval && !parameter.IsParamArray {
			// VBA source cannot declare a required parameter after an Optional
			// one, but Automation type libraries routinely publish such
			// signatures (for example `Update([Optional] middle, last)`). Named
			// arguments let the caller supply the trailing required parameter,
			// and BindArguments still rejects a call that omits it, so the
			// source-level ordering rule does not apply at this boundary.
			optionalSeen = true
		}
	}
	if retvalCount > 1 {
		return nil, fmt.Errorf("external member binding: %q declares more than one retval parameter", member.Name)
	}
	return &BoundExternalMember{
		LibraryIdentity: symbol.ExternalLibrary.Identity.Key(),
		LibraryName: symbol.ExternalLibrary.Name,
		TypeName: symbol.ExternalType.Name,
		TypeIdentity: symbol.ExternalType.Identity(symbol.ExternalLibrary.Identity),
		Member: member,
	}, nil
}

// BindArguments maps positional and named source arguments to the member's
// declared parameter order. LCID and retval slots are reserved for the
// Automation adapter and are not consumed by source arguments.
func (bound *BoundExternalMember) BindArguments(arguments []ExternalArgument) ([]BoundExternalArgument, error) {
	if bound == nil {
		return nil, fmt.Errorf("external argument binding: member descriptor is nil")
	}
	parameters := bound.Member.Parameters
	slots := make([]BoundExternalArgument, len(parameters))
	visible := make([]int, 0, len(parameters))
	byName := make(map[string]int, len(parameters))
	for i, parameter := range parameters {
		slots[i].Parameter = parameter
		slots[i].Missing = parameter.Optional
		if parameter.IsLCID || parameter.IsRetval {
			continue
		}
		visible = append(visible, i)
		byName[normalizeName(parameter.Name)] = i
	}
	assigned := make([]bool, len(parameters))
	nextPositional := 0
	seenNamed := false
	for argumentIndex, argument := range arguments {
		var parameterIndex int
		isNamedArgument := strings.TrimSpace(argument.Name) != ""
		if isNamedArgument {
			seenNamed = true
			var ok bool
			parameterIndex, ok = byName[normalizeName(argument.Name)]
			if !ok {
				return nil, fmt.Errorf("external argument binding: %q has no parameter named %q", bound.Member.Name, argument.Name)
			}
			if assigned[parameterIndex] {
				return nil, fmt.Errorf("external argument binding: parameter %q is supplied more than once", parameters[parameterIndex].Name)
			}
			if parameters[parameterIndex].IsParamArray {
				return nil, fmt.Errorf("external argument binding: ParamArray %q cannot be supplied by name", parameters[parameterIndex].Name)
			}
		} else {
			if seenNamed {
				return nil, fmt.Errorf("external argument binding: positional argument follows a named argument")
			}
			for nextPositional < len(visible) && assigned[visible[nextPositional]] {
				nextPositional++
			}
			if nextPositional >= len(visible) {
				if len(visible) > 0 {
					last := visible[len(visible)-1]
					if parameters[last].IsParamArray {
						slots[last].Variadic = append(slots[last].Variadic, argument.Value)
						slots[last].SourceIndices = append(slots[last].SourceIndices, argumentIndex)
						slots[last].Missing = false
						continue
					}
				}
				return nil, fmt.Errorf("external argument binding: %q received too many positional arguments (at %d)", bound.Member.Name, argumentIndex+1)
			}
			parameterIndex = visible[nextPositional]
			nextPositional++
		}
		parameter := parameters[parameterIndex]
		slots[parameterIndex].Named = isNamedArgument
		if argument.Missing && !parameter.Optional {
			return nil, fmt.Errorf("external argument binding: required parameter %q cannot be Missing", parameter.Name)
		}
		if parameter.IsParamArray {
			if values, ok := argument.Value.([]any); ok {
				slots[parameterIndex].Variadic = append(slots[parameterIndex].Variadic, values...)
			} else {
				slots[parameterIndex].Variadic = append(slots[parameterIndex].Variadic, argument.Value)
			}
			slots[parameterIndex].SourceIndices = append(slots[parameterIndex].SourceIndices, argumentIndex)
			slots[parameterIndex].Missing = false
			assigned[parameterIndex] = true
			continue
		}
		slots[parameterIndex].SourceIndices = append(slots[parameterIndex].SourceIndices, argumentIndex)
		slots[parameterIndex].Missing = argument.Missing
		if argument.Missing {
			// An omitted Optional argument is a callee-local default/missing
			// slot, never an alias to caller storage. Discard both payload and
			// reference so downstream adapters cannot accidentally write back
			// through a placeholder supplied by the argument evaluator.
			slots[parameterIndex].Value = nil
			slots[parameterIndex].Reference = nil
		} else {
			slots[parameterIndex].Value = argument.Value
			slots[parameterIndex].Reference = argument.Reference
		}
		assigned[parameterIndex] = true
	}
	for _, index := range visible {
		parameter := parameters[index]
		if assigned[index] || parameter.IsParamArray {
			continue
		}
		if !parameter.Optional {
			return nil, fmt.Errorf("external argument binding: required parameter %q was not supplied", parameter.Name)
		}
	}
	return slots, nil
}
