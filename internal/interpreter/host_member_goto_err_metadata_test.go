package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostDefaultMemberPartialByRefGoToHandlerPreservesCompleteErrMetadata(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(15)},
		failure: hostFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"first": runtime.Long(7),
		"second": runtime.Long(20),
		"number": runtime.Long(0),
		"description": runtime.String(""),
		"source": runtime.String(""),
		"helpFile": runtime.String(""),
		"helpContext": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	err := ctx.Execute(parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"obj(first, second)\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"number = Err.Number\n" +
			"description = Err.Description\n" +
			"source = Err.Source\n" +
			"helpFile = Err.HelpFile\n" +
			"helpContext = Err.HelpContext\n" +
			"Resume Next\n" +
			"Done:",
	))
	if err != nil {
		t.Fatalf("GoTo handler did not recover Host callback failure: %v", err)
	}

	assertions := map[string]int64{"first": 17, "second": 20, "number": 4605, "helpContext": 88}
	for name, want := range assertions {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"description": "Document is locked",
		"source": "Office.Document.Update",
		"helpFile": "office-help.chm",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatalf("error handler remains active after Resume Next: %+v", ctx.resumeState)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}
