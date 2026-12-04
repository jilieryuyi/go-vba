package runtime

// DispatchInvokeKind identifies the Automation operation requested from a
// host. Unknown is reserved for callers that have not resolved type-library
// metadata yet; adapters may reject it when they require an explicit kind.
type DispatchInvokeKind string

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
// HasDefault is true. Value remains a Variant so runtime stays typelib-neutral.
type DispatchArgument struct {
	Name        string
	Value       Variant
	Missing     bool
	ByReference bool
	Direction   string
	Optional    bool
	HasDefault  bool
	Default     Variant
	Variadic    []Variant
	ParameterType string
	IsLCID       bool
	IsRetval     bool
	IsParamArray bool
	Reference DispatchReference
}

// DispatchRequest is the host-neutral invocation descriptor passed to an
// Automation adapter. The interpreter fills source-level fields immediately;
// a resolved external symbol can enrich library/type/DISPID/signature metadata
// without changing the adapter interface.
type DispatchRequest struct {
	LibraryIdentity string
	LibraryName     string
	TypeName        string
	MemberName      string
	DISPID          int32
	HasDISPID       bool
	InvokeKind      DispatchInvokeKind
	Arguments       []DispatchArgument
}

// DispatchMemberInvoker is the metadata-aware Automation adapter contract.
// It is optional: existing MemberInvoker and NamedMemberInvoker implementations
// remain supported as compatibility fallbacks.
type DispatchMemberInvoker interface {
	InvokeDispatch(request DispatchRequest) (Variant, error)
}


// DispatchReference exposes a caller-owned VBA storage location to an
// Automation adapter. Adapters may read the current value and write a new
// value through this contract; the interpreter applies the variable's
// declared type, object-reference rules, and write-back behavior.
type DispatchReference interface {
	Read() (Variant, error)
	Write(Variant) error
}
