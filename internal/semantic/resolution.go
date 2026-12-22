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
	var seenExpressionNodes = make(map[ast.Node]struct{})
	var withReceivers []ast.Expression
	addExpression := func(expression ast.Expression) {
		if len(withReceivers) > 0 {
			expression = bindWithRelativeGetTarget(expression, withReceivers[len(withReceivers)-1])
		}
		for _, binding := range ResolveExpression(expression, scope) {
			// Implicit With member rewriting can reuse the exact receiver
			// identifier node already visited for the With statement. Emit a
			// lexical binding once per AST node, not once per rewritten path.
			if binding.Node != nil {
				if _, exists := seenExpressionNodes[binding.Node]; exists {
					continue
				}
				seenExpressionNodes[binding.Node] = struct{}{}
			}
			bindings = append(bindings, binding)
		}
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
		case *ast.OptionStatement:
			addExpression(node.Value)
		case *ast.RandomizeStatement:
			addExpression(node.Seed)
		case *ast.OpenFileStatement:
			addExpression(node.Path)
			addExpression(node.FileNumber)
			addExpression(node.RecordLength)
		case *ast.CloseFileStatement:
			for _, fileNumber := range node.FileNumbers {
				addExpression(fileNumber)
			}
		case *ast.RenameFileStatement:
			addExpression(node.OldPath)
			addExpression(node.NewPath)
		case *ast.PrintFileStatement:
			addExpression(node.FileNumber)
			for _, item := range node.Items {
				if item != nil {
					addExpression(item.Expression)
				}
			}
		case *ast.WidthFileStatement:
			addExpression(node.FileNumber)
			addExpression(node.LineWidth)
		case *ast.LineInputFileStatement:
			addExpression(node.FileNumber)
			addExpression(node.Target)
		case *ast.WriteFileStatement:
			addExpression(node.FileNumber)
			for _, value := range node.Values {
				addExpression(value)
			}
		case *ast.InputFileStatement:
			addExpression(node.FileNumber)
			for _, target := range node.Targets {
				addExpression(target)
			}
		case *ast.PutFileStatement:
			addExpression(node.FileNumber)
			addExpression(node.RecordNumber)
			addExpression(node.Value)
		case *ast.SeekFileStatement:
			addExpression(node.FileNumber)
			addExpression(node.Position)
		case *ast.LockFileStatement:
			addExpression(node.FileNumber)
			if node.Range != nil {
				addExpression(node.Range.Start)
				addExpression(node.Range.End)
			}
		case *ast.UnlockFileStatement:
			addExpression(node.FileNumber)
			if node.Range != nil {
				addExpression(node.Range.Start)
				addExpression(node.Range.End)
			}
		case *ast.ErrorStatement:
			addExpression(node.Number)
		case *ast.OnBranchStatement:
			addExpression(node.Expression)
		case *ast.LSetStatement:
			addExpression(node.Target)
			addExpression(node.Value)
		case *ast.RSetStatement:
			addExpression(node.Target)
			addExpression(node.Value)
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
			addName(node.Name, node)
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
				addExpression(target.Target)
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
			for _, target := range node.Targets {
				addExpression(target)
			}
		}
	}
	for _, statement := range statements {
		visit(statement)
	}
	// A With-relative rewrite can revisit the receiver node while walking an
	// implicit member target. Normalize once more at the API boundary so each
	// concrete AST node produces exactly one lexical binding.
	unique := make([]IdentifierBinding, 0, len(bindings))
	seen := make(map[ast.Node]struct{}, len(bindings))
	for _, binding := range bindings {
		if binding.Node != nil {
			if _, exists := seen[binding.Node]; exists {
				continue
			}
			seen[binding.Node] = struct{}{}
		}
		unique = append(unique, binding)
	}
	return unique
}
