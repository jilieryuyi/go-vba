// Package typelib defines a host-neutral representation of Automation type libraries.
package typelib

import (
	"fmt"
	"reflect"
	"strings"
)

// Identity uniquely identifies a registered type library.
type Identity struct {
	GUID    string
	Version string
	LCID    string
}

// Key returns a stable, case-insensitive identity key.
func normalizeGUID(guid string) string {
	guid = strings.TrimSpace(guid)
	// COM GUIDs are commonly rendered with braces, but the braces are not
	// part of the identifier. Providers may also differ in letter casing.
	if len(guid) >= 2 && guid[0] == '{' && guid[len(guid)-1] == '}' {
		guid = strings.TrimSpace(guid[1 : len(guid)-1])
	}
	return strings.ToLower(guid)
}

// Key returns a stable, case-insensitive identity key.
func (i Identity) Key() string {
	return normalizeGUID(i.GUID) + "|" +
		strings.TrimSpace(i.Version) + "|" + strings.TrimSpace(i.LCID)
}

// TypeKind identifies a type-library type category.
type TypeKind string

const (
	KindEnum       TypeKind = "enum"
	KindRecord     TypeKind = "record"
	KindInterface  TypeKind = "interface"
	KindDispatch   TypeKind = "dispatch"
	KindCoClass    TypeKind = "coclass"
	KindAlias      TypeKind = "alias"
	KindModule     TypeKind = "module"
	KindUnion      TypeKind = "union"
)

// MemberKind identifies an Automation member category.
type MemberKind string

const (
	MemberMethod   MemberKind = "method"
	MemberProperty MemberKind = "property"
	MemberConstant MemberKind = "constant"
)

// ParameterDirection describes the COM direction flags for a parameter.
type ParameterDirection string

const (
	DirectionIn    ParameterDirection = "in"
	DirectionOut   ParameterDirection = "out"
	DirectionInOut ParameterDirection = "inout"
)

// Parameter describes a function or property parameter. Direction is kept
// separately from ByReference because COM [out] and [in,out] flags are not
// equivalent to VBA's ByRef passing rule in every adapter.
type Parameter struct {
	Name string
	Type string
	// TypeLibrary identifies the declaring library for an explicitly external
	// parameter type. Nil preserves local/intrinsic name-based metadata.
	TypeLibrary *Identity
	Direction    ParameterDirection
	ParamFlags   uint16
	HasParamFlags bool
	Optional     bool
	ByReference  bool
	HasDefault   bool
	Default      any
	IsRetval     bool
	IsLCID       bool
	IsParamArray bool
}

// InvokeKind identifies the Automation invocation form.
type InvokeKind string

const (
	InvokeMethod         InvokeKind = "method"
	InvokePropertyGet    InvokeKind = "property-get"
	InvokePropertyPut    InvokeKind = "property-put"
	InvokePropertyPutRef InvokeKind = "property-put-ref"
)

// CallingConvention describes the native Automation FUNCDESC calling convention.
type CallingConvention string

const (
	CallConventionFastCall CallingConvention = "fastcall"
	CallConventionCDecl   CallingConvention = "cdecl"
	CallConventionPascal  CallingConvention = "pascal"
	CallConventionMacro     CallingConvention = "macro"
	CallConventionStdCall   CallingConvention = "stdcall"
	CallConventionSysCall   CallingConvention = "syscall"
	// CallConventionMPW is retained for source compatibility; native CALLCONV
	// value 7 is MPW C declaration, not this legacy generic label.
	CallConventionMPW       CallingConvention = "mpw"
	CallConventionMPWCDecl  CallingConvention = "mpw-cdecl"
	CallConventionMPWPascal CallingConvention = "mpw-pascal"
	CallConventionFPFastCall CallingConvention = "fpfastcall"
	// CallConventionPPC is retained for source compatibility but is not a CALLCONV value.
	CallConventionPPC     CallingConvention = "ppc"
)

// Member describes a method, property, or constant exported by a type.
type Member struct {
	Name       string
	Kind       MemberKind
	InvokeKind InvokeKind
	CallingConvention CallingConvention
	CallingConventionCode int32
	HasCallingConventionCode bool
	FunctionFlags uint16
	OptionalParameterCount int16
	VTableOffset int16
	HasVTableOffset bool
	DISPID     int32
	HasDISPID  bool
	ReturnType string
	// ReturnTypeLibrary identifies the declaring library for an explicitly
	// external return type. Nil preserves local/intrinsic name-based metadata.
	ReturnTypeLibrary *Identity
	Parameters []Parameter
	Value      any
	HelpString string
	Hidden     bool
	Restricted bool
	// DefaultMember marks the Automation default member (DISPID_VALUE or
	// provider metadata). Accessor entries for the same logical property may
	// all carry this flag, but a type cannot expose two default member names.
	DefaultMember bool
}

// VariableKind mirrors the Automation VARKIND categories without exposing COM enums.
type VariableKind string

const (
	VariablePerInstance VariableKind = "per-instance"
	VariableStatic      VariableKind = "static"
	VariableConstant    VariableKind = "constant"
	VariableDispatch    VariableKind = "dispatch"
)

// Variable describes a VARDESC entry. Flags preserves the raw VARFLAGS bits so
// newer or adapter-specific metadata is not lost by the portable model.
type Variable struct {
	Name        string
	Type        string
	TypeLibrary *Identity
	Kind        VariableKind
	Flags       uint16
	Value       any
	HasValue    bool
	HelpString  string
}

// HasFlag reports whether a raw Automation VARFLAGS bit is present. Unknown
// bits are intentionally queryable so adapters can preserve newer metadata.
func (v Variable) HasFlag(flag uint16) bool { return v.Flags&flag == flag }

