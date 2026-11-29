// Package source defines source text coordinates and diagnostics shared by
// the GoVBA front end.
package source

// Position identifies a point in a source file.
//
// Offset is a zero-based byte offset. Line and Column are one-based; Column
// counts Unicode code points rather than bytes. The zero value is invalid.
type Position struct {
	Offset int
	Line   int
	Column int
}

// IsValid reports whether p contains a usable source coordinate.
func (p Position) IsValid() bool {
	return p.Offset >= 0 && p.Line >= 1 && p.Column >= 1
}

// Span is a half-open source range: Start is included and End is excluded.
type Span struct {
	Start Position
	End   Position
}

// IsValid reports whether the span has valid, monotonically ordered offsets.
func (s Span) IsValid() bool {
	return s.Start.IsValid() && s.End.IsValid() && s.Start.Offset <= s.End.Offset
}

// Empty reports whether the span has no width.
func (s Span) Empty() bool {
	return s.IsValid() && s.Start.Offset == s.End.Offset
}

// Merge returns the smallest span containing both s and other.
// Invalid spans are ignored; if both are invalid, the zero span is returned.
func (s Span) Merge(other Span) Span {
	if !s.IsValid() {
		return other
	}
	if !other.IsValid() {
		return s
	}
	start, end := s.Start, s.End
	if other.Start.Offset < start.Offset {
		start = other.Start
	}
	if other.End.Offset > end.Offset {
		end = other.End
	}
	return Span{Start: start, End: end}
}
