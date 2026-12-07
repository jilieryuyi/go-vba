package runtime

import "errors"

// DispatchInvokeKind identifies the Automation operation requested from a
// host. Unknown is reserved for callers that have not resolved type-library
// metadata yet; adapters may reject it when they require an explicit kind.
type DispatchInvokeKind string

// DispatchPropertyPutDISPID is the reserved Automation DISPID for the value
// argument of a property assignment.
const DispatchPropertyPutDISPID int32 = -3

const (
	DispatchInvokeUnknown    DispatchInvokeKind = ""
	DispatchInvokeMethod     DispatchInvokeKind = "method"
	DispatchInvokePropertyGet DispatchInvokeKind = "property-get"
	DispatchInvokePropertyPut DispatchInvokeKind = "property-put"
	DispatchInvokePropertyPutRef DispatchInvokeKind = "property-put-ref"
)

// DispatchArgument is one argument slot in an Automation dispatch request.
// Missing is distinct from Empty/Null. Direction and Optional preserve
// signature metadata when available; Default is meaningful only when
// HasDefault is true. IsRetval marks a reserved COM [out, retval] slot: it is
// metadata only, is not supplied by VBA source, and its value is returned by
// DispatchMemberInvoker.InvokeDispatch rather than written through Reference.
// Value remains a Variant so runtime stays typelib-neutral.
type DispatchArgument struct {
	Name                          string
	// Named indicates that VBA source supplied this argument by parameter name.
	// Adapters resolve Name to an Automation named-argument DISPID.
	Named                         bool
	// IsPropertyValue marks the assigned-value slot of PropertyPut/PropertyPutRef.
	// COM adapters encode this slot with DISPID_PROPERTYPUT (-3).
	IsPropertyValue               bool
	Value                         Variant
	Missing                       bool
	ByReference                   bool
	Direction                     string
	Optional                      bool
	HasDefault                    bool
	Default                       Variant
	Variadic                      []Variant
	ParameterType                 string
	// ParameterTypeLibraryIdentity is the declaring Type Library identity
	// for a qualified parameter type; empty means local/intrinsic/unspecified.
	ParameterTypeLibraryIdentity string
	ParamFlags                    uint16
	HasParamFlags                 bool
	IsLCID                        bool
	IsRetval                      bool
	IsParamArray                  bool
	Reference                     DispatchReference
	// AutomationType optionally declares the COM base VARTYPE for a ByRef
	// argument. Zero means infer it from Value; VT_VARIANT permits replacement
	// of the complete Variant payload by the Automation server.
	AutomationType                AutomationVARTYPE
}

// DispatchRequest is the host-neutral invocation descriptor passed to an
// Automation adapter. The interpreter fills source-level fields immediately;
// a resolved external symbol can enrich library/type/DISPID/signature metadata
// without changing the adapter interface.
type DispatchRequest struct {
	LibraryIdentity            string
	LibraryName                string
	TypeName                   string
	// TypeIdentity is the canonical library-qualified identity of the
	// interface/dispatch type declaring MemberName. Empty preserves the
	// legacy name-only contract for source-level or manually built requests.
	TypeIdentity               string
	MemberName                 string
	ReturnType                 string
	// ReturnTypeLibraryIdentity qualifies ReturnType when it is declared by
	// another Type Library. Empty means local/intrinsic/unspecified.
	ReturnTypeLibraryIdentity string
	FunctionFlags              uint16
	CallingConvention          string
	CallingConventionCode      int32
	HasCallingConventionCode   bool
	OptionalParameterCount     int16
	DISPID                     int32
	HasDISPID                  bool
	InvokeKind                 DispatchInvokeKind
	Arguments                  []DispatchArgument
}

// DispatchMemberInvoker is the metadata-aware Automation adapter contract.
// Argument Variants (including Variadic items and Default values) are borrowed
// for the duration of InvokeDispatch. An adapter retaining them must clone
// their owned object references. The returned Variant transfers its owned
// object references to the caller and is the VBA-visible function result, including a COM
// [out, retval] value normalized by the provider. IsRetval argument slots are
// reserved metadata and must not be treated as ordinary source arguments.
// It is optional: existing MemberInvoker and NamedMemberInvoker implementations
// remain supported as compatibility fallbacks.
type DispatchMemberInvoker interface {
	InvokeDispatch(request DispatchRequest) (Variant, error)
}

// ErrDispatchReferenceWrite identifies a failed write through a caller-owned
// VBA storage reference, including declared-type conversion and assignment
// validation failures.
var ErrDispatchReferenceWrite = errors.New("external dispatch: caller reference write failed")

// DispatchReference exposes a caller-owned VBA storage location to an
// Automation adapter. Write applies the caller variable's declared VBA type,
// object-reference, and declaration-identity rules; conversion or assignment
// failures are returned without publishing a partially converted value. Writes
// are immediate: a successful write remains visible even if InvokeDispatch later
// returns an error or panics. This contract does not provide transactional
// rollback; adapters that need all-or-nothing behavior must stage their own
// changes and write only after the host operation succeeds.
// The interpreter applies the variable's declared type and object-reference rules.
type DispatchReference interface {
	Read() (Variant, error)
	Write(Variant) error
}

// DispatchReferenceIdentity is an optional capability for identifying aliases
// among DispatchReference wrappers. The returned value must be comparable,
// stable for the lifetime of one dispatch call, and unique to one physical
// caller-storage location within that call. Distinct locations must not share
// an identity, even if an adapter recycles native addresses or wrapper IDs
// after release; include a generation/token when the underlying handle can be
// reused. Identity maps are scoped to one BindAutomationDispatchReferences
// result and are not a process-wide object registry. Adapters can use this
// contract to preserve aliasing when distinct wrappers refer to one location.
type DispatchReferenceIdentity interface {
	DispatchReferenceIdentity() any
}

// AutomationEventReferenceIdentity is an optional adapter contract for event
// argument references. Distinct Go wrapper objects that expose the same
// comparable identity are treated as aliases by the interpreter's event
// ByRef snapshot and rollback transaction. The identity must be comparable,
// stable for the lifetime of one event dispatch, and unique to one physical
// caller-storage location within that dispatch. If native handles or IDs can
// be recycled, include a generation/token so unrelated locations cannot be
// mistaken for aliases. Implementations that do not provide this contract
// retain legacy behavior.
type AutomationEventReferenceIdentity interface {
	AutomationEventReferenceIdentity() any
}
