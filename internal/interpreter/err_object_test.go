package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestErrRaiseExposesNumberDescriptionAndSource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("number", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("description", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext("On Error GoTo Handler\nErr.Raise 513, \"unit-test\", \"boom\"\nGoTo Done\nHandler:\nnumber = Err.Number\ndescription = Err.Description\nsource = Err.Source\nResume Next\nDone:")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]string{
		"number":      "513",
		"description": "boom",
		"source":      "unit-test",
	} {
		got, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		textValue, err := runtime.CStr(got)
		if err != nil {
			t.Fatal(err)
		}
		value, _ := textValue.Text()
		if value != want {
			t.Fatalf("%s = %q, want %q", name, value, want)
		}
	}
}

func TestErrClearResetsStateAndErrPropertiesAreWritable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	program := parseStatementsForContext("Err.Number = 77\nErr.Description = \"manual\"\nErr.Source = \"test\"\nErr.HelpFile = \"help.chm\"\nErr.HelpContext = 42")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("assign Err properties: %v", err)
	}
	for name, want := range map[string]string{
		"Number":      "77",
		"Description": "manual",
		"Source":      "test",
		"HelpFile":    "help.chm",
		"HelpContext": "42",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "Number" || name == "HelpContext" {
			n, _ := value.Int64()
			expected := int64(77)
			if name == "HelpContext" {
				expected = 42
			}
			if n != expected {
				t.Fatalf("Err.%s = %d, want %d", name, n, expected)
			}
		} else {
			text, _ := value.Text()
			if text != want {
				t.Fatalf("Err.%s = %q, want %q", name, text, want)
			}
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	for _, name := range []string{"Number", "Description", "Source", "HelpFile", "HelpContext"} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "Number" || name == "HelpContext" {
			n, _ := value.Int64()
			if n != 0 {
				t.Fatalf("Err.%s = %d after Clear, want 0", name, n)
			}
		} else {
			text, _ := value.Text()
			if text != "" {
				t.Fatalf("Err.%s = %q after Clear, want empty", name, text)
			}
		}
	}
}

func TestErrStateIsIsolatedBetweenEvaluationContexts(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := first.Execute(parseStatementsForContext("On Error Resume Next\nmissing = 1")); err != nil {
		t.Fatal(err)
	}
	value, err := second.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatal(err)
	}
	number, _ := value.Int64()
	if number != 0 {
		t.Fatalf("second context Err.Number = %d, want 0", number)
	}
}

func TestErrCapturesRuntimeErrorNumberAndDescription(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Double(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nresult = 1 / 0")); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	number, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatal(err)
	}
	gotNumber, _ := number.Int64()
	if gotNumber != runtime.ErrNumberDivisionByZero {
		t.Fatalf("Err.Number = %d, want %d", gotNumber, runtime.ErrNumberDivisionByZero)
	}
	description, err := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if err != nil {
		t.Fatal(err)
	}
	gotDescription, _ := description.Text()
	if gotDescription != "Division by zero" {
		t.Fatalf("Err.Description = %q, want Division by zero", gotDescription)
	}
}

func TestErrRaiseHelpMetadataAndReadOnlyLastDllError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// Resume clears the public Err properties, so the handler leaves the active
	// error condition intact for the metadata assertions below.
	program := parseStatementsForContext("On Error GoTo Handler\nErr.Raise 700, \"host\", \"failed\", \"help.chm\", 42\nGoTo Done\nHandler:\nGoTo Done\nDone:")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]string{
		"HelpFile":     "help.chm",
		"HelpContext":  "42",
		"LastDllError": "0",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "HelpFile" {
			got, _ := value.Text()
			if got != want {
				t.Fatalf("Err.%s = %q, want %q", name, got, want)
			}
		} else {
			got, _ := value.Int64()
			if fmt.Sprint(got) != want {
				t.Fatalf("Err.%s = %d, want %s", name, got, want)
			}
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Err.HelpFile = \"manual.chm\"\nErr.HelpContext = 99")); err != nil {
		t.Fatalf("write help metadata: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"HelpFile":    "",
		"HelpContext": "0",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "HelpFile" {
			got, _ := value.Text()
			if got != want {
				t.Fatalf("Err.%s after Clear = %q, want empty", name, got)
			}
		} else {
			got, _ := value.Int64()
			if got != 0 {
				t.Fatalf("Err.%s after Clear = %d, want 0", name, got)
			}
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Err.LastDllError = 1")); err == nil {
		t.Fatal("Err.LastDllError assignment unexpectedly succeeded")
	}
}

func TestErrStateUsesHostErrorAdapter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cause := errors.New("backing document is locked")
	ctx.recordRuntimeError(runtime.NewHostError(4605, "Document is locked", "Office.Document.Save", "office-help.chm", 88, cause))
	for name, want := range map[string]string{
		"Number": "4605", "Description": "Document is locked",
		"Source": "Office.Document.Save", "HelpFile": "office-help.chm", "HelpContext": "88",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "Description" || name == "Source" || name == "HelpFile" {
			got, _ := value.Text()
			if got != want {
				t.Fatalf("Err.%s = %q, want %q", name, got, want)
			}
		} else {
			got, _ := value.Int64()
			if fmt.Sprint(got) != want {
				t.Fatalf("Err.%s = %d, want %s", name, got, want)
			}
		}
	}
}

func TestErrLongPropertiesRejectOverflowWithoutTruncation(t *testing.T) {
	state := &errState{number: 17, description: "preserve", source: "existing", helpContext: 23}
	object := &errObject{state: state}

	for _, tc := range []struct {
		name   string
		member string
		value  runtime.Variant
	}{
		{name: "positive Number", member: "Number", value: runtime.LongLong(2147483648)},
		{name: "negative Number", member: "Number", value: runtime.LongLong(-2147483649)},
		{name: "HelpContext", member: "HelpContext", value: runtime.LongLong(2147483648)},
	} {
		err := object.LetMember(tc.member, tc.value)
		if !errors.Is(err, runtime.ErrOverflow) {
			t.Errorf("Err.%s assignment error = %v, want ErrOverflow", tc.member, err)
		}
		if state.number != 17 || state.description != "preserve" ||
			state.source != "existing" || state.helpContext != 23 {
			t.Fatalf("Err state mutated after rejected %s assignment: %#v", tc.name, state)
		}
	}
}

func TestErrRaiseRejectsLongOverflowBeforeUpdatingState(t *testing.T) {
	for _, tc := range []struct {
		name      string
		arguments []runtime.Variant
	}{
		{
			name: "number",
			arguments: []runtime.Variant{
				runtime.LongLong(2147483648), runtime.String("new-source"), runtime.String("new-description"),
			},
		},
		{
			name: "help context",
			arguments: []runtime.Variant{
				runtime.Long(5), runtime.String("new-source"), runtime.String("new-description"),
				runtime.String("help.chm"), runtime.LongLong(2147483648),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &errState{number: 17, description: "preserve", source: "existing", helpFile: "old.chm", helpContext: 23}
			object := &errObject{state: state}
			_, err := object.InvokeMember("Raise", tc.arguments)
			if !errors.Is(err, runtime.ErrOverflow) {
				t.Fatalf("Err.Raise error = %v, want ErrOverflow", err)
			}
			if state.number != 17 || state.description != "preserve" ||
				state.source != "existing" || state.helpFile != "old.chm" || state.helpContext != 23 {
				t.Fatalf("Err.Raise mutated state after rejected %s: %#v", tc.name, state)
			}
		})
	}
}

