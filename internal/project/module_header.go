package project

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// moduleHeaderName returns the VB_Name declared in the contiguous module
// header. Member attributes that occur after the module body are not module
// identity metadata. A missing VB_Name is tolerated for host-created source
// units whose identity is supplied by the project container.
func moduleHeaderName(module *ast.Module) (string, bool, error) {
	if module == nil {
		return "", false, nil
	}
	bodyLine := int(^uint(0) >> 1)
	for _, option := range module.Options {
		if option != nil && option.GetSpan().Start.Line > 0 && int(option.GetSpan().Start.Line) < bodyLine {
			bodyLine = int(option.GetSpan().Start.Line)
		}
	}
	for _, declaration := range module.Declarations {
		if declaration != nil && declaration.GetSpan().Start.Line > 0 && int(declaration.GetSpan().Start.Line) < bodyLine {
			bodyLine = int(declaration.GetSpan().Start.Line)
		}
	}

	var names []string
	for _, attribute := range module.Attributes {
		if attribute == nil || !strings.EqualFold(attribute.Name, "VB_Name") {
			continue
		}
		line := int(attribute.GetSpan().Start.Line)
		if bodyLine != int(^uint(0)>>1) && line >= bodyLine {
			continue
		}
		literal, ok := attribute.Value.(*ast.LiteralExpression)
		if !ok || literal.Token.Kind != token.StringLiteral {
			return "", false, fmt.Errorf("module header VB_Name must be a quoted identifier")
		}
		raw := literal.Token.Lexeme
		if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
			return "", false, fmt.Errorf("module header VB_Name must be a quoted identifier")
		}
		name := strings.ReplaceAll(raw[1:len(raw)-1], "\"\"", "\"")
		if name == "" || strings.TrimSpace(name) != name || strings.ContainsAny(name, " \t\r\n\"") {
			return "", false, fmt.Errorf("module header VB_Name contains an invalid identifier %q", name)
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return "", false, nil
	}
	if module.Kind == ast.StandardModule && len(names) != 1 {
		return "", false, fmt.Errorf("procedural module header must contain exactly one VB_Name attribute")
	}
	// MS-VBAL §4.2 specifies last-attribute-wins for class-module attributes.
	name := names[len(names)-1]
	if len([]rune(name)) > 31 {
		return "", false, fmt.Errorf("module name %q exceeds the 31-character limit", name)
	}
	return name, true, nil
}
