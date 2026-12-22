// Package project organizes parsed VBA modules into project-level containers.
// It deliberately does not perform semantic name resolution or runtime execution.
package project

import (
	"errors"
	"strings"
	"unicode"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

var (
	ErrEmptyProjectName   = errors.New("project name is empty")
	ErrInvalidProjectName = errors.New("project name must be a valid VBA identifier")
	ErrNilModule          = errors.New("module syntax is nil")
	ErrEmptyModuleName    = errors.New("module name is empty")
	ErrModuleNameTooLong  = errors.New("module name exceeds the 31-character limit")
	ErrDuplicateModule    = errors.New("module name already exists in project")
	ErrEmptyReferenceName = errors.New("reference name is empty")
	ErrDuplicateReference = errors.New("reference name already exists in project")
	ErrModuleNameConflictsProject = errors.New("module name conflicts with project or referenced project name")
	ErrNilReferenceTarget = errors.New("project reference target is nil")
)

// ProjectKind identifies the MS-VBAL project category. Unspecified preserves
// compatibility for callers whose host has not classified the project.
type ProjectKind uint8

const (
	ProjectKindUnspecified ProjectKind = iota
	SourceProject
	HostProject
	LibraryProject
)

// Project is the compilation unit containing VBA modules and project references.
type Project struct {
	Kind          ProjectKind
	Name          string
	GUID          string
	Modules       []*Module
	References    []Reference
	TypeLibraries []*typelib.Library
	VBP           *VBPManifest
}

// Module is a project-owned view over a parsed AST module.
type Module struct {
	Name       string
	Kind       ast.ModuleKind
	SourcePath string
	Syntax     *ast.Module
	Procedures []*Procedure
	Class      *Class
}

// Procedure indexes a procedure declaration without copying its syntax tree.
type Procedure struct {
	Name        string
	Kind        ast.ProcedureKind
	Declaration *ast.ProcedureDeclaration
	Module      *Module
}

// Class is a view of a class-like module. Standard modules do not produce one.
// ClassModuleAttributes contains the effective MS-VBAL §4.2 class-module
// Boolean attributes. Omitted attributes have the specified False defaults.
type ClassModuleAttributes struct {
	Creatable       bool
	Customizable    bool
	Exposed         bool
	GlobalNameSpace bool
	PredeclaredID   bool
}

// ClassAccessibility describes whether a class name is visible outside its project.
type ClassAccessibility uint8

const (
	ClassAccessibilityPrivate ClassAccessibility = iota
	ClassAccessibilityPublic
)

// ClassInstancingMode is the standard MS-VBAL §5.2.4.1.1 instancing mode.
// Implementations may define additional modes for library projects.
type ClassInstancingMode uint8

const (
	ClassInstancingPrivate ClassInstancingMode = iota
	ClassInstancingPublicNotCreatable
	ClassInstancingPublicCreatable
	ClassInstancingImplementationDefined
)

// ClassSemantics is the effective, derived meaning of class-module attributes.
type ClassSemantics struct {
	Accessibility       ClassAccessibility
	Instancing          ClassInstancingMode
	CanCreateExternally bool
	HasDefaultInstance  bool
	DefaultInstanceName string
	IsGlobalClassModule bool
}

// Semantics derives the standard class characteristics from the effective
// module attributes. Unlisted Exposed/Creatable combinations are left
// implementation-defined rather than rejected, as library implementations may
// define additional instancing modes.
func (c *Class) Semantics() ClassSemantics {
	if c == nil {
		return ClassSemantics{}
	}
	s := ClassSemantics{
		Accessibility: ClassAccessibilityPrivate,
		Instancing: ClassInstancingPrivate,
		HasDefaultInstance: c.Attributes.PredeclaredID || c.Attributes.GlobalNameSpace,
		IsGlobalClassModule: c.Attributes.GlobalNameSpace,
	}
	if c.Attributes.PredeclaredID {
		s.DefaultInstanceName = c.Name
	}
	if c.Attributes.Exposed {
		s.Accessibility = ClassAccessibilityPublic
		if c.Attributes.Creatable {
			s.Instancing = ClassInstancingPublicCreatable
			s.CanCreateExternally = true
		} else {
			s.Instancing = ClassInstancingPublicNotCreatable
		}
	} else if c.Attributes.Creatable {
		s.Instancing = ClassInstancingImplementationDefined
	}
	return s
}

type Class struct {
	Name       string
	Kind       ast.ModuleKind
	Module     *Module
	Procedures []*Procedure
	Attributes ClassModuleAttributes
}

// Reference describes an external VBA project or type-library reference.
type Reference struct {
	Name      string
	Path      string
	GUID      string
	Version   string
	LCID      string
	Raw       string
	Kind      string
	IsBuiltIn bool
	Target    *Project
}

// New creates an empty project with a stable name that conforms to the
// identifier form required by MS-VBAL §4.1. The specification's SHOULD NOT
// guidance for "VBA" and reserved identifiers is advisory, not a MUST-level
// rejection, and is therefore not enforced here.
func New(name string) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrEmptyProjectName
	}
	if !isValidProjectIdentifier(name) {
		return nil, ErrInvalidProjectName
	}
	return &Project{Name: name}, nil
}

