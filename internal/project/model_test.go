package project

import (
	"testing"
	"testing/fstest"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"errors"
	"io/fs"
	"github.com/jilieryuyi/go-vba/internal/source"
	"context"
	"strings"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// ---- Consolidated from discovery_test.go ----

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


// ---- Consolidated from filesystem_test.go ----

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


// ---- Consolidated from loader_test.go ----

func TestLoadSourcesBuildsProjectAndModuleIndexes(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Accounting", "{PROJECT-1}", []ModuleSource{
		{Name: "Common", Kind: ast.StandardModule, Path: "src/Common.bas", Text: "Option Explicit\nPublic Function Tax() As Long\nTax = 5\nEnd Function"},
		{Name: "Invoice", Kind: ast.ClassModule, Path: "src/Invoice.cls", Text: "Private total As Long\nPublic Property Get Total() As Long\nTotal = total\nEnd Property"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diagnostics)
	}
	if loaded == nil || loaded.Name != "Accounting" || loaded.GUID != "{PROJECT-1}" {
		t.Fatalf("loaded project = %#v", loaded)
	}
	if len(loaded.Modules) != 2 {
		t.Fatalf("module count = %d, want 2", len(loaded.Modules))
	}
	common, ok := loaded.FindModule("common")
	if !ok || common.SourcePath != "src/Common.bas" || common.Class != nil {
		t.Fatalf("standard module metadata = %#v, %v", common, ok)
	}
	invoice, ok := loaded.FindModule("INVOICE")
	if !ok || invoice.Class == nil || invoice.Class.Module != invoice {
		t.Fatalf("class module metadata = %#v, %v", invoice, ok)
	}
	if got := len(common.FindProcedures("tax")); got != 1 {
		t.Fatalf("Tax procedure count = %d, want 1", got)
	}
}

