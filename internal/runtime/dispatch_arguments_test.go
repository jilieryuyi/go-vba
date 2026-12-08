package runtime

import "testing"

func TestBuildAutomationDispatchParametersReordersArguments(t *testing.T) {
	request := DispatchRequest{
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(1)},
			{Name: "named", Value: Long(3), Named: true},
			{Name: "locale", IsLCID: true, Missing: true},
			{Name: "second", Value: Long(2)},
			{Name: "result", IsRetval: true, Missing: true},
		},
	}
	got, err := BuildAutomationDispatchParameters(request, map[string]int32{"Named": 17})
	if err != nil { t.Fatal(err) }
	if len(got.Arguments) != 3 || len(got.NamedDISPIDs) != 1 {
		t.Fatalf("layout lengths = %d arguments, %d named DISPIDs", len(got.Arguments), len(got.NamedDISPIDs))
	}
	if got.Arguments[0].Name != "named" || got.NamedDISPIDs[0] != 17 {
		t.Fatalf("named argument layout = %#v / %#v", got.Arguments, got.NamedDISPIDs)
	}
	if got.Arguments[1].Name != "second" || got.Arguments[2].Name != "first" {
		t.Fatalf("positional arguments were not reversed: %#v", got.Arguments)
	}
}

func TestBuildAutomationDispatchParametersPutsPropertyValueFirst(t *testing.T) {
	request := DispatchRequest{
		InvokeKind: DispatchInvokePropertyPut,
		Arguments: []DispatchArgument{
			{Name: "Row", Value: Long(4)},
			{Name: "Column", Value: Long(2), Named: true},
			{Name: "Value", Value: String("hello"), IsPropertyValue: true},
		},
	}
	got, err := BuildAutomationDispatchParameters(request, map[string]int32{"Column": 9})
	if err != nil { t.Fatal(err) }
	if len(got.Arguments) != 3 || len(got.NamedDISPIDs) != 2 {
		t.Fatalf("layout = %#v", got)
	}
	if got.Arguments[0].Name != "Value" || got.NamedDISPIDs[0] != DispatchPropertyPutDISPID {
		t.Fatalf("property value must be first named argument with DISPID_PROPERTYPUT: %#v", got)
	}
	if got.Arguments[1].Name != "Column" || got.NamedDISPIDs[1] != 9 {
		t.Fatalf("named index argument mismatch: %#v / %#v", got.Arguments, got.NamedDISPIDs)
	}
	if got.Arguments[2].Name != "Row" {
		t.Fatalf("positional index argument missing: %#v", got.Arguments)
	}
}

func TestBuildAutomationDispatchParametersRejectsUnresolvedNamedArgument(t *testing.T) {
	request := DispatchRequest{InvokeKind: DispatchInvokeMethod, Arguments: []DispatchArgument{{Name: "Mode", Named: true, Value: Long(1)}}}
	if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
		t.Fatal("expected unresolved named DISPID error")
	}
}

func TestBuildAutomationDispatchParametersRequiresPropertyValue(t *testing.T) {
	request := DispatchRequest{InvokeKind: DispatchInvokePropertyPut, Arguments: []DispatchArgument{{Name: "Index", Value: Long(1)}}}
	if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
		t.Fatal("expected setter without property value to be rejected")
	}
}


func TestBuildAutomationDispatchParametersRejectsDuplicateParameterNames(t *testing.T) {
    tests := []struct {
        name string
        args []DispatchArgument
    }{
        {
            name:"duplicate named case-insensitively",
            args:[]DispatchArgument{
                {Name:"Mode", Named:true, Value:Long(1)},
                {Name:"mode", Named:true, Value:Long(2)},
            },
        },
        {
            name:"duplicate positional and named binding",
            args:[]DispatchArgument{
                {Name:"Mode", Value:Long(1)},
                {Name:"MODE", Named:true, Value:Long(2)},
            },
        },
    }
    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            if _, err := BuildAutomationDispatchParameters(
                DispatchRequest{InvokeKind:DispatchInvokeMethod, Arguments:test.args},
                map[string]int32{"Mode":7},
            ); err == nil {
                t.Fatal("expected duplicate parameter binding to be rejected")
            }
        })
    }
}

