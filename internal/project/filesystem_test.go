package project

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestLoadFilesReadsBasAndClsFromFS(t *testing.T) {
	filesystem := fstest.MapFS{
		"src/Math.bas": &fstest.MapFile{Data: []byte("\uFEFFOption Explicit\nPublic Function Twice() As Long\nTwice = 2\nEnd Function")},
		"classes/Counter.cls": &fstest.MapFile{Data: []byte("Public Sub Reset()\nEnd Sub")},
	}
	loaded, diagnostics, err := LoadFiles("Sample", "{GUID}", FSProvider{FS: filesystem}, []string{"src/Math.bas", "classes/Counter.cls"})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	math, ok := loaded.FindModule("math")
	if !ok || math.Kind != ast.StandardModule || math.SourcePath != "src/Math.bas" {
		t.Fatalf("standard module = %#v, %v", math, ok)
	}
	counter, ok := loaded.FindModule("COUNTER")
	if !ok || counter.Kind != ast.ClassModule || counter.Class == nil {
		t.Fatalf("class module = %#v, %v", counter, ok)
	}
}

func TestLoadFilesRejectsUnsupportedAndInvalidPaths(t *testing.T) {
	provider := FSProvider{FS: fstest.MapFS{}}
	for _, filePath := range []string{"Form.frm", "Project.vbp", "../outside.bas", "."} {
		if loaded, _, err := LoadFiles("Sample", "", provider, []string{filePath}); err == nil || loaded != nil {
			t.Errorf("path %q: project=%#v err=%v, want rejection", filePath, loaded, err)
		}
	}
}

func TestLoadFilesRejectsInvalidUTF8WithoutPublishing(t *testing.T) {
	filesystem := fstest.MapFS{
		"Broken.bas": &fstest.MapFile{Data: []byte{0xff, 0xfe, 0x00, 0x41}},
	}
	loaded, _, err := LoadFiles("Sample", "", FSProvider{FS: filesystem}, []string{"Broken.bas"})
	if err == nil || loaded != nil {
		t.Fatalf("project=%#v err=%v, want encoding error", loaded, err)
	}
}

func TestLoadFilesReportsReadErrorsAndNilProviders(t *testing.T) {
	if loaded, _, err := LoadFiles("Sample", "", nil, nil); err == nil || loaded != nil {
		t.Fatalf("nil provider: project=%#v err=%v", loaded, err)
	}
	provider := FSProvider{FS: fstest.MapFS{}}
	if loaded, _, err := LoadFiles("Sample", "", provider, []string{"Missing.bas"}); err == nil || loaded != nil {
		t.Fatalf("missing file: project=%#v err=%v", loaded, err)
	}
	if _, err := (FSProvider{}).ReadFile("x.bas"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("nil FS error = %v, want configuration error", err)
	}
}