func TestLoadSourcesIsAtomicOnSyntaxDiagnostics(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Broken", "", []ModuleSource{
		{Name: "Good", Kind: ast.StandardModule, Text: "Public Sub Run()\nEnd Sub"},
		{Name: "Bad", Kind: ast.StandardModule, Text: "not a declaration\nDim value As Long"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if loaded != nil {
		t.Fatalf("invalid source set published a project: %#v", loaded)
	}
	if len(diagnostics) == 0 || diagnostics[0].Severity != source.SeverityError {
		t.Fatalf("diagnostics = %+v, want parser error", diagnostics)
	}
}

func TestLoadSourcesRejectsDuplicateModuleNamesBeforePublishing(t *testing.T) {
	loaded, _, err := LoadSources("Duplicate", "", []ModuleSource{
		{Name: "Core", Kind: ast.StandardModule, Text: "Option Explicit"},
		{Name: "core", Kind: ast.ClassModule, Text: "Option Explicit"},
	})
	if err == nil {
		t.Fatal("expected duplicate module error")
	}
	if loaded != nil {
		t.Fatalf("duplicate source set published a project: %#v", loaded)
	}
}

func TestLoadSourcesRejectsEmptyProjectAndModuleNames(t *testing.T) {
	if loaded, _, err := LoadSources(" ", "", nil); err == nil || loaded != nil {
		t.Fatalf("empty project name: project=%#v err=%v", loaded, err)
	}
	if loaded, _, err := LoadSources("Valid", "", []ModuleSource{{Text: "Option Explicit"}}); err == nil || loaded != nil {
		t.Fatalf("empty module name: project=%#v err=%v", loaded, err)
	}
}

func TestLoadSourcesPreservesLexerDiagnosticsAndDoesNotPublish(t *testing.T) {
	loaded, diagnostics, err := LoadSources("LexicalError", "", []ModuleSource{
		{Name: "Broken", Kind: ast.StandardModule, Text: "Public Sub Run()\nDim value As Long\nvalue = \"unterminated\nEnd Sub"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if loaded != nil {
		t.Fatalf("lexically invalid source published a project: %#v", loaded)
	}
	if len(diagnostics) == 0 {
		t.Fatal("expected lexer/parser diagnostics")
	}
}


// ---- Consolidated from model_test.go ----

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


// ---- Consolidated from typelibraries_test.go ----

type failingTypeLibraryProvider struct { err error }

func (p failingTypeLibraryProvider) LoadTypeLibrary(context.Context, typelib.Identity) (*typelib.Library, error) {
	return nil, p.err
}

func TestProjectResolvesTypeLibrariesInReferenceOrder(t *testing.T) {
	project, _ := New("Client")
	registry := typelib.NewRegistry()
	first := &typelib.Library{
		Identity: typelib.Identity{GUID: "{A}", Version: "1.0", LCID: "0"},
		Name: "First", Types: []typelib.Type{{Name: "IAlpha", Kind: typelib.KindInterface}},
	}
	second := &typelib.Library{
		Identity: typelib.Identity{GUID: "{B}", Version: "2.0", LCID: "1033"},
		Name: "Second", Types: []typelib.Type{{Name: "IBeta", Kind: typelib.KindDispatch}},
	}
	if err := registry.Register(first); err != nil { t.Fatal(err) }
	if err := registry.Register(second); err != nil { t.Fatal(err) }
	if err := project.AddReference(Reference{Name: "Alpha", GUID: "{A}", Version: "1.0", LCID: "0"}); err != nil { t.Fatal(err) }
	if err := project.AddReference(Reference{Name: "Beta", GUID: "{B}", Version: "2.0", LCID: "1033"}); err != nil { t.Fatal(err) }
	if err := project.ResolveTypeLibraries(context.Background(), registry); err != nil { t.Fatal(err) }
	if len(project.TypeLibraries) != 2 ||
		project.TypeLibraries[0].Identity.Key() != first.Identity.Key() ||
		project.TypeLibraries[1].Identity.Key() != second.Identity.Key() {
		t.Fatalf("resolved libraries = %#v", project.TypeLibraries)
	}
	if project.TypeLibraries[0] == first || project.TypeLibraries[1] == second {
		t.Fatal("project must own snapshots rather than provider pointers")
	}
	typ, library, ok := project.FindExternalType("ibeta")
	if !ok || typ.Name != "IBeta" || library != project.TypeLibraries[1] {
		t.Fatalf("external type lookup = %#v, %#v, %v", typ, library, ok)
	}
}

func TestProjectTypeLibraryResolutionIsAtomic(t *testing.T) {
	project, _ := New("Client")
	existing := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OLD}"}, Name: "Existing",
	}
	project.TypeLibraries = []*typelib.Library{existing}
	_ = project.AddReference(Reference{Name: "Missing", GUID: "{MISSING}"})
	errExpected := errors.New("provider offline")
	if err := project.ResolveTypeLibraries(context.Background(), failingTypeLibraryProvider{err: errExpected}); !errors.Is(err, errExpected) {
		t.Fatalf("resolution error = %v", err)
	}
	if len(project.TypeLibraries) != 1 || project.TypeLibraries[0] != existing {
		t.Fatalf("partial resolution was published: %#v", project.TypeLibraries)
	}
}

func TestProjectSkipsOpaqueAndProjectReferencesAndDeduplicates(t *testing.T) {
	project, _ := New("Client")
	library := &typelib.Library{Identity: typelib.Identity{GUID: "{A}", Version: "1", LCID: "0"}, Name: "A"}
	registry := typelib.NewRegistry()
	if err := registry.Register(library); err != nil { t.Fatal(err) }
	target, _ := New("OtherProject")
	_ = project.AddProjectReference("Other", target)
	_ = project.AddReference(Reference{Name: "Opaque", Raw: "unknown"})
	_ = project.AddReference(Reference{Name: "A", GUID: "{A}", Version: "1", LCID: "0"})
	_ = project.AddReference(Reference{Name: "A duplicate", GUID: "{a}", Version: "1", LCID: "0"})
	if err := project.ResolveTypeLibraries(context.Background(), registry); err != nil { t.Fatal(err) }
	if len(project.TypeLibraries) != 1 || project.TypeLibraries[0].Identity.Key() != library.Identity.Key() {
		t.Fatalf("resolved libraries = %#v", project.TypeLibraries)
	}
	if project.TypeLibraries[0] == library {
		t.Fatal("project must own a structural snapshot")
	}
}

func TestProjectRejectsProviderIdentityMismatch(t *testing.T) {
	project, _ := New("Client")
	_ = project.AddReference(Reference{Name: "Expected", GUID: "{EXPECTED}", Version: "1", LCID: "0"})
	wrong := &typelib.Library{Identity: typelib.Identity{GUID: "{OTHER}", Version: "1", LCID: "0"}, Name: "Wrong"}
	registry := typelib.NewRegistry()
	if err := registry.Register(wrong); err != nil { t.Fatal(err) }
	if err := project.ResolveTypeLibraries(context.Background(), registry); err == nil {
		t.Fatal("expected provider identity mismatch")
	}
}

 
type countingTypeLibraryProvider struct {
	libraries map[string]*typelib.Library
	calls map[string]int
	errs map[string]error
}

func (p *countingTypeLibraryProvider) LoadTypeLibrary(_ context.Context, identity typelib.Identity) (*typelib.Library, error) {
	key := identity.Key()
	p.calls[key]++
	if err := p.errs[key]; err != nil {
		return nil, err
	}
	library := p.libraries[key]
	if library == nil {
		return nil, errors.New("type library not found")
	}
	return library, nil
}

func TestProjectGraphResolvesTypeLibrariesAcrossCyclesAndDeduplicates(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	_ = root.AddProjectReference("Child", child)
	_ = child.AddProjectReference("Root", root)
	_ = root.AddReference(Reference{Name: "Shared", GUID: "{SHARED}", Version: "1", LCID: "0"})
	_ = child.AddReference(Reference{Name: "SharedAgain", GUID: "{shared}", Version: "1", LCID: "0"})
	_ = child.AddReference(Reference{Name: "ChildOnly", GUID: "{CHILD}", Version: "1", LCID: "0"})

	shared := &typelib.Library{Identity: typelib.Identity{GUID: "{SHARED}", Version: "1", LCID: "0"}, Name: "Shared"}
	childOnly := &typelib.Library{Identity: typelib.Identity{GUID: "{CHILD}", Version: "1", LCID: "0"}, Name: "ChildOnly"}
	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{shared.Identity.Key(): shared, childOnly.Identity.Key(): childOnly},
		calls: make(map[string]int),
		errs: make(map[string]error),
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); err != nil {
		t.Fatal(err)
	}
	if provider.calls[shared.Identity.Key()] != 1 || provider.calls[childOnly.Identity.Key()] != 1 {
		t.Fatalf("provider calls = %#v; want one call per distinct library", provider.calls)
	}
	if len(root.TypeLibraries) != 1 || len(child.TypeLibraries) != 2 {
		t.Fatalf("root/child libraries = %d/%d", len(root.TypeLibraries), len(child.TypeLibraries))
	}
	if root.TypeLibraries[0] == shared || child.TypeLibraries[0] == shared {
		t.Fatal("projects must own snapshots, not provider pointers")
	}
}

func TestProjectGraphTypeLibraryResolutionIsAtomic(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	_ = root.AddProjectReference("Child", child)
	rootOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-OLD}"}, Name: "RootOld"}
	childOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{CHILD-OLD}"}, Name: "ChildOld"}
	root.TypeLibraries = []*typelib.Library{rootOriginal}
	child.TypeLibraries = []*typelib.Library{childOriginal}
	_ = root.AddReference(Reference{Name: "RootNew", GUID: "{ROOT-NEW}", Version: "1", LCID: "0"})
	_ = child.AddReference(Reference{Name: "ChildMissing", GUID: "{CHILD-MISSING}", Version: "1", LCID: "0"})
	expected := errors.New("provider unavailable")
	rootNew := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-NEW}", Version: "1", LCID: "0"}, Name: "RootNew"}
	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{rootNew.Identity.Key(): rootNew},
		calls: make(map[string]int),
		errs: map[string]error{(typelib.Identity{GUID: "{CHILD-MISSING}", Version: "1", LCID: "0"}).Key(): expected},
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); !errors.Is(err, expected) {
		t.Fatalf("resolution error = %v, want %v", err, expected)
	}
	if len(root.TypeLibraries) != 1 || root.TypeLibraries[0] != rootOriginal {
		t.Fatal("root project was partially updated")
	}
	if len(child.TypeLibraries) != 1 || child.TypeLibraries[0] != childOriginal {
		t.Fatal("referenced project was partially updated")
	}
}


