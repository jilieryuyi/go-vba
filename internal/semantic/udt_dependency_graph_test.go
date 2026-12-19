package semantic

// ---- Consolidated from udt_dependency_graph_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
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
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 2 || len(graph.Edges) != 2 || !graph.HasCycles() {
		t.Fatalf("unexpected graph: nodes=%d edges=%d cycles=%#v", len(graph.Nodes), len(graph.Edges), graph.Cycles)
	}
	if graph.Nodes[0].Identity().Key() != udtNodeKey(graph.Nodes[0]) {
		t.Fatal("UDT graph key diverges from canonical semantic type identity")
	}
	if len(graph.Cycles[0].Fields) != 2 {
		t.Fatalf("cycle fields = %#v", graph.Cycles[0].Fields)
	}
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
	if err := a.AddProjectReference("B", b); err != nil {
		t.Fatal(err)
	}
	if err := b.AddProjectReference("A", a); err != nil {
		t.Fatal(err)
	}
	graph, err := BuildUDTDependencyGraph(a)
	if err != nil {
		t.Fatal(err)
	}
	if !graph.HasCycles() {
		t.Fatal("expected cross-project UDT cycle")
	}
	foundCrossProject := false
	for _, cycle := range graph.Cycles {
		if len(cycle.Nodes) > 1 && cycle.Nodes[0].ProjectIdentity != cycle.Nodes[1].ProjectIdentity {
			foundCrossProject = true
		}
	}
	if !foundCrossProject {
		t.Fatalf("no cross-project cycle found: %#v", graph.Cycles)
	}
}

func TestBuildUDTDependencyGraphDoesNotTreatIntrinsicAsUDTEdge(t *testing.T) {
	p, _ := project.New("UDTPrimitive")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "String"}}}},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 1 || len(graph.Edges) != 0 || graph.HasCycles() {
		t.Fatalf("unexpected primitive dependency graph: %#v", graph)
	}
}

func TestUDTDependencyGraphValidateAcceptsBuiltGraph(t *testing.T) {
	p, _ := project.New("UDTValidate")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "First", Fields: []*ast.VariableDeclarator{{Name: "SecondValue", Type: &ast.TypeReference{Name: "Second"}}}},
		&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Second", Fields: []*ast.VariableDeclarator{{Name: "FirstValue", Type: &ast.TypeReference{Name: "First"}}}},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := graph.Validate(); err != nil {
		t.Fatalf("built graph failed validation: %v", err)
	}
}

func TestUDTDependencyGraphValidateRejectsDanglingEdge(t *testing.T) {
	first := UDTDependencyNode{ProjectIdentity: "project", ModuleName: "Types", TypeName: "First"}
	missing := UDTDependencyNode{ProjectIdentity: "project", ModuleName: "Types", TypeName: "Missing"}
	graph := &UDTDependencyGraph{
		Nodes: []UDTDependencyNode{first},
		Edges: []UDTDependencyEdge{{From: first, To: missing, Field: "MissingValue"}},
	}
	if err := graph.Validate(); err == nil {
		t.Fatal("expected dangling edge to be rejected")
	}
}

func TestUDTDependencyGraphValidateRejectsMalformedCycle(t *testing.T) {
	node := UDTDependencyNode{ProjectIdentity: "project", ModuleName: "Types", TypeName: "First"}
	graph := &UDTDependencyGraph{
		Nodes:  []UDTDependencyNode{node},
		Cycles: []UDTDependencyCycle{{Nodes: []UDTDependencyNode{node, node}}},
	}
	if err := graph.Validate(); err == nil {
		t.Fatal("expected malformed cycle to be rejected")
	}
}

func TestUDTDependencyGraphDynamicArrayDoesNotCreateInlineLayoutCycle(t *testing.T) {
	p, _ := project.New("UDTDynamicArray")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name:   "Node",
			Fields: []*ast.VariableDeclarator{{
				Name: "Children", Type: &ast.TypeReference{Name: "Node"}, IsArray: true,
			}},
		},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 1 || graph.Edges[0].StorageKind != UDTFieldStorageDynamicArray {
		t.Fatalf("dynamic array storage classification = %#v", graph.Edges)
	}
	if !graph.HasCycles() {
		t.Fatal("expected the general dependency graph to retain the self-reference")
	}
	if graph.HasLayoutCycles() {
		t.Fatal("dynamic array elements must not create an inline layout cycle")
	}
	if len(graph.LayoutCycles) != 0 {
		t.Fatalf("layout cycles = %#v", graph.LayoutCycles)
	}
	if diagnostics := DiagnoseUDTLayoutCycles(graph); len(diagnostics) != 0 {
		t.Fatalf("dynamic array produced layout diagnostics: %#v", diagnostics)
	}
}

func TestUDTDependencyGraphScalarFieldCreatesInlineLayoutCycle(t *testing.T) {
	p, _ := project.New("UDTInlineField")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name:   "Node",
			Fields: []*ast.VariableDeclarator{{
				Name: "Parent", Type: &ast.TypeReference{Name: "Node"},
			}},
		},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 1 || graph.Edges[0].StorageKind != UDTFieldStorageInline {
		t.Fatalf("inline storage classification = %#v", graph.Edges)
	}
	if !graph.HasLayoutCycles() {
		t.Fatal("scalar self-reference must be reported as an inline layout cycle")
	}
	if diagnostics := DiagnoseUDTLayoutCycles(graph); len(diagnostics) != 1 {
		t.Fatalf("layout diagnostics = %#v", diagnostics)
	}
}


func TestUDTDependencyGraphFixedArrayCreatesInlineLayoutCycle(t *testing.T) {
	p, _ := project.New("UDTFixedArray")
	addUDTModule(t, p, "Types",
		&ast.UserTypeDeclaration{
			Access: ast.PublicAccess,
			Name:   "Node",
			Fields: []*ast.VariableDeclarator{{
				Name: "Children",
				Type: &ast.TypeReference{Name: "Node"},
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "3"}},
				}},
			}},
		},
	)
	graph, err := BuildUDTDependencyGraph(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Edges) != 1 || graph.Edges[0].StorageKind != UDTFieldStorageFixedArray {
		t.Fatalf("fixed array storage classification = %#v", graph.Edges)
	}
	if !graph.HasLayoutCycles() {
		t.Fatal("fixed array of its containing UDT must be reported as an inline layout cycle")
	}
}


// ---- Consolidated from udt_diagnostics_test.go ----
import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestDiagnoseDeclarationTypesReportsDuplicateUDTFieldsCaseInsensitively(t *testing.T) {
	model, err := project.New("UDT")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.AddModule(&ast.Module{Name: "Types", Kind: ast.StandardModule}, "Types.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	first := &ast.VariableDeclarator{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}
	duplicate := &ast.VariableDeclarator{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "value",
		Type:     &ast.TypeReference{Name: "Double"},
	}
	declaration := &ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{first, duplicate}}
	diagnostics := DiagnoseDeclarationTypes("Types", declaration, analysis.Scopes)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM017" {
		t.Fatalf("diagnostics = %#v, want one SEM017 duplicate-field diagnostic", diagnostics)
	}
	if diagnostics[0].Span != duplicate.GetSpan() {
		t.Fatalf("duplicate diagnostic span = %#v, want %#v", diagnostics[0].Span, duplicate.GetSpan())
	}
}
