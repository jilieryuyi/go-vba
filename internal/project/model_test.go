package project

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestProjectAddsModuleAndIndexesProcedures(t *testing.T) {
	project, err := New("Sample")
	if err != nil {
		t.Fatal(err)
	}
	reset := &ast.ProcedureDeclaration{Name: "Reset", Kind: ast.SubProcedure}
	syntax := &ast.Module{
		Name: "Utilities",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{},
			reset,
		},
	}
	module, err := project.AddModule(syntax, "src/Utilities.bas")
	if err != nil {
		t.Fatal(err)
	}
	if module.SourcePath != "src/Utilities.bas" || module.Syntax != syntax {
		t.Fatalf("module did not preserve source metadata: %#v", module)
	}
	if module.Class != nil {
		t.Fatal("standard module must not produce a class view")
	}
	if len(module.Procedures) != 1 || module.Procedures[0].Declaration != reset {
		t.Fatalf("procedure index = %#v", module.Procedures)
	}
	found, ok := project.FindModule("utilities")
	if !ok || found != module {
		t.Fatalf("case-insensitive module lookup = %#v, %v", found, ok)
	}
	if got := module.FindProcedures("RESET"); len(got) != 1 || got[0].Declaration != reset {
		t.Fatalf("procedure lookup = %#v", got)
	}
}

func TestClassLikeModuleProducesClassView(t *testing.T) {
	project, _ := New("Sample")
	module, err := project.AddModule(&ast.Module{
		Name: "Customer",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Load", Kind: ast.SubProcedure},
		},
	}, "Customer.cls")
	if err != nil {
		t.Fatal(err)
	}
	if module.Class == nil || module.Class.Name != "Customer" || module.Class.Module != module {
		t.Fatalf("class view = %#v", module.Class)
	}
	if len(module.Class.Procedures) != 1 || module.Class.Procedures[0] != module.Procedures[0] {
		t.Fatalf("class procedure index = %#v", module.Class.Procedures)
	}
}

func TestPropertyAccessorsWithSameNameAreRetained(t *testing.T) {
	project, _ := New("Sample")
	module, err := project.AddModule(&ast.Module{
		Name: "Document",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure},
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure},
			&ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertySetProcedure},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	matches := module.FindProcedures("value")
	if len(matches) != 3 {
		t.Fatalf("got %d accessors, want 3", len(matches))
	}
}

func TestProjectRejectsInvalidAndDuplicateModules(t *testing.T) {
	if _, err := New("  "); !errors.Is(err, ErrEmptyProjectName) {
		t.Fatalf("New empty name error = %v", err)
	}
	project, err := New("Sample")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := project.AddModule(nil, ""); !errors.Is(err, ErrNilModule) {
		t.Fatalf("nil module error = %v", err)
	}
	if _, err := project.AddModule(&ast.Module{}, ""); !errors.Is(err, ErrEmptyModuleName) {
		t.Fatalf("empty module name error = %v", err)
	}
	if _, err := project.AddModule(&ast.Module{Name: "Core"}, "Core.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := project.AddModule(&ast.Module{Name: "core"}, "core.bas"); !errors.Is(err, ErrDuplicateModule) {
		t.Fatalf("duplicate module error = %v", err)
	}
}

func TestProjectReferencesAreUniqueCaseInsensitively(t *testing.T) {
	project, _ := New("Sample")
	if err := project.AddReference(Reference{Name: "Scripting", GUID: "{GUID}"}); err != nil {
		t.Fatal(err)
	}
	if err := project.AddReference(Reference{Name: "scripting"}); !errors.Is(err, ErrDuplicateReference) {
		t.Fatalf("duplicate reference error = %v", err)
	}
	if err := project.AddReference(Reference{}); !errors.Is(err, ErrEmptyReferenceName) {
		t.Fatalf("empty reference error = %v", err)
	}
}

func TestLoadedProjectReferencesResolveByAlias(t *testing.T) {
	importer, _ := New("Client")
	library, _ := New("SharedLibrary")
	if err := importer.AddProjectReference("Shared", library); err != nil {
		t.Fatal(err)
	}
	reference, ok := importer.FindReference("shared")
	if !ok || reference.Target != library {
		t.Fatalf("reference lookup = %#v, %v", reference, ok)
	}
	if reference.Name != "Shared" {
		t.Fatalf("reference alias = %q", reference.Name)
	}
}

func TestProjectReferenceRejectsNilAndDuplicateTargets(t *testing.T) {
	importer, _ := New("Client")
	if err := importer.AddProjectReference("Missing", nil); !errors.Is(err, ErrNilReferenceTarget) {
		t.Fatalf("nil target error = %v", err)
	}
	first, _ := New("First")
	second, _ := New("Second")
	if err := importer.AddProjectReference("Shared", first); err != nil {
		t.Fatal(err)
	}
	if err := importer.AddProjectReference("shared", second); !errors.Is(err, ErrDuplicateReference) {
		t.Fatalf("duplicate alias error = %v", err)
	}
}

func TestProjectReferenceGraphAllowsCycles(t *testing.T) {
	first, _ := New("First")
	second, _ := New("Second")
	if err := first.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	if err := second.AddProjectReference("First", first); err != nil {
		t.Fatalf("cyclic project reference should be represented, not rejected: %v", err)
	}
}


func TestProjectIdentityPrefersGUIDAndNormalizesIt(t *testing.T) {
	project, err := New("Accounting")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := project.Identity(), "name:accounting"; got != want {
		t.Fatalf("fallback project identity = %q, want %q", got, want)
	}
	project.GUID = "  {ABCDEF-1234}  "
	if got, want := project.Identity(), "guid:{abcdef-1234}"; got != want {
		t.Fatalf("GUID project identity = %q, want %q", got, want)
	}
}

func TestSameNamedProjectsCanUseDistinctGUIDIdentities(t *testing.T) {
	first, _ := New("Shared")
	second, _ := New("Shared")
	first.GUID = "{PROJECT-A}"
	second.GUID = "{PROJECT-B}"
	if first.Identity() == second.Identity() {
		t.Fatalf("same-named projects with different GUIDs share identity %q", first.Identity())
	}
}
