package semantic

import "github.com/jilieryuyi/go-vba/internal/ast"

// IdentifierBinding records the symbol found for a lexical identifier
// reference. A nil Symbol means the name is not declared in the supplied scope
// chain; callers decide whether that is an error (for example, under Option Explicit).
type IdentifierBinding struct {
	Name   string
	Node   ast.Node
	Symbol *Symbol
}

// ResolveExpression collects lexical identifier references in an expression.
// Object member names are intentionally not resolved here; their receiver is
// resolved locally and member access is delegated to semantic object handling
// or the Host Adapter.
func ResolveExpression(expression ast.Expression, scope *Scope) []IdentifierBinding {
	var bindings []IdentifierBinding
	lookup := func(name string) *Symbol {
		if scope == nil {
			return nil
		}
		symbol, _ := scope.Lookup(name)
		return symbol
	}
	var visit func(ast.Expression)
	visit = func(current ast.Expression) {
		if current == nil {
			return
		}
		switch node := current.(type) {
		case *ast.IdentifierExpression:
			bindings = append(bindings, IdentifierBinding{Name: node.Name, Node: node, Symbol: lookup(node.Name)})
		case *ast.NewExpression:
			symbol := lookup(node.TypeName)
			node.ProjectIdentity = ""
			if symbol != nil && symbol.Kind == ClassSymbol {
				node.ProjectIdentity = symbol.ProjectIdentity
			}
			bindings = append(bindings, IdentifierBinding{Name: node.TypeName, Node: node, Symbol: symbol})
		case *ast.UnaryExpression:
			visit(node.Operand)
		case *ast.BinaryExpression:
			visit(node.Left)
			visit(node.Right)
		case *ast.MemberExpression:
			visit(node.Receiver)
		case *ast.CallExpression:
			visit(node.Callee)
			for _, argument := range node.Arguments {
				if argument != nil {
					visit(argument.Value)
				}
			}
		case *ast.IndexExpression:
			visit(node.Target)
			for _, index := range node.Indices {
				visit(index)
			}
		case *ast.ParenthesizedExpression:
			visit(node.Inner)
		case *ast.CaseTestExpression:
			visit(node.Value)
			visit(node.Upper)
		}
	}
	visit(expression)
	return bindings
}

// ResolveStatements collects lexical references from statement bodies. It does
// not create loop variables or infer declarations; missing names remain
// unresolved for later Option Explicit and assignment-semantics checks.
func ResolveStatements(statements []ast.Statement, scope *Scope) []IdentifierBinding {
	var bindings []IdentifierBinding
	var withReceivers []ast.Expression
	addExpression := func(expression ast.Expression) {
		if len(withReceivers) > 0 {
			expression = bindWithRelativeGetTarget(expression, withReceivers[len(withReceivers)-1])
		}
		bindings = append(bindings, ResolveExpression(expression, scope)...)
	}
	addName := func(name string, node ast.Node) {
		if name == "" {
			return
		}
		var symbol *Symbol
		if scope != nil {
			symbol, _ = scope.Lookup(name)
		}
		bindings = append(bindings, IdentifierBinding{Name: name, Node: node, Symbol: symbol})
	}
	var visit func(ast.Statement)
	visit = func(statement ast.Statement) {
		if statement == nil {
			return
		}
		switch node := statement.(type) {
		case *ast.AssignmentStatement:
			addExpression(node.Target)
			addExpression(node.Value)
		case *ast.GetFileStatement:
			addExpression(node.FileNumber)
			addExpression(node.RecordNumber)
			addExpression(node.Target)
		case *ast.ExpressionStatement:
			addExpression(node.Expression)
		case *ast.BlockStatement:
			for _, child := range node.Statements {
				visit(child)
			}
		case *ast.IfStatement:
			for _, branch := range node.Branches {
				if branch == nil {
					continue
				}
				addExpression(branch.Condition)
				for _, child := range branch.Body {
					visit(child)
				}
			}
			for _, child := range node.ElseBody {
				visit(child)
			}
		case *ast.ForStatement:
			addName(node.Variable, node)
			addExpression(node.From)
			addExpression(node.To)
			addExpression(node.Step)
			for _, child := range node.Body {
				visit(child)
			}
		case *ast.ForEachStatement:
			addName(node.Variable, node)
			addExpression(node.Collection)
			for _, child := range node.Body {
				visit(child)
			}
		case *ast.DoStatement:
			addExpression(node.PreCondition)
			addExpression(node.PostCondition)
			for _, child := range node.Body {
				visit(child)
			}
		case *ast.WhileStatement:
			addExpression(node.Condition)
			for _, child := range node.Body {
				visit(child)
			}
		case *ast.SelectStatement:
			addExpression(node.Expression)
			for _, clause := range node.Cases {
				if clause == nil {
					continue
				}
				for _, test := range clause.Tests {
					addExpression(test)
				}
				for _, child := range clause.Body {
					visit(child)
				}
			}
		case *ast.WithStatement:
			receiver := node.Receiver
			if len(withReceivers) > 0 {
				receiver = bindWithRelativeGetTarget(receiver, withReceivers[len(withReceivers)-1])
			}
			addExpression(receiver)
			withReceivers = append(withReceivers, receiver)
			for _, child := range node.Body {
				visit(child)
			}
			withReceivers = withReceivers[:len(withReceivers)-1]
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
				addName(target.Name, target)
				for _, bound := range target.Dimensions {
					if bound != nil {
						addExpression(bound.Lower)
						addExpression(bound.Upper)
					}
				}
			}
		case *ast.EraseStatement:
			for _, name := range node.Names {
				addName(name, node)
			}
		}
	}
	for _, statement := range statements {
		visit(statement)
	}
	return bindings
}
