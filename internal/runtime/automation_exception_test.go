package runtime

import (
	"errors"
	"fmt"
	"testing"
)

func TestNewAutomationExceptionErrorMapsSCODEAndMetadata(t *testing.T) {
	err := NewAutomationExceptionError(-2147352567, &AutomationExceptionInfo{
		Source: "Excel.Application",
		Description: "Application-defined failure",
		HelpFile: "excel.chm",
		HelpContext: 12,
		SCODE: -2147352571,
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
	err := NewAutomationExceptionError(-2147352567, &AutomationExceptionInfo{})
	mapped := MapError(err)
	if mapped.Number != 440 { t.Fatalf("Number = %d, want 440", mapped.Number) }
}

func TestNewAutomationExceptionErrorWithoutEXCEPINFO(t *testing.T) {
	err := NewAutomationExceptionError(int32(0x80020005), nil)
	mapped := MapError(err)
	if mapped.Number != 13 { t.Fatalf("Number = %d, want 13", mapped.Number) }
}


func TestNewAutomationExceptionHostErrorPreservesInvokeAndArgumentMetadata(t *testing.T) {
	info := AutomationExceptionInfo{
		InvokeHRESULT: int32(uint32(0x80020009)),
		WCode: 91,
		ArgumentIndex: 3,
		HasArgumentIndex: true,
		Source: "Example.Server",
		Description: "Server rejected argument",
		HelpFile: "server.chm",
		HelpContext: 27,
	}
	err := NewAutomationExceptionHostError(info)
	var automationError *AutomationExceptionError
	if !errors.As(err, &automationError) {
		t.Fatalf("error chain does not expose AutomationExceptionError: %v", err)
	}
	if automationError.Info != info {
		t.Fatalf("exception info = %#v, want %#v", automationError.Info, info)
	}
	if index, ok := IsAutomationArgumentError(fmt.Errorf("invoke wrapper: %w", err)); !ok || index != 3 {
		t.Fatalf("raw argument index = %d, present=%v; want 3", index, ok)
	}
	mapped := MapError(err)
	if mapped.Number != 440 || mapped.Description != info.Description ||
		mapped.Source != info.Source || mapped.HelpFile != info.HelpFile || mapped.HelpContext != int(info.HelpContext) {
		t.Fatalf("mapped VBA error = %#v", mapped)
	}
	var hresult interface{ HRESULT() int32 }
	if !errors.As(err, &hresult) || uint32(hresult.HRESULT()) != 0x80020009 {
		t.Fatalf("Invoke HRESULT not preserved: %v", err)
	}
}

func TestNewAutomationExceptionHostErrorPrefersSCODEOverWCode(t *testing.T) {
	err := NewAutomationExceptionHostError(AutomationExceptionInfo{
		InvokeHRESULT: int32(uint32(0x80020009)),
		SCODE: int32(uint32(0x80020005)),
		WCode: 91,
	})
	mapped := MapError(err)
	if mapped.Number != 13 {
		t.Fatalf("SCODE mapping = %d, want type mismatch (13)", mapped.Number)
	}
}