func TestBuildAutomationDispatchParametersRejectsDuplicateAndReservedNamedDISPIDs(t *testing.T) {
    tests := []struct {
        name string
        args []DispatchArgument
        ids map[string]int32
    }{
        {
            name:"two names resolve to same DISPID",
            args:[]DispatchArgument{
                {Name:"First", Named:true, Value:Long(1)},
                {Name:"Second", Named:true, Value:Long(2)},
            },
            ids:map[string]int32{"First":11, "Second":11},
        },
        {
            name:"ordinary named argument uses property-put DISPID",
            args:[]DispatchArgument{{Name:"Mode", Named:true, Value:Long(1)}},
            ids:map[string]int32{"Mode":DispatchPropertyPutDISPID},
        },
    }
    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            if _, err := BuildAutomationDispatchParameters(
                DispatchRequest{InvokeKind:DispatchInvokeMethod, Arguments:test.args},
                test.ids,
            ); err == nil {
                t.Fatal("expected invalid named DISPID mapping to be rejected")
            }
        })
    }
}

func TestBuildAutomationDispatchParametersAllowsDistinctNamedDISPIDsAndSetterValue(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokePropertyPut,
        Arguments:[]DispatchArgument{
            {Name:"Row", Value:Long(3)},
            {Name:"Column", Named:true, Value:Long(4)},
            {Name:"Value", IsPropertyValue:true, Value:String("x")},
        },
    }
    got, err := BuildAutomationDispatchParameters(request, map[string]int32{"Column":9})
    if err != nil { t.Fatal(err) }
    if len(got.Arguments) != 3 || len(got.NamedDISPIDs) != 2 ||
        got.NamedDISPIDs[0] != DispatchPropertyPutDISPID || got.NamedDISPIDs[1] != 9 {
        t.Fatalf("valid setter named layout rejected or changed: %#v", got)
    }
}


func TestBuildAutomationDispatchParametersRejectsConflictingCaseFoldedDISPIDMap(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{{Name:"MODE", Named:true, Value:Long(1)}},
    }
    ids := map[string]int32{"Mode":7, "mode":8}
    if _, err := BuildAutomationDispatchParameters(request, ids); err == nil {
        t.Fatal("conflicting case-insensitive DISPID entries must be rejected")
    }
}


func TestBuildAutomationDispatchParametersExpandsParamArrayInReverseCOMOrder(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{
            {Name:"prefix", Value:Long(1)},
            {Name:"rest", Value:Empty(), IsParamArray:true, Variadic:[]Variant{String("a"), Long(2), Boolean(true)}},
        },
    }
    got, err := BuildAutomationDispatchParameters(request, nil)
    if err != nil { t.Fatal(err) }
    if len(got.Arguments) != 4 || len(got.NamedDISPIDs) != 0 {
        t.Fatalf("expanded DISPPARAMS = %#v", got)
    }
    want := []struct{name string; kind Kind}{
        {"rest", BooleanKind},
        {"rest", LongKind},
        {"rest", StringKind},
        {"prefix", LongKind},
    }
    for i, expected := range want {
        if got.Arguments[i].Name != expected.name || got.Arguments[i].Value.Kind() != expected.kind {
            t.Fatalf("rgvarg[%d] = %#v, want %s/%s", i, got.Arguments[i], expected.name, expected.kind)
        }
        if got.Arguments[i].ByReference || got.Arguments[i].Reference != nil {
            t.Fatalf("ParamArray element %d unexpectedly became ByRef: %#v", i, got.Arguments[i])
        }
    }
}

func TestBuildAutomationDispatchParametersOmitsEmptyParamArrayContainer(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{
            {Name:"prefix", Value:Long(1)},
            {Name:"rest", Value:Empty(), IsParamArray:true},
        },
    }
    got, err := BuildAutomationDispatchParameters(request, nil)
    if err != nil { t.Fatal(err) }
    if len(got.Arguments) != 1 || got.Arguments[0].Name != "prefix" {
        t.Fatalf("empty ParamArray should contribute zero DISPPARAMS arguments: %#v", got.Arguments)
    }
}

func TestBuildAutomationDispatchParametersRejectsInvalidParamArrayShapes(t *testing.T) {
    tests := []struct{
        name string
        argument DispatchArgument
    }{
        {
            name:"named ParamArray",
            argument:DispatchArgument{Name:"rest", Named:true, IsParamArray:true, Value:Empty()},
        },
        {
            name:"Missing ParamArray",
            argument:DispatchArgument{Name:"rest", IsParamArray:true, Missing:true, Value:Missing()},
        },
        {
            name:"ByRef ParamArray",
            argument:DispatchArgument{Name:"rest", IsParamArray:true, ByReference:true},
        },
        {
            name:"Missing ParamArray element",
            argument:DispatchArgument{Name:"rest", IsParamArray:true, Value:Empty(), Variadic:[]Variant{Long(1), Missing()}},
        },
        {
            name:"variadic values on ordinary parameter",
            argument:DispatchArgument{Name:"value", Value:Long(1), Variadic:[]Variant{Long(2)}},
        },
    }
    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            _, err := BuildAutomationDispatchParameters(
                DispatchRequest{InvokeKind:DispatchInvokeMethod, Arguments:[]DispatchArgument{test.argument}},
                nil,
            )
            if err == nil { t.Fatal("expected invalid argument shape to be rejected") }
        })
    }
}