// IsReadOnly reports FREADONLY on a VARDESC variable.
func (v Variable) IsReadOnly() bool { return v.HasFlag(VarFlagReadOnly) }

// IsSource reports FSOURCE on a VARDESC variable.
func (v Variable) IsSource() bool { return v.HasFlag(VarFlagSource) }

// IsBindable reports FBINDABLE on a VARDESC variable.
func (v Variable) IsBindable() bool { return v.HasFlag(VarFlagBindable) }

// IsHidden reports FHIDDEN on a VARDESC variable.
func (v Variable) IsHidden() bool { return v.HasFlag(VarFlagHidden) }

// IsRestricted reports FRESTRICTED on a VARDESC variable.
func (v Variable) IsRestricted() bool { return v.HasFlag(VarFlagRestricted) }

// IsDefaultBind reports FDEFAULTBIND on a VARDESC variable.
func (v Variable) IsDefaultBind() bool { return v.HasFlag(VarFlagDefaultBind) }

// IsNonBrowsable reports FNONBROWSABLE on a VARDESC variable.
func (v Variable) IsNonBrowsable() bool { return v.HasFlag(VarFlagNonBrowsable) }

// TypeIdentity identifies a type within the library that declares it.
// GUID is preferred when present; Name and Kind provide a stable fallback
// for providers that omit a per-type GUID.
type TypeIdentity struct {
	Library Identity
	GUID    string
	Name    string
	Kind    TypeKind
}

// Key returns a stable key that does not conflate same-named types from
// different libraries.
func (i TypeIdentity) Key() string {
	typeKey := normalizeGUID(i.GUID)
	if typeKey == "" {
		typeKey = strings.ToLower(strings.TrimSpace(i.Name)) + "|" + strings.ToLower(strings.TrimSpace(string(i.Kind)))
	}
	return i.Library.Key() + "|" + typeKey
}

// TypeReference identifies a named type and, optionally, the Type Library
// that declares it. A nil Library means the declaring library or an intrinsic
// Automation type; external libraries must be declared in Library.References.
type TypeReference struct {
	Name    string
	Library *Identity
}

// Type describes one named type exported by a library.
// ImplementedInterface preserves one COM IMPLEMENTEDTYPE relationship.
type ImplementedInterface struct {
	Reference     TypeReference
	Default       bool
	Source        bool
	Restricted    bool
	DefaultVTable bool
}

type Type struct {
	Name              string
	Kind              TypeKind
	GUID              string
	BaseType          string
	// BaseTypeLibrary identifies the referenced library when an alias targets
	// a type outside the declaring library. Nil means the target is local or
	// an intrinsic/unresolved Automation type.
	BaseTypeLibrary   *Identity
	DefaultInterface  string
	// DefaultInterfaceRef is the qualified form of DefaultInterface. The
	// legacy string remains available for existing providers.
	DefaultInterfaceRef *TypeReference
	SourceInterface     bool
	SourceInterfaces    []string
	// SourceInterfaceRefs carries qualified event/source-interface types.
	// Legacy SourceInterfaces remains source-compatible.
	SourceInterfaceRefs []TypeReference
	// ImplementedInterfaces preserves CoClass IMPLTYPEFLAGS, including flags
	// that cannot be represented by the legacy default/source convenience fields.
	ImplementedInterfaces []ImplementedInterface
	Hidden            bool
	Restricted        bool
	Members           []Member
	Variables         []Variable
}

// Clone returns an independent copy of a type definition, including
// parameter and source-interface slices.
func (t *Type) Clone() *Type {
	if t == nil {
		return nil
	}
	clone := *t
	clone.Members = cloneMembers(t.Members)
	clone.Variables = cloneVariables(t.Variables)
	if t.BaseTypeLibrary != nil {
		identity := *t.BaseTypeLibrary
		clone.BaseTypeLibrary = &identity
	}
	if t.DefaultInterfaceRef != nil {
		reference := *t.DefaultInterfaceRef
		if reference.Library != nil {
			identity := *reference.Library
			reference.Library = &identity
		}
		clone.DefaultInterfaceRef = &reference
	}
	if t.SourceInterfaces != nil {
		clone.SourceInterfaces = append([]string(nil), t.SourceInterfaces...)
	}
	if t.ImplementedInterfaces != nil {
		clone.ImplementedInterfaces = make([]ImplementedInterface, len(t.ImplementedInterfaces))
		for i, implemented := range t.ImplementedInterfaces {
			clone.ImplementedInterfaces[i] = implemented
			if implemented.Reference.Library != nil {
				identity := *implemented.Reference.Library
				clone.ImplementedInterfaces[i].Reference.Library = &identity
			}
		}
	}
	if t.SourceInterfaceRefs != nil {
		clone.SourceInterfaceRefs = make([]TypeReference, len(t.SourceInterfaceRefs))
		for i, source := range t.SourceInterfaceRefs {
			clone.SourceInterfaceRefs[i] = source
			if source.Library != nil {
				identity := *source.Library
				clone.SourceInterfaceRefs[i].Library = &identity
			}
		}
	}
	return &clone
}

// Library is a normalized, host-neutral type-library snapshot.
type Library struct {
	Identity    Identity
	// References lists the external Type Libraries used by this snapshot.
	// References are identities, not eagerly loaded Library pointers.
	References  []Identity
	Name        string
	Major       uint16
	Minor       uint16
	LCID        string
	Types       []Type
	// Variables contains module-level VARDESC entries. Constants remains for
	// compatibility with older importers that projected constants as members.
	Variables   []Variable
	Constants   []Member
}