// isValidProjectIdentifier accepts the identifier character forms supported
// by this implementation: a Unicode letter followed by letters, digits, or
// underscores. It deliberately does not apply the separate SHOULD NOT
// recommendations for reserved identifiers or the name "VBA".
func isValidProjectIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if !unicode.IsLetter(r) {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

// Identity returns the stable identity used to distinguish this loaded
// project from other projects when constructing runtime type identities.
// A project GUID is preferred. Name is a deterministic fallback for projects
// whose loader has no GUID; loaders must supply GUID when same-named projects
// can coexist in one runtime.
func (p *Project) Identity() string {
	if p == nil {
		return ""
	}
	if guid := strings.ToLower(strings.TrimSpace(p.GUID)); guid != "" {
		return "guid:" + guid
	}
	return "name:" + strings.ToLower(strings.TrimSpace(p.Name))
}

// AddModule adds parsed module syntax and indexes its procedure declarations.
func (p *Project) AddModule(syntax *ast.Module, sourcePath string) (*Module, error) {
	if syntax == nil {
		return nil, ErrNilModule
	}
	name := strings.TrimSpace(syntax.Name)
	if name == "" {
		return nil, ErrEmptyModuleName
	}
	if len([]rune(name)) > 31 {
		return nil, ErrModuleNameTooLong
	}
	if _, exists := p.FindModule(name); exists {
		return nil, ErrDuplicateModule
	}
	if strings.EqualFold(name, p.Name) {
		return nil, ErrModuleNameConflictsProject
	}
	for _, reference := range p.References {
		if strings.EqualFold(name, reference.Name) ||
			(reference.Target != nil && strings.EqualFold(name, reference.Target.Name)) {
			return nil, ErrModuleNameConflictsProject
		}
	}

	module := &Module{
		Name:       name,
		Kind:       syntax.Kind,
		SourcePath: sourcePath,
		Syntax:     syntax,
	}
	for _, declaration := range syntax.Declarations {
		procedure, ok := declaration.(*ast.ProcedureDeclaration)
		if !ok || procedure == nil {
			continue
		}
		module.Procedures = append(module.Procedures, &Procedure{
			Name:        procedure.Name,
			Kind:        procedure.Kind,
			Declaration: procedure,
			Module:      module,
		})
	}
	if syntax.Kind != ast.StandardModule {
		module.Class = &Class{
			Name:       name,
			Kind:       syntax.Kind,
			Module:     module,
			Procedures: module.Procedures,
			Attributes: classModuleAttributes(syntax),
		}
	}
	p.Modules = append(p.Modules, module)
	return module, nil
}

// AddProjectReference registers a reference to another loaded VBA project.
// The reference name is the importing project's alias; it need not match the
// referenced project's display name. Cyclic references are retained as graph
// edges and are handled by the semantic analysis layer.
func (p *Project) AddProjectReference(name string, target *Project) error {
	if target == nil {
		return ErrNilReferenceTarget
	}
	return p.AddReference(Reference{Name: name, Target: target})
}

// FindReference resolves a reference alias using VBA's case-insensitive name rule.
func (p *Project) FindReference(name string) (*Reference, bool) {
	for i := range p.References {
		if strings.EqualFold(p.References[i].Name, name) {
			return &p.References[i], true
		}
	}
	return nil, false
}

// FindModule resolves a module name using VBA's case-insensitive identifier rule.
func (p *Project) FindModule(name string) (*Module, bool) {
	for _, module := range p.Modules {
		if module != nil && strings.EqualFold(module.Name, name) {
			return module, true
		}
	}
	return nil, false
}

// FindProcedures returns all declarations with the requested name. Multiple
// entries are retained because Property Get/Let/Set accessors share a name.
func (m *Module) FindProcedures(name string) []*Procedure {
	var matches []*Procedure
	for _, procedure := range m.Procedures {
		if procedure != nil && strings.EqualFold(procedure.Name, name) {
			matches = append(matches, procedure)
		}
	}
	return matches
}

// AddReference adds an external project/type-library reference by its declared name.
func (p *Project) AddReference(reference Reference) error {
	reference.Name = strings.TrimSpace(reference.Name)
	if reference.Name == "" {
		return ErrEmptyReferenceName
	}
	for _, module := range p.Modules {
		if module != nil && (strings.EqualFold(module.Name, reference.Name) ||
			(reference.Target != nil && strings.EqualFold(module.Name, reference.Target.Name))) {
			return ErrModuleNameConflictsProject
		}
	}
	for _, existing := range p.References {
		if strings.EqualFold(existing.Name, reference.Name) {
			return ErrDuplicateReference
		}
		// A loaded project is a single reference target within an importing
		// project. Allowing multiple aliases for the same target makes name
		// resolution ambiguous even when the aliases themselves are unique.
		if existing.Target != nil && reference.Target != nil &&
			(existing.Target == reference.Target || existing.Target.Identity() == reference.Target.Identity()) {
			return ErrDuplicateReference
		}
	}
	p.References = append(p.References, reference)
	return nil
}