func TestProjectResolvesTransitiveTypeLibraryDependencies(t *testing.T) {
	project, _ := New("Client")
	rootID := typelib.Identity{GUID: "{ROOT-TLIB}", Version: "1", LCID: "0"}
	middleID := typelib.Identity{GUID: "{MIDDLE-TLIB}", Version: "1", LCID: "0"}
	leafID := typelib.Identity{GUID: "{LEAF-TLIB}", Version: "1", LCID: "0"}
	root := &typelib.Library{
		Identity: rootID, Name: "Root", References: []typelib.Identity{middleID},
		Types: []typelib.Type{{Name: "IClient", Kind: typelib.KindInterface}},
	}
	middle := &typelib.Library{
		Identity: middleID, Name: "Middle", References: []typelib.Identity{leafID},
		Types: []typelib.Type{{Name: "ExternalNumber", Kind: typelib.KindAlias, BaseType: "Long", BaseTypeLibrary: &leafID}},
	}
	leaf := &typelib.Library{
		Identity: leafID, Name: "Leaf",
		Types: []typelib.Type{{Name: "Long", Kind: typelib.KindAlias, BaseType: "Integer"}},
	}
	provider := typelib.NewRegistry()
	for _, library := range []*typelib.Library{root, middle, leaf} {
		if err := provider.Register(library); err != nil {
			t.Fatal(err)
		}
	}
	if err := project.AddReference(Reference{Name: "Root", GUID: rootID.GUID, Version: rootID.Version, LCID: rootID.LCID}); err != nil {
		t.Fatal(err)
	}
	if err := project.ResolveTypeLibraries(context.Background(), provider); err != nil {
		t.Fatalf("resolve transitive dependencies: %v", err)
	}
	if len(project.TypeLibraries) != 3 {
		t.Fatalf("resolved library count = %d, want root + middle + leaf", len(project.TypeLibraries))
	}
	if project.TypeLibraries[0].Identity.Key() != rootID.Key() ||
		project.TypeLibraries[1].Identity.Key() != middleID.Key() ||
		project.TypeLibraries[2].Identity.Key() != leafID.Key() {
		t.Fatalf("dependency order = %#v", []string{
			project.TypeLibraries[0].Identity.Key(),
			project.TypeLibraries[1].Identity.Key(),
			project.TypeLibraries[2].Identity.Key(),
		})
	}
}

func TestProjectTransitiveTypeLibraryFailureIsAtomic(t *testing.T) {
	project, _ := New("Client")
	rootID := typelib.Identity{GUID: "{ROOT-TRANSITIVE-FAIL}", Version: "1", LCID: "0"}
	missingID := typelib.Identity{GUID: "{MISSING-TRANSITIVE}", Version: "1", LCID: "0"}
	root := &typelib.Library{Identity: rootID, Name: "Root", References: []typelib.Identity{missingID}}
	provider := typelib.NewRegistry()
	if err := provider.Register(root); err != nil {
		t.Fatal(err)
	}
	original := &typelib.Library{Identity: typelib.Identity{GUID: "{ORIGINAL}"}, Name: "Original"}
	project.TypeLibraries = []*typelib.Library{original}
	if err := project.AddReference(Reference{Name: "Root", GUID: rootID.GUID, Version: rootID.Version, LCID: rootID.LCID}); err != nil {
		t.Fatal(err)
	}
	if err := project.ResolveTypeLibraries(context.Background(), provider); err == nil {
		t.Fatal("expected missing transitive dependency error")
	}
	if len(project.TypeLibraries) != 1 || project.TypeLibraries[0] != original {
		t.Fatal("failed transitive dependency resolution published partial state")
	}
}


