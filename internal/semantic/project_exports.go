package semantic

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

var ErrNilProjectScopes = errors.New("project scopes are nil")

// ProjectExportView contains declarations that another VBA project may import.
// It is deliberately separate from local scopes: Option Private Module changes
// cross-project visibility without changing visibility inside the owning project.
type ProjectExportView struct {
	project         *project.Project
	scopes          *ProjectScopes
	ProjectName     string
	ProjectIdentity string
	Modules         map[string]bool
	Symbols         map[string][]*Symbol
}

// BuildProjectExportView creates the externally visible symbol set for a
// loaded project. Only standard-module declarations with Public/Global
// effective access are exported; class members require an object instance.
// Modules marked Option Private Module contribute no exported symbols.
func BuildProjectExportView(model *project.Project, scopes *ProjectScopes) (*ProjectExportView, error) {
	if model == nil {
		return nil, ErrNilProject
	}
	if scopes == nil {
		return nil, ErrNilProjectScopes
	}

	view := &ProjectExportView{
		project:         model,
		scopes:          scopes,
		ProjectName:     model.Name,
		ProjectIdentity: model.Identity(),
		Modules:         make(map[string]bool),
		Symbols:         make(map[string][]*Symbol),
	}
	for _, module := range model.Modules {
		if module == nil || module.Syntax == nil || module.Kind != ast.StandardModule {
			continue
		}
		options, _ := AnalyzeModuleOptions(module.Syntax)
		if options.PrivateModule {
			continue
		}
		view.Modules[normalizeName(module.Name)] = true
		moduleScope, ok := scopes.ModuleScope(module.Name)
		if !ok || moduleScope.Kind != ModuleScope {
			continue
		}
		for _, symbol := range moduleScope.LocalSymbols() {
			if !isProjectExport(symbol) {
				continue
			}
			key := normalizeName(symbol.Name)
			view.Symbols[key] = append(view.Symbols[key], symbol)
		}
	}
	// Publicly exposed Class Modules are type exports, but their members
	// remain instance-scoped and are never flattened into the project export
	// namespace. VB_Exposed is the explicit COM/VBA project exposure switch.
	if scopes.Project != nil {
		for _, symbol := range scopes.Project.LocalSymbols() {
			if symbol == nil || symbol.Kind != ClassSymbol || !isExposedClassModule(symbol.Node) {
				continue
			}
			key := normalizeName(symbol.Name)
			view.Symbols[key] = append(view.Symbols[key], symbol)
		}
	}
	for key := range view.Symbols {
		sort.SliceStable(view.Symbols[key], func(i, j int) bool {
			left, right := view.Symbols[key][i], view.Symbols[key][j]
			if normalizeName(left.ModuleName) != normalizeName(right.ModuleName) {
				return normalizeName(left.ModuleName) < normalizeName(right.ModuleName)
			}
			return left.Name < right.Name
		})
	}
	return view, nil
}

// Lookup returns all exported declarations with the requested VBA identifier.
func (v *ProjectExportView) Lookup(name string) []*Symbol {
	if v == nil {
		return nil
	}
	return append([]*Symbol(nil), v.Symbols[normalizeName(name)]...)
}

func isExposedClassModule(node ast.Node) bool {
	module, ok := node.(*ast.Module)
	if !ok || module == nil || module.Kind != ast.ClassModule {
		return false
	}
	for _, attribute := range module.Attributes {
		if attribute == nil || !strings.EqualFold(strings.TrimSpace(attribute.Name), "VB_Exposed") {
			continue
		}
		switch value := attribute.Value.(type) {
		case *ast.IdentifierExpression:
			return strings.EqualFold(strings.TrimSpace(value.Name), "True")
		case *ast.LiteralExpression:
			return strings.EqualFold(strings.TrimSpace(value.Token.Lexeme), "True")
		default:
			return false
		}
	}
	return false
}

func isProjectExport(symbol *Symbol) bool {
	if symbol == nil {
		return false
	}
	if symbol.Kind == ClassSymbol {
		return isExposedClassModule(symbol.Node)
	}
	if symbol.Access != ast.PublicAccess && symbol.Access != ast.GlobalAccess {
		return false
	}
	switch symbol.Kind {
	case ProcedureSymbol, VariableSymbol, ConstantSymbol, EnumSymbol, ClassSymbol,
		EnumMemberSymbol, UserTypeSymbol, EventSymbol, ExternalProcedureSymbol:
		return true
	default:
		return false
	}
}

// ResolveType returns an exported Public/Global UDT from this project's
// external export surface. It intentionally does not resolve Private types.
func (v *ProjectExportView) ResolveType(name string) (ResolvedType, error) {
	if v == nil {
		return ResolvedType{}, ErrNilProjectScopes
	}
	var matches []*Symbol
	for _, symbol := range v.Lookup(name) {
		if symbol != nil && symbol.Kind == UserTypeSymbol {
			matches = append(matches, symbol)
		}
	}
	if len(matches) == 0 {
		return ResolvedType{}, fmt.Errorf("%w: %s", ErrUnknownReferencedMember, name)
	}
	return resolvedDeclaredType(name, matches)
}
