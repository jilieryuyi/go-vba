package semantic

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// BindingKind identifies how an AST node was resolved.
type BindingKind uint8

const (
	LexicalBinding BindingKind = iota + 1
	QualifiedMemberBinding
)

// SymbolBinding is the immutable result of resolving one source node.
// Symbol retains its declaring project/module identity; consumers must not
// replace that identity with the identity of the project performing analysis.
type SymbolBinding struct {
	Node   ast.Node
	Name   string
	Kind   BindingKind
	Symbol *Symbol
}

// BindingTable stores semantic bindings by AST node identity. AST nodes are
// pointer-backed, so the same parsed tree can be queried without source-text
// re-resolution. The table belongs to one ProjectAnalysis snapshot.
type TypeBinding struct {
	Reference *ast.TypeReference
	Resolved  ResolvedType
}

// BindingTable stores semantic bindings by AST node identity. AST nodes are
// pointer-backed, so the same parsed tree can be queried without source-text
// re-resolution. The table belongs to one ProjectAnalysis snapshot.
type BindingTable struct {
	entries     map[ast.Node]SymbolBinding
	typeEntries map[*ast.TypeReference]TypeBinding
}

func NewBindingTable() *BindingTable {
	return &BindingTable{
		entries: make(map[ast.Node]SymbolBinding),
		typeEntries: make(map[*ast.TypeReference]TypeBinding),
	}
}

// BindType records the canonical semantic result for a qualified type
// reference. A reference cannot be rebound to a different declaration.
func (t *BindingTable) BindType(reference *ast.TypeReference, resolved ResolvedType) error {
	if t == nil || reference == nil {
		return fmt.Errorf("cannot bind a nil table or type reference")
	}
	if err := resolved.Validate(); err != nil {
		return err
	}
	if t.typeEntries == nil {
		t.typeEntries = make(map[*ast.TypeReference]TypeBinding)
	}
	if existing, ok := t.typeEntries[reference]; ok {
		if existing.Resolved.IdentityKey() != resolved.IdentityKey() {
			return fmt.Errorf("type reference already bound to a different declaration: %s", reference.Name)
		}
		return nil
	}
	t.typeEntries[reference] = TypeBinding{Reference: reference, Resolved: resolved}
	return nil
}

// LookupType returns the canonical type bound to the exact AST reference.
func (t *BindingTable) LookupType(reference *ast.TypeReference) (TypeBinding, bool) {
	if t == nil || reference == nil {
		return TypeBinding{}, false
	}
	binding, ok := t.typeEntries[reference]
	return binding, ok
}

// Bind records a resolved symbol. Rebinding a node to a different symbol is
// rejected because it usually indicates inconsistent semantic passes.
func (t *BindingTable) Bind(node ast.Node, name string, kind BindingKind, symbol *Symbol) error {
	if t == nil || node == nil || symbol == nil {
		return fmt.Errorf("cannot bind a nil table, node, or symbol")
	}
	if kind != LexicalBinding && kind != QualifiedMemberBinding {
		return fmt.Errorf("unsupported binding kind %d", kind)
	}
	if existing, ok := t.entries[node]; ok {
		if existing.Symbol != symbol {
			return fmt.Errorf("AST node already bound to a different symbol: %s", existing.Name)
		}
		return nil
	}
	t.entries[node] = SymbolBinding{Node: node, Name: name, Kind: kind, Symbol: symbol}
	return nil
}

// Lookup returns the binding attached to the exact AST node.
func (t *BindingTable) Lookup(node ast.Node) (SymbolBinding, bool) {
	if t == nil || node == nil {
		return SymbolBinding{}, false
	}
	binding, ok := t.entries[node]
	return binding, ok
}

// Len returns the number of AST nodes with resolved symbols.
func (t *BindingTable) Len() int {
	if t == nil {
		return 0
	}
	return len(t.entries)
}

func (t *BindingTable) bindIdentifiers(bindings []IdentifierBinding) error {
	for _, binding := range bindings {
		if binding.Symbol == nil {
			continue
		}
		if err := t.Bind(binding.Node, binding.Name, LexicalBinding, binding.Symbol); err != nil {
			return err
		}
	}
	return nil
}

