package runtime

import (
	"errors"
	"fmt"
	"strings"
)

// AutomationExceptionInfo is the portable subset of COM EXCEPINFO. A Windows
// adapter copies BSTR fields before clearing the native EXCEPINFO structure.
// InvokeHRESULT is the HRESULT returned by IDispatch::Invoke; SCODE is the
// server-provided exception HRESULT and takes precedence for VBA classification.
type AutomationExceptionInfo struct {
	Code            uint16
	WCode           uint16
	Source          string
	Description     string
	HelpFile        string
	HelpContext     uint32
	SCODE           int32
	InvokeHRESULT   int32
	ArgumentIndex   uint32
	HasArgumentIndex bool
	ArgumentDetail   *AutomationArgumentErrorDetail
}

// AutomationExceptionError preserves the complete COM exception payload while
// exposing a HostError/HRESULTError through Unwrap for normal VBA error mapping.
type AutomationExceptionError struct {
	Info  AutomationExceptionInfo
	cause error
}

func (e *AutomationExceptionError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Info.Description != "" {
		return e.Info.Description
	}
	if e.cause != nil {
		return e.cause.Error()
	}
	return "Automation error"
}

func (e *AutomationExceptionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// HRESULT returns EXCEPINFO.SCODE when present, otherwise the Invoke HRESULT.
func (e *AutomationExceptionError) HRESULT() int32 {
	if e == nil {
		return 0
	}
	if e.Info.SCODE != 0 {
		return e.Info.SCODE
	}
	return e.Info.InvokeHRESULT
}

// NewAutomationExceptionHostError converts a copied EXCEPINFO payload and the
// Invoke HRESULT into an inspectable host error. SCODE has priority; when it is
// absent, WCode/Code is treated as the server's VBA-compatible error number.
// puArgErr is retained as diagnostic metadata and is never mistaken for a
// formal parameter index (it indexes raw DISPPARAMS.rgvarg order).
func cloneAutomationExceptionInfo(info AutomationExceptionInfo) AutomationExceptionInfo {
	if info.ArgumentDetail != nil {
		detail := *info.ArgumentDetail
		info.ArgumentDetail = &detail
	}
	return info
}

func NewAutomationExceptionHostError(info AutomationExceptionInfo) error {
	info = cloneAutomationExceptionInfo(info)
	primaryHRESULT := info.SCODE
	if primaryHRESULT == 0 {
		primaryHRESULT = info.InvokeHRESULT
	}
	number := 0
	if info.SCODE != 0 {
		number, _ = VBAErrorNumberFromHRESULT(int64(info.SCODE))
	} else {
		// EXCEPINFO.wCode is authoritative when scode is zero. In
		// particular, do not let the generic DISP_E_EXCEPTION Invoke
		// HRESULT mask a server-provided VBA error number.
		code := info.WCode
		if code == 0 {
			code = info.Code
		}
		if code != 0 {
			number = int(code)
		} else if info.InvokeHRESULT != 0 {
			number, _ = VBAErrorNumberFromHRESULT(int64(info.InvokeHRESULT))
		}
	}
	description := info.Description
	if description == "" {
		if definition, ok := ErrorDefinitionFor(number); ok {
			description = definition.Description
		} else {
			description = "Automation error"
		}
	}
	var cause error
	if primaryHRESULT != 0 {
		cause = NewHRESULTError(primaryHRESULT, nil)
	}
	host := NewHostError(number, description, info.Source, info.HelpFile, int(info.HelpContext), cause)
	return &AutomationExceptionError{Info: info, cause: host}
}

// NewAutomationExceptionError is the platform-neutral convenience conversion
// for callers that have the traditional EXCEPINFO fields but not puArgErr.
func NewAutomationExceptionError(invokeHRESULT int32, info *AutomationExceptionInfo) error {
	if info == nil {
		return NewHRESULTError(invokeHRESULT, nil)
	}
	copy := *info
	copy.InvokeHRESULT = invokeHRESULT
	// Preserve compatibility with callers that populated Code before WCode
	// was represented explicitly.
	if copy.WCode == 0 {
		copy.WCode = copy.Code
	}
	return NewAutomationExceptionHostError(copy)
}

// IsAutomationArgumentError reports whether the exception identifies a raw
// rgvarg slot. The returned index is intentionally not reordered.
func IsAutomationArgumentError(err error) (uint32, bool) {
	var automationError *AutomationExceptionError
	if !errors.As(err, &automationError) || automationError == nil {
		return 0, false
	}
	return automationError.Info.ArgumentIndex, automationError.Info.HasArgumentIndex
}

// AutomationArgumentErrorDetail associates puArgErr's raw rgvarg index
// with the argument slot that was actually sent to IDispatch::Invoke. The
// index is not a source-order or one-based formal-parameter position.
type AutomationArgumentErrorDetail struct {
	RawIndex       uint32
	Name           string
	Named          bool
	PropertyValue  bool
	// OmitParameterName is set by native IDispatch diagnostics when the
	// Property Put value slot is reported as its own DISPPARAMS role.
	OmitParameterName bool
	Direction      string
	Optional       bool
}

// ResolveAutomationArgumentError resolves the raw puArgErr index against the
// exact DISPPARAMS argument order. It returns an error for an out-of-range
// index rather than guessing a source parameter from a reordered argument list.
func ResolveAutomationArgumentError(err error, parameters AutomationDispatchParameters) (AutomationArgumentErrorDetail, bool, error) {
	index, present := IsAutomationArgumentError(err)
	if !present {
		return AutomationArgumentErrorDetail{}, false, nil
	}
	if uint64(index) >= uint64(len(parameters.Arguments)) {
		return AutomationArgumentErrorDetail{}, true, fmt.Errorf("Automation puArgErr raw rgvarg index %d is outside %d supplied arguments", index, len(parameters.Arguments))
	}
	argument := parameters.Arguments[index]
	return AutomationArgumentErrorDetail{
		RawIndex: index,
		Name: argument.Name,
		Named: argument.Named,
		PropertyValue: argument.IsPropertyValue,
		Direction: argument.Direction,
		Optional: argument.Optional,
	}, true, nil
}

// EnrichAutomationArgumentErrorInfo resolves puArgErr against the exact
// DISPPARAMS argument slice and stores the result alongside the original raw
// index. The returned metadata is safe to expose in diagnostics without
// changing VBA's server-provided error number or description.
func EnrichAutomationArgumentErrorInfo(info AutomationExceptionInfo, parameters AutomationDispatchParameters) (AutomationExceptionInfo, error) {
	if !info.HasArgumentIndex {
		return info, nil
	}
	err := NewAutomationExceptionHostError(info)
	detail, present, resolveErr := ResolveAutomationArgumentError(err, parameters)
	if resolveErr != nil {
		return info, resolveErr
	}
	if present {
		info.ArgumentDetail = &detail
	}
	return info, nil
}

// FormatAutomationArgumentError formats the raw COM argument index without
// claiming it is a one-based VBA formal-parameter position.
func FormatAutomationArgumentError(err error) string {
	index, ok := IsAutomationArgumentError(err)
	if !ok {
		return ""
	}
	var automationError *AutomationExceptionError
	if !errors.As(err, &automationError) || automationError == nil ||
		automationError.Info.ArgumentDetail == nil {
		return fmt.Sprintf("raw rgvarg index %d", index)
	}
	detail := automationError.Info.ArgumentDetail
	// puArgErr is the identity of the raw DISPPARAMS.rgvarg slot. Metadata
	// resolved for a different slot must never be attached to this diagnostic.
	if detail.RawIndex != index {
		return fmt.Sprintf("raw rgvarg index %d", index)
	}
	var parts []string
	// A Property Put value is a dedicated DISPPARAMS slot, not an
	// ordinary formal argument for diagnostic purposes. Keep its role label
	// without redundantly presenting the typelib parameter name.
	if detail.Name != "" && !detail.OmitParameterName {
		parts = append(parts, fmt.Sprintf("parameter %q", detail.Name))
	}
	if detail.Named {
		parts = append(parts, "named argument")
	}
	if detail.PropertyValue {
		parts = append(parts, "property value")
	}
	if detail.Direction != "" {
		parts = append(parts, fmt.Sprintf("direction %s", detail.Direction))
	}
	if detail.Optional {
		parts = append(parts, "Optional")
	}
	if len(parts) == 0 {
		return fmt.Sprintf("raw rgvarg index %d", index)
	}
	return fmt.Sprintf("raw rgvarg index %d (%s)", index, strings.Join(parts, ", "))
}