// Validate checks structural invariants without imposing platform-specific
// rules on how a provider obtained the metadata.
func (l *Library) Validate() error {
	if l == nil {
		return fmt.Errorf("type library is nil")
	}
	if strings.TrimSpace(l.Name) == "" {
		return fmt.Errorf("type library name is empty")
	}
	if strings.TrimSpace(l.Identity.GUID) == "" {
		return fmt.Errorf("type library GUID is empty")
	}
	seenReferences := make(map[string]struct{}, len(l.References))
	for _, reference := range l.References {
		if strings.TrimSpace(reference.GUID) == "" {
			return fmt.Errorf("type library %q declares a reference with an empty GUID", l.Name)
		}
		key := reference.Key()
		if _, exists := seenReferences[key]; exists {
			return fmt.Errorf("type library %q declares duplicate reference %q", l.Name, reference.GUID)
		}
		seenReferences[key] = struct{}{}
	}
	if err := validateVariables("type library "+l.Name, l.Variables, seenReferences); err != nil {
		return err
	}
	seenTypes := make(map[string]struct{}, len(l.Types))
	for _, typ := range l.Types {
		name := strings.TrimSpace(typ.Name)
		if name == "" {
			return fmt.Errorf("type library %q contains a type with an empty name", l.Name)
		}
		if !validTypeKind(typ.Kind) {
			return fmt.Errorf("type library %q type %q has invalid kind %q", l.Name, name, typ.Kind)
		}
		if err := validateVariables("type "+name, typ.Variables, seenReferences); err != nil {
			return err
		}
		for _, member := range typ.Members {
			if member.OptionalParameterCount < -1 ||
				(member.OptionalParameterCount >= 0 && int(member.OptionalParameterCount) > len(member.Parameters)) {
				return fmt.Errorf("member %q.%q has invalid optional parameter count %d for %d parameters",
					name, member.Name, member.OptionalParameterCount, len(member.Parameters))
			}
			if member.ReturnTypeLibrary != nil {
				if strings.TrimSpace(member.ReturnType) == "" {
					return fmt.Errorf("member %q.%q declares a return type library without a return type", name, member.Name)
				}
				if _, declared := seenReferences[member.ReturnTypeLibrary.Key()]; !declared {
					return fmt.Errorf("member %q.%q references undeclared return type library %q", name, member.Name, member.ReturnTypeLibrary.Key())
				}
			}
			for _, parameter := range member.Parameters {
				if parameter.TypeLibrary == nil {
					continue
				}
				if strings.TrimSpace(parameter.Type) == "" {
					return fmt.Errorf("member %q.%q parameter %q declares a type library without a type", name, member.Name, parameter.Name)
				}
				if _, declared := seenReferences[parameter.TypeLibrary.Key()]; !declared {
					return fmt.Errorf("member %q.%q parameter %q references undeclared type library %q", name, member.Name, parameter.Name, parameter.TypeLibrary.Key())
				}
			}
		}
		if typ.BaseTypeLibrary != nil {
			if typ.Kind != KindAlias && typ.Kind != KindInterface && typ.Kind != KindDispatch {
				return fmt.Errorf("type library %q type %q declares an external base library but kind %q cannot have an external base", l.Name, name, typ.Kind)
			}
			if _, declared := seenReferences[typ.BaseTypeLibrary.Key()]; !declared {
				return fmt.Errorf("type library %q type %q references undeclared base type library %q", l.Name, name, typ.BaseTypeLibrary.Key())
			}
		}
		if typ.DefaultInterfaceRef != nil {
			if typ.Kind != KindCoClass {
				return fmt.Errorf("type library %q type %q declares a default interface reference but is not a CoClass", l.Name, name)
			}
			if strings.TrimSpace(typ.DefaultInterfaceRef.Name) == "" {
				return fmt.Errorf("CoClass %q has an empty default interface reference", name)
			}
			if typ.DefaultInterface != "" && !strings.EqualFold(strings.TrimSpace(typ.DefaultInterface), strings.TrimSpace(typ.DefaultInterfaceRef.Name)) {
				return fmt.Errorf("CoClass %q default interface name %q conflicts with qualified reference %q", name, typ.DefaultInterface, typ.DefaultInterfaceRef.Name)
			}
			if typ.DefaultInterfaceRef.Library != nil {
				if _, declared := seenReferences[typ.DefaultInterfaceRef.Library.Key()]; !declared {
					return fmt.Errorf("CoClass %q default interface references undeclared type library %q", name, typ.DefaultInterfaceRef.Library.Key())
				}
			}
		}
		if len(typ.SourceInterfaceRefs) > 0 && typ.Kind != KindCoClass {
			return fmt.Errorf("type library %q type %q declares qualified source interfaces but is not a CoClass", l.Name, name)
		}
		seenQualifiedSources := make(map[string]bool, len(typ.SourceInterfaceRefs))
		for _, source := range typ.SourceInterfaceRefs {
			if strings.TrimSpace(source.Name) == "" {
				return fmt.Errorf("CoClass %q contains an empty qualified source interface name", name)
			}
			key := strings.ToLower(strings.TrimSpace(source.Name))
			if source.Library != nil {
				if _, declared := seenReferences[source.Library.Key()]; !declared {
					return fmt.Errorf("CoClass %q source interface %q references undeclared type library %q", name, source.Name, source.Library.Key())
				}
				key = source.Library.Key() + "|" + key
			}
			if seenQualifiedSources[key] {
				return fmt.Errorf("CoClass %q repeats qualified source interface %q", name, source.Name)
			}
			seenQualifiedSources[key] = true
		}
		if len(typ.ImplementedInterfaces) > 0 && typ.Kind != KindCoClass &&
			typ.Kind != KindInterface && typ.Kind != KindDispatch {
			return fmt.Errorf("type library %q type %q declares implemented interfaces but cannot implement interfaces", l.Name, name)
		}
		seenImplemented := make(map[string]bool, len(typ.ImplementedInterfaces))
		defaultImplemented := ""
		var defaultImplementedRef *TypeReference
		for _, implemented := range typ.ImplementedInterfaces {
			reference := implemented.Reference
			if strings.TrimSpace(reference.Name) == "" {
				return fmt.Errorf("CoClass %q contains an implemented interface with an empty name", name)
			}
			key := strings.ToLower(strings.TrimSpace(reference.Name))
			if reference.Library != nil {
				if _, declared := seenReferences[reference.Library.Key()]; !declared {
					return fmt.Errorf("CoClass %q implemented interface %q references undeclared type library %q", name, reference.Name, reference.Library.Key())
				}
				key = reference.Library.Key() + "|" + key
			}
			if seenImplemented[key] {
				return fmt.Errorf("CoClass %q repeats implemented interface %q", name, reference.Name)
			}
			seenImplemented[key] = true
			if (implemented.Default || implemented.Source || implemented.DefaultVTable) && typ.Kind != KindCoClass {
				return fmt.Errorf("type %q on %s cannot carry CoClass implementation flags", name, typ.Kind)
			}
			if implemented.DefaultVTable && !implemented.Default {
				return fmt.Errorf("CoClass %q marks non-default interface %q as default vtable", name, reference.Name)
			}
			// A source interface marked default is the default *event*
			// source, not the CoClass default implemented interface. The
			// two roles are independent in IMPLTYPEFLAGS, so only
			// non-source entries compete for the default slot.
			if implemented.Default && !implemented.Source {
				if defaultImplemented != "" {
					return fmt.Errorf("CoClass %q declares multiple default implemented interfaces %q and %q", name, defaultImplemented, reference.Name)
				}
				defaultImplemented = reference.Name
				copy := reference
				if reference.Library != nil {
					identity := *reference.Library
					copy.Library = &identity
				}
				defaultImplementedRef = &copy
			}
		}
		if defaultImplementedRef != nil && typ.DefaultInterfaceRef != nil {
			implementedLibrary := defaultImplementedRef.Library
			explicitLibrary := typ.DefaultInterfaceRef.Library
			libraryMismatch := (implementedLibrary == nil) != (explicitLibrary == nil)
			if implementedLibrary != nil && explicitLibrary != nil {
				libraryMismatch = implementedLibrary.Key() != explicitLibrary.Key()
			}
			if !strings.EqualFold(strings.TrimSpace(defaultImplementedRef.Name), strings.TrimSpace(typ.DefaultInterfaceRef.Name)) || libraryMismatch {
				return fmt.Errorf("CoClass %q implemented default interface %q conflicts with default interface reference %q", name, defaultImplementedRef.Name, typ.DefaultInterfaceRef.Name)
			}
		}
		if typ.SourceInterface && typ.Kind != KindInterface && typ.Kind != KindDispatch {
			return fmt.Errorf("type library %q type %q marks a non-interface type as a source interface", l.Name, name)
		}
		if len(typ.SourceInterfaces) > 0 && typ.Kind != KindCoClass {
			return fmt.Errorf("type library %q type %q declares source interfaces but is not a CoClass", l.Name, name)
		}
		seenSources := make(map[string]bool, len(typ.SourceInterfaces))
		for _, sourceName := range typ.SourceInterfaces {
			sourceKey := strings.ToLower(strings.TrimSpace(sourceName))
			if sourceKey == "" {
				return fmt.Errorf("CoClass %q contains an empty source interface name", name)
			}
			if seenSources[sourceKey] {
				return fmt.Errorf("CoClass %q repeats source interface %q", name, sourceName)
			}
			seenSources[sourceKey] = true
		}
		key := strings.ToLower(name)
		if _, exists := seenTypes[key]; exists {
			return fmt.Errorf("type library %q contains duplicate type %q", l.Name, name)
		}
		seenTypes[key] = struct{}{}
		// Validate property setter value roles before generic PARAMFLAGS
		// normalization checks so retval/LCID metadata on the final value
		// receives the accessor-specific diagnostic.
		if err := validatePropertyAccessorFamilies(l, &typ); err != nil {
			return fmt.Errorf("type %q: %w", name, err)
		}
		seenMembers := make(map[string]struct{}, len(typ.Members))
		defaultMemberName := ""
		for _, member := range typ.Members {
			if unknown := member.FunctionFlags &^ FuncFlagKnownMask; unknown != 0 {
				return fmt.Errorf("type %q member %q has unsupported FUNCFLAGS bits 0x%x", name, member.Name, unknown)
			}
			retvalCount := 0
			for _, parameter := range member.Parameters {
				if !parameter.IsRetval { continue }
				retvalCount++
				if effectiveParameterDirection(parameter) != DirectionOut || parameter.Optional || parameter.HasDefault || parameter.IsParamArray {
					return fmt.Errorf("member %q.%q retval parameter %q must be a required [out] parameter", name, member.Name, parameter.Name)
				}
			}
			if retvalCount > 1 {
				return fmt.Errorf("member %q.%q declares more than one retval parameter", name, member.Name)
			}
			memberName := strings.TrimSpace(member.Name)
			if memberName == "" {
				return fmt.Errorf("type %q contains a member with an empty name", name)
			}
			if !validMemberKind(member.Kind) {
				return fmt.Errorf("type %q member %q has invalid kind %q", name, memberName, member.Kind)
			}
			if member.DefaultMember {
				if member.Kind != MemberMethod && member.Kind != MemberProperty {
					return fmt.Errorf("type %q member %q marks a non-callable member as default", name, memberName)
				}
				if defaultMemberName != "" && !strings.EqualFold(defaultMemberName, memberName) {
					return fmt.Errorf("type %q declares multiple default members %q and %q", name, defaultMemberName, memberName)
				}
				defaultMemberName = memberName
			}
			if member.InvokeKind != "" && !validInvokeKind(member.InvokeKind) {
				return fmt.Errorf("type %q member %q has invalid invoke kind %q", name, memberName, member.InvokeKind)
			}
			if (member.InvokeKind == InvokePropertyGet || member.InvokeKind == InvokePropertyPut || member.InvokeKind == InvokePropertyPutRef) && member.Kind != MemberProperty {
				return fmt.Errorf("type %q member %q uses property invocation kind %q but is not a property", name, memberName, member.InvokeKind)
			}
			// Automation properties are represented by separate FUNCDESC
			// entries for the same source-level name (propget, propput and
			// propputref). Reject duplicate dispatch identities, not the
			// legitimate accessor family sharing one VBA member name.
			// Accessor uniqueness is governed by
			// validatePropertyAccessorFamilies, which reports the specific
			// accessor that was duplicated.
			if member.InvokeKind != InvokePropertyGet && member.InvokeKind != InvokePropertyPut && member.InvokeKind != InvokePropertyPutRef {
				memberKey := strings.ToLower(memberName) + "|" + strings.ToLower(string(member.InvokeKind))
				if _, exists := seenMembers[memberKey]; exists {
					return fmt.Errorf("type %q contains duplicate member %q (%s)", name, memberName, member.InvokeKind)
				}
				seenMembers[memberKey] = struct{}{}
			}
			// Keep this accessor-specific guard adjacent to generic parameter
			// validation: the setter's final value descriptor must not be
			// reported first as a normalized PARAMFLAGS mismatch.
			if member.InvokeKind == InvokePropertyPut || member.InvokeKind == InvokePropertyPutRef {
				if len(member.Parameters) == 0 {
					return fmt.Errorf("property %q accessor %s must declare a final value parameter", memberName, member.InvokeKind)
				}
				value := member.Parameters[len(member.Parameters)-1]
				if effectiveParameterDirection(value) == DirectionOut || effectiveParameterDirection(value) == DirectionInOut ||
					(value.HasParamFlags && value.ParamFlags&(ParamFlagOut|ParamFlagRetval|ParamFlagLCID) != 0) {
					return fmt.Errorf("property %q accessor %s final value parameter must be input-only", memberName, member.InvokeKind)
				}
			}
			for _, parameter := range member.Parameters {
				if strings.TrimSpace(parameter.Name) == "" {
					return fmt.Errorf("member %q.%q contains a parameter with an empty name", name, memberName)
				}
				if parameter.Direction != "" && !validParameterDirection(parameter.Direction) {
					return fmt.Errorf("member %q.%q parameter %q has invalid direction %q", name, memberName, parameter.Name, parameter.Direction)
				}
				effectiveDirection := effectiveParameterDirection(parameter)
				if (effectiveDirection == DirectionOut || effectiveDirection == DirectionInOut) && !parameter.ByReference && !parameter.IsLCID {
					return fmt.Errorf("member %q.%q parameter %q has direction %q but is not ByRef", name, memberName, parameter.Name, effectiveDirection)
				}
				if parameter.IsRetval && parameter.IsLCID {
					return fmt.Errorf("member %q.%q parameter %q cannot be both retval and LCID", name, memberName, parameter.Name)
				}
				if parameter.HasParamFlags {
					flags := parameter.ParamFlags
					if unknown := flags &^ ParamFlagKnownMask; unknown != 0 {
						return fmt.Errorf("member %q.%q parameter %q has unsupported PARAMFLAGS bits 0x%x", name, memberName, parameter.Name, unknown)
					}
					directionFlags := flags & (ParamFlagIn | ParamFlagOut)
					if directionFlags != 0 {
						expected := DirectionIn
						switch directionFlags {
						case ParamFlagOut:
							expected = DirectionOut
						case ParamFlagIn | ParamFlagOut:
							expected = DirectionInOut
						}
						if parameter.Direction != "" && parameter.Direction != expected {
							return fmt.Errorf("member %q.%q parameter %q direction %q conflicts with PARAMFLAGS direction %q", name, memberName, parameter.Name, parameter.Direction, expected)
						}
					}
					if parameter.Optional != (flags&ParamFlagOptional != 0) ||
						parameter.HasDefault != (flags&ParamFlagHasDefault != 0) ||
						parameter.IsRetval != (flags&ParamFlagRetval != 0) ||
						parameter.IsLCID != (flags&ParamFlagLCID != 0) {
						return fmt.Errorf("member %q.%q parameter %q normalized metadata conflicts with PARAMFLAGS 0x%x", name, memberName, parameter.Name, flags)
					}
				}
				if parameter.HasDefault && !parameter.Optional {
					return fmt.Errorf("member %q.%q parameter %q has a default but is not Optional", name, memberName, parameter.Name)
				}
				if parameter.IsParamArray && parameter.Optional {
					return fmt.Errorf("member %q.%q ParamArray parameter %q cannot be Optional", name, memberName, parameter.Name)
				}
			}
		}
	}
	seenConstants := make(map[string]struct{}, len(l.Constants))
	for _, constant := range l.Constants {
		name := strings.TrimSpace(constant.Name)
		if name == "" {
			return fmt.Errorf("type library %q contains a constant with an empty name", l.Name)
		}
		if constant.Kind != MemberConstant {
			return fmt.Errorf("type library %q global member %q is not a constant", l.Name, name)
		}
		key := strings.ToLower(name)
		if _, exists := seenConstants[key]; exists {
			return fmt.Errorf("type library %q contains duplicate constant %q", l.Name, name)
		}
		seenConstants[key] = struct{}{}
	}
	return nil
}