func TestProjectGraphMemoizesTransitiveTypeLibraryLookups(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	if err := root.AddProjectReference("Child", child); err != nil {
		t.Fatal(err)
	}

	rootID := typelib.Identity{GUID: "{GRAPH-ROOT}", Version: "1", LCID: "0"}
	childID := typelib.Identity{GUID: "{GRAPH-CHILD}", Version: "1", LCID: "0"}
	sharedID := typelib.Identity{GUID: "{GRAPH-SHARED}", Version: "1", LCID: "0"}
	rootLibrary := &typelib.Library{Identity: rootID, Name: "RootLibrary", References: []typelib.Identity{sharedID}}
	childLibrary := &typelib.Library{Identity: childID, Name: "ChildLibrary", References: []typelib.Identity{sharedID}}
	sharedLibrary := &typelib.Library{Identity: sharedID, Name: "SharedLibrary"}

	for _, item := range []struct {
		project *Project
		name    string
		id      typelib.Identity
	}{
		{root, "RootLibrary", rootID},
		{child, "ChildLibrary", childID},
	} {
		if err := item.project.AddReference(Reference{
			Name: item.name, GUID: item.id.GUID, Version: item.id.Version, LCID: item.id.LCID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{
			rootID.Key(): rootLibrary, childID.Key(): childLibrary, sharedID.Key(): sharedLibrary,
		},
		calls: make(map[string]int),
		errs:  make(map[string]error),
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); err != nil {
		t.Fatalf("resolve project graph: %v", err)
	}

	for _, identity := range []typelib.Identity{rootID, childID, sharedID} {
		if got := provider.calls[identity.Key()]; got != 1 {
			t.Errorf("provider calls for %s = %d, want 1", identity.Key(), got)
		}
	}
	if len(root.TypeLibraries) != 2 || len(child.TypeLibraries) != 2 {
		t.Fatalf("root/child library counts = %d/%d, want 2/2", len(root.TypeLibraries), len(child.TypeLibraries))
	}
	if root.TypeLibraries[1] == child.TypeLibraries[1] {
		t.Fatal("projects must receive independent snapshots of shared transitive dependencies")
	}
	if root.TypeLibraries[1] == sharedLibrary || child.TypeLibraries[1] == sharedLibrary {
		t.Fatal("projects must not retain provider-owned library pointers")
	}
}


func TestProjectGraphTransitiveDependencyFailureIsAtomic(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	if err := root.AddProjectReference("Child", child); err != nil {
		t.Fatal(err)
	}

	rootID := typelib.Identity{GUID: "{GRAPH-FAIL-ROOT}", Version: "1", LCID: "0"}
	childID := typelib.Identity{GUID: "{GRAPH-FAIL-CHILD}", Version: "1", LCID: "0"}
	missingID := typelib.Identity{GUID: "{GRAPH-FAIL-SHARED}", Version: "1", LCID: "0"}
	rootLibrary := &typelib.Library{Identity: rootID, Name: "RootLibrary", References: []typelib.Identity{missingID}}
	childLibrary := &typelib.Library{Identity: childID, Name: "ChildLibrary", References: []typelib.Identity{missingID}}
	rootOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{ROOT-ORIGINAL}"}, Name: "RootOriginal"}
	childOriginal := &typelib.Library{Identity: typelib.Identity{GUID: "{CHILD-ORIGINAL}"}, Name: "ChildOriginal"}
	root.TypeLibraries = []*typelib.Library{rootOriginal}
	child.TypeLibraries = []*typelib.Library{childOriginal}

	for _, item := range []struct {
		project *Project
		name    string
		id      typelib.Identity
	}{
		{root, "RootLibrary", rootID},
		{child, "ChildLibrary", childID},
	} {
		if err := item.project.AddReference(Reference{
			Name: item.name, GUID: item.id.GUID, Version: item.id.Version, LCID: item.id.LCID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	expected := errors.New("shared dependency unavailable")
	provider := &countingTypeLibraryProvider{
		libraries: map[string]*typelib.Library{
			rootID.Key(): rootLibrary, childID.Key(): childLibrary,
		},
		calls: make(map[string]int),
		errs:  map[string]error{missingID.Key(): expected},
	}
	if err := root.ResolveTypeLibrariesGraph(context.Background(), provider); !errors.Is(err, expected) {
		t.Fatalf("resolution error = %v, want %v", err, expected)
	}
	if got := provider.calls[missingID.Key()]; got != 1 {
		t.Fatalf("shared missing dependency provider calls = %d, want 1", got)
	}
	if len(root.TypeLibraries) != 1 || root.TypeLibraries[0] != rootOriginal {
		t.Fatal("failed graph resolution changed the root project's libraries")
	}
	if len(child.TypeLibraries) != 1 || child.TypeLibraries[0] != childOriginal {
		t.Fatal("failed graph resolution changed the child project's libraries")
	}
}


func TestProjectRejectsConflictingExistingTypeLibraryIdentity(t *testing.T) {
	project, _ := New("Client")
	identity := typelib.Identity{GUID: "{DUPLICATE-LOCAL}", Version: "1", LCID: "0"}
	first := &typelib.Library{Identity: identity, Name: "First"}
	conflict := &typelib.Library{Identity: identity, Name: "Conflicting"}
	project.TypeLibraries = []*typelib.Library{first, conflict}

	if err := project.ResolveTypeLibraries(context.Background(), typelib.NewRegistry()); err == nil ||
		!strings.Contains(err.Error(), "conflicting metadata") {
		t.Fatalf("resolution error = %v, want conflicting metadata error", err)
	}
	if len(project.TypeLibraries) != 2 || project.TypeLibraries[0] != first || project.TypeLibraries[1] != conflict {
		t.Fatal("conflicting library detection changed the project's original state")
	}
}

func TestProjectGraphRejectsConflictingTypeLibraryIdentityAcrossProjects(t *testing.T) {
	root, _ := New("Root")
	child, _ := New("Child")
	if err := root.AddProjectReference("Child", child); err != nil {
		t.Fatal(err)
	}
	identity := typelib.Identity{GUID: "{DUPLICATE-GRAPH}", Version: "1", LCID: "0"}
	rootLibrary := &typelib.Library{Identity: identity, Name: "RootView"}
	childLibrary := &typelib.Library{Identity: identity, Name: "ChildView"}
	root.TypeLibraries = []*typelib.Library{rootLibrary}
	child.TypeLibraries = []*typelib.Library{childLibrary}

	if err := root.ResolveTypeLibrariesGraph(context.Background(), typelib.NewRegistry()); err == nil ||
		!strings.Contains(err.Error(), "conflicting metadata") {
		t.Fatalf("graph resolution error = %v, want conflicting metadata error", err)
	}
	if len(root.TypeLibraries) != 1 || root.TypeLibraries[0] != rootLibrary {
		t.Fatal("conflict changed root project state")
	}
	if len(child.TypeLibraries) != 1 || child.TypeLibraries[0] != childLibrary {
		t.Fatal("conflict changed child project state")
	}
}



func TestProjectTypeLibraryResolutionUsesNormalizedIdentity(t *testing.T) {
	for _, resolve := range []struct {
		name string
		run  func(*Project, typelib.Provider) error
	}{
		{
			name: "single project",
			run: func(p *Project, provider typelib.Provider) error {
				return p.ResolveTypeLibraries(context.Background(), provider)
			},
		},
		{
			name: "project graph",
			run: func(p *Project, provider typelib.Provider) error {
				return p.ResolveTypeLibrariesGraph(context.Background(), provider)
			},
		},
	} {
		t.Run(resolve.name, func(t *testing.T) {
			project, _ := New("Client")
			expected := typelib.Identity{GUID: "{A1B2C3D4}", Version: "1", LCID: "0"}
			actual := typelib.Identity{GUID: "a1b2c3d4", Version: "1", LCID: "0"}
			library := &typelib.Library{Identity: actual, Name: "Normalized"}
			registry := typelib.NewRegistry()
			if err := registry.Register(library); err != nil {
				t.Fatal(err)
			}
			if err := project.AddReference(Reference{
				Name: "Normalized", GUID: expected.GUID, Version: expected.Version, LCID: expected.LCID,
			}); err != nil {
				t.Fatal(err)
			}
			if err := resolve.run(project, registry); err != nil {
				t.Fatalf("resolve normalized identity: %v", err)
			}
			if len(project.TypeLibraries) != 1 || project.TypeLibraries[0].Identity.Key() != expected.Key() {
				t.Fatalf("resolved libraries = %#v", project.TypeLibraries)
			}
		})
	}
}


// ---- Consolidated from vbp_loader_test.go ----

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


// ---- Consolidated from vbp_reference_test.go ----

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


// ---- Consolidated from vbp_test.go ----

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


func TestProjectRejectsModuleNamesLongerThan31Characters(t *testing.T) {
	project, err := New("Sample")
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("A", 32)
	if _, err := project.AddModule(&ast.Module{Name: name}, ""); !errors.Is(err, ErrModuleNameTooLong) {
		t.Fatalf("AddModule error = %v, want ErrModuleNameTooLong", err)
	}
}

func TestLoadSourcesUsesVBNameForModuleIdentity(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.StandardModule,
		Text: "Attribute VB_Name = \"LogicalName\"\nPublic Sub Run()\nEnd Sub",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if loaded == nil {
		t.Fatal("project was not loaded")
	}
	if _, ok := loaded.FindModule("ContainerName"); ok {
		t.Fatal("host/container name should not override declared VB_Name")
	}
	if module, ok := loaded.FindModule("LogicalName"); !ok || module.Name != "LogicalName" {
		t.Fatalf("VB_Name module lookup = %#v, %v", module, ok)
	}
}

func TestLoadSourcesRejectsOverlongVBName(t *testing.T) {
	name := strings.Repeat("A", 32)
	loaded, _, err := LoadSources("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.StandardModule,
		Text: "Attribute VB_Name = \"" + name + "\"\nOption Explicit",
	}})
	if err == nil || loaded != nil || !strings.Contains(err.Error(), "31-character limit") {
		t.Fatalf("project = %#v, err = %v; want 31-character module-name rejection", loaded, err)
	}
}

func TestLoadSourcesDetectsDuplicateResolvedVBNames(t *testing.T) {
	loaded, _, err := LoadSources("Sample", "", []ModuleSource{
		{Name: "FirstFile", Kind: ast.StandardModule, Text: "Attribute VB_Name = \"Shared\"\nOption Explicit"},
		{Name: "SecondFile", Kind: ast.StandardModule, Text: "Attribute VB_Name = \"shared\"\nOption Explicit"},
	})
	if err == nil || loaded != nil || !strings.Contains(err.Error(), "duplicate module") {
		t.Fatalf("project = %#v, err = %v; want case-insensitive duplicate VB_Name rejection", loaded, err)
	}
}


func TestLoadSourcesAppliesLastVBNameClassAttribute(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.ClassModule,
		Text: "Attribute VB_Name = \"OldName\"\nAttribute VB_Name = \"FinalName\"\nAttribute VB_PredeclaredId = True\nPublic Sub Run()\nEnd Sub",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if _, ok := loaded.FindModule("OldName"); ok {
		t.Fatal("earlier VB_Name should be superseded")
	}
	if _, ok := loaded.FindModule("FinalName"); !ok {
		t.Fatal("last VB_Name should determine class module identity")
	}
}

func TestLoadSourcesRejectsInvalidModuleHeaderAttributes(t *testing.T) {
	cases := []struct {
		name string
		kind ast.ModuleKind
		text string
	}{
		{name: "unknown class attribute", kind: ast.ClassModule, text: "Attribute VB_Name = \"C\"\nAttribute VB_Unknown = False\n"},
		{name: "non-boolean class attribute", kind: ast.ClassModule, text: "Attribute VB_Name = \"C\"\nAttribute VB_Exposed = 1\n"},
		{name: "extra procedural module attribute", kind: ast.StandardModule, text: "Attribute VB_Name = \"M\"\nAttribute VB_Exposed = False\n"},
		{name: "unquoted module name", kind: ast.StandardModule, text: "Attribute VB_Name = M\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loaded, _, err := LoadSources("Sample", "", []ModuleSource{{
				Name: "ContainerName", Kind: tc.kind, Text: tc.text,
			}})
			if err == nil || loaded != nil {
				t.Fatalf("project = %#v, err = %v; want header rejection", loaded, err)
			}
		})
	}
}

