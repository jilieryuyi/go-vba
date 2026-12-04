package project

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestLoadVBPLoadsDeclaredModulesInManifestOrder(t *testing.T) {
	filesystem := fstest.MapFS{
		"billing/project.vbp": &fstest.MapFile{Data: []byte("Name=Billing\nType=Exe\nModule=Core; src\\Core.bas\nClass=Invoice; classes/Invoice.cls\nForm=Main; forms/Main.frm\nReference=*\\G{00000000-0000-0000-0000-000000000001}#1.0#0#types.tlb#Types\n")},
		"billing/src/Core.bas": &fstest.MapFile{Data: []byte("Public Sub RunCore()\nEnd Sub")},
		"billing/classes/Invoice.cls": &fstest.MapFile{Data: []byte("Public Sub Save()\nEnd Sub")},
		"billing/forms/Main.frm": &fstest.MapFile{Data: []byte("VERSION 5.00\nBegin VB.Form Main\nEnd")},
	}
	loaded, diagnostics, err := LoadVBP("billing/project.vbp", FSProvider{FS: filesystem})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if loaded == nil {
		t.Fatal("project was not loaded")
	}
	if loaded.Name != "Billing" || loaded.VBP == nil || loaded.VBP.First("Type") != "Exe" {
		t.Fatalf("project metadata = %#v", loaded)
	}
	if len(loaded.Modules) != 2 {
		t.Fatalf("module count = %d", len(loaded.Modules))
	}
	if loaded.Modules[0].Name != "Core" || loaded.Modules[0].Kind != ast.StandardModule {
		t.Fatalf("first module = %#v", loaded.Modules[0])
	}
	if loaded.Modules[1].Name != "Invoice" || loaded.Modules[1].Kind != ast.ClassModule {
		t.Fatalf("second module = %#v", loaded.Modules[1])
	}
	if loaded.Modules[0].SourcePath != "billing/src/Core.bas" {
		t.Fatalf("source path = %q", loaded.Modules[0].SourcePath)
	}
	if len(loaded.VBP.Files) != 3 || len(loaded.VBP.References) != 1 {
		t.Fatalf("manifest entries lost: %#v", loaded.VBP)
	}
}

func TestLoadVBPUsesManifestFilenameWhenNameMissing(t *testing.T) {
	filesystem := fstest.MapFS{
		"Sample.vbp": &fstest.MapFile{Data: []byte("Type=Exe\nModule=Main; Main.bas\n")},
		"Main.bas":   &fstest.MapFile{Data: []byte("Public Sub Run()\nEnd Sub")},
	}
	loaded, _, err := LoadVBP("Sample.vbp", FSProvider{FS: filesystem})
	if err != nil {
		t.Fatal(err)
	}
	if loaded == nil || loaded.Name != "Sample" {
		t.Fatalf("loaded = %#v", loaded)
	}
}

func TestLoadVBPIsAtomicOnMissingOrInvalidModule(t *testing.T) {
	filesystem := fstest.MapFS{
		"project.vbp": &fstest.MapFile{Data: []byte("Name=Broken\nModule=Good; Good.bas\nClass=Missing; Missing.cls\n")},
		"Good.bas":    &fstest.MapFile{Data: []byte("Public Sub Run()\nEnd Sub")},
	}
	loaded, _, err := LoadVBP("project.vbp", FSProvider{FS: filesystem})
	if err == nil || loaded != nil {
		t.Fatalf("loaded=%#v err=%v, want atomic failure", loaded, err)
	}

	filesystem["project.vbp"] = &fstest.MapFile{Data: []byte("Name=Broken\nModule=Bad; Bad.bas\n")}
	filesystem["Bad.bas"] = &fstest.MapFile{Data: []byte("Public Sub Broken(\n")}
	loaded, diagnostics, err := LoadVBP("project.vbp", FSProvider{FS: filesystem})
	if err != nil {
		t.Fatal(err)
	}
	if loaded != nil || len(diagnostics) == 0 {
		t.Fatalf("loaded=%#v diagnostics=%+v, want parse diagnostics without project", loaded, diagnostics)
	}
}

func TestLoadVBPRejectsUnsupportedModuleExtensionAndNilProvider(t *testing.T) {
	filesystem := fstest.MapFS{
		"project.vbp": &fstest.MapFile{Data: []byte("Name=Bad\nModule=Bad; Bad.cls\n")},
	}
	if loaded, _, err := LoadVBP("project.vbp", FSProvider{FS: filesystem}); err == nil || loaded != nil {
		t.Fatalf("loaded=%#v err=%v", loaded, err)
	}
	if loaded, _, err := LoadVBP("project.vbp", nil); err == nil || loaded != nil {
		t.Fatalf("loaded=%#v err=%v", loaded, err)
	}
	if loaded, _, err := LoadVBP("bad/../project.vbp", FSProvider{FS: filesystem}); err == nil || loaded != nil {
		t.Fatalf("loaded=%#v err=%v", loaded, err)
	}
	if _, err := ParseVBP(strings.NewReader("Name=Still independent\n")); err != nil {
		t.Fatal(err)
	}
}
