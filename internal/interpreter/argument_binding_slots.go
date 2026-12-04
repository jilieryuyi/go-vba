package interpreter

import (
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// findNamedParameterIndex resolves a named argument within the caller-visible
// portion of a procedure signature. Property setters use limit to exclude the
// final value parameter, which is supplied by the assignment expression.
func findNamedParameterIndex(parameters []*ast.Parameter, name string, limit int) int {
	if limit < 0 || limit > len(parameters) {
		limit = len(parameters)
	}
	for i := 0; i < limit; i++ {
		if parameters[i] != nil && strings.EqualFold(parameters[i].Name, name) {
			return i
		}
	}
	return -1
}

// nextUnassignedParameterIndex returns the next positional parameter slot.
// Keeping this cursor logic shared prevents procedure and property binding
// from drifting on mixed positional/named argument sequences.
func nextUnassignedParameterIndex(assigned []bool, start, limit int) int {
	if limit > len(assigned) {
		limit = len(assigned)
	}
	if start < 0 {
		start = 0
	}
	for start < limit && assigned[start] {
		start++
	}
	return start
}