func TestLoadSourcesIgnoresMemberAttributeForModuleIdentity(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.StandardModule,
		Text: "Public Sub Run()\nEnd Sub\nAttribute Run.VB_Description = \"procedure\"\n",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	if _, ok := loaded.FindModule("ContainerName"); !ok {
		t.Fatal("member attribute after module body must not replace module identity")
	}
}


func TestLoadSourcesStrictRequiresAndUsesModuleHeaders(t *testing.T) {
	if loaded, _, err := LoadSourcesStrict("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.StandardModule, Text: "Option Explicit",
	}}); err == nil || loaded != nil {
		t.Fatalf("headerless strict load = %#v, %v; want rejection", loaded, err)
	}
	loaded, diagnostics, err := LoadSourcesStrict("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.StandardModule,
		Text: "Attribute VB_Name = \"LogicalName\"\nOption Explicit",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 || loaded == nil {
		t.Fatalf("strict load = %#v, diagnostics = %+v", loaded, diagnostics)
	}
	if _, ok := loaded.FindModule("LogicalName"); !ok {
		t.Fatal("strict loader did not use VB_Name")
	}
}


func TestLoadSourcesStrictDoesNotTreatPostImplementsAttributeAsHeader(t *testing.T) {
	loaded, _, err := LoadSourcesStrict("Sample", "", []ModuleSource{{
		Name: "ContainerName", Kind: ast.ClassModule,
		Text: "Implements IExample\nAttribute VB_Name = \"LateName\"\nPublic Sub Run()\nEnd Sub",
	}})
	if err == nil || loaded != nil || !strings.Contains(err.Error(), "missing its required VB_Name") {
		t.Fatalf("project = %#v, err = %v; want missing header error", loaded, err)
	}
}