func TestErrStateDoesNotWrapOutOfRangeHostMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.recordRuntimeError(runtime.NewHostError(
		2147483648, "invalid host error number", "Host.Operation", "help.chm", 2147483648, errors.New("host failure"),
	))

	for name, want := range map[string]int64{
		"Number":      int64(runtime.ErrNumberOverflow),
		"HelpContext": 0,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("Err.%s = %d, want %d", name, got, want)
		}
	}
	description, err := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := description.Text(); got != "Overflow" {
		t.Fatalf("Err.Description = %q, want Overflow", got)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("Err.Source"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := source.Text(); got != "Host.Operation" {
		t.Fatalf("Err.Source = %q, want Host.Operation", got)
	}
}


const vbObjectErrorTestNumber int64 = runtime.VBObjectError + 513

func TestErrRaiseUsesCatalogDescriptionWhenOmitted(t *testing.T) {
	for _, tc := range []struct {
		name        string
		number      int64
		want        string
	}{
		{name: "known VBA error", number: 6, want: "Overflow"},
		{name: "custom error", number:  vbObjectErrorTestNumber, want: "Application-defined or object-defined error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &errState{}
			object := &errObject{state: state}
			_, raised := object.InvokeMember("Raise", []runtime.Variant{runtime.LongLong(tc.number)})
			var runtimeErr *runtime.RuntimeError
			if !errors.As(raised, &runtimeErr) {
				t.Fatalf("Err.Raise error = %v, want RuntimeError", raised)
			}
			if state.description != tc.want || runtimeErr.Description != tc.want {
				t.Fatalf("description state/error = %q/%q, want %q", state.description, runtimeErr.Description, tc.want)
			}
		})
	}
}


func TestErrClearResetsLastDllErrorAndAllMetadata(t *testing.T) {
	state := &errState{
		number: 5, description: "failure", source: "Native.Api",
		helpFile: "native-help.chm", helpContext: 42, lastDllError: 1234,
	}
	object := &errObject{state: state}
	if _, err := object.InvokeMember("Clear", nil); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	if *state != (errState{}) {
		t.Fatalf("Err.Clear left stale state: %#v", state)
	}
}


func TestErrRaiseVBObjectErrorExpressionEndToEnd(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"number": runtime.Long(0),
		"source": runtime.String(""),
		"description": runtime.String(""),
		"helpFile": runtime.String(""),
		"helpContext": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	value, err := ctx.Evaluate(parseExpressionForContext("vbObjectError + 513"))
	if err != nil {
		t.Fatalf("evaluate vbObjectError expression: %v", err)
	}
	if value.Kind() != runtime.LongKind {
		t.Fatalf("vbObjectError + 513 kind = %v, want Long", value.Kind())
	}
	if got, _ := value.Int64(); got != runtime.VBObjectError+513 {
		t.Fatalf("vbObjectError + 513 = %d, want %d", got, runtime.VBObjectError+513)
	}

	program := parseStatementsForContext("On Error GoTo Handler\nErr.Raise vbObjectError + 513, \"custom.source\", \"custom description\", \"custom-help.chm\", 23\nGoTo Done\nHandler:\nnumber = Err.Number\nsource = Err.Source\ndescription = Err.Description\nhelpFile = Err.HelpFile\nhelpContext = Err.HelpContext\nResume Next\nDone:")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Err.Raise vbObjectError + 513: %v", err)
	}
	for name, want := range map[string]string{
		"number": "-2147220991",
		"source": "custom.source",
		"description": "custom description",
		"helpFile": "custom-help.chm",
		"helpContext": "23",
	} {
		got, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "source" || name == "description" || name == "helpFile" {
			textValue, textErr := runtime.CStr(got)
			if textErr != nil {
				t.Fatal(textErr)
			}
			actual, _ := textValue.Text()
			if actual != want {
				t.Errorf("%s = %q, want %q", name, actual, want)
			}
			continue
		}
		actual, intErr := got.Int64()
		if intErr != nil {
			t.Fatal(intErr)
		}
		if fmt.Sprint(actual) != want {
			t.Errorf("%s = %d, want %s", name, actual, want)
		}
	}
	// Resume Next clears the public Err properties. The most recently raised
	// error stays observable through Error() without an argument.
	if ctx.errState.number != 0 || ctx.errState.source != "" || ctx.errState.description != "" {
		t.Fatalf("Err public properties were not cleared by Resume Next: %+v", ctx.errState)
	}
	if wantNumber := runtime.VBObjectError + 513; int64(ctx.errState.lastRaisedNumber) != wantNumber {
		t.Fatalf("last raised Err.Number = %d, want %d", ctx.errState.lastRaisedNumber, wantNumber)
	}
}


// TestVBObjectErrorCanBeShadowedByVisibleVariable verifies that the built-in
// constant follows normal VBA identifier lookup rather than bypassing scope.
func TestVBObjectErrorCanBeShadowedByVisibleVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("vbObjectError", runtime.Long(1234)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("vbObjectError"))
	if err != nil {
		t.Fatalf("resolve shadowing variable: %v", err)
	}
	if value.Kind() != runtime.LongKind {
		t.Fatalf("shadowing value kind = %v, want Long", value.Kind())
	}
	if got, _ := value.Int64(); got != 1234 {
		t.Fatalf("vbObjectError = %d, want shadowing value 1234", got)
	}
}

// TestVBObjectErrorBuiltInRemainsAvailableWithoutShadowing protects the
// built-in value and its VBA Long subtype after ordinary scope lookup.
func TestVBObjectErrorBuiltInRemainsAvailableWithoutShadowing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.Evaluate(parseExpressionForContext("vbObjectError"))
	if err != nil {
		t.Fatalf("resolve built-in vbObjectError: %v", err)
	}
	if value.Kind() != runtime.LongKind {
		t.Fatalf("built-in value kind = %v, want Long", value.Kind())
	}
	if got, _ := value.Int64(); got != runtime.VBObjectError {
		t.Fatalf("vbObjectError = %d, want %d", got, runtime.VBObjectError)
	}
}


func TestErrRaiseReusesExistingMetadataForOmittedArguments(t *testing.T) {
	state := &errState{
		number: 17, description: "previous description", source: "Previous.Project.Module",
		helpFile: "previous-help.chm", helpContext: 314,
	}
	object := &errObject{state: state}
	_, raised := object.InvokeMember("Raise", []runtime.Variant{
		runtime.Long(701), runtime.Missing(), runtime.Missing(), runtime.Missing(), runtime.Missing(),
	})
	var runtimeErr *runtime.RuntimeError
	if !errors.As(raised, &runtimeErr) {
		t.Fatalf("Err.Raise error = %v, want RuntimeError", raised)
	}
	if state.number != 701 || runtimeErr.Number != 701 {
		t.Fatalf("Err.Number = %d / raised number %d, want 701", state.number, runtimeErr.Number)
	}
	if state.description != "previous description" || runtimeErr.Description != "previous description" ||
		state.source != "Previous.Project.Module" || runtimeErr.Source != "Previous.Project.Module" ||
		state.helpFile != "previous-help.chm" || runtimeErr.HelpFile != "previous-help.chm" ||
		state.helpContext != 314 || runtimeErr.HelpContext != 314 {
		t.Fatalf("omitted Err.Raise arguments did not reuse existing metadata: state=%#v error=%#v", state, runtimeErr)
	}
}

func TestErrRaiseTreatsExplicitEmptyArgumentsAsValues(t *testing.T) {
	state := &errState{
		number: 17, description: "previous description", source: "Previous.Project.Module",
		helpFile: "previous-help.chm", helpContext: 314,
	}
	object := &errObject{state: state}
	_, raised := object.InvokeMember("Raise", []runtime.Variant{
		runtime.Long(702), runtime.Empty(), runtime.Empty(), runtime.Empty(), runtime.Long(0),
	})
	var runtimeErr *runtime.RuntimeError
	if !errors.As(raised, &runtimeErr) {
		t.Fatalf("Err.Raise error = %v, want RuntimeError", raised)
	}
	if state.source != "" || runtimeErr.Source != "" ||
		state.description != "" || runtimeErr.Description != "" ||
		state.helpFile != "" || runtimeErr.HelpFile != "" ||
		state.helpContext != 0 || runtimeErr.HelpContext != 0 {
		t.Fatalf("explicit Empty arguments did not replace prior metadata: state=%#v error=%#v", state, runtimeErr)
	}
}


