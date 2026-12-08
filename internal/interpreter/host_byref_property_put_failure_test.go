package interpreter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type byRefPropertyPutFailureHost struct {
	value runtime.Variant
	gets  int
	puts  int
	failPut bool
}

func (*byRefPropertyPutFailureHost) VBATypeName() string { return "IByRefPropertyPutFailureHost" }

func (host *byRefPropertyPutFailureHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "value":
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			host.gets++
			return host.value.Clone(), nil
		case runtime.DispatchInvokePropertyPut:
			host.puts++
			if host.failPut {
				host.failPut = false
				return runtime.Variant{}, runtime.NewHostError(
					4631, "The host property is protected", "TestHost.Value", "host-help.chm", 17,
					fmt.Errorf("property put rejected"),
				)
			}
			if len(request.Arguments) != 1 {
				return runtime.Variant{}, fmt.Errorf("Property Put got %d arguments, want 1", len(request.Arguments))
			}
			host.value = request.Arguments[0].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		if request.InvokeKind != runtime.DispatchInvokeMethod || len(request.Arguments) != 1 {
			return runtime.Variant{}, fmt.Errorf("unexpected Mutate request: %+v", request)
		}
		ref := request.Arguments[0].Reference
		if !request.Arguments[0].ByReference || ref == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate requires a live ByRef reference")
		}
		return runtime.Variant{}, ref.Write(runtime.Long(99))
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

func TestHostByRefPropertyWritebackFailureReachesCallerHandler(t *testing.T) {
	host := &byRefPropertyPutFailureHost{value: runtime.Long(7), failPut: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-PROPERTY-PUT-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "ByRefPropertyPutFailure",
		Types: []typelib.Type{{Name: "IByRefPropertyPutFailureHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
				Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s binding: %v", member.Name, err)
		}
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"number": runtime.Long(0),
		"description": runtime.String(""),
		"source": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	source := `Option Explicit
Public Sub MutateHostProperty(ByVal target As Object, ByRef number As Long, ByRef description As String, ByRef source As String)
    On Error GoTo Failed
    target.Mutate target.Value
    Exit Sub
Failed:
    number = Err.Number
    description = Err.Description
    source = Err.Source
    Resume Next
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostByRefPropertyPutFailureModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateHostProperty(host, number, description, source)")); err != nil {
		t.Fatalf("caller handler did not handle ByRef Property Put failure: %v", err)
	}

	for name, want := range map[string]string{
		"number": "4631",
		"description": "The host property is protected",
		"source": "TestHost.Value",
	} {
		got, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "number" {
			value, valueErr := got.Int64()
			if valueErr != nil || fmt.Sprint(value) != want {
				t.Errorf("%s = %d, %v; want %s", name, value, valueErr, want)
			}
		} else {
			value, valueErr := got.Text()
			if valueErr != nil || value != want {
				t.Errorf("%s = %q, %v; want %q", name, value, valueErr, want)
			}
		}
	}
	if host.gets != 1 {
		t.Errorf("Host Property Get count = %d, want 1", host.gets)
	}
	if host.puts != 1 {
		t.Errorf("Host Property Put count = %d, want 1", host.puts)
	}
	if value, _ := host.value.Int64(); value != 7 {
		t.Errorf("Host property value changed despite rejected Put: %d, want 7", value)
	}

	// A failed write-through must not poison a later, independent ByRef call.
	if err := ctx.Execute(parseStatementsForContext("MutateHostProperty(host, number, description, source)")); err != nil {
		t.Fatalf("subsequent Host ByRef invocation failed after the earlier Put error: %v", err)
	}
	if host.gets != 2 || host.puts != 2 {
		t.Errorf("Host property calls after retry invocation: gets=%d puts=%d, want 2 each", host.gets, host.puts)
	}
	if value, _ := host.value.Int64(); value != 99 {
		t.Errorf("Host property value after successful second invocation = %d, want 99", value)
	}
}
