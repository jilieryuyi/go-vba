package project

import (
	"strings"
	"testing"
)

func TestParseVBPManifestPreservesPropertiesFilesAndReferences(t *testing.T) {
	input := "\uFEFFType=Exe\r\nName=Billing\r\nStartup=\"MainForm\"\r\nModule=Core; src\\Core.bas\r\nClass=Invoice; classes/Invoice.cls\r\nForm=MainForm; forms/Main.frm\r\nReference=*\\G{00000000-0000-0000-0000-000000000001}#1.0#0#..\\lib\\types.tlb#Types\r\nCustomSetting=Keep=Everything\r\n"
	manifest, err := ParseVBP(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.First("name") != "Billing" || manifest.First("TYPE") != "Exe" || manifest.First("startup") != "\"MainForm\"" {
		t.Fatalf("properties = %#v", manifest.Properties)
	}
	if len(manifest.Files) != 3 {
		t.Fatalf("files = %#v", manifest.Files)
	}
	if manifest.Files[0].Kind != VBPStandardModule || manifest.Files[0].Name != "Core" || manifest.Files[0].Path != "src/Core.bas" {
		t.Fatalf("module entry = %#v", manifest.Files[0])
	}
	if manifest.Files[1].Kind != VBPClassModule || manifest.Files[2].Kind != VBPForm {
		t.Fatalf("file kinds = %#v", manifest.Files)
	}
	if len(manifest.References) != 1 || !strings.Contains(manifest.References[0], "{00000000-0000-0000-0000-000000000001}") {
		t.Fatalf("references = %#v", manifest.References)
	}
	if manifest.Entries[len(manifest.Entries)-1].Value != "Keep=Everything" {
		t.Fatalf("unknown property not preserved: %#v", manifest.Entries)
	}
	if got := manifest.Values("MODULE"); len(got) != 1 || got[0] != "Core; src\\Core.bas" {
		t.Fatalf("module values = %#v", got)
	}
}

func TestParseVBPRejectsMalformedAndUnsafeFileDeclarations(t *testing.T) {
	cases := []string{
		"Name=Broken\nModule=MissingSeparator\n",
		"Form=Main; ../outside.frm\n",
		"Class=Bad; C:\\outside.cls\n",
		"Module=; Module1.bas\n",
		"Module=Module1; \n",
		"=value\n",
	}
	for _, input := range cases {
		if manifest, err := ParseVBP(strings.NewReader(input)); err == nil || manifest != nil {
			t.Errorf("input %q: manifest=%#v err=%v, want error", input, manifest, err)
		}
	}
}

func TestParseVBPAllowsUnknownPropertiesAndRepeatedKeys(t *testing.T) {
	manifest, err := ParseVBP(strings.NewReader("Name=First\nName=Second\nOptimization=0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := manifest.Values("name"); len(got) != 2 || got[0] != "First" || got[1] != "Second" {
		t.Fatalf("Name values = %#v", got)
	}
	if len(manifest.Files) != 0 || len(manifest.References) != 0 {
		t.Fatalf("unexpected declarations: %#v", manifest)
	}
}

func TestParseVBPRejectsNilReader(t *testing.T) {
	if manifest, err := ParseVBP(nil); err == nil || manifest != nil {
		t.Fatalf("manifest=%#v err=%v", manifest, err)
	}
}
