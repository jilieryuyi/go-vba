//go:build windows

package govba

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestWindowsTransactionStoreNTStatusErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		status uint32
		want error
	}{
		{name: "name collision", status: transactionStoreStatusObjectNameCollision, want: os.ErrExist},
		{name: "name missing", status: transactionStoreStatusObjectNameNotFound, want: os.ErrNotExist},
		{name: "path missing", status: transactionStoreStatusObjectPathNotFound, want: os.ErrNotExist},
		{name: "access denied", status: transactionStoreStatusAccessDenied, want: os.ErrPermission},
		{name: "unsupported", status: transactionStoreStatusNotSupported, want: errors.ErrUnsupported},
		{name: "invalid device request", status: transactionStoreStatusInvalidDeviceRequest, want: errors.ErrUnsupported},
		{name: "not implemented", status: transactionStoreStatusNotImplemented, want: errors.ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := windowsTransactionStoreNTStatusError("test operation", "entry", uintptr(tt.status))
			if !errors.Is(err, tt.want) {
				t.Fatalf("error=%v, want errors.Is(_, %v)", err, tt.want)
			}
			if got := err.Error(); got == "" || !containsNTStatus(got, tt.status) {
				t.Fatalf("error %q does not retain NTSTATUS 0x%08x", got, tt.status)
			}
		})
	}
}

func TestWindowsTransactionStoreUnknownNTStatusIsNotMisclassified(t *testing.T) {
	const unknown = uint32(0xC00000FF)
	err := windowsTransactionStoreNTStatusError("test operation", "entry", uintptr(unknown))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, sentinel := range []error{os.ErrExist, os.ErrNotExist, os.ErrPermission, errors.ErrUnsupported} {
		if errors.Is(err, sentinel) {
			t.Fatalf("unknown NTSTATUS was misclassified as %v: %v", sentinel, err)
		}
	}
	if !containsNTStatus(err.Error(), unknown) {
		t.Fatalf("error %q does not retain unknown status", err)
	}
}

func containsNTStatus(message string, status uint32) bool {
	const digits = "0123456789abcdef"
	var encoded [8]byte
	for i := 7; i >= 0; i-- {
		encoded[i] = digits[status&0xf]
		status >>= 4
	}
	for i := 0; i+len(encoded) <= len(message); i++ {
		match := true
		for j := range encoded {
			b := message[i+j]
			if b >= 'A' && b <= 'F' {
				b += 'a' - 'A'
			}
			if b != encoded[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}


func TestWindowsTransactionStoreCloseOnErrorPreservesPrimaryAndCloseErrors(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "closed-handle-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	primary := errors.New("primary metadata failure")
	got := closeWindowsTransactionStoreFileOnError(file, "test operation", primary)
	if !errors.Is(got, primary) {
		t.Fatalf("error=%v, want primary error preserved", got)
	}
	if got == primary {
		t.Fatal("expected close failure to be joined with primary error")
	}
	if !strings.Contains(got.Error(), "close Windows transaction store handle") {
		t.Fatalf("error=%v, want close failure context", got)
	}
}

func TestWindowsTransactionStoreNativeCallChecksCompletionStatus(t *testing.T) {
	tests := []struct {
		name string
		returnStatus uintptr
		completionStatus uintptr
		want error
	}{
		{name: "both success"},
		{name: "informational return is success", returnStatus: 0x40000000},
		{name: "informational completion is success", completionStatus: 0x40000000},
		{name: "completion access denied", completionStatus: transactionStoreStatusAccessDenied, want: os.ErrPermission},
		{name: "return collision", returnStatus: transactionStoreStatusObjectNameCollision, want: os.ErrExist},
		{name: "both statuses preserve both classifications", returnStatus: transactionStoreStatusObjectNameCollision, completionStatus: transactionStoreStatusAccessDenied, want: os.ErrExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			iosb := transactionStoreIOStatusBlock{Status: tt.completionStatus}
			err := windowsTransactionStoreNativeCallError("native operation", "entry", tt.returnStatus, &iosb)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("error=%v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("error=%v, want errors.Is(_, %v)", err, tt.want)
			}
			if tt.completionStatus != 0 && tt.returnStatus != 0 &&
				!errors.Is(err, os.ErrPermission) {
				t.Fatalf("completion failure was lost: %v", err)
			}
		})
	}
}

func TestWindowsTransactionStoreRejectsUnexpectedPending(t *testing.T) {
	err := windowsTransactionStoreNativeCallError("native operation", "entry", transactionStoreStatusPending, &transactionStoreIOStatusBlock{})
	if err == nil || !strings.Contains(err.Error(), "STATUS_PENDING") {
		t.Fatalf("error=%v, want explicit unexpected STATUS_PENDING error", err)
	}
}