// BindQualifiedTypeReferences resolves explicitly project-qualified
// declaration types once during semantic analysis and stores their canonical
// identity for the interpreter to consume later.
func BindQualifiedTypeReferences(declarations []ast.Declaration, resolver *ProjectReferenceResolver, table *BindingTable) error {
	if resolver == nil || table == nil {
		return nil
	}
	var references []*ast.TypeReference
	add := func(reference *ast.TypeReference) {
		if reference != nil && len(reference.ProjectAliases) > 0 {
			references = append(references, reference)
		}
	}
	for _, declaration := range declarations {
		switch node := declaration.(type) {
		case *ast.VariableDeclaration:
			for _, item := range node.Variables { if item != nil { add(item.Type) } }
		case *ast.ConstantDeclaration:
			add(node.Type)
		case *ast.ProcedureDeclaration:
			add(node.ReturnType)
			for _, item := range node.Parameters { if item != nil { add(item.Type) } }
		case *ast.UserTypeDeclaration:
			for _, item := range node.Fields { if item != nil { add(item.Type) } }
		case *ast.EventDeclaration:
			for _, item := range node.Parameters { if item != nil { add(item.Type) } }
		case *ast.ExternalDeclaration:
			for _, item := range node.Parameters { if item != nil { add(item.Type) } }
		}
	}
	for _, reference := range references {
		resolved, err := resolver.ResolveQualifiedTypeReference(reference)
		if err != nil {
			// Invalid or unavailable references are diagnosed by the normal
			// declaration-type diagnostic pass. Binding must not turn a
			// recoverable source diagnostic into an analysis construction error.
			continue
		}
		if err := table.BindType(reference, resolved); err != nil {
			return err
		}
	}
	return nil
}

// BindQualifiedLocalTypeReferences walks procedure statements and binds
// project-qualified types on local Dim/Static declarations as part of the
// same semantic snapshot used for module-level declarations.
func BindQualifiedLocalTypeReferences(statements []ast.Statement, resolver *ProjectReferenceResolver, table *BindingTable) error {
	var visit func([]ast.Statement) error
	visit = func(items []ast.Statement) error {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.LocalDeclarationStatement:
				if node != nil && node.Declaration != nil {
					if err := BindQualifiedTypeReferences([]ast.Declaration{node.Declaration}, resolver, table); err != nil { return err }
				}
			case *ast.BlockStatement:
				if node != nil { if err := visit(node.Statements); err != nil { return err } }
			case *ast.IfStatement:
				if node != nil {
					for _, branch := range node.Branches { if branch != nil { if err := visit(branch.Body); err != nil { return err } } }
					if err := visit(node.ElseBody); err != nil { return err }
				}
			case *ast.SelectStatement:
				if node != nil { for _, clause := range node.Cases { if clause != nil { if err := visit(clause.Body); err != nil { return err } } } }
			case *ast.ForStatement:
				if node != nil { if err := visit(node.Body); err != nil { return err } }
			case *ast.ForEachStatement:
				if node != nil { if err := visit(node.Body); err != nil { return err } }
			case *ast.DoStatement:
				if node != nil { if err := visit(node.Body); err != nil { return err } }
			case *ast.WhileStatement:
				if node != nil { if err := visit(node.Body); err != nil { return err } }
			case *ast.WithStatement:
				if node != nil { if err := visit(node.Body); err != nil { return err } }
			}
		}
		return nil
	}
	return visit(statements)
}

