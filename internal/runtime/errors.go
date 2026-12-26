package runtime

import (
	"errors"
	"fmt"
)

// VBObjectError is the base value used by VBA for application-defined errors.
// Libraries normally raise VBObjectError + n to avoid colliding with intrinsic
// VBA runtime error numbers.
const VBObjectError int64 = -2147221504

// ErrorDefinition describes a built-in VBA runtime error.
type ErrorDefinition struct {
	Number      int
	Name        string
	Description string
}

var (
	ErrHostArgumentCommitOutcomeUnknown = errors.New("Host transaction Commit outcome is unknown")
	ErrHostArgumentTransactionConflict  = errors.New("Host argument transaction conflict")
	ErrReturnWithoutGoSub               = errors.New("VBA Return without GoSub")
	ErrOutOfStackSpace                  = errors.New("VBA out of stack space")
	ErrSubFunctionNotDefined            = errors.New("VBA Sub or Function not defined")
	ErrForLoopNotInitialized            = errors.New("VBA For loop not initialized")
	ErrPropertyLetNotDefined            = errors.New("VBA Property Let procedure not defined")
	ErrResumeWithoutError               = errors.New("VBA Resume without error")
	ErrInvalidProcedureCall             = errors.New("VBA invalid procedure call or argument")
)

// VBAErrorCatalog is the canonical set of common VBA runtime errors.
var VBAErrorCatalog = map[int]ErrorDefinition{
	3:  {Number: 3, Name: "ReturnWithoutGoSub", Description: "Return without GoSub"},
	10: {Number: 10, Name: "ArrayFixedOrLocked", Description: "This array is fixed or temporarily locked"},
	14: {Number: 14, Name: "OutOfStringSpace", Description: "Out of string space"},
	16: {Number: 16, Name: "ExpressionTooComplex", Description: "Expression too complex"},
	17: {Number: 17, Name: "CantPerformRequestedOperation", Description: "Can't perform requested operation"},
	18: {Number: 18, Name: "UserInterrupt", Description: "User interrupt occurred"},
	47: {Number: 47, Name: "TooManyDLLApplicationClients", Description: "Too many DLL application clients"},
	48: {Number: 48, Name: "ErrorLoadingDLL", Description: "Error in loading DLL"},
	49: {Number: 49, Name: "BadDLLCallingConvention", Description: "Bad DLL calling convention"},
	51: {Number: 51, Name: "InternalError", Description: "Internal error"},
	57: {Number: 57, Name: "DeviceIOError", Description: "Device I/O error"},
	59: {Number: 59, Name: "BadRecordLength", Description: "Bad record length"},
	63: {Number: 63, Name: "BadRecordNumber", Description: "Bad record number"},
	67: {Number: 67, Name: "TooManyFiles", Description: "Too many files"},
	68: {Number: 68, Name: "DeviceUnavailable", Description: "Device unavailable"},
	71: {Number: 71, Name: "DiskNotReady", Description: "Disk not ready"},
	93: {Number: 93, Name: "InvalidPatternString", Description: "Invalid pattern string"},
	97: {Number: 97, Name: "FriendProcedureWrongInstance", Description: "Can't call Friend procedure on an object that is not an instance of the defining class"},
	98: {Number: 98, Name: "PrivateObjectReference", Description: "A property or method call cannot include a reference to a private object, either as an argument or as a return value"},

	5:   {Number: 5, Name: "InvalidProcedureCall", Description: "Invalid procedure call or argument"},
	6:   {Number: 6, Name: "Overflow", Description: "Overflow"},
	7:   {Number: 7, Name: "OutOfMemory", Description: "Out of memory"},
	9:   {Number: 9, Name: "SubscriptOutOfRange", Description: "Subscript out of range"},
	11:  {Number: 11, Name: "DivisionByZero", Description: "Division by zero"},
	13:  {Number: 13, Name: "TypeMismatch", Description: "Type mismatch"},
	20:  {Number: 20, Name: "ResumeWithoutError", Description: "Resume without error"},
	28:  {Number: 28, Name: "OutOfStackSpace", Description: "Out of stack space"},
	35:  {Number: 35, Name: "SubOrFunctionNotDefined", Description: "Sub or Function not defined"},
	52:  {Number: 52, Name: "BadFileNameOrNumber", Description: "Bad file name or number"},
	54:  {Number: 54, Name: "BadFileMode", Description: "Bad file mode"},
	55:  {Number: 55, Name: "FileAlreadyOpen", Description: "File already open"},
	61:  {Number: 61, Name: "DiskFull", Description: "Disk full"},
	62:  {Number: 62, Name: "InputPastEndOfFile", Description: "Input past end of file"},
	53:  {Number: 53, Name: "FileNotFound", Description: "File not found"},
	58:  {Number: 58, Name: "FileAlreadyExists", Description: "File already exists"},
	70:  {Number: 70, Name: "PermissionDenied", Description: "Permission denied"},
	74:  {Number: 74, Name: "CantRenameWithDifferentDrive", Description: "Can't rename with different drive"},
	75:  {Number: 75, Name: "PathFileAccessError", Description: "Path/File access error"},
	76:  {Number: 76, Name: "PathNotFound", Description: "Path not found"},
	91:  {Number: 91, Name: "ObjectNotSet", Description: "Object variable or With block variable not set"},
	92:  {Number: 92, Name: "ForLoopNotInitialized", Description: "For loop not initialized"},
	94:  {Number: 94, Name: "InvalidUseOfNull", Description: "Invalid use of Null"},
	430: {Number: 430, Name: "ClassDoesNotSupportAutomation", Description: "Class does not support Automation or does not support expected interface"},
	440: {Number: 440, Name: "AutomationError", Description: "Automation error"},
	424: {Number: 424, Name: "ObjectRequired", Description: "Object required"},
	429: {Number: 429, Name: "ActiveXComponentCantCreateObject", Description: "ActiveX component can't create object or return reference to object"},
	438: {Number: 438, Name: "ObjectDoesNotSupportMember", Description: "Object doesn't support this property or method"},
	448: {Number: 448, Name: "NamedArgumentNotFound", Description: "Named argument not found"},
	449: {Number: 449, Name: "ArgumentNotOptional", Description: "Argument not optional"},
	450: {Number: 450, Name: "WrongNumberOfArguments", Description: "Wrong number of arguments or invalid property assignment"},
	451: {Number: 451, Name: "PropertyLetNotDefined", Description: "Property let procedure not defined and property get procedure did not return an object"},
	458: {Number: 458, Name: "VariableUsesAutomationTypeNotSupported", Description: "Variable uses an Automation type not supported in Visual Basic"},
}

