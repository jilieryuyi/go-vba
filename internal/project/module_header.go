package project

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/token"
)

const noModuleBodyLine = int(^uint(0) >> 1)

// moduleHeaderAttributes returns only Attribute statements that precede the
// first module-body statement. Member attributes following procedures are
// deliberately excluded from module identity and module-header validation.
func moduleHeaderAttributes(module *ast.Module) []*ast.Attribute {
	if module == nil {
		return nil
	}
	bodyLine := noModuleBodyLine
	if module.BodyStartLine > 0 {
		bodyLine = module.BodyStartLine
	}
	for _, option := range module.Options {
		if option != nil && option.GetSpan().Start.Line > 0 && option.GetSpan().Start.Line < bodyLine {
			bodyLine = option.GetSpan().Start.Line
		}
	}
	for _, declaration := range module.Declarations {
		if declaration != nil && declaration.GetSpan().Start.Line > 0 && declaration.GetSpan().Start.Line < bodyLine {
			bodyLine = declaration.GetSpan().Start.Line
		}
	}
	var header []*ast.Attribute
	for _, attribute := range module.Attributes {
		if attribute == nil {
			continue
		}
		line := attribute.GetSpan().Start.Line
		if bodyLine != noModuleBodyLine && line >= bodyLine {
			continue
		}
		header = append(header, attribute)
	}
	return header
}

// moduleHeaderName validates the module-header productions that are relevant
// to module identity. A missing VB_Name is tolerated for host-created source
// units whose identity is supplied by the project container; when present,
// the declared name takes precedence over the container's filename metadata.
func moduleHeaderName(module *ast.Module) (string, bool, error) {
	if module == nil {
		return "", false, nil
	}
	header := moduleHeaderAttributes(module)
	if len(header) == 0 {
		return "", false, nil
	}

	var names []string
	for _, attribute := range header {
		name := attribute.Name
		if module.Kind == ast.StandardModule {
			if !strings.EqualFold(name, "VB_Name") {
				return "", false, fmt.Errorf("procedural module header only permits VB_Name")
			}
		} else if !isClassHeaderAttribute(name) {
			return "", false, fmt.Errorf("unsupported class module header attribute %q", name)
		}

		if strings.EqualFold(name, "VB_Name") {
			value, err := quotedHeaderIdentifier(attribute.Value)
			if err != nil {
				return "", false, fmt.Errorf("module header VB_Name: %w", err)
			}
			names = append(names, value)
			continue
		}
		if !isBooleanHeaderAttribute(name) {
			return "", false, fmt.Errorf("unsupported class module header attribute %q", name)
		}
		if _, ok := booleanHeaderValue(attribute.Value); !ok {
			return "", false, fmt.Errorf("class module header attribute %s must have a Boolean value", name)
		}
	}
	if module.Kind == ast.StandardModule && len(names) != 1 {
		return "", false, fmt.Errorf("procedural module header must contain exactly one VB_Name attribute")
	}
	if len(names) == 0 {
		return "", false, fmt.Errorf("module header does not define VB_Name")
	}
	// MS-VBAL §4.2 specifies last-attribute-wins for class-module attributes.
	name := names[len(names)-1]
	if len([]rune(name)) > 31 {
		return "", false, fmt.Errorf("module name %q exceeds the 31-character limit", name)
	}
	return name, true, nil
}

func isClassHeaderAttribute(name string) bool {
	switch strings.ToLower(name) {
	case "vb_name", "vb_globalnamespace", "vb_creatable", "vb_predeclaredid", "vb_exposed", "vb_customizable":
		return true
	default:
		return false
	}
}

func isBooleanHeaderAttribute(name string) bool {
	switch strings.ToLower(name) {
	case "vb_globalnamespace", "vb_creatable", "vb_predeclaredid", "vb_exposed", "vb_customizable":
		return true
	default:
		return false
	}
}

func quotedHeaderIdentifier(expression ast.Expression) (string, error) {
	literal, ok := expression.(*ast.LiteralExpression)
	if !ok || literal.Token.Kind != token.StringLiteral {
		return "", fmt.Errorf("value must be a quoted identifier")
	}
	raw := literal.Token.Lexeme
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", fmt.Errorf("value must be a quoted identifier")
	}
	name := strings.ReplaceAll(raw[1:len(raw)-1], "\"\"", "\"")
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsAny(name, " \t\r\n\"") {
		return "", fmt.Errorf("value %q is not an identifier", name)
	}
	return name, nil
}

func booleanHeaderValue(expression ast.Expression) (bool, bool) {
	// The parser represents VBA True/False as literal expressions whose token
	// kind is Keyword, not as identifier expressions.
	literal, ok := expression.(*ast.LiteralExpression)
	if !ok || literal.Token.Kind != token.Keyword {
		return false, false
	}
	switch strings.ToLower(literal.Token.Lexeme) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

// classModuleAttributes resolves the effective Boolean class-header values.
// MS-VBAL §4.2 defines False for each attribute when it is omitted and uses
// the last occurrence when an attribute is repeated.
func classModuleAttributes(module *ast.Module) ClassModuleAttributes {
	var result ClassModuleAttributes
	if module == nil || module.Kind == ast.StandardModule {
		return result
	}
	for _, attribute := range moduleHeaderAttributes(module) {
		if attribute == nil {
			continue
		}
		value, ok := booleanHeaderValue(attribute.Value)
		if !ok {
			continue // moduleHeaderName reports malformed values before registration
		}
		switch strings.ToLower(attribute.Name) {
		case "vb_creatable":
			result.Creatable = value
		case "vb_customizable":
			result.Customizable = value
		case "vb_exposed":
			result.Exposed = value
		case "vb_globalnamespace":
			result.GlobalNameSpace = value
		case "vb_predeclaredid":
			result.PredeclaredID = value
		}
	}
	return result
}
