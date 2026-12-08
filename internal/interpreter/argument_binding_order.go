package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// validateArgumentOrdering is the shared syntax-only gate for source and Host
// calls. It intentionally runs before parameter lookup or expression evaluation
// so both entry points reject the same malformed ordering and duplicate names.
func validateArgumentOrdering(arguments []argumentPositionInput) error {
	seenNamed := false
	seenNames := make(map[string]struct{}, len(arguments))
	for i, argument := range arguments {
		if !argument.HasValue {
			return fmt.Errorf("%w: missing argument at position %d", ErrUnsupportedArgument, i+1)
		}
		name := strings.TrimSpace(argument.Name)
		if name == "" {
			if seenNamed {
				return fmt.Errorf("%w: %w: positional argument follows named argument", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments)
			}
			continue
		}
		seenNamed = true
		key := strings.ToLower(name)
		if _, exists := seenNames[key]; exists {
			return fmt.Errorf("%w: %w: duplicate named argument %q", ErrUnsupportedArgument, runtime.ErrWrongNumberOfArguments, name)
		}
		seenNames[key] = struct{}{}
	}
	return nil
}