func TestLoadSourcesResolvesClassModuleAttributeDefaultsAndOverrides(t *testing.T) {
	loaded, diagnostics, err := LoadSources("Attributes", "", []ModuleSource{
		{
			Name: "Widget", Kind: ast.ClassModule, Path: "Widget.cls",
			Text: "Attribute VB_Name = \"Widget\"\nAttribute VB_Creatable = True\nAttribute VB_Exposed = True\nAttribute VB_Creatable = False\nPublic Sub Run()\nEnd Sub",
		},
		{
			Name: "Defaults", Kind: ast.ClassModule, Path: "Defaults.cls",
			Text: "Attribute VB_Name = \"Defaults\"\nPublic Sub Run()\nEnd Sub",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	widget, ok := loaded.FindModule("Widget")
	if !ok || widget.Class == nil {
		t.Fatalf("Widget class metadata = %#v, found=%v", widget, ok)
	}
	if widget.Class.Attributes.Creatable {
		t.Fatal("last VB_Creatable=False must override the earlier True value")
	}
	if !widget.Class.Attributes.Exposed {
		t.Fatal("VB_Exposed=True was not retained")
	}
	if widget.Class.Attributes.Customizable || widget.Class.Attributes.GlobalNameSpace || widget.Class.Attributes.PredeclaredID {
		t.Fatalf("omitted class attributes must default to False: %+v", widget.Class.Attributes)
	}
	defaults, ok := loaded.FindModule("Defaults")
	if !ok || defaults.Class == nil {
		t.Fatalf("Defaults class metadata = %#v, found=%v", defaults, ok)
	}
	if defaults.Class.Attributes != (ClassModuleAttributes{}) {
		t.Fatalf("omitted class attributes = %+v, want all-False defaults", defaults.Class.Attributes)
	}
}


func TestLoadSourcesResolvesEachClassModuleBooleanAttribute(t *testing.T) {
	cases := []struct {
		name string
		want ClassModuleAttributes
	}{
		{name: "VB_Creatable", want: ClassModuleAttributes{Creatable: true}},
		{name: "VB_Customizable", want: ClassModuleAttributes{Customizable: true}},
		{name: "VB_Exposed", want: ClassModuleAttributes{Exposed: true}},
		{name: "VB_GlobalNameSpace", want: ClassModuleAttributes{GlobalNameSpace: true}},
		{name: "VB_PredeclaredId", want: ClassModuleAttributes{PredeclaredID: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sourceText := "Attribute VB_Name = \"Widget\"\nAttribute " + tc.name + " = True\nPublic Sub Run()\nEnd Sub"
			loaded, diagnostics, err := LoadSourcesStrict("Attributes", "", []ModuleSource{{
				Name: "Widget", Kind: ast.ClassModule, Path: "Widget.cls", Text: sourceText,
			}})
			if err != nil {
				t.Fatal(err)
			}
			if len(diagnostics) != 0 {
				t.Fatalf("diagnostics = %+v", diagnostics)
			}
			widget, ok := loaded.FindModule("Widget")
			if !ok || widget.Class == nil {
				t.Fatalf("Widget class = %#v, found=%v", widget, ok)
			}
			if widget.Class.Attributes != tc.want {
				t.Fatalf("attributes = %+v, want %+v", widget.Class.Attributes, tc.want)
			}
		})
	}
}



func TestLoadSourcesEnforcesProjectKindModuleAttributePolicy(t *testing.T) {
	cases := []struct {
		name string
		kind ProjectKind
		attribute string
		wantError bool
	}{
		{name: "source creatable true rejected", kind: SourceProject, attribute: "VB_Creatable", wantError: true},
		{name: "source global namespace true rejected", kind: SourceProject, attribute: "VB_GlobalNameSpace", wantError: true},
		{name: "source creatable false accepted", kind: SourceProject, attribute: "VB_Creatable = False"},
		{name: "source global namespace false accepted", kind: SourceProject, attribute: "VB_GlobalNameSpace = False"},
		{name: "library creatable true allowed", kind: LibraryProject, attribute: "VB_Creatable = True"},
		{name: "library global namespace true allowed", kind: LibraryProject, attribute: "VB_GlobalNameSpace = True"},
		{name: "host policy remains host-defined", kind: HostProject, attribute: "VB_Creatable = True"},
		{name: "unspecified policy remains compatible", kind: ProjectKindUnspecified, attribute: "VB_GlobalNameSpace = True"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			attribute := tc.attribute
			if !strings.Contains(attribute, "=") {
				attribute += " = True"
			}
			text := "Attribute VB_Name = \"Widget\"\nAttribute " + attribute + "\nPublic Sub Run()\nEnd Sub"
			loaded, _, err := LoadSourcesWithKind("Attributes", "", tc.kind, []ModuleSource{{
				Name: "Widget", Kind: ast.ClassModule, Path: "Widget.cls", Text: text,
			}})
			if tc.wantError {
				if err == nil || loaded != nil || !strings.Contains(err.Error(), "must be False in a VBA source project") {
					t.Fatalf("project = %#v, err = %v; want source-project policy error", loaded, err)
				}
				return
			}
			if err != nil || loaded == nil {
				t.Fatalf("project = %#v, err = %v; want accepted project kind %v", loaded, err, tc.kind)
			}
			if loaded.Kind != tc.kind {
				t.Fatalf("project kind = %v, want %v", loaded.Kind, tc.kind)
			}
		})
	}
}



func TestLoadSourcesProjectAttributePolicyUsesLastOccurrence(t *testing.T) {
	cases := []struct {
		name string
		attributes string
		wantError bool
	}{
		{name: "creatable true then false", attributes: "Attribute VB_Creatable = True\nAttribute VB_Creatable = False"},
		{name: "creatable false then true", attributes: "Attribute VB_Creatable = False\nAttribute VB_Creatable = True", wantError: true},
		{name: "global namespace true then false", attributes: "Attribute VB_GlobalNameSpace = True\nAttribute VB_GlobalNameSpace = False"},
		{name: "global namespace false then true", attributes: "Attribute VB_GlobalNameSpace = False\nAttribute VB_GlobalNameSpace = True", wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := "Attribute VB_Name = \"Widget\"\n" + tc.attributes + "\nPublic Sub Run()\nEnd Sub"
			loaded, _, err := LoadSourcesWithKind("Attributes", "", SourceProject, []ModuleSource{{
				Name: "Widget", Kind: ast.ClassModule, Path: "Widget.cls", Text: text,
			}})
			if tc.wantError {
				if err == nil || loaded != nil {
					t.Fatalf("project = %#v, err = %v; want rejection of effective True value", loaded, err)
				}
				return
			}
			if err != nil || loaded == nil {
				t.Fatalf("project = %#v, err = %v; superseded True value must not be enforced", loaded, err)
			}
		})
	}
}



func TestLoadVBPUsesSourceProjectAttributePolicy(t *testing.T) {
	cases := []struct {
		name string
		classAttributes string
		wantError bool
	}{
		{name: "False attributes accepted", classAttributes: "Attribute VB_Creatable = False\nAttribute VB_GlobalNameSpace = False"},
		{name: "Creatable True rejected", classAttributes: "Attribute VB_Creatable = True", wantError: true},
		{name: "GlobalNameSpace True rejected", classAttributes: "Attribute VB_GlobalNameSpace = True", wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			filesystem := fstest.MapFS{
				"project/Attributes.vbp": &fstest.MapFile{Data: []byte("Type=OleDll\nName=Attributes\nClass=Widget;Widget.cls\n")},
				"project/Widget.cls": &fstest.MapFile{Data: []byte("Attribute VB_Name = \"Widget\"\n" + tc.classAttributes + "\nPublic Sub Run()\nEnd Sub")},
			}
			loaded, _, err := LoadVBP("project/Attributes.vbp", FSProvider{FS: filesystem})
			if tc.wantError {
				if err == nil || loaded != nil {
					t.Fatalf("project = %#v, err = %v; want source-project policy rejection", loaded, err)
				}
				return
			}
			if err != nil || loaded == nil {
				t.Fatalf("project = %#v, err = %v; want successful source-project load", loaded, err)
			}
			if loaded.Kind != SourceProject {
				t.Fatalf("project kind = %v, want SourceProject", loaded.Kind)
			}
		})
	}
}