func TestBuiltinErrorFunctionLookupAndLastRaisedError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	evaluateText := func(expression string) string {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", expression, err)
		}
		got, err := value.Text()
		if err != nil {
			t.Fatalf("read %s result: %v", expression, err)
		}
		return got
	}

	if got := evaluateText("Error()"); got != "" {
		t.Fatalf("Error() before any error = %q, want empty", got)
	}
	if got := evaluateText("Error(0)"); got != "" {
		t.Fatalf("Error(0) = %q, want empty", got)
	}
	if got := evaluateText("Error(6)"); got != "Overflow" {
		t.Fatalf("Error(6) = %q, want Overflow", got)
	}
	if got := evaluateText("Error(65000)"); got != "Application-defined or object-defined error" {
		t.Fatalf("Error(65000) = %q, want application-defined fallback", got)
	}
	// MS-VBAL permits negative HRESULT-style values; values above 65535 are
	// rejected with VBA error 6.
	if got := evaluateText("Error(-2147221503)"); got != "Application-defined or object-defined error" {
		t.Fatalf("Error(negative HRESULT) = %q, want application-defined fallback", got)
	}
	if got := evaluateText("Error(-2147483648)"); got != "Application-defined or object-defined error" {
		t.Fatalf("Error(minimum signed Long HRESULT) = %q, want application-defined fallback", got)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Error(65536)")); !errors.Is(err, runtime.ErrOverflow) {
		t.Fatalf("Error(65536) = %v, want Overflow", err)
	}
}

func TestBuiltinErrorWithoutArgumentUsesLastRaisedNotErrNumber(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	object := &errObject{state: ctx.errState}
	_, raised := object.InvokeMember("Raise", []runtime.Variant{runtime.Long(6)})
	var runtimeErr *runtime.RuntimeError
	if !errors.As(raised, &runtimeErr) {
		t.Fatalf("Err.Raise = %v, want RuntimeError", raised)
	}

	if err := object.LetMember("Number", runtime.Long(7)); err != nil {
		t.Fatalf("assign Err.Number: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Error()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "Overflow" {
		t.Fatalf("Error() = %q after Err.Number changed, want most recent raised error description", got)
	}

	if _, err := object.InvokeMember("Clear", nil); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("Error()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "Overflow" {
		t.Fatalf("Error() = %q after Err.Clear, want last raised error description", got)
	}
}


func TestBuiltinErrorDollarAndHRESULTLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for expression, want := range map[string]string{
		"Error$(6)": "Overflow",
		"Error$(-2146828282)": "Overflow", // 0x800A0006
		"Error(-2147352571)": "Type mismatch", // DISP_E_TYPEMISMATCH
		"Error$(-2147221503)": "Application-defined or object-defined error", // vbObjectError + 1
		"Error$(-2147483648)": "Application-defined or object-defined error", // minimum signed Long
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Errorf("%s: %v", expression, err)
			continue
		}
		got, err := value.Text()
		if err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", expression, got, err, want)
		}
		if value.Kind() != runtime.StringKind {
			t.Errorf("%s returned Variant kind %v, want String payload", expression, value.Kind())
		}
	}
}


// Err.Clear separates the public Err metadata from Error()'s historical
// last-raised record. A later Err.Raise with omitted optional arguments must
// use the cleared public metadata, not resurrect the older description.
func TestErrRaiseAfterClearDoesNotReusePreviousRaisedDescription(t *testing.T) {
	for _, tc := range []struct {
		name   string
		number int64
		want   string
	}{
		{name: "known error catalog", number: 6, want: "Overflow"},
		{name: "custom error fallback", number: runtime.VBObjectError + 513, want: "Application-defined or object-defined error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			object := &errObject{state: ctx.errState}

			_, firstErr := object.InvokeMember("Raise", []runtime.Variant{
				runtime.LongLong(runtime.VBObjectError + 513), runtime.String("old.source"), runtime.String("stale description"),
				runtime.String("old-help.chm"), runtime.Long(91),
			})
			var firstRuntimeErr *runtime.RuntimeError
			if !errors.As(firstErr, &firstRuntimeErr) {
				t.Fatalf("first Err.Raise = %v, want RuntimeError", firstErr)
			}
			if _, err := object.InvokeMember("Clear", nil); err != nil {
				t.Fatalf("Err.Clear: %v", err)
			}

			_, secondErr := object.InvokeMember("Raise", []runtime.Variant{runtime.LongLong(tc.number)})
			var secondRuntimeErr *runtime.RuntimeError
			if !errors.As(secondErr, &secondRuntimeErr) {
				t.Fatalf("second Err.Raise = %v, want RuntimeError", secondErr)
			}
			if secondRuntimeErr.Description != tc.want || ctx.errState.description != tc.want {
				t.Fatalf("description after Clear + Raise = %q / %q, want %q",
					secondRuntimeErr.Description, ctx.errState.description, tc.want)
			}
			if ctx.errState.source != "GoVBA" || ctx.errState.helpFile != "" || ctx.errState.helpContext != 0 {
				t.Fatalf("omitted metadata resurrected values from before Err.Clear: %#v", ctx.errState)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("Error()"))
			if err != nil {
				t.Fatalf("Error(): %v", err)
			}
			if got, _ := value.Text(); got != tc.want {
				t.Fatalf("Error() after second Raise = %q, want %q", got, tc.want)
			}
		})
	}
}


func TestErrRaiseAfterClearOptionalMetadataEndToEnd(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	initial := map[string]runtime.Variant{
		"number": runtime.Long(0),
		"description": runtime.String(""),
		"source": runtime.String(""),
		"helpFile": runtime.String(""),
		"helpContext": runtime.Long(0),
		"lastDescription": runtime.String(""),
	}
	for name, value := range initial {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(`On Error Resume Next
Err.Raise vbObjectError + 513, "old.source", "stale description", "old-help.chm", 91
Err.Clear
Err.Raise 6
number = Err.Number
description = Err.Description
source = Err.Source
helpFile = Err.HelpFile
helpContext = Err.HelpContext
lastDescription = Error()`)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Err.Raise lifecycle: %v", err)
	}

	for name, want := range map[string]string{
		"description": "Overflow",
		"source": "GoVBA",
		"helpFile": "",
		"lastDescription": "Overflow",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		got, err := runtime.CStr(value)
		if err != nil {
			t.Fatalf("convert %s: %v", name, err)
		}
		actual, _ := got.Text()
		if actual != want {
			t.Errorf("%s = %q, want %q", name, actual, want)
		}
	}

	for name, want := range map[string]int64{
		"number": 6,
		"helpContext": 0,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil {
			t.Fatalf("convert %s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
}


func TestErrRaiseAcceptsProtocolErrorNumberBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		number int64
		want   int64
		desc   string
	}{
		{name: "zero", number: 0, want: 0, desc: ""},
		{name: "last reserved system number", number: 512, want: 512, desc: "Application-defined or object-defined error"},
		{name: "first user-defined number", number: 513, want: 513, desc: "Application-defined or object-defined error"},
		{name: "last built-in range number", number: 65535, want: 65535, desc: "Application-defined or object-defined error"},
		{name: "first object error number", number: runtime.VBObjectError + 513, want: runtime.VBObjectError + 513, desc: "Application-defined or object-defined error"},
		{name: "last object error number", number: runtime.VBObjectError + 65535, want: runtime.VBObjectError + 65535, desc: "Application-defined or object-defined error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state := &errState{}
			object := &errObject{state: state}
			_, raised := object.InvokeMember("Raise", []runtime.Variant{runtime.LongLong(tc.number)})
			var runtimeErr *runtime.RuntimeError
			if !errors.As(raised, &runtimeErr) {
				t.Fatalf("Err.Raise(%d) = %v, want RuntimeError", tc.number, raised)
			}
			if int64(state.number) != tc.want || int64(runtimeErr.Number) != tc.want {
				t.Fatalf("Err.Number/runtime error = %d/%d, want %d", state.number, runtimeErr.Number, tc.want)
			}
			if state.description != tc.desc || runtimeErr.Description != tc.desc {
				t.Fatalf("Err.Description/runtime description = %q/%q, want %q", state.description, runtimeErr.Description, tc.desc)
			}
		})
	}
}

