package semantic

import (
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// CompareMode defines the string comparison mode selected by Option Compare.
type CompareMode uint8

const (
	CompareBinary CompareMode = iota
	CompareText
	CompareDatabase
)

// ModuleOptions contains the language options that affect one VBA module.
// The zero value matches VBA defaults: Option Explicit Off, Binary comparison,
// and a zero-based default array lower bound.
type ModuleOptions struct {
	Explicit      bool
	Compare       CompareMode
	Base          int
	PrivateModule bool
}

// AnalyzeModuleOptions validates and evaluates a module's Option statements.
// Database comparison is retained as a distinct mode; its collation behavior
// is supplied by the host and is not emulated by the language front end.
func AnalyzeModuleOptions(module *ast.Module) (ModuleOptions, []source.Diagnostic) {
	options := ModuleOptions{Compare: CompareBinary, Base: 0}
	if module == nil {
		return options, []source.Diagnostic{{
			Code:     "SEM001",
			Severity: source.SeverityError,
			Message:  "cannot analyze options of a nil module",
			Span: source.Span{
				Start: source.Position{Line: 1, Column: 1},
				End:   source.Position{Line: 1, Column: 1},
			},
		}}
	}

	var diagnostics []source.Diagnostic
	seen := make(map[string]bool)
	for _, statement := range module.Options {
		if statement == nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(statement.Name))
		if seen[name] {
			diagnostics = append(diagnostics, optionDiagnostic("SEM002", "duplicate Option "+statement.Name, statement.GetSpan()))
			continue
		}
		seen[name] = true

		switch name {
		case "private":
			value, ok := optionWord(statement.Value)
			if !ok || !strings.EqualFold(value, "module") {
				diagnostics = append(diagnostics, optionDiagnostic("SEM011", "Option Private must be followed by Module", statement.GetSpan()))
				continue
			}
			options.PrivateModule = true
		case "explicit":
			if statement.Value != nil {
				diagnostics = append(diagnostics, optionDiagnostic("SEM003", "Option Explicit does not accept a value", statement.GetSpan()))
				continue
			}
			options.Explicit = true
		case "compare":
			value, ok := optionWord(statement.Value)
			if !ok {
				diagnostics = append(diagnostics, optionDiagnostic("SEM004", "Option Compare requires Binary, Text, or Database", statement.GetSpan()))
				continue
			}
			switch strings.ToLower(value) {
			case "binary":
				options.Compare = CompareBinary
			case "text":
				options.Compare = CompareText
			case "database":
				options.Compare = CompareDatabase
			default:
				diagnostics = append(diagnostics, optionDiagnostic("SEM004", "invalid Option Compare value "+value, statement.GetSpan()))
			}
		case "base":
			value, ok := optionInteger(statement.Value)
			if !ok || (value != 0 && value != 1) {
				diagnostics = append(diagnostics, optionDiagnostic("SEM005", "Option Base must be 0 or 1", statement.GetSpan()))
				continue
			}
			options.Base = value
		default:
			diagnostics = append(diagnostics, optionDiagnostic("SEM006", "unknown Option "+statement.Name, statement.GetSpan()))
		}
	}
	return options, diagnostics
}

// AnalyzeProjectOptions evaluates options independently for each module.
// Diagnostics are returned in project module order and then source order.
func AnalyzeProjectOptions(modelModules []*ast.Module) (map[string]ModuleOptions, []source.Diagnostic) {
	result := make(map[string]ModuleOptions, len(modelModules))
	var diagnostics []source.Diagnostic
	for _, module := range modelModules {
		if module == nil {
			continue
		}
		options, moduleDiagnostics := AnalyzeModuleOptions(module)
		result[strings.ToLower(strings.TrimSpace(module.Name))] = options
		diagnostics = append(diagnostics, moduleDiagnostics...)
	}
	return result, diagnostics
}

func optionWord(expression ast.Expression) (string, bool) {
	switch value := expression.(type) {
	case *ast.IdentifierExpression:
		return value.Name, true
	case *ast.LiteralExpression:
		if value.Token.Kind == token.Identifier || value.Token.Kind == token.Keyword {
			return value.Token.Lexeme, true
		}
	}
	return "", false
}

func optionInteger(expression ast.Expression) (int, bool) {
	value, ok := expression.(*ast.LiteralExpression)
	if !ok || value.Token.Kind != token.IntegerLiteral {
		return 0, false
	}
	parsed, err := strconv.ParseInt(strings.ReplaceAll(value.Token.Lexeme, "_", ""), 0, 32)
	if err == nil {
		return int(parsed), true
	}
	// Decimal integer literals are commonly tokenized without a base prefix.
	decimal, err := strconv.Atoi(value.Token.Lexeme)
	if err != nil {
		return 0, false
	}
	return decimal, true
}

func optionDiagnostic(code, message string, span source.Span) source.Diagnostic {
	return source.Diagnostic{Code: code, Severity: source.SeverityError, Message: message, Span: span}
}