func TestProjectRejectsModuleNamesConflictingWithProjectOrReferences(t *testing.T) {
	t.Run("project name", func(t *testing.T) {
		project, _ := New("Sample")
		if _, err := project.AddModule(&ast.Module{Name: "sample", Kind: ast.StandardModule}, "sample.bas"); !errors.Is(err, ErrModuleNameConflictsProject) {
			t.Fatalf("module/project name conflict = %v", err)
		}
	})
	t.Run("reference alias", func(t *testing.T) {
		project, _ := New("Client")
		if err := project.AddReference(Reference{Name: "Scripting"}); err != nil {
			t.Fatal(err)
		}
		if _, err := project.AddModule(&ast.Module{Name: "scripting", Kind: ast.StandardModule}, "scripting.bas"); !errors.Is(err, ErrModuleNameConflictsProject) {
			t.Fatalf("module/reference alias conflict = %v", err)
		}
	})
	t.Run("referenced project name differs from alias", func(t *testing.T) {
		project, _ := New("Client")
		target, _ := New("SharedLibrary")
		if err := project.AddProjectReference("Shared", target); err != nil {
			t.Fatal(err)
		}
		if _, err := project.AddModule(&ast.Module{Name: "sharedlibrary", Kind: ast.StandardModule}, "sharedlibrary.bas"); !errors.Is(err, ErrModuleNameConflictsProject) {
			t.Fatalf("module/target project name conflict = %v", err)
		}
	})
}

func TestProjectReferenceRejectsNamesConflictingWithModulesAndTargets(t *testing.T) {
	t.Run("reference alias conflicts with module", func(t *testing.T) {
		project, _ := New("Client")
		if _, err := project.AddModule(&ast.Module{Name: "Utilities", Kind: ast.StandardModule}, "Utilities.bas"); err != nil {
			t.Fatal(err)
		}
		if err := project.AddReference(Reference{Name: "utilities"}); !errors.Is(err, ErrModuleNameConflictsProject) {
			t.Fatalf("reference/module name conflict = %v", err)
		}
	})
	t.Run("target project name conflicts with module", func(t *testing.T) {
		project, _ := New("Client")
		if _, err := project.AddModule(&ast.Module{Name: "SharedLibrary", Kind: ast.StandardModule}, "SharedLibrary.bas"); err != nil {
			t.Fatal(err)
		}
		target, _ := New("SharedLibrary")
		if err := project.AddProjectReference("Shared", target); !errors.Is(err, ErrModuleNameConflictsProject) {
			t.Fatalf("target/module name conflict = %v", err)
		}
	})
	t.Run("same target cannot be referenced under two aliases", func(t *testing.T) {
		project, _ := New("Client")
		target, _ := New("SharedLibrary")
		if err := project.AddProjectReference("Shared", target); err != nil {
			t.Fatal(err)
		}
		if err := project.AddProjectReference("SharedAlias", target); !errors.Is(err, ErrDuplicateReference) {
			t.Fatalf("duplicate referenced project name = %v", err)
		}
	})
}