func TestErrRaiseValidationFailureDoesNotMutateExistingState(t *testing.T) {
	tests := []struct {
		name      string
		arguments []runtime.Variant
		wantErr   error
	}{
		{
			name:      "negative non-object error number",
			arguments: []runtime.Variant{runtime.Long(-1)},
			wantErr:   ErrUnsupportedArgument,
		},
		{
			name:      "number above built-in range",
			arguments: []runtime.Variant{runtime.Long(65536)},
			wantErr:   ErrUnsupportedArgument,
		},
		{
			name:      "object error below reserved custom range",
			arguments: []runtime.Variant{runtime.LongLong(runtime.VBObjectError + 512)},
			wantErr:   ErrUnsupportedArgument,
		},
		{
			name:      "object error above custom range",
			arguments: []runtime.Variant{runtime.LongLong(runtime.VBObjectError + 65536)},
			wantErr:   ErrUnsupportedArgument,
		},
		{
			name:      "help context overflow",
			arguments: []runtime.Variant{runtime.Long(703), runtime.Missing(), runtime.Missing(), runtime.Missing(), runtime.LongLong(2147483648)},
			wantErr:   runtime.ErrOverflow,
		},
		{
			name:      "number conversion overflow",
			arguments: []runtime.Variant{runtime.LongLong(2147483648)},
			wantErr:   runtime.ErrOverflow,
		},
		{
			name:      "missing required number",
			arguments: nil,
			wantErr:   ErrUnsupportedArgument,
		},
		{
			name:      "too many arguments",
			arguments: []runtime.Variant{
				runtime.Long(704), runtime.Missing(), runtime.Missing(),
				runtime.Missing(), runtime.Missing(), runtime.Missing(),
			},
			wantErr: ErrUnsupportedArgument,
		},
		{
			name:      "invalid help context conversion",
			arguments: []runtime.Variant{
				runtime.Long(705), runtime.Missing(), runtime.Missing(),
				runtime.Missing(), runtime.String("not a number"),
			},
			wantErr: runtime.ErrTypeMismatch,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := errState{
				number: 17, description: "prior description", source: "Prior.Module",
				helpFile: "prior-help.chm", helpContext: 314, lastDllError: 123,
				lastRaisedNumber: 16, lastRaisedDescription: "last raised description",
			}
			state := before
			object := &errObject{state: &state}
			_, err := object.InvokeMember("Raise", tc.arguments)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Err.Raise error = %v, want errors.Is(_, %v)", err, tc.wantErr)
			}
			if state != before {
				t.Fatalf("failed Err.Raise mutated state: before=%#v after=%#v", before, state)
			}
		})
	}
}


func TestErrRaiseMixedOmittedAndExplicitOptionalArguments(t *testing.T) {
	tests := []struct {
		name      string
		wantNumber int32
		arguments []runtime.Variant
		source    string
		desc      string
		helpFile  string
		context   int32
	}{
		{
			name: "omitted source and help file", wantNumber: 721,
			arguments: []runtime.Variant{
				runtime.Long(721), runtime.Missing(), runtime.String("new description"),
				runtime.Missing(), runtime.Long(7210),
			},
			source: "Prior.Module", desc: "new description",
			helpFile: "prior-help.chm", context: 7210,
		},
		{
			name: "omitted description and context", wantNumber: 722,
			arguments: []runtime.Variant{
				runtime.Long(722), runtime.String("New.Module"), runtime.Missing(),
				runtime.String("new-help.chm"), runtime.Missing(),
			},
			source: "New.Module", desc: "prior description",
			helpFile: "new-help.chm", context: 314,
		},
		{
			name: "explicit empty source with omitted remaining values", wantNumber: 723,
			arguments: []runtime.Variant{
				runtime.Long(723), runtime.Empty(), runtime.Missing(),
				runtime.Missing(), runtime.Missing(),
			},
			source: "", desc: "prior description",
			helpFile: "prior-help.chm", context: 314,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state := &errState{
				number: 17, description: "prior description", source: "Prior.Module",
				helpFile: "prior-help.chm", helpContext: 314,
			}
			object := &errObject{state: state}
			_, raised := object.InvokeMember("Raise", tc.arguments)
			var runtimeErr *runtime.RuntimeError
			if !errors.As(raised, &runtimeErr) {
				t.Fatalf("Err.Raise = %v, want RuntimeError", raised)
			}
			if state.number != int32(tc.wantNumber) {
				t.Fatalf("Err.Number = %d, want supplied number", state.number)
			}
			if state.source != tc.source || state.description != tc.desc ||
				state.helpFile != tc.helpFile || state.helpContext != tc.context {
				t.Fatalf("Err state = %#v, want source=%q description=%q helpFile=%q helpContext=%d",
					state, tc.source, tc.desc, tc.helpFile, tc.context)
			}
			if runtimeErr.Source != tc.source || runtimeErr.Description != tc.desc ||
				runtimeErr.HelpFile != tc.helpFile || runtimeErr.HelpContext != int(tc.context) {
				t.Fatalf("raised metadata = %#v, want source=%q description=%q helpFile=%q helpContext=%d",
					runtimeErr, tc.source, tc.desc, tc.helpFile, tc.context)
			}
		})
	}
}


func TestErrRaiseUsesProjectIdentityWhenSourceIsNotAlreadySet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity("Contoso.WordAutomation"); err != nil {
		t.Fatalf("SetProjectIdentity: %v", err)
	}
	if err := ctx.DeclareVariable("capturedSource", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"Err.Raise 785\n" +
			"capturedSource = Err.Source",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Err.Raise without Source: %v", err)
	}
	value, err := ctx.Variables.Get("capturedSource")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "Contoso.WordAutomation" {
		t.Fatalf("Err.Source = %q, want project identity", got)
	}
}

func TestErrRaiseOptionalSourceReuseAndExplicitEmpty(t *testing.T) {
	state := &errState{defaultSource: "Project.Default", source: ""}
	object := &errObject{state: state}

	_, raised := object.InvokeMember("Raise", []runtime.Variant{runtime.Long(785)})
	if raised == nil {
		t.Fatal("Err.Raise should return the raised runtime error")
	}
	if state.source != "Project.Default" {
		t.Fatalf("default Err.Source = %q, want project identity", state.source)
	}

	state.source = "Existing.Component"
	_, raised = object.InvokeMember("Raise", []runtime.Variant{
		runtime.Long(786), runtime.Missing(),
	})
	if raised == nil {
		t.Fatal("Err.Raise with Missing Source should raise")
	}
	if state.source != "Existing.Component" {
		t.Fatalf("omitted Err.Source = %q, want preserved source", state.source)
	}

	_, raised = object.InvokeMember("Raise", []runtime.Variant{
		runtime.Long(787), runtime.Empty(),
	})
	if raised == nil {
		t.Fatal("Err.Raise with explicit Empty Source should raise")
	}
	if state.source != "" {
		t.Fatalf("explicit Empty Err.Source = %q, want empty string", state.source)
	}
}


