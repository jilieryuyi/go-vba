package runtime

import "testing"

func TestLogicalBooleanTruthTables(t *testing.T) {
	cases := []struct {
		op   LogicalOperator
		a, b bool
		want bool
	}{
		{LogicalAnd, true, true, true}, {LogicalAnd, true, false, false}, {LogicalAnd, false, false, false},
		{LogicalOr, true, false, true}, {LogicalOr, false, false, false}, {LogicalXor, true, false, true},
		{LogicalXor, true, true, false}, {LogicalEqv, true, true, true}, {LogicalEqv, true, false, false},
		{LogicalImp, true, false, false}, {LogicalImp, false, false, true}, {LogicalImp, false, true, true},
	}
	for _, tc := range cases {
		got, err := LogicalBinary(tc.op, Boolean(tc.a), Boolean(tc.b))
		if err != nil {
			t.Fatalf("op %d: %v", tc.op, err)
		}
		value, err := got.Bool()
		if err != nil || value != tc.want {
			t.Fatalf("op %d (%v,%v): got %v, %v; want %v", tc.op, tc.a, tc.b, value, err, tc.want)
		}
	}
}

func TestLogicalIntegerBitwise(t *testing.T) {
	cases := []struct {
		op   LogicalOperator
		want int64
	}{
		{LogicalAnd, 0x0c}, {LogicalOr, 0x3c}, {LogicalXor, 0x30},
		{LogicalEqv, ^int64(0x30)}, {LogicalImp, ^int64(0x0c) | 0x30},
	}
	for _, tc := range cases {
		got, err := LogicalBinary(tc.op, Long(0x3c), Long(0x0f))
		if err != nil {
			t.Fatal(err)
		}
		value, err := got.Int64()
		if err != nil || value != tc.want {
			t.Fatalf("op %d: got %d, %v; want %d", tc.op, value, err, tc.want)
		}
	}
}

func TestLogicalNot(t *testing.T) {
	got, err := EvalUnary(UnaryNot, Boolean(true))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := got.Bool()
	if b {
		t.Fatal("Not True must be False")
	}
	got, err = EvalUnary(UnaryNot, Long(0x0f))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := got.Int64()
	if n != ^int64(0x0f) {
		t.Fatalf("got %d", n)
	}
}

func TestLogicalSpecialValuesAndTypeErrors(t *testing.T) {
	got, err := LogicalBinary(LogicalAnd, Null(), Boolean(false))
	if err != nil || got.Kind() != NullKind {
		t.Fatalf("Null propagation: %v, %v", got.Kind(), err)
	}
	got, err = LogicalBinary(LogicalOr, ErrorValue(2042), Long(1))
	if err != nil {
		t.Fatal(err)
	}
	code, _ := got.ErrorCode()
	if code != 2042 {
		t.Fatalf("error code = %d", code)
	}
	if _, err := LogicalBinary(LogicalAnd, Nothing(), Boolean(true)); err == nil {
		t.Fatal("expected error 91")
	}
	if _, err := LogicalBinary(LogicalAnd, Double(1), Long(1)); err == nil {
		t.Fatal("expected type mismatch for floating operand")
	}
	if _, err := EvalUnary(UnaryNot, String("True")); err == nil {
		t.Fatal("expected type mismatch for string")
	}
}