func TestBuildAutomationDispatchParametersPreservesOptionalMissingPositionalHole(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{
            {Name:"first", Value:Long(1)},
            {Name:"middle", Value:Missing(), Missing:true, Optional:true},
            {Name:"last", Value:Long(3)},
        },
    }
    got, err := BuildAutomationDispatchParameters(request, nil)
    if err != nil { t.Fatal(err) }
    if len(got.Arguments) != 3 {
        t.Fatalf("argument count = %d, want 3: %#v", len(got.Arguments), got.Arguments)
    }
    if got.Arguments[0].Name != "last" || got.Arguments[1].Name != "middle" || got.Arguments[2].Name != "first" {
        t.Fatalf("optional positional hole moved or disappeared: %#v", got.Arguments)
    }
    if !got.Arguments[1].Missing || got.Arguments[1].Value.Kind() != MissingKind {
        t.Fatalf("optional hole = %#v, want Missing sentinel", got.Arguments[1])
    }
}

func TestBuildAutomationDispatchParametersPreservesNamedOptionalMissing(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{
            {Name:"Format", Named:true, Value:Missing(), Missing:true, Optional:true},
            {Name:"FileName", Value:String("report.docx")},
        },
    }
    got, err := BuildAutomationDispatchParameters(request, map[string]int32{"Format":17})
    if err != nil { t.Fatal(err) }
    if len(got.Arguments) != 2 || len(got.NamedDISPIDs) != 1 || got.NamedDISPIDs[0] != 17 {
        t.Fatalf("named optional Missing layout = %#v", got)
    }
    if got.Arguments[0].Name != "Format" || !got.Arguments[0].Missing ||
        got.Arguments[0].Value.Kind() != MissingKind || got.Arguments[1].Name != "FileName" {
        t.Fatalf("named optional Missing was not retained in the named prefix: %#v", got.Arguments)
    }
}


func TestBuildAutomationDispatchParametersRejectsDuplicateNameAcrossParamArraySlot(t *testing.T) {
    request := DispatchRequest{
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{
            {Name:"rest", Value:Empty(), IsParamArray:true, Variadic:[]Variant{Long(2)}},
            {Name:"REST", Value:Long(1)},
        },
    }
    if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
        t.Fatal("duplicate parameter identity involving ParamArray must be rejected")
    }
}


func TestBuildAutomationDispatchParametersRejectsInvalidPropertyValueSlotShapes(t *testing.T) {
	storage := Long(1)
	tests := []struct {
		name string
		argument DispatchArgument
	}{
		{name: "named", argument: DispatchArgument{Name: "Value", Named: true, IsPropertyValue: true, Value: Long(1)}},
		{name: "ByRef flag", argument: DispatchArgument{Name: "Value", ByReference: true, IsPropertyValue: true, Value: Long(1)}},
		{name: "reference handle", argument: DispatchArgument{Name: "Value", IsPropertyValue: true, Reference: &automationDispatchReferenceStub{identity: "setter-value", value: &storage}, Value: Long(1)}},
		{name: "ParamArray", argument: DispatchArgument{Name: "Value", IsPropertyValue: true, IsParamArray: true, Value: Empty()}},
		{name: "variadic payload", argument: DispatchArgument{Name: "Value", IsPropertyValue: true, Value: Long(1), Variadic: []Variant{Long(2)}}},
		{name: "LCID collision", argument: DispatchArgument{Name: "Value", IsPropertyValue: true, IsLCID: true, Value: Long(1)}},
		{name: "retval collision", argument: DispatchArgument{Name: "Value", IsPropertyValue: true, IsRetval: true, Value: Long(1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := DispatchRequest{
				InvokeKind: DispatchInvokePropertyPut,
				Arguments: []DispatchArgument{
					{Name: "Value", IsPropertyValue: true, Value: String("valid")},
					test.argument,
				},
			}
			if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
				t.Fatal("malformed property value slot was accepted")
			}
		})
	}
}