func validTypeKind(kind TypeKind) bool {
	return kind == KindEnum || kind == KindRecord || kind == KindInterface ||
		kind == KindDispatch || kind == KindCoClass || kind == KindAlias || kind == KindModule || kind == KindUnion
}

func validMemberKind(kind MemberKind) bool {
	return kind == MemberMethod || kind == MemberProperty || kind == MemberConstant
}

func validInvokeKind(kind InvokeKind) bool {
	return kind == InvokeMethod || kind == InvokePropertyGet ||
		kind == InvokePropertyPut || kind == InvokePropertyPutRef
}

func effectiveParameterDirection(parameter Parameter) ParameterDirection {
	if parameter.Direction != "" || !parameter.HasParamFlags {
		return parameter.Direction
	}
	switch parameter.ParamFlags & (ParamFlagIn | ParamFlagOut) {
	case ParamFlagIn:
		return DirectionIn
	case ParamFlagOut:
		return DirectionOut
	case ParamFlagIn | ParamFlagOut:
		return DirectionInOut
	default:
		return ""
	}
}

func validParameterDirection(direction ParameterDirection) bool {
	return direction == DirectionIn || direction == DirectionOut || direction == DirectionInOut
}

// Identity returns this type's library-qualified identity.
func (t *Type) Identity(library Identity) TypeIdentity {
	if t == nil {
		return TypeIdentity{Library: library}
	}
	return TypeIdentity{Library: library, GUID: t.GUID, Name: t.Name, Kind: t.Kind}
}

