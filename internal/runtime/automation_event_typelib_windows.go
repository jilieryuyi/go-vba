//go:build windows && amd64

package runtime

import (
	"context"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// NativeAutomationEventInterfaceMetadata is the resolved event contract for
// one CoClass source interface. It can be passed directly to
// NewNativeAutomationEventSource once a COM object and STA are available.
type NativeAutomationEventInterfaceMetadata struct {
	Identity typelib.TypeIdentity
	IID NativeAutomationInterfaceID
	DefaultSource bool
	Members []NativeAutomationEventMember
}

// ResolveNativeAutomationEventInterfaces resolves every source interface
// declared by a CoClass and converts its inherited Automation methods into
// native event-sink metadata. The provider supplies referenced type libraries;
// this function performs no COM activation or registry access itself.
func ResolveNativeAutomationEventInterfaces(ctx context.Context, library *typelib.Library, provider typelib.Provider, coclassName string) ([]NativeAutomationEventInterfaceMetadata, error) {
	if ctx == nil { return nil, fmt.Errorf("resolve COM event interfaces: context is nil") }
	if library == nil { return nil, fmt.Errorf("resolve COM event interfaces: type library is nil") }
	if provider == nil { return nil, fmt.Errorf("resolve COM event interfaces: type library provider is nil") }
	resolved, err := library.ResolveCoClassInterfacesWithProvider(ctx, provider, coclassName)
	if err != nil { return nil, err }
	if len(resolved.Sources) == 0 { return nil, fmt.Errorf("CoClass %q declares no source interfaces", coclassName) }

	result := make([]NativeAutomationEventInterfaceMetadata, 0, len(resolved.Sources))
	defaultSources := make(map[string]bool, len(resolved.DefaultSources))
	for _, identity := range resolved.DefaultSources { defaultSources[identity.Key()] = true }
	seen := make(map[string]struct{}, len(resolved.Sources))
	for _, identity := range resolved.Sources {
		if err := ctx.Err(); err != nil { return nil, err }
		key := identity.Key()
		if _, exists := seen[key]; exists { continue }
		seen[key] = struct{}{}
		iid, err := parseNativeAutomationEventIID(identity.GUID)
		if err != nil { return nil, fmt.Errorf("source interface %q: %w", identity.Name, err) }
		members, err := library.ResolveInterfaceMembersWithProvider(ctx, provider, typelib.TypeReference{
			Name: identity.Name, Library: &identity.Library,
		})
		if err != nil { return nil, fmt.Errorf("resolve source interface %q members: %w", identity.Name, err) }
		events := make([]NativeAutomationEventMember, 0, len(members))
		for _, declaration := range members {
			if err := ctx.Err(); err != nil { return nil, err }
			member := declaration.Member
			if member.Kind != typelib.MemberMethod || member.InvokeKind == typelib.InvokePropertyGet ||
				member.InvokeKind == typelib.InvokePropertyPut || member.InvokeKind == typelib.InvokePropertyPutRef {
				continue
			}
			if member.Hidden || member.Restricted || member.FunctionFlags&typelib.FuncFlagHidden != 0 ||
				member.FunctionFlags&typelib.FuncFlagRestricted != 0 { continue }
			if !member.HasDISPID { return nil, fmt.Errorf("source event %q.%q has no DISPID", identity.Name, member.Name) }
			event := NativeAutomationEventMember{Name: member.Name, DISPID: member.DISPID}
			for _, parameter := range member.Parameters {
				// LCID and retval parameters are ABI metadata, not arguments in the
				// IDispatch Invoke DISPPARAMS frame.
				if parameter.IsLCID || parameter.IsRetval { continue }
				direction := parameter.Direction
				if direction == "" {
					switch {
					case parameter.ParamFlags&typelib.ParamFlagIn != 0 && parameter.ParamFlags&typelib.ParamFlagOut != 0: direction = typelib.DirectionInOut
					case parameter.ParamFlags&typelib.ParamFlagOut != 0: direction = typelib.DirectionOut
					default: direction = typelib.DirectionIn
					}
				}
				optional := parameter.Optional || parameter.ParamFlags&typelib.ParamFlagOptional != 0
				hasDefault := parameter.HasDefault || parameter.ParamFlags&typelib.ParamFlagHasDefault != 0
				var defaultValue Variant
				if hasDefault {
					defaultValue, err = nativeAutomationEventDefault(parameter.Default)
					if err != nil { return nil, fmt.Errorf("source event %q parameter %q default: %w", member.Name, parameter.Name, err) }
				}
				// ITypeInfo::GetIDsOfNames defines parameter IDs as zero-based
				// ordinals in the member's argument list. For dispinterfaces,
				// LCID and retval entries are not exposed as named Invoke arguments
				// (MS-OAUT ITypeInfo::GetNames), so len(event.Parameters) is the
				// correct ordinal after the exclusions above.
				event.Parameters = append(event.Parameters, NativeAutomationEventParameter{
					Name: parameter.Name, DISPID: int32(len(event.Parameters)), Direction: string(direction),
					ByReference: parameter.ByReference, Optional: optional, ParameterType: parameter.Type,
					HasDefault: hasDefault, Default: defaultValue,
				})
			}
			events = append(events, event)
		}
		if len(events) == 0 { return nil, fmt.Errorf("source interface %q has no dispatchable event methods", identity.Name) }
		result = append(result, NativeAutomationEventInterfaceMetadata{Identity: identity, IID: iid, DefaultSource: defaultSources[key], Members: events})
	}
	return result, nil
}

func parseNativeAutomationEventIID(value string) (NativeAutomationInterfaceID, error) {
	var result NativeAutomationInterfaceID
	text := strings.TrimSpace(value)
	if strings.HasPrefix(text, "{") || strings.HasSuffix(text, "}") {
		if len(text) < 2 || text[0] != '{' || text[len(text)-1] != '}' {
			return result, fmt.Errorf("invalid interface GUID %q: braces must be balanced", value)
		}
		text = text[1 : len(text)-1]
	}
	// Accept the canonical 8-4-4-4-12 form and the compact 32-hex-digit
	// form. Removing arbitrary hyphens would also accept malformed GUIDs
	// such as misplaced separators or partially braced identifiers.
	if len(text) == 36 {
		for _, position := range []int{8, 13, 18, 23} {
			if text[position] != '-' {
				return result, fmt.Errorf("invalid interface GUID %q: malformed separator placement", value)
			}
		}
		text = strings.ReplaceAll(text, "-", "")
	} else if len(text) != 32 || strings.Contains(text, "-") {
		return result, fmt.Errorf("invalid interface GUID %q", value)
	}
	decoded, err := hex.DecodeString(text)
	if err != nil { return result, fmt.Errorf("invalid interface GUID %q: %w", value, err) }
	for i := 0; i < 4; i++ { result.Data1 = (result.Data1 << 8) | uint32(decoded[i]) }
	result.Data2 = uint16(decoded[4])<<8 | uint16(decoded[5])
	result.Data3 = uint16(decoded[6])<<8 | uint16(decoded[7])
	copy(result.Data4[:], decoded[8:])
	return result, nil
}

func nativeAutomationEventDefault(value any) (Variant, error) {
	switch item := value.(type) {
	case typelib.AutomationValue:
		return nativeAutomationValueDefault(item)
	case *typelib.AutomationValue:
		if item == nil { return Variant{}, fmt.Errorf("nil Automation default pointer") }
		return nativeAutomationValueDefault(*item)
	default:
		return nativeAutomationEventDefaultScalar(value)
	}
}

func nativeAutomationValueDefault(item typelib.AutomationValue) (Variant, error) {
	if err := item.Validate(); err != nil {
		return Variant{}, fmt.Errorf("invalid Automation default: %w", err)
	}
	if item.ByRef {
		return Variant{}, fmt.Errorf("Automation default cannot be VT_BYREF")
	}
	switch item.Kind {
	case typelib.VariantEmpty:
		return Empty(), nil
	case typelib.VariantNull:
		return Null(), nil
	case typelib.VariantMissing:
		return Missing(), nil
	case typelib.VariantBool:
		return Boolean(item.Bool), nil
	case typelib.VariantI1:
		return Integer(int16(item.Int64)), nil
	case typelib.VariantI2:
		return Integer(int16(item.Int64)), nil
	case typelib.VariantI4:
		return Long(int32(item.Int64)), nil
	case typelib.VariantI8:
		return LongLong(item.Int64), nil
	case typelib.VariantUI1:
		return Byte(byte(item.Uint64)), nil
	case typelib.VariantUI2:
		if item.Uint64 > math.MaxInt16 {
			return Variant{}, fmt.Errorf("unsigned 16-bit default %d is outside VBA Integer range", item.Uint64)
		}
		return Integer(int16(item.Uint64)), nil
	case typelib.VariantUI4:
		if item.Uint64 > math.MaxInt32 {
			return Variant{}, fmt.Errorf("unsigned 32-bit default %d is outside VBA Long range", item.Uint64)
		}
		return Long(int32(item.Uint64)), nil
	case typelib.VariantUI8:
		if item.Uint64 > math.MaxInt64 {
			return Variant{}, fmt.Errorf("unsigned 64-bit default %d is outside VBA LongLong range", item.Uint64)
		}
		return LongLong(int64(item.Uint64)), nil
	case typelib.VariantR4:
		return Single(float32(item.Float64)), nil
	case typelib.VariantR8:
		return Double(item.Float64), nil
	case typelib.VariantDate:
		return DateFromOADate(item.Float64)
	case typelib.VariantCurrency:
		rational, ok := new(big.Rat).SetString(item.Text)
		if !ok {
			return Variant{}, fmt.Errorf("invalid Automation Currency default %q", item.Text)
		}
		scaled := new(big.Rat).Mul(rational, big.NewRat(10000, 1))
		if !scaled.IsInt() || !scaled.Num().IsInt64() {
			return Variant{}, fmt.Errorf("Automation Currency default %q cannot be represented exactly by VBA Currency", item.Text)
		}
		return Currency(scaled.Num().Int64()), nil
	case typelib.VariantDecimal:
		rational, ok := new(big.Rat).SetString(item.Text)
		if !ok {
			return Variant{}, fmt.Errorf("invalid Automation Decimal default %q", item.Text)
		}
		return Decimal(rational)
	case typelib.VariantVariant:
		// Some importers retain a VT_VARIANT wrapper. Resolve the contained
		// value recursively so Missing/Null and scalar subtypes survive.
		return nativeAutomationEventDefault(*item.Inner)
	case typelib.VariantBSTR:
		return String(item.Text), nil
	case typelib.VariantError:
		// COM uses DISP_E_PARAMNOTFOUND as the canonical value for an
		// omitted optional argument. Preserve it as VBA's Missing sentinel
		// rather than exposing it as an ordinary CVErr value.
		const dispEParamNotFound int32 = -2147352572
		if item.ErrorCode == dispEParamNotFound {
			return Missing(), nil
		}
		return ErrorValue(item.ErrorCode), nil
	default:
		return Variant{}, fmt.Errorf("unsupported Automation default kind %q", item.Kind)
	}
}

func nativeAutomationEventDefaultScalar(value any) (Variant, error) {
	switch item := value.(type) {
	case nil: return Empty(), nil
	case bool: return Boolean(item), nil
	case int:
		if int64(item) < math.MinInt32 || int64(item) > math.MaxInt32 { return Variant{}, fmt.Errorf("integer default %d is outside VBA Long range", item) }
		return Long(int32(item)), nil
	case int8: return Integer(int16(item)), nil
	case int16: return Integer(item), nil
	case int32: return Long(item), nil
	case int64: return LongLong(item), nil
	case uint8: return Byte(item), nil
	case uint16:
		if item > math.MaxInt16 { return Variant{}, fmt.Errorf("unsigned 16-bit default %d is outside VBA Integer range", item) }
		return Integer(int16(item)), nil
	case uint32:
		if item > math.MaxInt32 { return Variant{}, fmt.Errorf("unsigned 32-bit default %d is outside VBA Long range", item) }
		return Long(int32(item)), nil
	case float32: return Single(item), nil
	case float64: return Double(item), nil
	case string: return String(item), nil
	case Variant: return item.Clone(), nil
	default: return Variant{}, fmt.Errorf("unsupported default value type %T", value)
	}
}