func TestBuildAutomationDispatchParametersValidatesMissingSentinelContract(t *testing.T) {
	tests := []struct {
		name string
		argument DispatchArgument
	}{
		{
			name: "flag without sentinel",
			argument: DispatchArgument{Name: "optional", Optional: true, Missing: true, Value: Long(1)},
		},
		{
			name: "sentinel without flag",
			argument: DispatchArgument{Name: "optional", Optional: true, Value: Missing()},
		},
		{
			name: "required parameter marked Missing",
			argument: DispatchArgument{Name: "required", Value: Missing(), Missing: true},
		},
		{
			name: "property value sentinel",
			argument: DispatchArgument{Name: "Value", IsPropertyValue: true, Value: Missing()},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind := DispatchInvokeMethod
			if test.argument.IsPropertyValue {
				kind = DispatchInvokePropertyPut
			}
			_, err := BuildAutomationDispatchParameters(
				DispatchRequest{InvokeKind: kind, Arguments: []DispatchArgument{test.argument}},
				nil,
			)
			if err == nil {
				t.Fatal("inconsistent or illegal Missing argument was accepted")
			}
		})
	}
}

func TestBuildAutomationDispatchParametersAcceptsConsistentOptionalMissing(t *testing.T) {
	request := DispatchRequest{
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "first", Value: Long(1)},
			{Name: "middle", Optional: true, Missing: true, Value: Missing()},
		},
	}
	got, err := BuildAutomationDispatchParameters(request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Arguments) != 2 || got.Arguments[0].Name != "middle" ||
		!got.Arguments[0].Missing || got.Arguments[0].Value.Kind() != MissingKind {
		t.Fatalf("optional Missing argument was not preserved: %#v", got.Arguments)
	}
}


func TestBuildAutomationDispatchParametersRejectsMalformedReservedMetadataSlots(t *testing.T) {
	tests := []struct {
		name string
		args []DispatchArgument
	}{
		{
			name: "LCID also retval",
			args: []DispatchArgument{{Name: "metadata", IsLCID: true, IsRetval: true}},
		},
		{
			name: "duplicate LCID",
			args: []DispatchArgument{{Name: "lcid1", IsLCID: true}, {Name: "lcid2", IsLCID: true}},
		},
		{
			name: "duplicate retval",
			args: []DispatchArgument{{Name: "retval1", IsRetval: true}, {Name: "retval2", IsRetval: true}},
		},
		{
			name: "named LCID",
			args: []DispatchArgument{{Name: "lcid", IsLCID: true, Named: true}},
		},
		{
			name: "ByRef retval",
			args: []DispatchArgument{{Name: "result", IsRetval: true, ByReference: true}},
		},
		{
			name: "reference-bearing retval",
			args: []DispatchArgument{{Name: "result", IsRetval: true, Reference: &automationDispatchReferenceStub{identity: "retval", value: new(Variant)}}},
		},
		{
			name: "ParamArray LCID",
			args: []DispatchArgument{{Name: "lcid", IsLCID: true, IsParamArray: true}},
		},
		{
			name: "variadic retval",
			args: []DispatchArgument{{Name: "result", IsRetval: true, Variadic: []Variant{Long(1)}}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := BuildAutomationDispatchParameters(
				DispatchRequest{InvokeKind: DispatchInvokeMethod, Arguments: test.args},
				nil,
			); err == nil {
				t.Fatal("malformed reserved metadata slots were accepted")
			}
		})
	}
}

func TestBuildAutomationDispatchParametersAcceptsSingleReservedMetadataSlots(t *testing.T) {
	request := DispatchRequest{
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "lcid", IsLCID: true, Missing: true},
			{Name: "result", IsRetval: true, Missing: true},
			{Name: "value", Value: Long(42)},
		},
	}
	got, err := BuildAutomationDispatchParameters(request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Arguments) != 1 || got.Arguments[0].Name != "value" {
		t.Fatalf("reserved metadata slots leaked into DISPPARAMS: %#v", got.Arguments)
	}
}

func TestBuildAutomationDispatchParametersRejectsMissingByRefStorage(t *testing.T) {
	storage := Long(42)
	request := DispatchRequest{
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{{
			Name: "optionalValue", Value: Missing(), Missing: true, Optional: true,
			ByReference: true, Reference: &automationDispatchReferenceStub{
				identity: "missing-optional", value: &storage,
			},
		}},
	}
	if _, err := BuildAutomationDispatchParameters(request, nil); err == nil {
		t.Fatal("Missing Optional argument must not retain writable ByRef storage")
	}
	if got, _ := storage.Int64(); got != 42 {
		t.Fatalf("dispatch validation changed caller storage: %d", got)
	}
}

