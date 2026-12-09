package govba

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type publicReferenceErrorFixture struct {
	readErr error
	writeErr error
}

func (f *publicReferenceErrorFixture) Read() (Value, error) {
	return Empty(), f.readErr
}

func (f *publicReferenceErrorFixture) Write(Value) error {
	return f.writeErr
}

type publicVersionedReferenceErrorFixture struct {
	*publicReferenceErrorFixture
	readVersionErr error
	compareErr error
}

func (f *publicVersionedReferenceErrorFixture) ReadWithVersion() (Value, string, error) {
	return Empty(), "version-1", f.readVersionErr
}

func (f *publicVersionedReferenceErrorFixture) CompareAndWrite(string, Value) (string, error) {
	return "version-2", f.compareErr
}

type publicArrayReferenceErrorFixture struct {
	*publicReferenceErrorFixture
	metadataErr error
	readSnapshotErr error
	compareArrayErr error
}

func (f *publicArrayReferenceErrorFixture) ArrayMetadata() (HostArrayArgumentMetadata, error) {
	return HostArrayArgumentMetadata{}, f.metadataErr
}

func (f *publicArrayReferenceErrorFixture) ReadArrayWithMetadataAndVersion() (Value, HostArrayArgumentMetadata, string, error) {
	return Empty(), HostArrayArgumentMetadata{}, "array-v1", f.readSnapshotErr
}

func (f *publicArrayReferenceErrorFixture) CompareAndWriteArray(string, Value, HostArrayArgumentMetadata) (string, error) {
	return "array-v2", f.compareArrayErr
}

func (*publicArrayReferenceErrorFixture) ArgumentReferenceIdentity() string {
	return "array-error-fixture"
}

func (*publicArrayReferenceErrorFixture) ArrayStorageIdentity() string {
	return "array-error-fixture"
}

func assertPublicHostCallbackError(t *testing.T, err error, sentinel error, callback string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected callback error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatal("callback error did not preserve original cause")
	}
	if !strings.Contains(err.Error(), "Host callback error formatter panicked") {
		t.Fatalf("error = %q, want safe formatter fallback", err)
	}
	if !strings.Contains(err.Error(), callback) {
		t.Fatalf("error = %q, want callback name %q", err, callback)
	}
}

func TestPublicHostReferenceCallbacksSnapshotHostileErrors(t *testing.T) {
	sentinel := errors.New("reference callback sentinel")
	t.Run("Read", func(t *testing.T) {
		adapter := &publicHostArgumentReference{reference: &publicReferenceErrorFixture{readErr: hostileTransactionLifecycleError{cause: sentinel}}}
		_, err := adapter.Read()
		assertPublicHostCallbackError(t, err, sentinel, "Read")
	})
	t.Run("Write", func(t *testing.T) {
		adapter := &publicHostArgumentReference{reference: &publicReferenceErrorFixture{writeErr: hostileTransactionLifecycleError{cause: sentinel}}}
		err := adapter.Write(runtime.Long(9))
		assertPublicHostCallbackError(t, err, sentinel, "Write")
	})
}

func TestPublicVersionedHostReferenceCallbacksSnapshotHostileErrors(t *testing.T) {
	sentinel := errors.New("versioned callback sentinel")
	t.Run("ReadWithVersion", func(t *testing.T) {
		fixture := &publicVersionedReferenceErrorFixture{
			publicReferenceErrorFixture: &publicReferenceErrorFixture{},
			readVersionErr: hostileTransactionLifecycleError{cause: sentinel},
		}
		adapter := &publicVersionedHostArgumentAdapter{versioned: fixture}
		_, version, err := adapter.ReadWithVersion()
		if version != "version-1" { t.Fatalf("version = %q, want version-1", version) }
		assertPublicHostCallbackError(t, err, sentinel, "ReadWithVersion")
	})
	t.Run("CompareAndWrite", func(t *testing.T) {
		fixture := &publicVersionedReferenceErrorFixture{
			publicReferenceErrorFixture: &publicReferenceErrorFixture{},
			compareErr: hostileTransactionLifecycleError{cause: sentinel},
		}
		adapter := &publicVersionedHostArgumentAdapter{versioned: fixture}
		version, err := adapter.CompareAndWrite("version-1", runtime.Long(11))
		if version != "version-2" { t.Fatalf("version = %q, want version-2", version) }
		assertPublicHostCallbackError(t, err, sentinel, "CompareAndWrite")
	})
}

func TestPublicHostArrayCallbacksSnapshotHostileErrors(t *testing.T) {
	sentinel := errors.New("array callback sentinel")
	t.Run("ArrayMetadata", func(t *testing.T) {
		fixture := &publicArrayReferenceErrorFixture{
			publicReferenceErrorFixture: &publicReferenceErrorFixture{},
			metadataErr: hostileTransactionLifecycleError{cause: sentinel},
		}
		adapter := &publicHostArrayArgumentAdapter{array: fixture}
		_, err := adapter.ArrayMetadata()
		assertPublicHostCallbackError(t, err, sentinel, "ArrayMetadata")
	})
	t.Run("ReadArrayWithMetadataAndVersion", func(t *testing.T) {
		fixture := &publicArrayReferenceErrorFixture{
			publicReferenceErrorFixture: &publicReferenceErrorFixture{},
			readSnapshotErr: hostileTransactionLifecycleError{cause: sentinel},
		}
		adapter := &publicHostVersionedArrayAdapter{versioned: fixture}
		_, _, version, err := adapter.ReadArrayWithMetadataAndVersion()
		if version != "array-v1" { t.Fatalf("version = %q, want array-v1", version) }
		assertPublicHostCallbackError(t, err, sentinel, "ReadArrayWithMetadataAndVersion")
	})
	t.Run("CompareAndWriteArray", func(t *testing.T) {
		fixture := &publicArrayReferenceErrorFixture{
			publicReferenceErrorFixture: &publicReferenceErrorFixture{},
			compareArrayErr: hostileTransactionLifecycleError{cause: sentinel},
		}
		adapter := &publicHostVersionedArrayAdapter{versioned: fixture}
		version, err := adapter.CompareAndWriteArray("array-v1", runtime.Long(1), runtime.ArrayArgumentMetadata{})
		if version != "array-v2" { t.Fatalf("version = %q, want array-v2", version) }
		assertPublicHostCallbackError(t, err, sentinel, "CompareAndWriteArray")
	})
}