func TestProjectNameMustBeValidVBAIdentifier(t *testing.T) {
	valid := []string{"Sample", "Sample_1", "Module2", "项目名称"}
	for _, name := range valid {
		t.Run("valid "+name, func(t *testing.T) {
			project, err := New(name)
			if err != nil || project == nil || project.Name != name {
				t.Fatalf("New(%q) = %#v, %v; want valid project identifier", name, project, err)
			}
		})
	}
	invalid := []string{"_Sample", "1Sample", "Has Space", "Has-Hyphen", "A.B", "Name%"}
	for _, name := range invalid {
		t.Run("invalid "+name, func(t *testing.T) {
			project, err := New(name)
			if project != nil || !errors.Is(err, ErrInvalidProjectName) {
				t.Fatalf("New(%q) = %#v, %v; want ErrInvalidProjectName", name, project, err)
			}
		})
	}
}

func TestProjectNameShouldNotRecommendationsAreNotHardErrors(t *testing.T) {
	for _, name := range []string{"VBA", "Date", "Close", "AddressOf"} {
		t.Run(name, func(t *testing.T) {
			project, err := New(name)
			if err != nil || project == nil {
				t.Fatalf("New(%q) = %#v, %v; SHOULD NOT guidance must not become a MUST-level rejection", name, project, err)
			}
		})
	}
}



func TestClassSemanticsFollowMSVBALAccessibilityAndInstancingTable(t *testing.T) {
	cases := []struct {
		name string
		attributes ClassModuleAttributes
		wantAccessibility ClassAccessibility
		wantInstancing ClassInstancingMode
		wantExternalCreate bool
	}{
		{name: "private default", attributes: ClassModuleAttributes{}, wantAccessibility: ClassAccessibilityPrivate, wantInstancing: ClassInstancingPrivate},
		{name: "public not creatable", attributes: ClassModuleAttributes{Exposed: true}, wantAccessibility: ClassAccessibilityPublic, wantInstancing: ClassInstancingPublicNotCreatable},
		{name: "public creatable", attributes: ClassModuleAttributes{Exposed: true, Creatable: true}, wantAccessibility: ClassAccessibilityPublic, wantInstancing: ClassInstancingPublicCreatable, wantExternalCreate: true},
		{name: "library extension remains implementation defined", attributes: ClassModuleAttributes{Creatable: true}, wantAccessibility: ClassAccessibilityPrivate, wantInstancing: ClassInstancingImplementationDefined},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			class := &Class{Name: "Widget", Attributes: tc.attributes}
			got := class.Semantics()
			if got.Accessibility != tc.wantAccessibility || got.Instancing != tc.wantInstancing || got.CanCreateExternally != tc.wantExternalCreate {
				t.Fatalf("Semantics() = %+v; want accessibility=%v instancing=%v external-create=%v", got, tc.wantAccessibility, tc.wantInstancing, tc.wantExternalCreate)
			}
		})
	}
}

func TestClassSemanticsDeriveDefaultInstanceAndGlobalAccess(t *testing.T) {
	cases := []struct {
		name string
		attributes ClassModuleAttributes
		wantDefault bool
		wantName string
		wantGlobal bool
	}{
		{name: "no default instance", attributes: ClassModuleAttributes{}},
		{name: "predeclared named default instance", attributes: ClassModuleAttributes{PredeclaredID: true}, wantDefault: true, wantName: "Widget"},
		{name: "global namespace unnamed default instance", attributes: ClassModuleAttributes{GlobalNameSpace: true}, wantDefault: true, wantGlobal: true},
		{name: "both attributes share one default instance", attributes: ClassModuleAttributes{PredeclaredID: true, GlobalNameSpace: true}, wantDefault: true, wantName: "Widget", wantGlobal: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := (&Class{Name: "Widget", Attributes: tc.attributes}).Semantics()
			if got.HasDefaultInstance != tc.wantDefault || got.DefaultInstanceName != tc.wantName || got.IsGlobalClassModule != tc.wantGlobal {
				t.Fatalf("Semantics() = %+v; want default=%v name=%q global=%v", got, tc.wantDefault, tc.wantName, tc.wantGlobal)
			}
		})
	}
	if got := (*Class)(nil).Semantics(); got != (ClassSemantics{}) {
		t.Fatalf("nil class semantics = %+v; want zero semantics", got)
	}
}



func TestLoadSourcesRejectsNonBooleanClassHeaderValues(t *testing.T) {
	for _, value := range []string{"1", "\"True\"", "Enabled", "Not False"} {
		t.Run(value, func(t *testing.T) {
			sourceText := "Attribute VB_Name = \"Widget\"\\nAttribute VB_Creatable = " + value + "\\nPublic Sub Run()\\nEnd Sub"
			loaded, _, err := LoadSources("Attributes", "", []ModuleSource{{
				Name: "Widget", Kind: ast.ClassModule, Path: "Widget.cls", Text: sourceText,
			}})
			if err == nil || loaded != nil || !strings.Contains(err.Error(), "must have a Boolean value") {
				t.Fatalf("project = %#v, err = %v; want malformed Boolean header value rejection", loaded, err)
			}
		})
	}
}
