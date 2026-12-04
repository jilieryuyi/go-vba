package project

import (
	"testing"
	"testing/fstest"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestDiscoverSourceFilesFiltersAndSortsRecursively(t *testing.T) {
	filesystem := fstest.MapFS{
		"project/zeta.bas":       &fstest.MapFile{Data: []byte("")},
		"project/Alpha.cls":      &fstest.MapFile{Data: []byte("")},
		"project/forms/Main.frm": &fstest.MapFile{Data: []byte("designer data")},
		"project/readme.txt":     &fstest.MapFile{Data: []byte("ignored")},
		"project/nested/Beta.BAS": &fstest.MapFile{Data: []byte("")},
	}
	got, err := DiscoverSourceFiles(filesystem, "project")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"project/Alpha.cls", "project/nested/Beta.BAS", "project/zeta.bas"}
	if len(got) != len(want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("paths = %#v, want %#v", got, want)
		}
	}
}

func TestLoadDirectoryBuildsDeterministicProject(t *testing.T) {
	filesystem := fstest.MapFS{
		"src/Zulu.bas": &fstest.MapFile{Data: []byte("Public Sub ZuluProc()\nEnd Sub")},
		"src/Alpha.bas": &fstest.MapFile{Data: []byte("Public Sub AlphaProc()\nEnd Sub")},
		"src/Thing.cls": &fstest.MapFile{Data: []byte("Public Sub Run()\nEnd Sub")},
		"src/notes.md": &fstest.MapFile{Data: []byte("not source")},
	}
	loaded, diagnostics, err := LoadDirectory("Sample", "", filesystem, "src")
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if len(loaded.Modules) != 3 {
		t.Fatalf("module count = %d", len(loaded.Modules))
	}
	want := []string{"Alpha", "Thing", "Zulu"}
	for i, module := range loaded.Modules {
		if module.Name != want[i] {
			t.Fatalf("module[%d] = %q, want %q", i, module.Name, want[i])
		}
	}
	if loaded.Modules[1].Kind != ast.ClassModule {
		t.Fatalf("Thing kind = %v, want class module", loaded.Modules[1].Kind)
	}
}

func TestDiscoverSourceFilesRejectsMissingRootAndNilFS(t *testing.T) {
	filesystem := fstest.MapFS{}
	if _, err := DiscoverSourceFiles(nil, "."); err == nil {
		t.Fatal("nil filesystem should fail")
	}
	if _, err := DiscoverSourceFiles(filesystem, "missing"); err == nil {
		t.Fatal("missing root should fail")
	}
	if _, err := DiscoverSourceFiles(filesystem, "../outside"); err == nil {
		t.Fatal("invalid root should fail")
	}
}