func TestErrClearPreservesErrorFunctionAfterHandledRuntimeError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("divisor", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Double(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext("On Error Resume Next\nresult = 1 / divisor\nErr.Clear")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute handled error and Err.Clear: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
		t.Errorf("Err.Number = %v, %v; want 0", value, valueErr)
	}

	value, err = ctx.Evaluate(parseExpressionForContext("Error()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, textErr := value.Text(); textErr != nil || got != "Division by zero" {
		t.Errorf("Error() after Err.Clear = %q, %v; want last raised division error", got, textErr)
	}
}


func TestRecordLastDllErrorExposesHostValueAndErrClearResetsIt(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	first.RecordLastDllError(1234)
	first.RecordLastDllError(-2147024891) // HRESULT-shaped signed DWORD value.
	for ctx, want := range map[*EvaluationContext]int64{
		first:  -2147024891,
		second: 0,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err.LastDllError"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("Err.LastDllError = %d, %v; want %d", got, err, want)
		}
	}

	if err := first.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	value, err := first.Evaluate(parseExpressionForContext("Err.LastDllError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("Err.LastDllError after Clear = %d, want 0", got)
	}
}

func TestRecordLastDllErrorIsSafeOnNilContext(t *testing.T) {
	var ctx *EvaluationContext
	ctx.RecordLastDllError(5)
}


func TestErrRaiseAndNumberAssignmentPreserveLastDllError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// Configure the handler first: executing an On Error statement clears the
	// public Err properties, including LastDllError.
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next")); err != nil {
		t.Fatalf("configure Resume Next: %v", err)
	}
	ctx.RecordLastDllError(-2147024891)

	program := parseStatementsForContext("Err.Raise 714\nErr.Number = 9")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute handled Err.Raise and Err.Number assignment: %v", err)
	}

	for member, want := range map[string]int64{
		"Err.Number":       9,
		"Err.LastDllError": -2147024891,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(member))
		if err != nil {
			t.Fatalf("evaluate %s: %v", member, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d, %v; want %d", member, got, err, want)
		}
	}
}


func TestErrorFunctionAndErrRaiseUseExpandedRuntimeCatalog(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for number, want := range map[string]string{
		"10": "This array is fixed or temporarily locked",
		"14": "Out of string space",
		"16": "Expression too complex",
		"17": "Can't perform requested operation",
		"18": "User interrupt occurred",
		"47": "Too many DLL application clients",
		"48": "Error in loading DLL",
		"49": "Bad DLL calling convention",
		"51": "Internal error",
		"57": "Device I/O error",
		"59": "Bad record length",
		"63": "Bad record number",
		"67": "Too many files",
		"68": "Device unavailable",
		"71": "Disk not ready",
		"93": "Invalid pattern string",
		"97": "Can't call Friend procedure on an object that is not an instance of the defining class",
		"98": "A property or method call cannot include a reference to a private object, either as an argument or as a return value",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Error(" + number + ")"))
		if err != nil {
			t.Errorf("Error(%s): %v", number, err)
			continue
		}
		if got, textErr := value.Text(); textErr != nil || got != want {
			t.Errorf("Error(%s) = %q, %v; want %q", number, got, textErr, want)
		}
	}

	program := parseStatementsForContext("On Error GoTo Handler\nErr.Raise 48\nGoTo Done\nHandler:\nraisedDescription = Err.Description\nResume Next\nDone:")
	if err := ctx.DeclareVariable("raisedDescription", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Err.Raise 48: %v", err)
	}
	value, err := ctx.Resolve("raisedDescription")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "Error in loading DLL" {
		t.Fatalf("Err.Description after Err.Raise 48 = %q, want catalog description", got)
	}
}


func TestErrErlReportsFailingStatementLineAndClearResetsIt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("reportedLine", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"reportedLine = 1\n" +
			"30 Err.Raise 713, \"erl.test\", \"line tracking\"\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"reportedLine = Err.Erl\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Resolve("reportedLine")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 30 {
		t.Fatalf("Err.Erl = %d, want numeric VBA line label 30", got)
	}

	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	erl, err := ctx.Evaluate(parseExpressionForContext("Err.Erl"))
	if err != nil {
		t.Fatalf("read Err.Erl after clear: %v", err)
	}
	if got, _ := erl.Int64(); got != 0 {
		t.Fatalf("Err.Erl after Err.Clear = %d, want 0", got)
	}
}

func TestErrErlIsZeroWhenStatementHasNoSourceLine(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.recordRuntimeErrorAt(errors.New("synthetic error without source"), 0)
	value, err := ctx.Evaluate(parseExpressionForContext("Err.Erl"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("Err.Erl without source line = %d, want 0", got)
	}
}


func TestErrErlPreservesInnerFaultLineThroughNestedBlock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("reportedLine", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"If True Then\n" +
			"  300 Err.Raise 714, \"nested.erl\", \"nested line\"\n" +
			"End If\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"reportedLine = Err.Erl\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute nested fault: %v", err)
	}
	value, err := ctx.Resolve("reportedLine")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 300 {
		t.Fatalf("Err.Erl for nested fault = %d, want original numeric line label 300", got)
	}
}


func TestErrErlIsZeroWithoutNumericLineLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("reportedLine", runtime.Long(int32(-1))); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 715, \"erl.test\", \"unlabelled\"\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"reportedLine = Err.Erl\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Resolve("reportedLine")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("Err.Erl without a numeric line label = %d, want 0", got)
	}
}


func TestErrErlInheritsOuterNumericLineInsideIf(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("reportedLine", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"100 If True Then\n" +
			"Err.Raise 716, \"erl.test\", \"inherits outer line\"\n" +
			"End If\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"reportedLine = Err.Erl\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Resolve("reportedLine")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 100 {
		t.Fatalf("Err.Erl inside unnumbered If body = %d, want inherited line 100", got)
	}
}


func TestErrErlTracksNumericLabelAfterGoTo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("reportedLine", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo 100\n" +
			"200 Err.Raise 717, \"erl.test\", \"must be skipped\"\n" +
			"100 Err.Raise 718, \"erl.test\", \"jump target\"\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"reportedLine = Err.Erl\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Resolve("reportedLine")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 100 {
		t.Fatalf("Err.Erl after GoTo numeric label = %d, want 100", got)
	}
}


func TestResumeCanTargetNumericLineLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("resumedValue", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"100 Err.Raise 719, \"resume.numeric\", \"jump to recovery line\"\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume 200\n" +
			"200 resumedValue = 42\n" +
			"GoTo Done\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute Resume numeric label: %v", err)
	}
	value, err := ctx.Resolve("resumedValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("resumedValue = %d, want 42", got)
	}
}

func TestOnErrorGoToCanTargetNumericLineLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("handled", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo 900\n" +
			"100 Err.Raise 720, \"handler.numeric\", \"numeric handler\"\n" +
			"GoTo Done\n" +
			"900 handled = Err.Number\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute On Error GoTo numeric label: %v", err)
	}
	value, err := ctx.Resolve("handled")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 720 {
		t.Fatalf("handled = %d, want 720", got)
	}
}


func TestGoSubCanTargetNumericLineAndReturnToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{"callerValue": true, "subValue": true} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"GoSub 100\n" +
			"callerValue = 1\n" +
			"GoTo Done\n" +
			"100 subValue = 2\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute GoSub/Return: %v", err)
	}
	for name, want := range map[string]int64{"callerValue": 1, "subValue": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %d, want %d", name, got, want)
		}
	}
}

func TestReturnWithoutGoSubReportsControlFlowError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	err := ctx.Execute(parseStatementsForContext("Return"))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "return without gosub") {
		t.Fatalf("Execute Return without GoSub error = %v, want explicit control-flow error", err)
	}
}


