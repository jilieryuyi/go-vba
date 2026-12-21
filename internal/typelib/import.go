package typelib

import (
	"fmt"
	"strings"
)

// IMPLTYPEFLAGS values from OLE Automation TYPEFLAGS/IMPLTYPEFLAGS.
// They are kept as portable constants so importers need not depend on Windows.
const (
	ImplTypeFlagDefault       uint16 = 0x1
	ImplTypeFlagSource        uint16 = 0x2
	ImplTypeFlagRestricted    uint16 = 0x4
	ImplTypeFlagDefaultVTable uint16 = 0x8
)

// PARAMFLAG values from OLE Automation. ParamFlags retains the complete raw bitset.
const (
	ParamFlagIn         uint16 = 0x0001
	ParamFlagOut        uint16 = 0x0002
	ParamFlagLCID       uint16 = 0x0004
	ParamFlagRetval     uint16 = 0x0008
	ParamFlagOptional   uint16 = 0x0010
	ParamFlagHasDefault uint16 = 0x0020
	ParamFlagHasCustData uint16 = 0x0040
	ParamFlagKnownMask  uint16 = ParamFlagIn | ParamFlagOut | ParamFlagLCID | ParamFlagRetval | ParamFlagOptional | ParamFlagHasDefault | ParamFlagHasCustData
)

// FUNCFLAGS values from OLE Automation. FunctionFlags retains the raw bitset.
const (
	FuncFlagRestricted    uint16 = 0x0001
	FuncFlagSource        uint16 = 0x0002
	FuncFlagBindable      uint16 = 0x0004
	FuncFlagRequestEdit   uint16 = 0x0008
	FuncFlagDisplayBind   uint16 = 0x0010
	FuncFlagDefaultBind   uint16 = 0x0020
	FuncFlagHidden        uint16 = 0x0040
	FuncFlagUsesGetLastError uint16 = 0x0080
	FuncFlagDefaultCollelem uint16 = 0x0100
	FuncFlagUIDefault     uint16 = 0x0200
	FuncFlagNonBrowsable  uint16 = 0x0400
	FuncFlagReplaceable   uint16 = 0x0800
	FuncFlagImmediateBind uint16 = 0x1000
)

// FuncFlagKnownMask contains the documented FUNCFLAGS bits through FIMMEDIATEBIND.
const FuncFlagKnownMask uint16 = FuncFlagRestricted | FuncFlagSource | FuncFlagBindable |
	FuncFlagRequestEdit | FuncFlagDisplayBind | FuncFlagDefaultBind | FuncFlagHidden |
	FuncFlagUsesGetLastError | FuncFlagDefaultCollelem | FuncFlagUIDefault |
	FuncFlagNonBrowsable | FuncFlagReplaceable | FuncFlagImmediateBind

// VARFLAGS values from OLE Automation. Raw bits are also retained on Variable.
const (
	VarFlagReadOnly        uint16 = 0x0001
	VarFlagSource          uint16 = 0x0002
	VarFlagBindable        uint16 = 0x0004
	VarFlagRequestEdit     uint16 = 0x0008
	VarFlagDisplayBind     uint16 = 0x0010
	VarFlagDefaultBind     uint16 = 0x0020
	VarFlagHidden          uint16 = 0x0040
	VarFlagRestricted      uint16 = 0x0080
	VarFlagDefaultCollelem uint16 = 0x0100
	VarFlagUIDefault       uint16 = 0x0200
	VarFlagNonBrowsable    uint16 = 0x0400
	VarFlagReplaceable     uint16 = 0x0800
	VarFlagImmediateBind   uint16 = 0x1000
)

// VarFlagKnownMask contains every documented VARFLAGS bit through FIMMEDIATEBIND.
const VarFlagKnownMask uint16 = VarFlagReadOnly | VarFlagSource | VarFlagBindable |
	VarFlagRequestEdit | VarFlagDisplayBind | VarFlagDefaultBind | VarFlagHidden |
	VarFlagRestricted | VarFlagDefaultCollelem | VarFlagUIDefault | VarFlagNonBrowsable |
	VarFlagReplaceable | VarFlagImmediateBind

// LibraryDescriptor is the host-neutral input to the Type Library importer.
// A Windows adapter may populate it from ITypeLib/ITypeInfo; tests and other
// hosts can construct it directly without COM dependencies.
type LibraryDescriptor struct {
	Identity   Identity
	Name       string
	Major      uint16
	Minor      uint16
	LCID       string
	References []Identity
	Types      []TypeDescriptor
	Variables  []VariableDescriptor
	Constants  []FunctionDescriptor
}

// TypeDescriptor represents the normalized fields obtained from TYPEATTR and
// the associated ITypeInfo member/implementation descriptors.
type TypeDescriptor struct {
	Name             string
	Kind             TypeKind
	GUID             string
	BaseType         string
	BaseTypeLibrary  *Identity
	DefaultInterface *TypeReference
	SourceInterface  bool
	Hidden           bool
	Restricted       bool
	Members          []FunctionDescriptor
	ImplementedTypes []ImplementedTypeDescriptor
	Variables        []VariableDescriptor
}