// HRESULTError preserves a native Automation/COM HRESULT at the host boundary.
// Adapters should use this wrapper when the host does not already provide a VBA
// error number through HostError.Number.
type HRESULTError struct {
	Value int32
	Cause error
}

func (e *HRESULTError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("HRESULT 0x%08X", uint32(e.Value))
}

func (e *HRESULTError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// HRESULT returns the original signed 32-bit HRESULT value.
func (e *HRESULTError) HRESULT() int32 {
	if e == nil {
		return 0
	}
	return e.Value
}

// NewHRESULTError wraps a native HRESULT without coupling the runtime to COM.
func NewHRESULTError(value int32, cause error) error {
	return &HRESULTError{Value: value, Cause: cause}
}

// HostError is the stable boundary contract for errors raised by an embedding
// host (for example, an Office document engine). Number zero asks GoVBA to
// classify the underlying cause; non-zero preserves the host's VBA error code.
type HostError struct {
	Number      int
	Description string
	Source      string
	HelpFile    string
	HelpContext int
	Cause       error
}

func (e *HostError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Description != "" {
		return e.Description
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "host operation failed"
}

func (e *HostError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// mappedHostCause preserves the complete adapter/HostError unwrap chain while
// presenting the provider's original cause at the RuntimeError.Cause boundary.
// This keeps Err.Description and Cause.Error() useful without making host
// metadata undiscoverable through errors.As.
type mappedHostCause struct {
	chain error
	cause error
}

func (e *mappedHostCause) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.cause != nil {
		return e.cause.Error()
	}
	if e.chain != nil {
		return e.chain.Error()
	}
	return "host operation failed"
}

func (e *mappedHostCause) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.chain
}

// NewHostError constructs a host-boundary error without coupling the runtime
// package to any particular Office kernel or host implementation.
func NewHostError(number int, description, source, helpFile string, helpContext int, cause error) error {
	return &HostError{Number: number, Description: description, Source: source, HelpFile: helpFile, HelpContext: helpContext, Cause: cause}
}

// VBAErrorNumberFromHRESULT maps HRESULT values that the Visual Basic runtime
// recognizes back to their VBA error number. FACILITY_CONTROL encodes the VBA
// error number in the low word; selected standard Automation HRESULTs are
// mapped explicitly. Unknown HRESULTs remain implementation-defined.
func VBAErrorNumberFromHRESULT(value int64) (int, bool) {
	if value >= 0 || value < -1<<31 {
		return 0, false
	}
	hresult := uint32(int32(value))
	const (
		facilityMask    uint32 = 0x1fff0000
		facilityControl uint32 = 0x000a0000
	)
	if hresult&facilityMask == facilityControl {
		number := int(hresult & 0xffff)
		if number == 0 {
			return 0, false
		}
		return number, true
	}
	switch hresult {
	case 0x80004002: // E_NOINTERFACE
		return 430, true
	case 0x80040154: // REGDB_E_CLASSNOTREG
		return 429, true
	case 0x80020001: // DISP_E_UNKNOWNINTERFACE
		return 430, true
	case 0x80020003, // DISP_E_MEMBERNOTFOUND
		0x80020006: // DISP_E_UNKNOWNNAME
		return 438, true
	case 0x80020004: // DISP_E_PARAMNOTFOUND
		return 448, true
	case 0x80020005: // DISP_E_TYPEMISMATCH
		return 13, true
	case 0x8002000a: // DISP_E_OVERFLOW
		return 6, true
	case 0x8002000b: // DISP_E_BADINDEX
		return 9, true
	case 0x8002000e: // DISP_E_BADPARAMCOUNT
		return 450, true
	case 0x8002000f: // DISP_E_PARAMNOTOPTIONAL
		return 449, true
	case 0x80020009: // DISP_E_EXCEPTION
		return 440, true
	case 0x80020012: // DISP_E_DIVBYZERO
		return 11, true
	case 0x80020008: // DISP_E_BADVARTYPE
		return 458, true
	default:
		return 0, false
	}
}

// ErrorDefinitionFor returns the canonical definition for a known VBA error.
func ErrorDefinitionFor(number int) (ErrorDefinition, bool) {
	definition, ok := VBAErrorCatalog[number]
	return definition, ok
}

// MapError converts a Go or host error into a VBA RuntimeError. Existing
// RuntimeError values are copied so callers can safely enrich the result.
func MapError(err error) *RuntimeError {
	if err == nil {
		return nil
	}

	// errors.Join is used by execution and cleanup paths to retain both the
	// operation failure and later rollback/close failures. The first joined
	// branch is the primary operation outcome. Map it before looking for typed
	// HostError metadata in later branches, otherwise a cleanup HostError can
	// incorrectly replace the VBA error raised by the operation itself.
	if primary := firstJoinedPrimaryBranch(err); primary != nil {
		mapped := MapError(primary)
		if mapped != nil {
			copy := *mapped
			copy.CallStack = append([]ErrorFrame(nil), mapped.CallStack...)
			copy.Cause = err
			return &copy
		}
	}

	// Multi-error wrappers are ordered: the first branch is the primary
	// failure, while later branches commonly contain cleanup diagnostics.
	// errors.As searches the entire tree and can otherwise select a HostError
	// from a later Rollback/Close branch before the primary RuntimeError.
	// Find the first explicitly typed VBA/Host error in traversal order and
	// map that branch first, retaining the complete outer tree as its cause.
	switch err.(type) {
	case *RuntimeError, *HostError:
		// A directly supplied typed error already is the primary branch.
		// Avoid comparing error interface values here: an outer adapter may
		// implement error with a non-comparable value type (for example a
		// slice-backed wrapper), and interface equality would panic.
	default:
		if primary := firstTypedRuntimeOrHostError(err); primary != nil {
			mapped := MapError(primary)
			if mapped != nil {
				copy := *mapped
				copy.CallStack = append([]ErrorFrame(nil), mapped.CallStack...)
				if host, ok := primary.(*HostError); ok {
					// Preserve the full outer operation chain for errors.Is/As,
					// while keeping Cause.Error() focused on the provider failure
					// rather than the interpreter's contextual fmt.Errorf text.
					copy.Cause = &mappedHostCause{chain: err, cause: host.Cause}
				} else {
					copy.Cause = err
				}
				return &copy
			}
		}
	}

	// A RuntimeError that encloses a HostError already carries authoritative
	// VBA metadata: the interpreter classifies the host failure and builds the
	// RuntimeError before the value reaches this boundary. Walking into the
	// nested HostError here would let an unclassifiable host cause replace an
	// already established VBA error number and description.
	if primary := firstTypedRuntimeOrHostError(err); primary != nil {
		if runtimeErr, ok := primary.(*RuntimeError); ok && runtimeErr.Number != 0 {
			copy := *runtimeErr
			copy.CallStack = append([]ErrorFrame(nil), runtimeErr.CallStack...)
			if direct, isDirect := err.(*RuntimeError); !isDirect || direct != runtimeErr {
				copy.Cause = err
			}
			return &copy
		}
	}

	// Host wrappers may be nested (for example, an Office adapter wrapping
	// a transport adapter). Map the cause first so inner metadata is retained,
	// then let each outer wrapper override only the fields it explicitly sets.
	var host *HostError
	if errors.As(err, &host) {
		if mappedCause := MapError(host.Cause); mappedCause != nil {
			copy := *mappedCause
			copy.CallStack = append([]ErrorFrame(nil), mappedCause.CallStack...)
			// Remember whether the inherited description is merely the
			// canonical text of the inherited number. Only that derived text
			// becomes stale when an outer host selects a different number;
			// a description an inner host supplied explicitly still applies.
			inheritedNumber, inheritedDescription := copy.Number, copy.Description
			if host.Number != 0 {
				copy.Number = host.Number
			}
			if host.Description != "" {
				copy.Description = host.Description
			} else if host.Number != 0 || copy.Description == "" {
				// When the host changes the VBA number but omits a description,
				// do not retain a description belonging to the previous number.
				inheritedDefinition, inheritedCanonical := ErrorDefinitionFor(inheritedNumber)
				if inheritedCanonical && inheritedDefinition.Description == inheritedDescription {
					if definition, ok := ErrorDefinitionFor(copy.Number); ok {
						copy.Description = definition.Description
					} else {
						copy.Description = ""
					}
				}
			}
			if host.Source != "" {
				copy.Source = host.Source
			}
			if host.HelpFile != "" {
				copy.HelpFile = host.HelpFile
			}
			if host.HelpContext != 0 {
				copy.HelpContext = host.HelpContext
			}
			// Preserve the full outer/HostError chain for errors.Is/errors.As,
			// but expose the provider's original cause through Error(). The VBA
			// metadata has already been copied onto RuntimeError above.
			copy.Cause = &mappedHostCause{chain: err, cause: host.Cause}
			return &copy
		}
		number := host.Number
		if number == 0 {
			number = classifyError(host.Cause)
		}
		description := host.Description
		if description == "" {
			if definition, ok := ErrorDefinitionFor(number); ok {
				description = definition.Description
			} else {
				description = host.Error()
			}
		}
		// Keep the complete adapter/HostError chain available to errors.Is
		// and errors.As while exposing the provider's original cause text.
		cause := &mappedHostCause{chain: err, cause: host.Cause}
		return &RuntimeError{Number: number, Description: description, Source: host.Source, HelpFile: host.HelpFile, HelpContext: host.HelpContext, Cause: cause}
	}

	var existing *RuntimeError
	if errors.As(err, &existing) {
		copy := *existing
		copy.CallStack = append([]ErrorFrame(nil), existing.CallStack...)
		directRuntimeError, isDirectRuntimeError := err.(*RuntimeError)
		isDirectRuntimeError = isDirectRuntimeError && directRuntimeError == existing
		if !isDirectRuntimeError {
			// Preserve wrappers outside a RuntimeError just as we do for
			// HostError. Adapters often add operation context with fmt.Errorf
			// or errors.Join; unwrapping to the inner RuntimeError must not
			// discard those causes from the returned error chain.
			copy.Cause = err
		}
		return &copy
	}
	number := classifyError(err)
	// Error 5 is both the canonical "Invalid procedure call or argument" and the
	// catch-all number used for failures GoVBA cannot classify. Only the
	// explicit ErrInvalidProcedureCall sentinel owns the canonical text; an
	// unclassified adapter failure keeps its native diagnostic so
	// Err.Description stays actionable instead of naming a call that never
	// happened.
	if number == ErrNumberApplicationDefined && !errors.Is(err, ErrInvalidProcedureCall) {
		return &RuntimeError{Number: number, Description: err.Error(), Cause: err}
	}
	definition, ok := ErrorDefinitionFor(number)
	description := err.Error()
	if ok {
		description = definition.Description
	}
	return &RuntimeError{Number: number, Description: description, Cause: err}
}

// firstJoinedPrimaryBranch finds the first branch of an errors.Join tree
// without crossing an explicitly typed RuntimeError or HostError boundary.
// Single-error wrappers are transparent; typed host wrappers retain their
// own metadata and are mapped by MapError's normal wrapper logic.
func firstJoinedPrimaryBranch(err error) error {
	if err == nil {
		return nil
	}
	switch err.(type) {
	case *RuntimeError, *HostError:
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		if len(causes) == 0 {
			return nil
		}

		// A known VBA/runtime failure in the first branch is the operation's
		// primary outcome, even when a later cleanup branch carries HostError
		// metadata. An unclassified adapter diagnostic (the generic
		// ErrNumberApplicationDefined fallback) is not enough evidence to displace
		// a typed HostError in a later branch; retain the established typed-error
		// discovery behavior.
		primary := causes[0]
		if hasExplicitErrorClassification(primary) {
			return primary
		}
		return nil
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return firstJoinedPrimaryBranch(wrapped.Unwrap())
	}
	return nil
}

// hasExplicitErrorClassification distinguishes a genuinely classified VBA
// error from the generic application-defined fallback used for unknown adapter
// errors. A recognized HRESULT that maps to Automation error 440 is still an
// authoritative operation result and must not be displaced by cleanup.
func hasExplicitErrorClassification(err error) bool {
	if err == nil {
		return false
	}
	if hasTypedRuntimeOrHostError(err) {
		return true
	}
	var hresultProvider interface{ HRESULT() int32 }
	if errors.As(err, &hresultProvider) {
		if _, ok := VBAErrorNumberFromHRESULT(int64(hresultProvider.HRESULT())); ok {
			return true
		}
	}
	return classifyError(err) != ErrNumberApplicationDefined
}

func hasTypedRuntimeOrHostError(err error) bool {
	return firstTypedRuntimeOrHostError(err) != nil
}

func firstTypedRuntimeOrHostError(err error) error {
	if err == nil {
		return nil
	}
	switch err.(type) {
	case *HostError, *RuntimeError:
		return err
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			if primary := firstTypedRuntimeOrHostError(cause); primary != nil {
				return primary
			}
		}
		return nil
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return firstTypedRuntimeOrHostError(wrapped.Unwrap())
	}
	return nil
}