func TestNestedGoSubUsesLIFOReturnStack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"first", "second", "third"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"GoSub 100\n" +
			"first = 1\n" +
			"GoTo Done\n" +
			"100 GoSub 200\n" +
			"second = 2\n" +
			"Return\n" +
			"200 third = 3\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute nested GoSub: %v", err)
	}
	for name, want := range map[string]int64{"first": 1, "second": 2, "third": 3} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %d, want %d", name, got, want)
		}
	}
}


func TestGoSubErrorResumeNextPreservesReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"subValue", "afterCall"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub 100\n" +
			"afterCall = 1\n" +
			"GoTo Done\n" +
			"100 Err.Raise 731, \"gosub.error\", \"recover inside GoSub\"\n" +
			"subValue = 2\n" +
			"Return\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute GoSub error recovery: %v", err)
	}
	for name, want := range map[string]int64{"subValue": 2, "afterCall": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %d, want %d", name, got, want)
		}
	}
}

func TestNestedGoSubErrorResumeNextPreservesBothReturnAddresses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"outerValue", "innerValue", "afterOuter"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub 100\n" +
			"afterOuter = 1\n" +
			"GoTo Done\n" +
			"100 GoSub 200\n" +
			"outerValue = 2\n" +
			"Return\n" +
			"200 Err.Raise 732, \"gosub.nested.error\", \"recover inside nested GoSub\"\n" +
			"innerValue = 3\n" +
			"Return\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute nested GoSub error recovery: %v", err)
	}
	for name, want := range map[string]int64{"outerValue": 2, "innerValue": 3, "afterOuter": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %d, want %d", name, got, want)
		}
	}
}



func TestOnErrorGoToMinusOneResetsActiveErrorAndRetainsPolicy(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("handlerCount", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 740, \"reset.first\", \"first error\"\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"If handlerCount = 1 Then GoTo ResetAndRaise\n" +
			"Resume Next\n" +
			"ResetAndRaise:\n" +
			"On Error GoTo -1\n" +
			"Err.Raise 741, \"reset.second\", \"second error after reset\"\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute On Error GoTo -1 re-entry: %v", err)
	}
	value, err := ctx.Resolve("handlerCount")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 2 {
		t.Fatalf("handlerCount = %d, want 2 (configured handler should remain available)", got)
	}
}


func TestErrClearInsideResumeNextHandlerPreservesLastRaisedError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"result": runtime.Double(0),
		"handlerNumber": runtime.Long(0),
		"handlerDescription": runtime.String(""),
		"handlerLastError": runtime.String(""),
		"afterResume": runtime.Long(0),
		"publicNumberAfterResume": runtime.Long(int32(-1)),
		"lastErrorAfterResume": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n"+
			"result = 1 / 0\n"+
			"afterResume = 1\n"+
			"GoTo Finished\n"+
			"Handler:\n"+
			"handlerNumber = Err.Number\n"+
			"handlerDescription = Err.Description\n"+
			"handlerLastError = Error()\n"+
			"Err.Clear\n"+
			"Resume Next\n"+
			"Finished:\n"+
			"publicNumberAfterResume = Err.Number\n"+
			"lastErrorAfterResume = Error()",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute Err.Clear/Resume Next flow: %v", err)
	}

	for name, want := range map[string]string{
		"handlerNumber": "11",
		"handlerDescription": "Division by zero",
		"handlerLastError": "Division by zero",
		"afterResume": "1",
		"publicNumberAfterResume": "0",
		"lastErrorAfterResume": "Division by zero",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		if name == "handlerDescription" || name == "handlerLastError" ||
			name == "lastErrorAfterResume" {
			got, textErr := value.Text()
			if textErr != nil || got != want {
				t.Errorf("%s = %q, %v; want %q", name, got, textErr, want)
			}
			continue
		}
		got, numberErr := value.Int64()
		if numberErr != nil || fmt.Sprint(got) != want {
			t.Errorf("%s = %d, %v; want %s", name, got, numberErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next left the procedure error handler active")
	}
}


// TestErrorHRESULTArgumentConversionStages separates expression evaluation,
// CLng conversion, HRESULT classification, and builtin invocation so an
// Overflow regression identifies the first failing boundary.
func TestErrorHRESULTArgumentConversionStages(t *testing.T) {
	cases := []struct {
		name       string
		magnitude  string
		want       int64
		wantNumber int
		wantMapped bool
		wantText   string
	}{
		{name: "dispatch type mismatch", magnitude: "2147352571", want: -2147352571, wantNumber: 13, wantMapped: true, wantText: "Type mismatch"},
		{name: "dispatch division by zero", magnitude: "2147352558", want: -2147352558, wantNumber: 11, wantMapped: true, wantText: "Division by zero"},
		{name: "class not registered", magnitude: "2147221164", want: -2147221164, wantNumber: 429, wantMapped: true, wantText: "ActiveX component can't create object or return reference to object"},
		{name: "unrecognized vbObjectError identifier", magnitude: "2147221503", want: -2147221503, wantText: "Application-defined or object-defined error"},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			magnitude, err := ctx.Evaluate(parseExpressionForContext(tc.magnitude))
			if err != nil {
				t.Fatalf("evaluate positive literal %s: %v", tc.magnitude, err)
			}
			wantMagnitude := -tc.want
			if got, valueErr := magnitude.Int64(); valueErr != nil || got != wantMagnitude {
				t.Fatalf("positive literal value = %d, %v; want %d", got, valueErr, wantMagnitude)
			}
			negative, err := runtime.Sub(runtime.Long(0), magnitude)
			if err != nil {
				t.Fatalf("runtime.Sub(0, %s): %v", tc.magnitude, err)
			}
			if got, valueErr := negative.Int64(); valueErr != nil || got != tc.want {
				t.Fatalf("runtime.Sub result = %d, %v; want %d", got, valueErr, tc.want)
			}
			converted, err := runtime.CLng(negative)
			if err != nil {
				t.Fatalf("CLng(%d): %v", tc.want, err)
			}
			convertedNumber, err := converted.Int64()
			if err != nil || convertedNumber != tc.want {
				t.Fatalf("CLng result = %d, %v; want %d", convertedNumber, err, tc.want)
			}
			mapped, ok := runtime.VBAErrorNumberFromHRESULT(convertedNumber)
			if ok != tc.wantMapped || (ok && mapped != tc.wantNumber) {
				t.Fatalf("VBAErrorNumberFromHRESULT(%d) = %d, %t; want mapped=%t number=%d", convertedNumber, mapped, ok, tc.wantMapped, tc.wantNumber)
			}
			result, err := ctx.builtinError([]runtime.Variant{converted})
			if err != nil {
				t.Fatalf("builtinError(%d): %v", convertedNumber, err)
			}
			if got, textErr := result.Text(); textErr != nil || got != tc.wantText {
				t.Fatalf("builtinError(%d) = %q, %v; want %q", convertedNumber, got, textErr, tc.wantText)
			}
			expression := "Error(-" + tc.magnitude + ")"
			publicResult, err := ctx.Evaluate(parseExpressionForContext(expression))
			if err != nil {
				t.Fatalf("evaluate public %s: %v", expression, err)
			}
			if got, textErr := publicResult.Text(); textErr != nil || got != tc.wantText {
				t.Fatalf("public %s = %q, %v; want %q", expression, got, textErr, tc.wantText)
			}
		})
	}
}
func TestErrorFunctionMapsKnownAutomationHRESULTsToVBACatalog(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		name       string
		expression string
		want       string
	}{
		{name: "dispatch exception", expression: "Error(-2147352567)", want: "Automation error"},
		{name: "dispatch type mismatch", expression: "Error(-2147352571)", want: "Type mismatch"},
		{name: "dispatch division by zero", expression: "Error(-2147352558)", want: "Division by zero"},
		{name: "class not registered", expression: "Error(-2147221164)", want: "ActiveX component can't create object or return reference to object"},
		{name: "facility control HRESULT", expression: "Error(-2146828277)", want: "Division by zero"},
		{name: "direct VBA number", expression: "Error(440)", want: "Automation error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.expression, err)
			}
			got, err := value.Text()
			if err != nil {
				t.Fatalf("read result: %v", err)
			}
			if got != tc.want {
				t.Fatalf("%s = %q, want %q", tc.expression, got, tc.want)
			}
		})
	}
}


func TestErrObjectReceivesAutomationExceptionMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	errInfo := runtime.AutomationExceptionInfo{
		SCODE:         int32(-2147352571), // DISP_E_TYPEMISMATCH
		InvokeHRESULT: int32(-2147352567), // DISP_E_EXCEPTION
		Description:   "The host rejected the property value",
		Source:        "Example.Range.Value",
		HelpFile:      "example.chm",
		HelpContext:   73,
		ArgumentIndex: 2,
		HasArgumentIndex: true,
	}
	ctx.recordRuntimeError(runtime.NewAutomationExceptionHostError(errInfo))

	for member, want := range map[string]string{
		"Number":      "13",
		"Description": errInfo.Description,
		"Source":      errInfo.Source,
		"HelpFile":    errInfo.HelpFile,
		"HelpContext": "73",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("evaluate Err.%s: %v", member, err)
		}
		var got string
		if member == "Number" || member == "HelpContext" {
			n, numberErr := value.Int64()
			if numberErr != nil {
				t.Fatalf("Err.%s conversion: %v", member, numberErr)
			}
			got = fmt.Sprint(n)
		} else {
			got, err = value.Text()
			if err != nil {
				t.Fatalf("Err.%s conversion: %v", member, err)
			}
		}
		if got != want {
			t.Errorf("Err.%s = %q, want %q", member, got, want)
		}
	}
}


func TestErrRaiseUsesProjectIdentityOnlyWhenSourceIsOmitted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity("Acme.Automation"); err != nil {
		t.Fatalf("SetProjectIdentity: %v", err)
	}
	module := &ast.Module{
		Name: "ErrSourceDefaults",
		Declarations: []ast.Declaration{
			procedure("RaiseWithoutSource", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\nErr.Raise 731\nExit Sub\nFailed:\nobservedDefaultSource = Err.Source\nResume Next"),
			procedure("RaiseWithEmptySource", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\nErr.Raise 732, \"\"\nExit Sub\nFailed:\nobservedEmptySource = Err.Source\nResume Next"),
			procedure("RaiseWithExplicitSource", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\nErr.Raise 733, \"Acme.Module.Procedure\"\nExit Sub\nFailed:\nobservedExplicitSource = Err.Source\nResume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	for name := range map[string]runtime.Variant{
		"observedDefaultSource": runtime.String(""),
		"observedEmptySource": runtime.String("not empty"),
		"observedExplicitSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, runtime.String("")); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	for _, procedureName := range []string{
		"RaiseWithoutSource", "RaiseWithEmptySource", "RaiseWithExplicitSource",
	} {
		if err := ctx.Execute(parseStatementsForContext(procedureName)); err != nil {
			t.Fatalf("%s: %v", procedureName, err)
		}
	}
	for name, want := range map[string]string{
		"observedDefaultSource": "Acme.Automation",
		"observedEmptySource": "",
		"observedExplicitSource": "Acme.Module.Procedure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
}

func TestHostRuntimeErrorWithoutSourceUsesProjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity("Acme.HostedProject"); err != nil {
		t.Fatalf("SetProjectIdentity: %v", err)
	}
	ctx.recordRuntimeError(runtime.NewHostError(
		4605, "Document is locked", "", "office-help.chm", 88, errors.New("locked"),
	))
	value, err := ctx.Evaluate(parseExpressionForContext("Err.Source"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "Acme.HostedProject" {
		t.Fatalf("Err.Source = %q, want project identity fallback", got)
	}
}


func TestErrErlPreservesFailingCalleeLineAtCallerHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedErrErlPropagation",
		Declarations: []ast.Declaration{
			procedure("FailOnNumberedCalleeLine", ast.SubProcedure, nil, nil,
				"100 Err.Raise 741, \"callee.erl\", \"failure on callee line\""),
			procedure("CallerReadsCalleeErl", ast.SubProcedure, nil, nil,
				"On Error GoTo Handler\n" +
					"200 FailOnNumberedCalleeLine\n" +
					"GoTo Done\n" +
					"Handler:\n" +
					"observedErl = Err.Erl\n" +
					"observedNumber = Err.Number\n" +
					"Resume Next\n" +
					"Done:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"observedErl":    runtime.Long(0),
		"observedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("CallerReadsCalleeErl")); err != nil {
		t.Fatalf("nested caller handler: %v", err)
	}
	for name, want := range map[string]int64{"observedErl": 100, "observedNumber": 741} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


func TestOnErrorStatementsAutomaticallyClearErrProperties(t *testing.T) {
	tests := []struct {
		name      string
		statement string
	}{
		{name: "GoTo label", statement: "On Error GoTo Handler\nHandler:"},
		{name: "Resume Next", statement: "On Error Resume Next"},
		{name: "GoTo zero", statement: "On Error GoTo 0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			ctx.recordRuntimeErrorAt(&runtime.RuntimeError{
				Number: 742, Description: "previous failure", Source: "previous.source",
				HelpFile: "previous-help.chm", HelpContext: 987,
			}, 123)

			if err := ctx.Execute(parseStatementsForContext(test.statement)); err != nil {
				t.Fatalf("%s: %v", test.statement, err)
			}
			for name, want := range map[string]string{
				"Number": "0", "Description": "", "Source": "", "HelpFile": "", "HelpContext": "0", "Erl": "0",
			} {
				value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
				if err != nil {
					t.Fatalf("read Err.%s: %v", name, err)
				}
				var got string
				if name == "Number" || name == "HelpContext" || name == "Erl" {
					n, valueErr := value.Int64()
					if valueErr != nil {
						t.Fatalf("read Err.%s as Long: %v", name, valueErr)
					}
					got = fmt.Sprint(n)
				} else {
					got, err = value.Text()
					if err != nil {
						t.Fatalf("read Err.%s as String: %v", name, err)
					}
				}
				if got != want {
					t.Errorf("Err.%s after %s = %q, want %q", name, test.statement, got, want)
				}
			}
		})
	}
}

// Err.Clear and Error() lifecycle regressions share this Err object test file.
func TestErrClearThenLaterHandledErrorReplacesLastErrorDescription(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"firstResult": runtime.Double(0),
		"firstNumber": runtime.Long(0),
		"firstDescription": runtime.String(""),
		"firstLastError": runtime.String(""),
		"clearedNumber": runtime.Long(int32(-1)),
		"lastErrorAfterClear": runtime.String(""),
		"secondNumber": runtime.Long(0),
		"secondDescription": runtime.String(""),
		"lastErrorAfterSecond": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"firstResult = 1 / 0\n" +
			"firstNumber = Err.Number\n" +
			"firstDescription = Err.Description\n" +
			"firstLastError = Error()\n" +
			"Err.Clear\n" +
			"clearedNumber = Err.Number\n" +
			"lastErrorAfterClear = Error()\n" +
			"Err.Raise 777, \"lifecycle.second\", \"second failure\"\n" +
			"secondNumber = Err.Number\n" +
			"secondDescription = Err.Description\n" +
			"lastErrorAfterSecond = Error()",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Err lifecycle sequence: %v", err)
	}

	for name, want := range map[string]int64{
		"firstNumber":  runtime.ErrNumberDivisionByZero,
		"clearedNumber": 0,
		"secondNumber": 777,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	for name, want := range map[string]string{
		"firstDescription": "Division by zero",
		"firstLastError": "Division by zero",
		"lastErrorAfterClear": "Division by zero",
		"secondDescription": "second failure",
		"lastErrorAfterSecond": "second failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}

	if ctx.resumeState.handlerActive {
		t.Fatal("On Error Resume Next left the handler active")
	}
}


// Clearing Err while executing a GoTo handler must not erase the historical
// Error() description, and Resume Next must consume the handler activation.
func TestErrClearInsideGoToHandlerPreservesErrorDescriptionAfterResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"result": runtime.Double(0),
		"capturedNumber": runtime.Long(int32(-1)),
		"capturedDescription": runtime.String(""),
		"capturedLastError": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"result = 1 / 0\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedLastError = Error()\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Err.Clear\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute handler Err.Clear sequence: %v", err)
	}

	for name, want := range map[string]string{
		"capturedNumber": "0",
		"capturedDescription": "",
		"capturedLastError": "Division by zero",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "capturedDescription" || name == "capturedLastError" {
			got, valueErr := value.Text()
			if valueErr != nil || got != want {
				t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
			}
			continue
		}
		got, valueErr := value.Int64()
		if valueErr != nil || got != 0 {
			t.Errorf("%s = %d, %v; want 0", name, got, valueErr)
		}
	}

	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next left the GoTo handler active")
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" {
		t.Fatalf("Err.Clear was undone after Resume Next: %#v", ctx.errState)
	}
	if ctx.errState.lastRaisedDescription != "Division by zero" {
		t.Fatalf("last raised description = %q, want Division by zero", ctx.errState.lastRaisedDescription)
	}
}

