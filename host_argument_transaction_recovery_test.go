package govba

import (
	"errors"
	"strings"
	"testing"
)

func TestNewHostArgumentTransactionOperationIDTrimsAndRejectsEmpty(t *testing.T) {
	id, err := NewHostArgumentTransactionOperationID("  request-2026-0001  ")
	if err != nil { t.Fatal(err) }
	if id.String() != "request-2026-0001" { t.Fatalf("ID = %q", id) }
	for _, value := range []string{"", "  \t\n ", "operation\nforged", "operation\u0000id", strings.Repeat("x", maxHostArgumentTransactionOperationIDBytes+1)} {
		if _, err := NewHostArgumentTransactionOperationID(value); !errors.Is(err, ErrInvalidHostArgumentOperationID) {
			t.Fatalf("value %q error = %v, want ErrInvalidHostArgumentOperationID", value, err)
		}
	}
}

func TestValidateHostArgumentTransactionRecoveryRequest(t *testing.T) {
	validID, err := NewHostArgumentTransactionOperationID("operation-1")
	if err != nil { t.Fatal(err) }
	validFingerprint := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := ValidateHostArgumentTransactionRecoveryRequest("workbook", validID, validFingerprint); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	cases := []struct {
		name string
		domain string
		id HostArgumentTransactionOperationID
		fingerprint string
		want error
	}{
		{name:"empty domain", domain:" ", id:validID, fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"empty ID", domain:"workbook", id:" ", fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"untrimmed ID", domain:"workbook", id:" operation-1 ", fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"short fingerprint", domain:"workbook", id:validID, fingerprint:"abcd", want:ErrInvalidHostArgumentTransactionFingerprint},
		{name:"uppercase fingerprint", domain:"workbook", id:validID, fingerprint:"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF", want:ErrInvalidHostArgumentTransactionFingerprint},
		{name:"non hexadecimal fingerprint", domain:"workbook", id:validID, fingerprint:"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", want:ErrInvalidHostArgumentTransactionFingerprint},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateHostArgumentTransactionRecoveryRequest(test.domain, test.id, test.fingerprint)
			if !errors.Is(err, test.want) { t.Fatalf("error = %v, want %v", err, test.want) }
		})
	}
}