// BindProjectReferenceDeclarations records declaration-name/type-expression
// bindings and qualified project members used in declaration initializers,
// parameter defaults, enum values, and array bounds.
func BindProjectReferenceDeclarations(declarations []ast.Declaration, scope *Scope, resolver *ProjectReferenceResolver, table *BindingTable) error {
	for _, declaration := range declarations {
		if declaration == nil {
			continue
		}
		if err := table.bindIdentifiers(resolveDeclarationExpressions(declaration, scope)); err != nil {
			return err
		}
		var expressions []ast.Expression
		addBounds := func(bounds []*ast.ArrayBound) {
			for _, bound := range bounds {
				if bound != nil {
					expressions = append(expressions, bound.Lower, bound.Upper)
				}
			}
		}
		switch node := declaration.(type) {
		case *ast.VariableDeclaration:
			for _, variable := range node.Variables {
				if variable != nil {
					addBounds(variable.Dimensions)
				}
			}
		case *ast.ConstantDeclaration:
			expressions = append(expressions, node.Value)
		case *ast.ProcedureDeclaration:
			for _, parameter := range node.Parameters {
				if parameter != nil {
					expressions = append(expressions, parameter.Default)
					addBounds(parameter.Dimensions)
				}
			}
		case *ast.EnumDeclaration:
			for _, member := range node.Members {
				if member != nil {
					expressions = append(expressions, member.Value)
				}
			}
		case *ast.UserTypeDeclaration:
			for _, field := range node.Fields {
				if field != nil {
					addBounds(field.Dimensions)
				}
			}
		case *ast.EventDeclaration:
			for _, parameter := range node.Parameters {
				if parameter != nil {
					expressions = append(expressions, parameter.Default)
					addBounds(parameter.Dimensions)
				}
			}
		case *ast.ExternalDeclaration:
			for _, parameter := range node.Parameters {
				if parameter != nil {
					expressions = append(expressions, parameter.Default)
					addBounds(parameter.Dimensions)
				}
			}
		}
		statements := make([]ast.Statement, 0, len(expressions))
		for _, expression := range expressions {
			if expression != nil {
				statements = append(statements, &ast.ExpressionStatement{Expression: expression})
			}
		}
		if err := BindProjectReferenceStatements(statements, scope, resolver, table); err != nil {
			return err
		}
	}
	return nil
}

