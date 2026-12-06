package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func addUDTModule(t *testing.T, p *project.Project, moduleName string, declarations ...ast.Declaration) {
	t.Helper()
	if _, err := p.AddModule(&ast.Module{Name: moduleName, Kind: ast.StandardModule, Declarations: declarations}, moduleName+".bas"); err != nil {
		t.Fatal(err)
	}
}

func TestBuildUDTDependencyGraphFindsLocalCycle(t *testing.T) {
	p, _ := project.New("UDTLocal")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Alpha", Fields: []*ast.VariableDeclarator{{Name: "Next", Type: &ast.TypeReference{Name: "Beta"}}}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Beta", Fields: []*ast.VariableDeclarator{{Name: "Owner", Type: &ast.TypeReference{Name: "Alpha"}}}},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil { t.Fatal(err) }
	if len(graph.Nodes) != 2 || len(graph.Edges) != 2 || !graph.HasCycles() {
		t.Fatalf("unexpected graph: nodes=%d edges=%d cycles=%#v", len(graph.Nodes), len(graph.Edges), graph.Cycles)
	}
	if len(graph.Cycles[0].Fields) != 2 { t.Fatalf("cycle fields = %#v", graph.Cycles[0].Fields) }
	diagnostics := DiagnoseUDTDependencyCycles(graph)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM019" {
		t.Fatalf("cycle diagnostics = %#v", diagnostics)
	}
}

func TestBuildUDTDependencyGraphFindsCrossProjectCycle(t *testing.T) {
	a, _ := project.New("UDTA")
	b, _ := project.New("UDTB")
	a.GUID, b.GUID = "{UDT-A}", "{UDT-B}"
	addUDTModule(t, a, "AType",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Alpha", Fields: []*ast.VariableDeclarator{{Name: "Peer", Type: &ast.TypeReference{Name: "Beta"}}}},
	)
	addUDTModule(t, b, "BType",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Beta", Fields: []*ast.VariableDeclarator{{Name: "Peer", Type: &ast.TypeReference{Name: "Alpha"}}}},
	)
	if err := a.AddProjectReference("B", b); err != nil { t.Fatal(err) }
	if err := b.AddProjectReference("A", a); err != nil { t.Fatal(err) }
	graph, err := BuildUDTDependencyGraph(a)
	if err != nil { t.Fatal(err) }
	if !graph.HasCycles() { t.Fatal("expected cross-project UDT cycle") }
	foundCrossProject := false
	for _, cycle := range graph.Cycles {
		if len(cycle.Nodes) > 1 && cycle.Nodes[0].ProjectIdentity != cycle.Nodes[1].ProjectIdentity {
			foundCrossProject = true
		}
	}
	if !foundCrossProject { t.Fatalf("no cross-project cycle found: %#v", graph.Cycles) }
}

func TestBuildUDTDependencyGraphDoesNotTreatIntrinsicAsUDTEdge(t *testing.T) {
	p, _ := project.New("UDTPrimitive")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "String"}}}},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil { t.Fatal(err) }
	if len(graph.Nodes) != 1 || len(graph.Edges) != 0 || graph.HasCycles() {
		t.Fatalf("unexpected primitive dependency graph: %#v", graph)
	}
}


func TestUDTDependencyGraphValidateAcceptsBuiltGraph(t *testing.T) {
 p, _ := project.New("UDTValidate")
 addUDTModule(t, p, "Types",
  &ast.UserTypeDeclaration{Access:ast.PublicAccess, Name:"First", Fields:[]*ast.VariableDeclarator{{Name:"SecondValue", Type:&ast.TypeReference{Name:"Second"}}}},
  &ast.UserTypeDeclaration{Access:ast.PublicAccess, Name:"Second", Fields:[]*ast.VariableDeclarator{{Name:"FirstValue", Type:&ast.TypeReference{Name:"First"}}}},
 )
 graph, err := BuildUDTDependencyGraph(p)
 if err != nil { t.Fatal(err) }
 if err := graph.Validate(); err != nil { t.Fatalf("built graph failed validation: %v", err) }
}

func TestUDTDependencyGraphValidateRejectsDanglingEdge(t *testing.T) {
 first := UDTDependencyNode{ProjectIdentity:"project", ModuleName:"Types", TypeName:"First"}
 missing := UDTDependencyNode{ProjectIdentity:"project", ModuleName:"Types", TypeName:"Missing"}
 graph := &UDTDependencyGraph{Nodes:[]UDTDependencyNode{first}, Edges:[]UDTDependencyEdge{{From:first, To:missing, Field:"MissingValue"}}}
 if err := graph.Validate(); err == nil { t.Fatal("expected dangling edge to be rejected") }
}

func TestUDTDependencyGraphValidateRejectsMalformedCycle(t *testing.T) {
 node := UDTDependencyNode{ProjectIdentity:"project", ModuleName:"Types", TypeName:"First"}
 graph := &UDTDependencyGraph{Nodes:[]UDTDependencyNode{node}, Cycles:[]UDTDependencyCycle{{Nodes:[]UDTDependencyNode{node,node}}}}
 if err := graph.Validate(); err == nil { t.Fatal("expected malformed cycle to be rejected") }
}
