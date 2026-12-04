package project

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestParseVBPReferenceExtractsKnownFieldsAndPreservesRaw(t *testing.T) {
	raw := "*\\G{00000000-0000-0000-0000-000000000001}#1.2#1033#C:\\Windows\\System32\\stdole2.tlb#OLE Automation"
	manifest, err := ParseVBP(strings.NewReader("Reference=" + raw + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.ParsedReferences) != 1 {
		t.Fatalf("parsed references = %#v", manifest.ParsedReferences)
	}
	got := manifest.ParsedReferences[0]
	if !got.Parsed || got.GUID != "{00000000-0000-0000-0000-000000000001}" {
		t.Fatalf("reference identity = %#v", got)
	}
	if got.Prefix != "*\\G" || got.Version != "1.2" || got.LCID != "1033" {
		t.Fatalf("reference metadata = %#v", got)
	}
	if got.Path != "C:\\Windows\\System32\\stdole2.tlb" || got.Description != "OLE Automation" || got.Raw != raw {
		t.Fatalf("reference payload = %#v", got)
	}
}

func TestParseVBPReferenceRetainsUnknownSyntaxWithoutFailure(t *testing.T) {
	raw := "legacy-reference-format"
	manifest, err := ParseVBP(strings.NewReader("Reference=" + raw + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.ParsedReferences) != 1 {
		t.Fatalf("references = %#v", manifest.ParsedReferences)
	}
	got := manifest.ParsedReferences[0]
	if got.Parsed || got.Raw != raw {
		t.Fatalf("unknown reference should be preserved unparsed: %#v", got)
	}
}

func TestParseVBPReferenceLeavesMalformedGUIDUnparsed(t *testing.T) {
	raw := "*\\G{00000000000000000000000000000000}#1.0#0#x.tlb#Broken"
	manifest, err := ParseVBP(strings.NewReader("Reference=" + raw + "\\n"))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.ParsedReferences[0].Parsed {
		t.Fatalf("malformed GUID was accepted: %#v", manifest.ParsedReferences[0])
	}
}

func TestLoadVBPRegistersReferenceMetadata(t *testing.T) {
	raw := "*\\G{00000000-0000-0000-0000-000000000001}#1.2#1033#C:\\libs\\automation.tlb#Automation Library"
	filesystem := fstest.MapFS{
		"app/project.vbp": &fstest.MapFile{Data: []byte("Name=App\nReference=" + raw + "\nModule=Main; Main.bas\n")},
		"app/Main.bas": &fstest.MapFile{Data: []byte("Public Sub Run()\nEnd Sub")},
	}
	loaded, diagnostics, err := LoadVBP("app/project.vbp", FSProvider{FS: filesystem})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 || loaded == nil {
		t.Fatalf("loaded=%#v diagnostics=%+v", loaded, diagnostics)
	}
	reference, ok := loaded.FindReference("automation library")
	if !ok {
		t.Fatalf("reference not registered: %#v", loaded.References)
	}
	if reference.GUID != "{00000000-0000-0000-0000-000000000001}" ||
		reference.Version != "1.2" || reference.LCID != "1033" ||
		reference.Path != "C:\\libs\\automation.tlb" || reference.Raw != raw {
		t.Fatalf("reference = %#v", reference)
	}
}

func TestLoadVBPRejectsDuplicateReferenceAliasesAtomically(t *testing.T) {
	filesystem := fstest.MapFS{
		"project.vbp": &fstest.MapFile{Data: []byte("Name=App\nReference=*\\G{00000000-0000-0000-0000-000000000001}#1.0#0#a.tlb#Shared\nReference=*\\G{00000000-0000-0000-0000-000000000002}#1.0#0#b.tlb#shared\n")},
	}
	loaded, _, err := LoadVBP("project.vbp", FSProvider{FS: filesystem})
	if err == nil || loaded != nil {
		t.Fatalf("loaded=%#v err=%v, want duplicate alias error", loaded, err)
	}
}
