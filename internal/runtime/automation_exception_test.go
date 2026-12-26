package runtime

import (
	"errors"
	"fmt"
	"strings"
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
	err := NewAutomationExceptionError(-2147352571, nil)
	mapped := MapError(err)
	if mapped.Number != 13 { t.Fatalf("Number = %d, want 13", mapped.Number) }
}


func TestNewAutomationExceptionHostErrorPreservesInvokeAndArgumentMetadata(t *testing.T) {
	info := AutomationExceptionInfo{
		InvokeHRESULT: int32(-2147352567),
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
	if mapped.Number != 91 || mapped.Description != info.Description ||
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
		InvokeHRESULT: int32(-2147352567),
		SCODE: int32(-2147352571),
		WCode: 91,
	})
	mapped := MapError(err)
	if mapped.Number != 13 {
		t.Fatalf("SCODE mapping = %d, want type mismatch (13)", mapped.Number)
	}
}

func TestResolveAutomationArgumentErrorUsesRawDISPPARAMSOrder(t *testing.T) {
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
		InvokeHRESULT: int32(-2147352567),
		ArgumentIndex: 1,
		HasArgumentIndex: true,
	})
	parameters := AutomationDispatchParameters{Arguments: []DispatchArgument{
		{Name: "namedFirst", Named: true, Optional: true},
		{Name: "secondPositional", Direction: "in"},
		{Name: "propertyValue", IsPropertyValue: true},
	}}
	detail, present, err := ResolveAutomationArgumentError(invokeErr, parameters)
	if err != nil || !present {
		t.Fatalf("resolve argument error: detail=%#v present=%v err=%v", detail, present, err)
	}
	if detail.RawIndex != 1 || detail.Name != "secondPositional" || detail.Direction != "in" || detail.Named || detail.PropertyValue {
		t.Fatalf("resolved detail = %#v", detail)
	}
}

func TestResolveAutomationArgumentErrorRejectsOutOfRangeRawIndex(t *testing.T) {
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
		InvokeHRESULT: int32(-2147352567),
		ArgumentIndex: 4,
		HasArgumentIndex: true,
	})
	_, present, err := ResolveAutomationArgumentError(invokeErr, AutomationDispatchParameters{
		Arguments: []DispatchArgument{{Name: "onlyArgument"}},
	})
	if !present || err == nil || !strings.Contains(err.Error(), "outside 1 supplied arguments") {
		t.Fatalf("out-of-range puArgErr: present=%v err=%v", present, err)
	}
}

func TestResolveAutomationArgumentErrorWithoutPUArgErr(t *testing.T) {
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{InvokeHRESULT: int32(-2147352567)})
	_, present, err := ResolveAutomationArgumentError(invokeErr, AutomationDispatchParameters{})
	if present || err != nil {
		t.Fatalf("no puArgErr: present=%v err=%v", present, err)
	}
}


func TestEnrichAutomationArgumentErrorInfoAttachesRawDISPPARAMSMetadata(t *testing.T) {
	parameters := AutomationDispatchParameters{Arguments: []DispatchArgument{
		{Name: "namedArgument", Named: true, Optional: true, Direction: "in"},
		{Name: "propertyValue", IsPropertyValue: true, Direction: "inout"},
		{Name: "thirdArgument", Direction: "out"},
	}}
	info := AutomationExceptionInfo{
		InvokeHRESULT: int32(-2147352571),
		ArgumentIndex: 1,
		HasArgumentIndex: true,
		Description: "Server rejected an argument",
	}
	enriched, err := EnrichAutomationArgumentErrorInfo(info, parameters)
	if err != nil {
		t.Fatal(err)
	}
	if enriched.ArgumentDetail == nil {
		t.Fatal("argument detail was not attached")
	}
	got := enriched.ArgumentDetail
	if got.RawIndex != 1 || got.Name != "propertyValue" || !got.PropertyValue ||
		got.Named || got.Direction != "inout" || got.Optional {
		t.Fatalf("argument detail = %#v", got)
	}
	mapped := MapError(NewAutomationExceptionHostError(enriched))
	if mapped.Description != info.Description || mapped.Number != 13 {
		t.Fatalf("enrichment changed VBA error classification: %#v", mapped)
	}
	var automationError *AutomationExceptionError
	if !errors.As(mapped, &automationError) || automationError.Info.ArgumentDetail == nil ||
		automationError.Info.ArgumentDetail.Name != "propertyValue" {
		t.Fatalf("mapped error lost argument metadata: %#v", automationError)
	}
}