// ResolveTypeReference follows aliases declared in this library. A terminal
// name not declared locally is returned as an unresolved external or intrinsic
// type name; callers can compare it without pretending it belongs to this
// library. Alias cycles and aliases without a target are reported.
func (l *Library) ResolveTypeReference(name string) (canonical string, resolved *Type, err error) {
	if l == nil {
		return "", nil, fmt.Errorf("type library is nil")
	}
	current := strings.TrimSpace(name)
	if current == "" {
		return "", nil, fmt.Errorf("type reference is empty")
	}
	seen := make(map[string]bool)
	aliasDepth := 0
	for {
		key := strings.ToLower(current)
		if seen[key] {
			return "", nil, fmt.Errorf("type alias cycle at %q", current)
		}
		seen[key] = true
		typ, ok := l.FindType(current)
		if !ok {
			return strings.ToLower(current), nil, nil
		}
		if typ.Kind != KindAlias {
			return typ.Identity(l.Identity).Key(), typ, nil
		}
		aliasDepth++
		if aliasDepth > maxTypeAliasResolutionDepth {
			return "", nil, fmt.Errorf("type alias resolution exceeds maximum depth %d", maxTypeAliasResolutionDepth)
		}
		target := strings.TrimSpace(typ.BaseType)
		if target == "" {
			return "", nil, fmt.Errorf("type alias %q has no base type", typ.Name)
		}
		if typ.BaseTypeLibrary != nil {
			return "", nil, fmt.Errorf("type alias %q requires cross-library resolution", typ.Name)
		}
		current = target
	}
}

