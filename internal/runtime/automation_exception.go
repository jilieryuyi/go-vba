package runtime

// AutomationExceptionInfo is the portable subset of COM EXCEPINFO. A Windows
// adapter copies BSTR fields before clearing the native EXCEPINFO structure.
type AutomationExceptionInfo struct {
	Code uint16
	Source string
	Description string
	HelpFile string
	HelpContext uint32
	SCODE int32
}

// NewAutomationExceptionError converts an Invoke failure and optional
// EXCEPINFO into the existing HostError/HRESULTError chain. EXCEPINFO's SCODE
// takes precedence over Code; Code is used as a host/VBA error number only
// when SCODE is absent. The original HRESULT remains discoverable with
// errors.As when supplied.
func NewAutomationExceptionError(invokeHRESULT int32, info *AutomationExceptionInfo) error {
	if info == nil {
		return NewHRESULTError(invokeHRESULT, nil)
	}
	var cause error
	number := 0
	if info.SCODE != 0 {
		cause = NewHRESULTError(info.SCODE, nil)
	} else if info.Code != 0 {
		number = int(info.Code)
	} else {
		cause = NewHRESULTError(invokeHRESULT, nil)
	}
	description := info.Description
	if description == "" {
		if number != 0 {
			if definition, ok := ErrorDefinitionFor(number); ok {
				description = definition.Description
			}
		}
		if description == "" {
			description = "Automation error"
		}
	}
	return NewHostError(number, description, info.Source, info.HelpFile, int(info.HelpContext), cause)
}