func TestEnrichAutomationArgumentErrorInfoRejectsInvalidRawIndex(t *testing.T) {
	info := AutomationExceptionInfo{ArgumentIndex: 2, HasArgumentIndex: true}
	_, err := EnrichAutomationArgumentErrorInfo(info, AutomationDispatchParameters{
		Arguments: []DispatchArgument{{Name: "only"}},
	})
	if err == nil || !strings.Contains(err.Error(), "outside 1 supplied arguments") {
		t.Fatalf("invalid raw index error = %v", err)
	}
}

func TestEnrichAutomationArgumentErrorInfoLeavesNonArgumentErrorsUnchanged(t *testing.T) {
	info := AutomationExceptionInfo{Description: "server failure"}
	got, err := EnrichAutomationArgumentErrorInfo(info, AutomationDispatchParameters{})
	if err != nil || got.ArgumentDetail != nil || got.Description != info.Description {
		t.Fatalf("non-argument exception changed: info=%#v err=%v", got, err)
	}
}


func TestFormatAutomationArgumentErrorIncludesResolvedParameterContext(t *testing.T) {
	detail := AutomationArgumentErrorDetail{
		RawIndex: 2,
		Name: "Value",
		PropertyValue: true,
		OmitParameterName: true,
		Direction: "inout",
		Optional: true,
	}
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
		InvokeHRESULT: int32(-2147352571),
		ArgumentIndex: 2,
		HasArgumentIndex: true,
		ArgumentDetail: &detail,
	})
	got := FormatAutomationArgumentError(fmt.Errorf("invoke wrapper: %w", invokeErr))
	want := `raw rgvarg index 2 (property value, direction inout, Optional)`
	if got != want {
		t.Fatalf("formatted argument diagnostic = %q, want %q", got, want)
	}
}

func TestFormatAutomationArgumentErrorPreservesOrdinaryNamedParameterContext(t *testing.T) {
	detail := AutomationArgumentErrorDetail{
		RawIndex: 1,
		Name: "count",
		Named: true,
		Direction: "in",
	}
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
		InvokeHRESULT: int32(-2147352571),
		ArgumentIndex: 1,
		HasArgumentIndex: true,
		ArgumentDetail: &detail,
	})
	got := FormatAutomationArgumentError(invokeErr)
	want := `raw rgvarg index 1 (parameter "count", named argument, direction in)`
	if got != want {
		t.Fatalf("formatted ordinary named argument = %q, want %q", got, want)
	}
}

func TestFormatAutomationArgumentErrorFallsBackToRawIndexWithoutResolvedDetail(t *testing.T) {
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
		ArgumentIndex: 4,
		HasArgumentIndex: true,
	})
	if got, want := FormatAutomationArgumentError(invokeErr), "raw rgvarg index 4"; got != want {
		t.Fatalf("formatted diagnostic = %q, want %q", got, want)
	}
}


func TestNewAutomationExceptionHostErrorSnapshotsArgumentDetail(t *testing.T) {
	detail := &AutomationArgumentErrorDetail{RawIndex: 1, Name: "Original"}
	err := NewAutomationExceptionHostError(AutomationExceptionInfo{
		ArgumentIndex: 1,
		HasArgumentIndex: true,
		ArgumentDetail: detail,
	})
	detail.Name = "Mutated after construction"
	var automationError *AutomationExceptionError
	if !errors.As(err, &automationError) {
		t.Fatalf("error chain does not expose AutomationExceptionError: %v", err)
	}
	if automationError.Info.ArgumentDetail == nil || automationError.Info.ArgumentDetail.Name != "Original" {
		t.Fatalf("constructor retained caller-owned argument metadata: %#v", automationError.Info.ArgumentDetail)
	}
}


func TestFormatAutomationArgumentErrorIgnoresMismatchedResolvedMetadata(t *testing.T) {
	invokeErr := NewAutomationExceptionHostError(AutomationExceptionInfo{
		ArgumentIndex: 2,
		HasArgumentIndex: true,
		ArgumentDetail: &AutomationArgumentErrorDetail{
			RawIndex: 1,
			Name: "WrongParameter",
			Named: true,
		},
	})
	if got, want := FormatAutomationArgumentError(invokeErr), "raw rgvarg index 2"; got != want {
		t.Fatalf("mismatched metadata diagnostic = %q, want %q", got, want)
	}
}