// FindType performs VBA-style case-insensitive type-name lookup.
func (l *Library) FindType(name string) (*Type, bool) {
	if l == nil {
		return nil, false
	}
	for i := range l.Types {
		if strings.EqualFold(l.Types[i].Name, name) {
			return &l.Types[i], true
		}
	}
	return nil, false
}

// ResolveEnumValue resolves a named constant from an enum in this library.
// Local aliases are followed before checking the terminal type. External aliases
// require ResolveTypeReferenceWithProvider and are intentionally not guessed here.
func (l *Library) ResolveEnumValue(enumName, memberName string) (any, error) {
	if l == nil {
		return nil, fmt.Errorf("enum resolver: type library is nil")
	}
	if strings.TrimSpace(memberName) == "" {
		return nil, fmt.Errorf("enum resolver: member name is empty")
	}
	_, enumType, err := l.ResolveTypeReference(enumName)
	if err != nil {
		return nil, fmt.Errorf("resolve enum %q: %w", enumName, err)
	}
	if enumType == nil {
		return nil, fmt.Errorf("enum %q is not declared in type library %q", enumName, l.Name)
	}
	return resolveEnumMemberValue(enumType, memberName)
}


// resolveEnumMemberValue performs case-insensitive member lookup after the
// declaring enum has already been resolved to its canonical type identity.
func resolveEnumMemberValue(enumType *Type, memberName string) (any, error) {
	if enumType == nil || enumType.Kind != KindEnum {
		return nil, fmt.Errorf("resolved type is not an enum")
	}
	for i := range enumType.Members {
		member := &enumType.Members[i]
		if !strings.EqualFold(strings.TrimSpace(member.Name), strings.TrimSpace(memberName)) {
			continue
		}
		if member.Kind != MemberConstant {
			return nil, fmt.Errorf("enum %q member %q is %s, not a constant", enumType.Name, member.Name, member.Kind)
		}
		if member.Value == nil {
			return nil, fmt.Errorf("enum %q member %q has no constant value", enumType.Name, member.Name)
		}
		return member.Value, nil
	}
	return nil, fmt.Errorf("enum %q has no member %q", enumType.Name, memberName)
}

// FindDefaultMember returns the default member accessor for the requested
// invocation kind. A type may represent one default property with multiple
// accessors (Get/Put/PutRef); callers must still request the correct kind.
func (t *Type) FindDefaultMember(invokeKind InvokeKind) (*Member, bool) {
	if t == nil {
		return nil, false
	}
	for i := range t.Members {
		member := &t.Members[i]
		if member.DefaultMember && member.InvokeKind == invokeKind {
			return member, true
		}
	}
	return nil, false
}

// FindMember performs case-insensitive lookup within a type.
// If a property has multiple Automation accessors, this preserves the
// historical first-match behavior; callers that need a specific accessor
// must use FindMemberByInvokeKind.
func (t *Type) FindMember(name string) (*Member, bool) {
	if t == nil {
		return nil, false
	}
	for i := range t.Members {
		if strings.EqualFold(t.Members[i].Name, name) {
			return &t.Members[i], true
		}
	}
	return nil, false
}

