package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestProjectReferenceResolverRefreshRebuildsExportSnapshots(t *testing.T) {
	library, err := project.New("RefreshLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{REFRESH-LIBRARY}"
	consumer, err := project.New("RefreshConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{REFRESH-CONSUMER}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}

	original, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := library.AddModule(&ast.Module{
		Name: "Types", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "RunMode", Members: []*ast.EnumMember{{Name: "Ready"}}},
		},
	}, "Types.bas"); err != nil {
		t.Fatal(err)
	}

	// A resolver already handed to an analysis remains a stable snapshot.
	if _, err := original.ResolveQualifiedType("Lib", "Types", "RunMode"); !errors.Is(err, ErrUnknownReferencedModule) {
		t.Fatalf("old resolver observed later module mutation: %v", err)
	}

	refreshed, err := original.Refresh()
	if err != nil {
		t.Fatalf("refresh resolver: %v", err)
	}
	if refreshed == original {
		t.Fatal("Refresh returned the original snapshot")
	}
	resolved, err := refreshed.ResolveQualifiedType("Lib", "Types", "RunMode")
	if err != nil {
		t.Fatalf("refreshed resolver did not observe exported type: %v", err)
	}
	if resolved.Kind != EnumType || resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("resolved type = %#v, want library enum identity %q", resolved, library.Identity())
	}

	// Refresh is repeatable and does not mutate the previous refreshed view.
	again, err := refreshed.Refresh()
	if err != nil {
		t.Fatalf("second refresh: %v", err)
	}
	if _, err := again.ResolveQualifiedType("Lib", "Types", "RunMode"); err != nil {
		t.Fatalf("second refreshed resolver lost exported type: %v", err)
	}
}

func TestProjectReferenceResolverRefreshRejectsNilReceiver(t *testing.T) {
	var resolver *ProjectReferenceResolver
	if _, err := resolver.Refresh(); !errors.Is(err, ErrNilProject) {
		t.Fatalf("Refresh error = %v, want ErrNilProject", err)
	}
}

func TestProjectReferenceResolverRefreshObservesReferenceGraphChanges(t *testing.T) {
	library, err := project.New("LateLibrary")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{LATE-LIBRARY}"
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Lifecycle", Members: []*ast.EnumMember{{Name: "Loaded"}}},
		},
	}, "PublicAPI.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("LateConsumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{LATE-CONSUMER}"
	original, err := BuildProjectReferenceResolver(consumer)
	if err != nil {
		t.Fatal(err)
	}

	if err := consumer.AddProjectReference("LateLib", library); err != nil {
		t.Fatal(err)
	}
	if _, err := original.ResolveQualifiedType("LateLib", "PublicAPI", "Lifecycle"); !errors.Is(err, ErrUnknownProjectReference) {
		t.Fatalf("old resolver observed newly-added reference: %v", err)
	}

	refreshed, err := original.Refresh()
	if err != nil {
		t.Fatalf("refresh after reference graph change: %v", err)
	}
	resolved, err := refreshed.ResolveQualifiedType("LateLib", "PublicAPI", "Lifecycle")
	if err != nil {
		t.Fatalf("refreshed resolver did not observe new reference: %v", err)
	}
	if resolved.Kind != EnumType || resolved.ProjectIdentity != library.Identity() {
		t.Fatalf("resolved type = %#v, want enum owned by %q", resolved, library.Identity())
	}
}
