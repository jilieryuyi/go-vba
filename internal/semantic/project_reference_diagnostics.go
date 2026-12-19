package semantic

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
)

// DiagnoseProjectReferenceBindings reports ambiguous unqualified identifiers
// found while resolving declaration expressions (constant values, enum values,
// parameter defaults, array bounds, and similar declaration operands).
func DiagnoseProjectReferenceBindings(bindings []IdentifierBinding, resolver *ProjectReferenceResolver) []source.Diagnostic {
	if resolver == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	for _, binding := range bindings {
		node, ok := binding.Node.(*ast.IdentifierExpression)
		if !ok || node == nil {
			continue
		}
		if _, err := resolver.ResolveUnqualified(node.Name); errors.Is(err, ErrAmbiguousReferencedName) {
			diagnostics = append(diagnostics, source.Diagnostic{
				Code: "SEM013", Severity: source.SeverityError,
				Message: fmt.Sprintf("unqualified project reference name %q is ambiguous: %v", node.Name, err),
				Span: node.GetSpan(),
			})
		}
	}
	return diagnostics
}

// DiagnoseProjectReferenceStatements validates qualified project-reference
// expressions in a statement tree. Ordinary object member access is left to
// the object type resolver and Host Adapter.
func DiagnoseProjectReferenceStatements(statements []ast.Statement, scope *Scope, resolver *ProjectReferenceResolver) []source.Diagnostic {
	if resolver == nil {
		return nil
	}
	var diagnostics []source.Diagnostic
	var addExpression func(ast.Expression)
	var visitExpression func(ast.Expression)
	visitExpression = func(expression ast.Expression) {
		if expression == nil {
			return
		}
		if member, ok := expression.(*ast.MemberExpression); ok {
			if alias, parts, ok := projectReferenceMemberPath(member); ok && len(parts) >= 2 {
				var symbol *Symbol
				var found bool
				if scope != nil {
					symbol, found = scope.Lookup(alias)
				}
				if found && symbol.Kind == ProjectReferenceSymbol {
					_, err := resolver.ResolveQualifiedMemberPath(append([]string{alias}, parts[:len(parts)-2]...), parts[len(parts)-2], parts[len(parts)-1])
					if err != nil {
						diagnostics = append(diagnostics, projectReferenceDiagnostic(member, alias, parts, err))
					}
					return
				}
			}
		}
		switch node := expression.(type) {
		case *ast.IdentifierExpression:
			// A name that is only reachable through the project's merged
			// sibling-module layer can still be ambiguous across referenced
			// projects. The scope chain keeps the nearest group, so ambiguity
			// has to be re-derived from the reference graph instead of from
			// the presence of any symbol.
			if _, err := resolver.ResolveUnqualified(node.Name); errors.Is(err, ErrAmbiguousReferencedName) {
				diagnostics = append(diagnostics, source.Diagnostic{
					Code:     "SEM013",
					Severity: source.SeverityError,
					Message:  fmt.Sprintf("unqualified project reference name %q is ambiguous: %v", node.Name, err),
					Span:     node.GetSpan(),
				})
			}
		case *ast.UnaryExpression:
			visitExpression(node.Operand)
		case *ast.BinaryExpression:
			visitExpression(node.Left)
			visitExpression(node.Right)
		case *ast.MemberExpression:
			visitExpression(node.Receiver)
		case *ast.CallExpression:
			visitExpression(node.Callee)
			for _, argument := range node.Arguments {
				if argument != nil {
					visitExpression(argument.Value)
				}
			}
		case *ast.IndexExpression:
			visitExpression(node.Target)
			for _, index := range node.Indices {
				visitExpression(index)
			}
		case *ast.ParenthesizedExpression:
			visitExpression(node.Inner)
		case *ast.CaseTestExpression:
			visitExpression(node.Value)
			visitExpression(node.Upper)
		}
	}
	addExpression = visitExpression

	var visitStatements func([]ast.Statement)
	visitStatements = func(items []ast.Statement) {
		for _, statement := range items {
			switch node := statement.(type) {
			case *ast.AssignmentStatement:
				addExpression(node.Target)
				addExpression(node.Value)
			case *ast.ExpressionStatement:
				addExpression(node.Expression)
			case *ast.IfStatement:
				for _, branch := range node.Branches {
					if branch != nil {
						addExpression(branch.Condition)
						visitStatements(branch.Body)
					}
				}
				visitStatements(node.ElseBody)
			case *ast.ForStatement:
				addExpression(node.From)
				addExpression(node.To)
				addExpression(node.Step)
				visitStatements(node.Body)
			case *ast.ForEachStatement:
				addExpression(node.Collection)
				visitStatements(node.Body)
			case *ast.DoStatement:
				addExpression(node.PreCondition)
				addExpression(node.PostCondition)
				visitStatements(node.Body)
			case *ast.WhileStatement:
				addExpression(node.Condition)
				visitStatements(node.Body)
			case *ast.SelectStatement:
				addExpression(node.Expression)
				for _, clause := range node.Cases {
					if clause != nil {
						for _, test := range clause.Tests {
							addExpression(test)
						}
						visitStatements(clause.Body)
					}
				}
			case *ast.WithStatement:
				addExpression(node.Receiver)
				visitStatements(node.Body)
			case *ast.RaiseEventStatement:
				for _, argument := range node.Arguments {
					if argument != nil {
						addExpression(argument.Value)
					}
				}
			case *ast.ReDimStatement:
				for _, target := range node.Targets {
					if target == nil {
						continue
					}
					for _, bound := range target.Dimensions {
						if bound != nil {
							addExpression(bound.Lower)
							addExpression(bound.Upper)
						}
					}
				}
			case *ast.BlockStatement:
				visitStatements(node.Statements)
			case *ast.LocalDeclarationStatement:
				if node != nil && node.Declaration != nil {
					for _, binding := range resolveDeclarationExpressions(node.Declaration, scope) {
						if expression, ok := binding.Node.(ast.Expression); ok {
							addExpression(expression)
						}
					}
				}
			}
		}
	}
	visitStatements(statements)
	return diagnostics
}

func projectReferenceMemberPath(expression ast.Expression) (string, []string, bool) {
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		return node.Name, nil, true
	case *ast.MemberExpression:
		root, members, ok := projectReferenceMemberPath(node.Receiver)
		if !ok {
			return "", nil, false
		}
		return root, append(members, node.Name), true
	default:
		return "", nil, false
	}
}

func projectReferenceDiagnostic(node ast.Node, alias string, parts []string, err error) source.Diagnostic {
	code := "SEM012"
	switch {
	case errors.Is(err, ErrAmbiguousReferencedName):
		code = "SEM013"
	}
	return source.Diagnostic{
		Code:     code,
		Severity: source.SeverityError,
		Message:  fmt.Sprintf("cannot resolve project reference member %s: %v", strings.Join(append([]string{alias}, parts...), "."), err),
		Span:     node.GetSpan(),
	}
}
