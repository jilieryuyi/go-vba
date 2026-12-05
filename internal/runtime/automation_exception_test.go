package runtime

import (
	"errors"
	"testing"
)

func TestNewAutomationExceptionErrorMapsSCODEAndMetadata(t *testing.T) {
	err := NewAutomationExceptionError(-2147352567, &AutomationExceptionInfo{
		Source: "Excel.Application",
		Description: "Application-defined failure",
		HelpFile: "excel.chm",
		HelpContext: 12,
		SCODE: int32(0x80020005),
	})
	mapped := MapError(err)
	if mapped.Number != 13 { t.Fatalf("Number = %d, want 13", mapped.Number) }
	if mapped.Description != "Application-defined failure" || mapped.Source != "Excel.Application" ||
		mapped.HelpFile != "excel.chm" || mapped.HelpContext != 12 {
		t.Fatalf("EXCEPINFO metadata was not preserved: %#v", mapped)
	}
	var hresult interface{ HRESULT() int32 }
	if !errors.As(err, &hresult) || uint32(hresult.HRESULT()) != 0x80020005 {
		t.Fatalf("SCODE HRESULT not preserved in error chain: %v", err)
	}
}

func TestNewAutomationExceptionErrorUsesCodeWhenSCODEAbsent(t *testing.T) {
	err := NewAutomationExceptionError(-2147352567, &AutomationExceptionInfo{
		Code: 91,
		Source: "Automation.Server",
	})
	mapped := MapError(err)
	if mapped.Number != 91 { t.Fatalf("Number = %d, want 91", mapped.Number) }
	if mapped.Description != "Object variable or With block variable not set" {
		t.Fatalf("Description = %q", mapped.Description)
	}
}

func TestNewAutomationExceptionErrorFallsBackToInvokeHRESULT(t *testing.T) {
	err := NewAutomationExceptionError(int32(0x80020009), &AutomationExceptionInfo{})
	mapped := MapError(err)
	if mapped.Number != 440 { t.Fatalf("Number = %d, want 440", mapped.Number) }
}

func TestNewAutomationExceptionErrorWithoutEXCEPINFO(t *testing.T) {
	err := NewAutomationExceptionError(int32(0x80020005), nil)
	mapped := MapError(err)
	if mapped.Number != 13 { t.Fatalf("Number = %d, want 13", mapped.Number) }
}
