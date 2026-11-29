package source

import "testing"

func TestPositionValidity(t *testing.T) {
	tests := []struct {
		name string
		pos  Position
		want bool
	}{
		{name: "zero value", pos: Position{}, want: false},
		{name: "first character", pos: Position{Offset: 0, Line: 1, Column: 1}, want: true},
		{name: "zero line", pos: Position{Offset: 0, Line: 0, Column: 1}, want: false},
		{name: "zero column", pos: Position{Offset: 0, Line: 1, Column: 0}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pos.IsValid(); got != tt.want {
				t.Fatalf("IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSpanMerge(t *testing.T) {
	a := Span{
		Start: Position{Offset: 2, Line: 1, Column: 3},
		End:   Position{Offset: 5, Line: 1, Column: 6},
	}
	b := Span{
		Start: Position{Offset: 4, Line: 1, Column: 5},
		End:   Position{Offset: 9, Line: 2, Column: 3},
	}
	got := a.Merge(b)
	if got.Start.Offset != 2 || got.End.Offset != 9 {
		t.Fatalf("Merge() = [%d,%d), want [2,9)", got.Start.Offset, got.End.Offset)
	}
}

func TestSpanEmpty(t *testing.T) {
	p := Position{Offset: 4, Line: 2, Column: 1}
	if !(Span{Start: p, End: p}).Empty() {
		t.Fatal("zero-width valid span should be empty")
	}
}