// BindProjectReferenceStatements attaches resolved qualified project members
// to their outermost MemberExpression node. It deliberately does not bind
// arbitrary object members: those require receiver type information and are
// handled by the object/type binding pass.
func BindProjectReferenceStatements(statements []ast.Statement, scope *Scope, resolver *ProjectReferenceResolver, table *BindingTable) error {
	if resolver == nil || table == nil {
		return nil
	}
	var visitExpression func(ast.Expression) error
	visitExpression = func(expression ast.Expression) error {
		if expression == nil {
			return nil
		}
		if member, ok := expression.(*ast.MemberExpression); ok {
			if alias, parts, qualified := projectReferenceMemberPath(member); qualified && len(parts) >= 2 {
				var aliasSymbol *Symbol
				if scope != nil {
					aliasSymbol, _ = scope.Lookup(alias)
				}
				if aliasSymbol != nil && aliasSymbol.Kind == ProjectReferenceSymbol {
					symbol, err := resolver.ResolveQualifiedMemberPath(
						append([]string{alias}, parts[:len(parts)-2]...),
						parts[len(parts)-2], parts[len(parts)-1],
					)
					if err == nil {
						if err := table.Bind(member, fmt.Sprintf("%s.%s", alias, joinMemberPath(parts)), QualifiedMemberBinding, symbol); err != nil {
							return err
						}
					}
					// A qualified reference is one semantic unit. Do not bind
					// its nested member fragments as independent object accesses.
					return nil
				}
			}
		}
		switch node := expression.(type) {
		case *ast.NewExpression:
			parts := strings.Split(node.TypeName, ".")
			if len(parts) >= 2 {
				aliases := parts[:len(parts)-1]
				className := parts[len(parts)-1]
				var aliasSymbol *Symbol
				if scope != nil {
					aliasSymbol, _ = scope.Lookup(aliases[0])
				}
				if aliasSymbol != nil && aliasSymbol.Kind == ProjectReferenceSymbol {
					symbol, err := resolver.ResolveQualifiedMemberPath(aliases, className, className)
					if err == nil {
						if err := table.Bind(node, node.TypeName, QualifiedMemberBinding, symbol); err != nil {
							return err
						}
					}
				}
			}
		case *ast.UnaryExpression:
			return visitExpression(node.Operand)
		case *ast.BinaryExpression:
			if err := visitExpression(node.Left); err != nil {
				return err
			}
			return visitExpression(node.Right)
		case *ast.MemberExpression:
			return visitExpression(node.Receiver)
		case *ast.CallExpression:
			if err := visitExpression(node.Callee); err != nil {
				return err
			}
			for _, argument := range node.Arguments {
				if argument != nil {
					if err := visitExpression(argument.Value); err != nil {
						return err
					}
				}
			}
		case *ast.IndexExpression:
			if err := visitExpression(node.Target); err != nil {
				return err
			}
			for _, index := range node.Indices {
				if err := visitExpression(index); err != nil {
					return err
				}
			}
		case *ast.ParenthesizedExpression:
			return visitExpression(node.Inner)
		case *ast.CaseTestExpression:
			if err := visitExpression(node.Value); err != nil {
				return err
			}
			return visitExpression(node.Upper)
		}
		return nil
	}

	var visitStatements func([]ast.Statement) error
	visitStatements = func(items []ast.Statement) error {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.AssignmentStatement:
				if err := visitExpression(node.Target); err != nil {
					return err
				}
				if err := visitExpression(node.Value); err != nil {
					return err
				}
			case *ast.ExpressionStatement:
				if err := visitExpression(node.Expression); err != nil {
					return err
				}
			case *ast.IfStatement:
				for _, branch := range node.Branches {
					if branch != nil {
						if err := visitExpression(branch.Condition); err != nil {
							return err
						}
						if err := visitStatements(branch.Body); err != nil {
							return err
						}
					}
				}
				if err := visitStatements(node.ElseBody); err != nil {
					return err
				}
			case *ast.ForStatement:
				for _, expression := range []ast.Expression{node.From, node.To, node.Step} {
					if err := visitExpression(expression); err != nil {
						return err
					}
				}
				if err := visitStatements(node.Body); err != nil {
					return err
				}
			case *ast.ForEachStatement:
				if err := visitExpression(node.Collection); err != nil {
					return err
				}
				if err := visitStatements(node.Body); err != nil {
					return err
				}
			case *ast.DoStatement:
				if err := visitExpression(node.PreCondition); err != nil {
					return err
				}
				if err := visitExpression(node.PostCondition); err != nil {
					return err
				}
				if err := visitStatements(node.Body); err != nil {
					return err
				}
			case *ast.WhileStatement:
				if err := visitExpression(node.Condition); err != nil {
					return err
				}
				if err := visitStatements(node.Body); err != nil {
					return err
				}
			case *ast.SelectStatement:
				if err := visitExpression(node.Expression); err != nil {
					return err
				}
				for _, clause := range node.Cases {
					if clause != nil {
						for _, test := range clause.Tests {
							if err := visitExpression(test); err != nil {
								return err
							}
						}
						if err := visitStatements(clause.Body); err != nil {
							return err
						}
					}
				}
			case *ast.WithStatement:
				if err := visitExpression(node.Receiver); err != nil {
					return err
				}
				if err := visitStatements(node.Body); err != nil {
					return err
				}
			case *ast.RaiseEventStatement:
				for _, argument := range node.Arguments {
					if argument != nil {
						if err := visitExpression(argument.Value); err != nil {
							return err
						}
					}
				}
			case *ast.ReDimStatement:
				for _, target := range node.Targets {
					if target != nil {
						for _, bound := range target.Dimensions {
							if bound != nil {
								if err := visitExpression(bound.Lower); err != nil {
									return err
								}
								if err := visitExpression(bound.Upper); err != nil {
									return err
								}
							}
						}
					}
				}
			case *ast.BlockStatement:
				if err := visitStatements(node.Statements); err != nil {
					return err
				}
			case *ast.LocalDeclarationStatement:
				if node.Declaration != nil {
					if err := BindProjectReferenceDeclarations([]ast.Declaration{node.Declaration}, scope, resolver, table); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	return visitStatements(statements)
}

func joinMemberPath(parts []string) string {
	result := ""
	for index, part := range parts {
		if index > 0 {
			result += "."
		}
		result += part
	}
	return result
}