func classifyError(err error) int {
	// Native Automation errors may reach GoVBA through an adapter that cannot
	// supply a VBA number directly. Preserve the HRESULT until this boundary,
	// then apply the same mapping used by the public conversion helper.
	var hresultProvider interface{ HRESULT() int32 }
	if errors.As(err, &hresultProvider) {
		if number, ok := VBAErrorNumberFromHRESULT(int64(hresultProvider.HRESULT())); ok {
			return number
		}
	}
	switch {
	case err == nil:
		return ErrNumberApplicationDefined
	case errors.Is(err, ErrReturnWithoutGoSub):
		return 3
	case errors.Is(err, ErrResumeWithoutError):
		return 20
	case errors.Is(err, ErrOutOfStackSpace):
		return 28
	case errors.Is(err, ErrSubFunctionNotDefined):
		return 35
	case errors.Is(err, ErrForLoopNotInitialized):
		return 92
	case errors.Is(err, ErrPropertyLetNotDefined):
		return 451
	case errors.Is(err, ErrInvalidProcedureCall):
		return 5
	case errors.Is(err, ErrArrayNotAllocated), errors.Is(err, ErrArraySubscriptOutOfRange), errors.Is(err, ErrArrayDimensionMismatch):
		return ErrNumberSubscriptOutOfRange
	case errors.Is(err, ErrDivisionByZero):
		return ErrNumberDivisionByZero
	case errors.Is(err, ErrOverflow):
		return ErrNumberOverflow
	case errors.Is(err, ErrObjectNotSet):
		return ErrNumberObjectNotSet
	case errors.Is(err, ErrInvalidUseNull):
		return ErrNumberInvalidUseNull
	case errors.Is(err, ErrTypeMismatch):
		return ErrNumberTypeMismatch
	case errors.Is(err, ErrObjectRequired):
		return ErrNumberObjectRequired
	case errors.Is(err, ErrObjectDoesNotSupportMember):
		return ErrNumberObjectDoesNotSupport
	case errors.Is(err, ErrArgumentNotOptional):
		return ErrNumberArgumentNotOptional
	case errors.Is(err, ErrNamedArgumentNotFound):
		return ErrNumberNamedArgumentNotFound
	case errors.Is(err, ErrWrongNumberOfArguments):
		return ErrNumberWrongNumberOfArguments
	default:
		return ErrNumberApplicationDefined
	}
}

// ErrorSummary returns a concise, stable VBA-facing representation.
func ErrorSummary(err error) string {
	mapped := MapError(err)
	if mapped == nil {
		return ""
	}
	if mapped.Description == "" {
		return fmt.Sprintf("VBA error %d", mapped.Number)
	}
	return mapped.Description
}