// FindMemberByInvokeKind resolves one Automation accessor without conflating
// Property Get, Let, and Set entries that share the same VBA source name.
func (t *Type) FindMemberByInvokeKind(name string, invokeKind InvokeKind) (*Member, bool) {
	if t == nil || !validInvokeKind(invokeKind) {
		return nil, false
	}
	for i := range t.Members {
		member := &t.Members[i]
		if strings.EqualFold(member.Name, name) && member.InvokeKind == invokeKind {
			return member, true
		}
	}
	return nil, false
}

// FindPropertyAccessors returns the available Get, Let, and Set descriptors
// for a property name. Missing accessors are nil; returned members point into
// the type's member slice and must not be retained across mutations.
func (t *Type) FindPropertyAccessors(name string) (get, let, set *Member) {
	if t == nil {
		return nil, nil, nil
	}
	for i := range t.Members {
		member := &t.Members[i]
		if !strings.EqualFold(member.Name, name) {
			continue
		}
		switch member.InvokeKind {
		case InvokePropertyGet:
			get = member
		case InvokePropertyPut:
			let = member
		case InvokePropertyPutRef:
			set = member
		}
	}
	return get, let, set
}


// validatePropertyAccessorFamilies checks the shared dispatch identity and
// index-argument contract of Property Get/Put/PutRef descriptors.
func validatePropertyAccessorFamilies(library *Library, typ *Type) error {
	if typ == nil {
		return nil
	}
	type accessorFamily struct {
		name string
		get  *Member
		put  *Member
		putRef *Member
	}
	families := make(map[string]*accessorFamily)
	for index := range typ.Members {
		member := &typ.Members[index]
		if member.InvokeKind != InvokePropertyGet &&
			member.InvokeKind != InvokePropertyPut &&
			member.InvokeKind != InvokePropertyPutRef {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(member.Name))
		family := families[key]
		if family == nil {
			family = &accessorFamily{name: member.Name}
			families[key] = family
		}
		switch member.InvokeKind {
		case InvokePropertyGet:
			if family.get != nil {
				return fmt.Errorf("property %q declares more than one Property Get accessor", family.name)
			}
			family.get = member
		case InvokePropertyPut:
			if family.put != nil {
				return fmt.Errorf("property %q declares more than one Property Let accessor", family.name)
			}
			family.put = member
		case InvokePropertyPutRef:
			if family.putRef != nil {
				return fmt.Errorf("property %q declares more than one Property Set accessor", family.name)
			}
			family.putRef = member
		}
	}
	for _, family := range families {
		// Property Let assigns a value of the property's declared value
		// type. When both descriptors carry type information, its final
		// value parameter must agree with Property Get's return type.
		// Property Set is deliberately excluded: COM reference assignment
		// metadata may use an interface type while the getter exposes a
		// dispatch/variant-compatible return descriptor.
		if family.get != nil && family.put != nil {
			getterType := strings.TrimSpace(family.get.ReturnType)
			putParameters := visibleAutomationPropertyParameters(family.put)
			if getterType != "" && len(putParameters) > 0 {
				putValue := putParameters[len(putParameters)-1]
				putType := strings.TrimSpace(putValue.Type)
				if putType != "" && !sameAutomationTypeIdentity(library,
					getterType, family.get.ReturnTypeLibrary, putType, putValue.TypeLibrary) {
					return fmt.Errorf("property %q Property Get return type %q differs from Property Let value type %q",
						family.name, getterType, putType)
				}
			}
		}
		for _, setter := range []*Member{family.put, family.putRef} {
			if setter == nil {
				continue
			}
			if len(setter.Parameters) == 0 {
				return fmt.Errorf("property %q accessor %s must declare a final value parameter", family.name, setter.InvokeKind)
			}
			// The final descriptor parameter is the assigned value. Do not
			// discard a trailing retval/LCID slot before validating its role.
			value := setter.Parameters[len(setter.Parameters)-1]
			direction := effectiveParameterDirection(value)
			if direction == DirectionOut || direction == DirectionInOut ||
				(value.HasParamFlags && value.ParamFlags&(ParamFlagOut|ParamFlagRetval|ParamFlagLCID) != 0) {
				return fmt.Errorf("property %q accessor %s final value parameter must be input-only", family.name, setter.InvokeKind)
			}
			if value.Optional || value.HasDefault || value.IsParamArray {
				return fmt.Errorf("property %q accessor %s final value parameter must be input-only and required", family.name, setter.InvokeKind)
			}
		}
		var accessors []*Member
		for _, member := range []*Member{family.get, family.put, family.putRef} {
			if member != nil {
				accessors = append(accessors, member)
			}
		}
		if len(accessors) < 2 {
			continue
		}
		for _, member := range accessors[1:] {
			canonical := accessors[0]
			if canonical.HasDISPID && member.HasDISPID && canonical.DISPID != member.DISPID {
				return fmt.Errorf("property %q accessors have different DISPIDs (%d and %d)",
					family.name, canonical.DISPID, member.DISPID)
			}
			if !sameAutomationPropertyIndexParameters(library, accessors[0], member) {
				return fmt.Errorf("property %q accessor %s has an incompatible index parameter contract",
					family.name, member.InvokeKind)
			}
		}
	}
	return nil
}

