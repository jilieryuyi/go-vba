// Package typelib defines a host-neutral representation of Automation type libraries.
package typelib

import (
	"fmt"
	"strings"
)

// Identity uniquely identifies a registered type library.
type Identity struct {
	GUID    string
	Version string
	LCID    string
}

// Key returns a stable, case-insensitive identity key.
func (i Identity) Key() string {
	return strings.ToLower(strings.TrimSpace(i.GUID)) + "|" +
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
	Name         string
	Type         string
	Direction    ParameterDirection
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

// Member describes a method, property, or constant exported by a type.
type Member struct {
	Name       string
	Kind       MemberKind
	InvokeKind InvokeKind
	DISPID     int32
	HasDISPID  bool
	ReturnType string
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

// Type describes one named type exported by a library.
type Type struct {
	Name              string
	Kind              TypeKind
	GUID              string
	BaseType          string
	DefaultInterface  string
	SourceInterface   bool
	SourceInterfaces  []string
	Hidden            bool
	Restricted        bool
	Members           []Member
}

// Clone returns an independent copy of a type definition, including
// parameter and source-interface slices.
func (t *Type) Clone() *Type {
	if t == nil {
		return nil
	}
	clone := *t
	clone.Members = cloneMembers(t.Members)
	if t.SourceInterfaces != nil {
		clone.SourceInterfaces = append([]string(nil), t.SourceInterfaces...)
	}
	return &clone
}

// Library is a normalized, host-neutral type-library snapshot.
type Library struct {
	Identity    Identity
	Name        string
	Major       uint16
	Minor       uint16
	LCID        string
	Types       []Type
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
	seenTypes := make(map[string]struct{}, len(l.Types))
	for _, typ := range l.Types {
		name := strings.TrimSpace(typ.Name)
		if name == "" {
			return fmt.Errorf("type library %q contains a type with an empty name", l.Name)
		}
		if !validTypeKind(typ.Kind) {
			return fmt.Errorf("type library %q type %q has invalid kind %q", l.Name, name, typ.Kind)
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
		seenMembers := make(map[string]struct{}, len(typ.Members))
		defaultMemberName := ""
		for _, member := range typ.Members {
			retvalCount := 0
			for _, parameter := range member.Parameters {
				if !parameter.IsRetval { continue }
				retvalCount++
				if parameter.Direction != DirectionOut || parameter.Optional || parameter.HasDefault || parameter.IsParamArray {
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
			// Automation properties are represented by separate FUNCDESC
			// entries for the same source-level name (propget, propput and
			// propputref). Reject duplicate dispatch identities, not the
			// legitimate accessor family sharing one VBA member name.
			memberKey := strings.ToLower(memberName) + "|" + strings.ToLower(string(member.InvokeKind))
			if _, exists := seenMembers[memberKey]; exists {
				return fmt.Errorf("type %q contains duplicate member %q (%s)", name, memberName, member.InvokeKind)
			}
			seenMembers[memberKey] = struct{}{}
			for _, parameter := range member.Parameters {
				if strings.TrimSpace(parameter.Name) == "" {
					return fmt.Errorf("member %q.%q contains a parameter with an empty name", name, memberName)
				}
				if parameter.Direction != "" && !validParameterDirection(parameter.Direction) {
					return fmt.Errorf("member %q.%q parameter %q has invalid direction %q", name, memberName, parameter.Name, parameter.Direction)
				}
				if (parameter.Direction == DirectionOut || parameter.Direction == DirectionInOut) && !parameter.ByReference && !parameter.IsRetval && !parameter.IsLCID {
					return fmt.Errorf("member %q.%q parameter %q has direction %q but is not ByRef", name, memberName, parameter.Name, parameter.Direction)
				}
				if parameter.IsRetval && parameter.IsLCID {
					return fmt.Errorf("member %q.%q parameter %q cannot be both retval and LCID", name, memberName, parameter.Name)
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
		kind == KindDispatch || kind == KindCoClass || kind == KindAlias || kind == KindModule
}

func validMemberKind(kind MemberKind) bool {
	return kind == MemberMethod || kind == MemberProperty || kind == MemberConstant
}

func validInvokeKind(kind InvokeKind) bool {
	return kind == InvokeMethod || kind == InvokePropertyGet ||
		kind == InvokePropertyPut || kind == InvokePropertyPutRef
}

func validParameterDirection(direction ParameterDirection) bool {
	return direction == DirectionIn || direction == DirectionOut || direction == DirectionInOut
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
