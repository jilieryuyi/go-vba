package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type testFileSystem struct {
	entries map[string]VBAFileInfo
	current string
}

func (fs *testFileSystem) Stat(path string) (VBAFileInfo, error) {
	info, ok := fs.entries[path]
	if !ok {
		return VBAFileInfo{}, errors.New("file not found")
	}
	return info, nil
}

func (fs *testFileSystem) CurrentDir() (string, error) { return fs.current, nil }

func TestFilesystemBuiltinsUseInjectedCapability(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	when := time.Date(2026, 12, 1, 9, 30, 0, 0, time.Local)
	ctx.SetFileSystem(&testFileSystem{
		entries: map[string]VBAFileInfo{
			"report.docx": {Size: 1234, ModifiedAt: when, Attributes: 1},
			"assets":      {ModifiedAt: when, IsDir: true},
		},
		current: "/workspace/project",
	})

	tests := []struct {
		expression string
		kind       runtime.Kind
		number     int64
		text       string
		date       time.Time
	}{
		{expression: "FileLen(\"report.docx\")", kind: runtime.LongKind, number: 1234},
		{expression: "GetAttr(\"report.docx\")", kind: runtime.LongKind, number: 1},
		{expression: "GetAttr(\"assets\")", kind: runtime.LongKind, number: 16},
		{expression: "CurDir()", kind: runtime.StringKind, text: "/workspace/project"},
		{expression: "CurDir(\"\")", kind: runtime.StringKind, text: "/workspace/project"},
		{expression: "FileDateTime(\"report.docx\")", kind: runtime.DateKind, date: when},
	}
	for _, test := range tests {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if value.Kind() != test.kind {
			t.Errorf("%s kind = %s, want %s", test.expression, value.Kind(), test.kind)
			continue
		}
		switch test.kind {
		case runtime.LongKind:
			got, _ := value.Int64()
			if got != test.number {
				t.Errorf("%s = %d, want %d", test.expression, got, test.number)
			}
		case runtime.StringKind:
			got, _ := value.Text()
			if got != test.text {
				t.Errorf("%s = %q, want %q", test.expression, got, test.text)
			}
		case runtime.DateKind:
			got, _ := value.Time()
			if !got.Equal(test.date) {
				t.Errorf("%s = %v, want %v", test.expression, got, test.date)
			}
		}
	}
}

func TestFilesystemBuiltinsRequireCapabilityAndValidatePaths(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if _, err := ctx.Evaluate(parseExpressionForContext("FileLen(\"x\")")); err == nil {
		t.Fatal("FileLen without an injected filesystem must fail")
	}

	ctx.SetFileSystem(&testFileSystem{entries: map[string]VBAFileInfo{
		"folder": {IsDir: true},
		"large":  {Size: 1 << 31},
	}})
	if _, err := ctx.Evaluate(parseExpressionForContext("FileLen(\"folder\")")); err == nil {
		t.Fatal("FileLen on a directory must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("FileLen(\"large\")")); err == nil {
		t.Fatal("FileLen outside VBA Long range must fail")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("GetAttr(\"missing\")")); err == nil {
		t.Fatal("GetAttr for a missing path must propagate provider error")
	}
}
