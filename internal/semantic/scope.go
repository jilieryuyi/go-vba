// Package semantic contains VBA declaration and scope analysis primitives.
package semantic

import (
	"errors"
	"sort"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

var (
	ErrNilSymbol       = errors.New("symbol is nil")
	ErrEmptySymbolName = errors.New("symbol name is empty")
	ErrDuplicateSymbol = errors.New("symbol already declared in scope")
	ErrAmbiguousName   = errors.New("name is ambiguous across modules")
)

// ScopeKind identifies the semantic environment represented by a scope.
type ScopeKind uint8

const (
	ProjectScope ScopeKind = iota
	ModuleScope
	ClassScope
	ProcedureScope
	BlockScope
	TypeScope
	BuiltinScope
)

// SymbolKind classifies declarations independently of their AST node type.
type SymbolKind uint8

const (
	ModuleSymbol SymbolKind = iota
	ClassSymbol
	ProcedureSymbol
	VariableSymbol
	ConstantSymbol
	ParameterSymbol
	EnumSymbol
	EnumMemberSymbol
	UserTypeSymbol
	EventSymbol
	ExternalProcedureSymbol
	BuiltinSymbol
	ProjectReferenceSymbol
	ExternalTypeSymbol
	ExternalMemberSymbol
)

// Symbol is a named declaration visible to semantic analysis.
type Symbol struct {
	Name             string
	Kind             SymbolKind
	Node             ast.Node
	IsStatic         bool
	Access           ast.AccessModifier
	ModuleName       string
	ContainerName    string
	ProjectIdentity  string
	DeclarationScope *Scope
	DeclaredType     *ResolvedType
	ReturnType       *ResolvedType
	ExternalLibrary  *typelib.Library
	ExternalType      *typelib.Type
	ExternalMember    *typelib.Member
}

// Scope stores declarations local to one lexical environment.
type Scope struct {
	Name    string
	Kind    ScopeKind
	Parent  *Scope
	symbols map[string][]*Symbol
}

// NewScope creates an empty scope. Parent may be nil for a root scope.
func NewScope(name string, kind ScopeKind, parent *Scope) *Scope {
	return &Scope{
		Name:    name,
		Kind:    kind,
		Parent:  parent,
		symbols: make(map[string][]*Symbol),
	}
}

// Child creates a nested scope whose unresolved names fall back to this scope.
func (s *Scope) Child(name string, kind ScopeKind) *Scope {
	return NewScope(name, kind, s)
}

// Declare adds a symbol to this scope. It rejects duplicate declarations,
// except distinct Property Get/Let/Set accessors that form one property group.
func (s *Scope) Declare(symbol *Symbol) error {
	if symbol == nil {
		return ErrNilSymbol
	}
	name := strings.TrimSpace(symbol.Name)
	if name == "" {
		return ErrEmptySymbolName
	}
	key := normalizeName(name)
	existing := s.symbols[key]
	if len(existing) > 0 && !canSharePropertyName(existing, symbol) {
		return ErrDuplicateSymbol
	}
	symbol.Name = name
	s.symbols[key] = append(existing, symbol)
	return nil
}

// DeclareGrouped adds a symbol without rejecting a same-named declaration in
// this scope. Merged visibility layers such as project-wide module exports use
// this so duplicate names become precedence/ambiguity decisions at lookup time
// instead of a scope construction error.
func (s *Scope) DeclareGrouped(symbol *Symbol) error {
	if symbol == nil {
		return ErrNilSymbol
	}
	name := strings.TrimSpace(symbol.Name)
	if name == "" {
		return ErrEmptySymbolName
	}
	key := normalizeName(name)
	symbol.Name = name
	s.symbols[key] = append(s.symbols[key], symbol)
	return nil
}

// LookupLocal returns the first declaration in this scope only.
func (s *Scope) LookupLocal(name string) (*Symbol, bool) {
	entries := s.symbols[normalizeName(name)]
	if len(entries) == 0 {
		return nil, false
	}
	return entries[0], true
}

// LookupLocalAll returns every declaration with the name in this scope.
func (s *Scope) LookupLocalAll(name string) []*Symbol {
	return append([]*Symbol(nil), s.symbols[normalizeName(name)]...)
}

// Lookup resolves the nearest visible declaration, walking parent scopes.
func (s *Scope) Lookup(name string) (*Symbol, bool) {
	for scope := s; scope != nil; scope = scope.Parent {
		if symbol, ok := scope.LookupLocal(name); ok {
			return symbol, true
		}
	}
	return nil, false
}

// LookupAll returns the nearest visible declaration group. A local declaration
// shadows the entire parent group with the same name.
func (s *Scope) LookupAll(name string) []*Symbol {
	for scope := s; scope != nil; scope = scope.Parent {
		if entries := scope.symbols[normalizeName(name)]; len(entries) > 0 {
			return append([]*Symbol(nil), entries...)
		}
	}
	return nil
}

// LocalSymbols returns a deterministic snapshot of declarations in this scope.
func (s *Scope) LocalSymbols() []*Symbol {
	keys := make([]string, 0, len(s.symbols))
	for key := range s.symbols {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var symbols []*Symbol
	for _, key := range keys {
		symbols = append(symbols, s.symbols[key]...)
	}
	return symbols
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func canSharePropertyName(existing []*Symbol, candidate *Symbol) bool {
	if candidate == nil || len(existing) == 0 {
		return false
	}
	candidateProcedure, candidateIsProcedure := candidate.Node.(*ast.ProcedureDeclaration)
	candidateIsProperty := candidate.Kind == ProcedureSymbol && candidateIsProcedure &&
		candidateProcedure != nil && isPropertyAccessor(candidateProcedure.Kind)
	propertyKinds := make(map[ast.ProcedureKind]bool)
	nonPropertyCount := 0
	for _, symbol := range existing {
		if symbol == nil {
			return false
		}
		procedure, isProcedure := symbol.Node.(*ast.ProcedureDeclaration)
		isProperty := symbol.Kind == ProcedureSymbol && isProcedure &&
			procedure != nil && isPropertyAccessor(procedure.Kind)
		if !isProperty {
			nonPropertyCount++
			continue
		}
		if propertyKinds[procedure.Kind] {
			return false
		}
		propertyKinds[procedure.Kind] = true
	}
	if candidateIsProperty {
		if propertyKinds[candidateProcedure.Kind] {
			return false
		}
		return nonPropertyCount <= 1
	}
	// Permit one non-property declaration to coexist temporarily with
	// accessors so semantic analysis can report a source diagnostic instead
	// of aborting project-scope construction with ErrDuplicateSymbol.
	return nonPropertyCount == 0 && len(propertyKinds) > 0
}

func isPropertyAccessor(kind ast.ProcedureKind) bool {
	return kind == ast.PropertyGetProcedure ||
		kind == ast.PropertyLetProcedure ||
		kind == ast.PropertySetProcedure
}