// VariableDescriptor represents a VARDESC entry from a type or module.
type VariableDescriptor struct {
	Name        string
	Type        string
	TypeLibrary *Identity
	Kind        VariableKind
	Flags       uint16
	Value       any
	HasValue    bool
	HelpString  string
}

// FunctionDescriptor represents a FUNCDESC entry.
type FunctionDescriptor struct {
	Name              string
	Kind              MemberKind
	InvokeKind        InvokeKind
	CallingConvention CallingConvention
	CallingConventionCode int32
	HasCallingConventionCode bool
	FunctionFlags uint16
	OptionalParameterCount int16
	VTableOffset int16
	HasVTableOffset bool
	DISPID            int32
	HasDISPID         bool
	ReturnType        string
	ReturnTypeLibrary *Identity
	Parameters        []ParameterDescriptor
	Value             any
	HelpString        string
	Hidden            bool
	Restricted        bool
	DefaultMember     bool
}

// ParameterDescriptor is the host-neutral projection of ELEMDESC/PARAMDESC.
type ParameterDescriptor struct {
	Name         string
	Type         string
	TypeLibrary  *Identity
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

// ImplementedTypeDescriptor represents one GetRefTypeOfImplType relationship
// together with its IMPLTYPEFLAGS.
type ImplementedTypeDescriptor struct {
	Reference TypeReference
	Flags     uint16
}

// ImportLibrary converts host-provided descriptors into a validated,
// independent Type Library snapshot. It deliberately performs no COM calls,
// registry access, or platform-specific type inspection.
func ImportLibrary(descriptor LibraryDescriptor) (*Library, error) {
	library := &Library{
		Identity: descriptor.Identity,
		Name: descriptor.Name,
		Major: descriptor.Major,
		Minor: descriptor.Minor,
		LCID: descriptor.LCID,
		References: append([]Identity(nil), descriptor.References...),
		Types: make([]Type, 0, len(descriptor.Types)),
		Constants: importMembers(descriptor.Constants),
		Variables: importVariables(descriptor.Variables),
	}
	for _, source := range descriptor.Types {
		if strings.TrimSpace(source.Name) == "" {
			return nil, fmt.Errorf("type library importer: type name is empty")
		}
		typ := Type{
			Name: source.Name,
			Kind: source.Kind,
			GUID: source.GUID,
			BaseType: source.BaseType,
			Hidden: source.Hidden,
			Restricted: source.Restricted,
			SourceInterface: source.SourceInterface,
			Members: importMembers(source.Members),
			Variables: importVariables(source.Variables),
		}
		if source.BaseTypeLibrary != nil {
			identity := *source.BaseTypeLibrary
			typ.BaseTypeLibrary = &identity
		}
		if source.DefaultInterface != nil {
			reference := cloneTypeReference(*source.DefaultInterface)
			typ.DefaultInterfaceRef = &reference
			typ.DefaultInterface = reference.Name
		}
		for _, implemented := range source.ImplementedTypes {
			const knownFlags = ImplTypeFlagDefault | ImplTypeFlagSource | ImplTypeFlagRestricted | ImplTypeFlagDefaultVTable
			if unknown := implemented.Flags &^ knownFlags; unknown != 0 {
				return nil, fmt.Errorf("type library importer: CoClass/type %q has unknown IMPLTYPEFLAGS bits 0x%x", typ.Name, unknown)
			}
			reference := cloneTypeReference(implemented.Reference)
			flags := implemented.Flags
			relationship := ImplementedInterface{
				Reference: reference,
				Default: flags&ImplTypeFlagDefault != 0,
				Source: flags&ImplTypeFlagSource != 0,
				Restricted: flags&ImplTypeFlagRestricted != 0,
				DefaultVTable: flags&ImplTypeFlagDefaultVTable != 0,
			}
			typ.ImplementedInterfaces = append(typ.ImplementedInterfaces, relationship)
			if relationship.Default {
				if typ.DefaultInterfaceRef != nil &&
					(!strings.EqualFold(typ.DefaultInterfaceRef.Name, reference.Name) ||
						!sameOptionalIdentity(typ.DefaultInterfaceRef.Library, reference.Library)) {
					return nil, fmt.Errorf("type library importer: CoClass %q has conflicting default interface descriptors", typ.Name)
				}
				typ.DefaultInterface = reference.Name
				typ.DefaultInterfaceRef = typeReferencePointer(reference)
			}
			if relationship.Source {
				typ.SourceInterfaceRefs = append(typ.SourceInterfaceRefs, reference)
				typ.SourceInterfaces = append(typ.SourceInterfaces, reference.Name)
			}
		}
		library.Types = append(library.Types, typ)
	}
	if err := library.Validate(); err != nil {
		return nil, fmt.Errorf("type library importer: %w", err)
	}
	return library.Clone(), nil
}

func importVariables(descriptors []VariableDescriptor) []Variable {
	if descriptors == nil {
		return nil
	}
	variables := make([]Variable, len(descriptors))
	for i, source := range descriptors {
		variable := Variable{
			Name: source.Name,
			Type: source.Type,
			Kind: source.Kind,
			Flags: source.Flags,
			Value: source.Value,
			HasValue: source.HasValue,
			HelpString: source.HelpString,
		}
		if source.TypeLibrary != nil {
			identity := *source.TypeLibrary
			variable.TypeLibrary = &identity
		}
		variables[i] = variable
	}
	return variables
}

func importMembers(descriptors []FunctionDescriptor) []Member {
	if descriptors == nil {
		return nil
	}
	members := make([]Member, len(descriptors))
	for i, source := range descriptors {
		callingConvention := source.CallingConvention
		if callingConvention == "" && source.HasCallingConventionCode {
			callingConvention = callingConventionFromCode(source.CallingConventionCode)
		}
		member := Member{
			Name: source.Name,
			Kind: source.Kind,
			InvokeKind: source.InvokeKind,
			CallingConvention: callingConvention,
			CallingConventionCode: source.CallingConventionCode,
			HasCallingConventionCode: source.HasCallingConventionCode,
			FunctionFlags: source.FunctionFlags,
			OptionalParameterCount: source.OptionalParameterCount,
			VTableOffset: source.VTableOffset,
			HasVTableOffset: source.HasVTableOffset,
			DISPID: source.DISPID,
			HasDISPID: source.HasDISPID,
			ReturnType: source.ReturnType,
			Value: source.Value,
			HelpString: source.HelpString,
			Hidden: source.Hidden || source.FunctionFlags&FuncFlagHidden != 0,
			Restricted: source.Restricted || source.FunctionFlags&FuncFlagRestricted != 0,
			DefaultMember: source.DefaultMember,
		}
		if source.ReturnTypeLibrary != nil {
			identity := *source.ReturnTypeLibrary
			member.ReturnTypeLibrary = &identity
		}
		if source.Parameters != nil {
			member.Parameters = make([]Parameter, len(source.Parameters))
			for j, parameter := range source.Parameters {
				member.Parameters[j] = Parameter{
					Name: parameter.Name,
					Type: parameter.Type,
					Direction: parameter.Direction,
					ParamFlags: parameter.ParamFlags,
					HasParamFlags: parameter.HasParamFlags,
					Optional: parameter.Optional,
					ByReference: parameter.ByReference,
					HasDefault: parameter.HasDefault,
					Default: parameter.Default,
					IsRetval: parameter.IsRetval,
					IsLCID: parameter.IsLCID,
					IsParamArray: parameter.IsParamArray,
				}
				if parameter.HasParamFlags {
					flags := parameter.ParamFlags
					switch flags & (ParamFlagIn | ParamFlagOut) {
					case ParamFlagIn:
						member.Parameters[j].Direction = DirectionIn
					case ParamFlagOut:
						member.Parameters[j].Direction = DirectionOut
					case ParamFlagIn | ParamFlagOut:
						member.Parameters[j].Direction = DirectionInOut
					}
					member.Parameters[j].Optional = flags&ParamFlagOptional != 0
					member.Parameters[j].HasDefault = flags&ParamFlagHasDefault != 0
					member.Parameters[j].IsLCID = flags&ParamFlagLCID != 0
					member.Parameters[j].IsRetval = flags&ParamFlagRetval != 0
				}
				if parameter.TypeLibrary != nil {
					identity := *parameter.TypeLibrary
					member.Parameters[j].TypeLibrary = &identity
				}
			}
		}
		members[i] = member
	}
	return members
}

// callingConventionFromCode maps the portable CALLCONV numeric values used
// by FUNCDESC to their normalized names. Unknown values remain represented by
// CallingConventionCode; callers can still inspect the raw metadata.
func callingConventionFromCode(code int32) CallingConvention {
	switch code {
	case 0:
		return CallConventionFastCall
	case 1:
		return CallConventionCDecl
	case 2:
		return CallConventionPascal
	case 3:
		return CallConventionMacro
	case 4:
		return CallConventionStdCall
	case 5:
		return CallConventionFPFastCall
	case 6:
		return CallConventionSysCall
	case 7:
		return CallConventionMPW
	case 8:
		return CallConventionMPWCDecl
	case 9:
		return CallConventionPPC
	default:
		return ""
	}
}

func cloneTypeReference(reference TypeReference) TypeReference {
	if reference.Library != nil {
		identity := *reference.Library
		reference.Library = &identity
	}
	return reference
}

func typeReferencePointer(reference TypeReference) *TypeReference {
	clone := cloneTypeReference(reference)
	return &clone
}

func sameOptionalIdentity(left, right *Identity) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Key() == right.Key()
}