// sameAutomationTypeReference compares local types by library-qualified
// identity and resolves aliases before comparing. Intrinsic or external names
// that are not declared in this snapshot use case-insensitive name matching.
func sameAutomationTypeReference(library *Library, left, right string) bool {
	if library == nil {
		return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
	}
	// Validate() has no provider and therefore cannot resolve explicit
	// cross-library aliases. Defer those comparisons to provider-aware
	// validation rather than accidentally resolving a same-named local type.
	if hasExternalAliasReference(library, left) || hasExternalAliasReference(library, right) {
		return true
	}
	leftKey, _, leftErr := library.ResolveTypeReference(left)
	rightKey, _, rightErr := library.ResolveTypeReference(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return leftKey == rightKey
}

// sameAutomationTypeIdentity compares both the textual type and any explicit
// external Type Library qualification. An explicit qualifier on only one
// side is a real identity mismatch, even when the short names are equal.
func sameAutomationTypeIdentity(library *Library, leftName string, leftLibrary *Identity, rightName string, rightLibrary *Identity) bool {
	if leftLibrary != nil || rightLibrary != nil {
		return leftLibrary != nil && rightLibrary != nil &&
			leftLibrary.Key() == rightLibrary.Key() &&
			strings.EqualFold(strings.TrimSpace(leftName), strings.TrimSpace(rightName))
	}
	return sameAutomationTypeReference(library, leftName, rightName)
}

func hasExternalAliasReference(library *Library, name string) bool {
	if library == nil {
		return false
	}
	seen := make(map[string]bool)
	aliasDepth := 0
	for {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" || seen[key] {
			return false
		}
		seen[key] = true
		typ, ok := library.FindType(name)
		if !ok || typ.Kind != KindAlias {
			return false
		}
		aliasDepth++
		if aliasDepth > maxTypeAliasResolutionDepth {
			return false
		}
		if typ.BaseTypeLibrary != nil {
			return true
		}
		name = typ.BaseType
	}
}

// sameAutomationPropertyIndexParameters ignores the final value parameter
// of Put/PutRef and metadata-only LCID/retval slots. The value types of Put
// and PutRef are intentionally not compared: COM providers may expose
// distinct scalar/reference assignment descriptors for one logical property.
func sameAutomationPropertyIndexParameters(library *Library, left, right *Member) bool {
	leftParameters, rightParameters := visibleAutomationPropertyParameters(left), visibleAutomationPropertyParameters(right)
	if left.InvokeKind == InvokePropertyPut || left.InvokeKind == InvokePropertyPutRef {
		if len(leftParameters) == 0 {
			return false
		}
		leftParameters = leftParameters[:len(leftParameters)-1]
	}
	if right.InvokeKind == InvokePropertyPut || right.InvokeKind == InvokePropertyPutRef {
		if len(rightParameters) == 0 {
			return false
		}
		rightParameters = rightParameters[:len(rightParameters)-1]
	}
	if len(leftParameters) != len(rightParameters) {
		return false
	}
	for index := range leftParameters {
		l, r := leftParameters[index], rightParameters[index]
		// Parameter names are part of the source-visible Automation
		// contract: named arguments are resolved against the selected
		// accessor, so a getter/setter family must expose the same names.
		if !strings.EqualFold(strings.TrimSpace(l.Name), strings.TrimSpace(r.Name)) ||
			!sameAutomationTypeIdentity(library, l.Type, l.TypeLibrary, r.Type, r.TypeLibrary) ||
			l.Direction != r.Direction ||
			l.ByReference != r.ByReference ||
			l.Optional != r.Optional ||
			l.HasDefault != r.HasDefault ||
			!reflect.DeepEqual(l.Default, r.Default) ||
			l.IsParamArray != r.IsParamArray {
			return false
		}
	}
	return true
}


// visibleAutomationPropertyParameters removes metadata-only COM slots while
// preserving the order of source-visible arguments.
func visibleAutomationPropertyParameters(member *Member) []Parameter {
	if member == nil {
		return nil
	}
	parameters := make([]Parameter, 0, len(member.Parameters))
	for _, parameter := range member.Parameters {
		if parameter.IsLCID || parameter.IsRetval {
			continue
		}
		parameters = append(parameters, parameter)
	}
	return parameters
}


// FindVariable returns a module-level variable by case-insensitive name.
func (l *Library) FindVariable(name string) (*Variable, bool) {
	if l == nil {
		return nil, false
	}
	for i := range l.Variables {
		if strings.EqualFold(l.Variables[i].Name, name) {
			return &l.Variables[i], true
		}
	}
	return nil, false
}

// FindVariable returns a type-level variable by case-insensitive name.
func (t *Type) FindVariable(name string) (*Variable, bool) {
	if t == nil {
		return nil, false
	}
	for i := range t.Variables {
		if strings.EqualFold(t.Variables[i].Name, name) {
			return &t.Variables[i], true
		}
	}
	return nil, false
}

// validateVariables checks VARDESC identity and explicit external type qualifiers.
func validateVariables(owner string, variables []Variable, references map[string]struct{}) error {
	seen := make(map[string]struct{}, len(variables))
	for _, variable := range variables {
		name := strings.TrimSpace(variable.Name)
		if name == "" {
			return fmt.Errorf("%s contains a variable with an empty name", owner)
		}
		if strings.TrimSpace(variable.Type) == "" {
			return fmt.Errorf("%s variable %q has an empty type", owner, name)
		}
		switch variable.Kind {
		case VariablePerInstance, VariableStatic, VariableConstant, VariableDispatch:
		default:
			return fmt.Errorf("%s variable %q has invalid VARKIND %q", owner, name, variable.Kind)
		}
		if variable.Kind == VariableConstant && !variable.HasValue {
			return fmt.Errorf("%s constant variable %q has no value", owner, name)
		}
		if unknown := variable.Flags &^ VarFlagKnownMask; unknown != 0 {
			return fmt.Errorf("%s variable %q has unsupported VARFLAGS bits 0x%x", owner, name, unknown)
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("%s contains duplicate variable %q", owner, name)
		}
		seen[key] = struct{}{}
		if variable.TypeLibrary != nil {
			if _, declared := references[variable.TypeLibrary.Key()]; !declared {
				return fmt.Errorf("%s variable %q references undeclared type library %q", owner, name, variable.TypeLibrary.Key())
			}
		}
	}
	return nil
}
