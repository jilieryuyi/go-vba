package semantic

import (
	"strings"
	"testing"
)

func TestRegisteredVBAIntrinsicsAreKnownToSemanticCatalog(t *testing.T) {
	// These functions are registered by the interpreter today. They must also
	// be recognized by semantic name resolution so Option Explicit does not
	// mistake a supported intrinsic for an undeclared variable.
	for _, name := range []string{
		"Filter", "GetObject", "Randomize", "StrReverse", "Switch", "WeekdayName", "vbDefaultButton4",
	} {
		if !IsVBABuiltin(name) {
			t.Errorf("%s is registered by the interpreter but absent from the semantic catalog", name)
		}
		if !IsVBABuiltin("  "+name+"  ") {
			t.Errorf("%s should be recognized after trimming whitespace", name)
		}
		mixed := []rune(name)
		for i, r := range mixed {
			if i%2 == 0 && r >= 'a' && r <= 'z' {
				mixed[i] = r - ('a' - 'A')
			}
		}
		if !IsVBABuiltin(string(mixed)) {
			t.Errorf("%s should be recognized case-insensitively", string(mixed))
		}
	}
}


func TestVBABuiltinFunctionCatalogHasNoDuplicateNames(t *testing.T) {
	seen := make(map[string]string, len(vbaBuiltinFunctions))
	for _, name := range vbaBuiltinFunctions {
		key := strings.ToLower(name)
		if previous, exists := seen[key]; exists {
			t.Errorf("VBA built-in function catalog contains duplicate name %q (already listed as %q)", name, previous)
			continue
		}
		seen[key] = name
	}
}