func TestErrorFunctionUsesLastRaisedErrorAcrossErrMutationAndClear(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Double(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nresult = 1 / 0")); err != nil {
		t.Fatalf("raise runtime error: %v", err)
	}

	assertLastErrorDescription := func(stage string) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("Error()"))
		if err != nil {
			t.Fatalf("%s: Error(): %v", stage, err)
		}
		got, err := value.Text()
		if err != nil || got != "Division by zero" {
			t.Fatalf("%s: Error() = %q, want %q (err %v)", stage, got, "Division by zero", err)
		}
	}

	assertLastErrorDescription("after raise")
	if err := ctx.Execute(parseStatementsForContext("Err.Number = 77\nErr.Description = \"changed\"")); err != nil {
		t.Fatalf("mutate current Err properties: %v", err)
	}
	assertLastErrorDescription("after Err property mutation")

	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	assertLastErrorDescription("after Err.Clear")

	description, err := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := description.Text(); got != "" {
		t.Fatalf("Err.Description after Clear = %q, want empty", got)
	}
}

// On Error resets the entire Err object, including LastDllError.
// Err.Raise itself does not clear the separately recorded native DLL value.
func TestErrLastDllErrorResetByOnErrorAndClear(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	assertLastDllError := func(want int64, stage string) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("Err.LastDllError"))
		if err != nil {
			t.Fatalf("%s: read Err.LastDllError: %v", stage, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Fatalf("%s: Err.LastDllError = %v, %v; want %d", stage, value, valueErr, want)
		}
	}

	ctx.RecordLastDllError(1234)
	if err := ctx.Execute(parseStatementsForContext("On Error GoTo Handler\nErr.Raise 777\nGoTo Done\nHandler:\nResume Next\nDone:")); err != nil {
		t.Fatalf("execute On Error GoTo / Resume Next: %v", err)
	}
	assertLastDllError(0, "after Resume Next")

	ctx.RecordLastDllError(2345)
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next")); err != nil {
		t.Fatalf("execute On Error Resume Next: %v", err)
	}
	assertLastDllError(0, "after On Error Resume Next")

	ctx.RecordLastDllError(3456)
	if err := ctx.Execute(parseStatementsForContext("On Error GoTo 0")); err != nil {
		t.Fatalf("execute On Error GoTo 0: %v", err)
	}
	assertLastDllError(0, "after On Error GoTo 0")

	ctx.RecordLastDllError(4567)
	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("execute Err.Clear: %v", err)
	}
	assertLastDllError(0, "after Err.Clear")

	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

func TestErrClearResetsPublicPropertiesButPreservesLastRaisedError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"numberAfterClear": runtime.Long(int32(-1)),
		"descriptionAfterClear": runtime.String("not cleared"),
		"sourceAfterClear": runtime.String("not cleared"),
		"helpFileAfterClear": runtime.String("not cleared"),
		"helpContextAfterClear": runtime.Long(int32(-1)),
		"lastRaisedDescription": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"Err.Raise 780, \"Err.Clear.Test\", \"failure before clear\", \"clear-help.chm\", 7800\n" +
			"Err.Clear\n" +
			"numberAfterClear = Err.Number\n" +
			"descriptionAfterClear = Err.Description\n" +
			"sourceAfterClear = Err.Source\n" +
			"helpFileAfterClear = Err.HelpFile\n" +
			"helpContextAfterClear = Err.HelpContext\n" +
			"lastRaisedDescription = Error()",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Err.Clear lifecycle: %v", err)
	}
	for name, want := range map[string]int64{
		"numberAfterClear": 0,
		"helpContextAfterClear": 0,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name := range map[string]bool{
		"descriptionAfterClear": true,
		"sourceAfterClear": true,
		"helpFileAfterClear": true,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != "" {
			t.Errorf("%s = %q, %v; want empty string", name, got, valueErr)
		}
	}
	lastRaised, err := ctx.Variables.Get("lastRaisedDescription")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := lastRaised.Text(); valueErr != nil || got != "failure before clear" {
		t.Fatalf("Error() after Err.Clear = %q, %v; want preserved last raised description", got, valueErr)
	}
	if ctx.errState.lastRaisedNumber != 780 || ctx.errState.lastRaisedDescription != "failure before clear" {
		t.Fatalf("last raised record changed after Err.Clear: %+v", ctx.errState)
	}
}

func TestErrReadOnlyPropertiesRejectAssignment(t *testing.T) {
	state := &errState{number: 17, description: "failure", source: "Module.Procedure", lastDllError: 1234, erl: 42}
	object := &errObject{state: state}
	for _, member := range []string{"LastDllError", "Erl", "LASTDLLERROR", "ERL"} {
		t.Run(member, func(t *testing.T) {
			err := object.LetMember(member, runtime.Long(99))
			if !errors.Is(err, ErrUnsupportedMember) {
				t.Fatalf("assign Err.%s error = %v, want ErrUnsupportedMember", member, err)
			}
			if state.lastDllError != 1234 || state.erl != 42 {
				t.Fatalf("read-only property assignment mutated state: LastDllError=%d Erl=%d",
					state.lastDllError, state.erl)
			}
		})
	}
	for member, want := range map[string]int64{"lastdllerror": 1234, "eRl": 42} {
		value, err := object.ReadMember(member)
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("Err.%s = %v, %v; want %d", member, value, valueErr, want)
		}
	}
}

func TestErrClearRejectsArgumentsWithoutMutatingState(t *testing.T) {
	before := errState{
		number: 17, description: "failure", source: "Module.Procedure",
		helpFile: "help.chm", helpContext: 42, lastDllError: 1234, erl: 9,
		lastRaisedNumber: 16, lastRaisedDescription: "previous failure",
	}
	state := before
	object := &errObject{state: &state}
	for _, arguments := range [][]runtime.Variant{
		{runtime.Long(1)},
		{runtime.String("unexpected")},
	} {
		_, err := object.InvokeMember("cLeAr", arguments)
		if !errors.Is(err, ErrUnsupportedArgument) {
			t.Errorf("Err.Clear(%v) error = %v, want ErrUnsupportedArgument", arguments, err)
		}
		if state != before {
			t.Fatalf("invalid Err.Clear mutated state: before=%#v after=%#v", before, state)
		}
	}
}

