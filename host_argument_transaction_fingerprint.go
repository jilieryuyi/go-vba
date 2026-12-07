package govba

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// HostArgumentTransactionFingerprintInput describes the stable, non-value
// identity of one recoverable Host transaction request. Opaque location
// handles and mutable Host values are deliberately excluded.
type HostArgumentTransactionFingerprintInput struct {
	CoordinatorIdentity string
	DomainIdentity      string
	OperationKind       string
	Locations           []HostArgumentLocation
	Metadata            []byte
}


 // ComputeHostArgumentInvocationFingerprint computes the exact canonical
// fingerprint used by the explicit recoverable VBA procedure invocation API.
// Pass coordinator/domain/location identities from the same Host descriptors,
// normalized module/procedure names, and the same caller metadata. This lets
// callers construct a matching recovery request after a process restart.
func ComputeHostArgumentInvocationFingerprint(
	coordinatorIdentity, domainIdentity, moduleName, procedureName string,
	locations []HostArgumentLocation,
	metadata []byte,
) (string, error) {
	coordinator := strings.TrimSpace(coordinatorIdentity)
	domain := strings.TrimSpace(domainIdentity)
	module := strings.ToLower(strings.TrimSpace(moduleName))
	procedure := strings.ToLower(strings.TrimSpace(procedureName))
	if coordinator == "" || domain == "" || module == "" || procedure == "" || len(locations) == 0 {
		return "", fmt.Errorf("%w: coordinator, domain, module, procedure, and locations are required", ErrInvalidHostArgumentLocation)
	}
	identities := make([]string, 0, len(locations))
	seen := make(map[string]struct{}, len(locations))
	for _, location := range locations {
		identity := strings.TrimSpace(location.Identity())
		if identity == "" || isNilInterface(location.Handle()) {
			return "", fmt.Errorf("%w: every invocation location requires identity and handle", ErrInvalidHostArgumentLocation)
		}
		if _, ok := seen[identity]; ok { continue }
		seen[identity] = struct{}{}
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	hash := sha256.New()
	writeField := func(value []byte) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write(value)
	}
	writeField([]byte("govba-host-invocation-fingerprint-v1"))
	writeField([]byte(coordinator))
	writeField([]byte(domain))
	writeField([]byte("vba-procedure-call"))
	writeField([]byte(module))
	writeField([]byte(procedure))
	writeField([]byte(fmt.Sprint(len(identities))))
	for _, identity := range identities { writeField([]byte(identity)) }
	writeField(metadata)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// ComputeHostArgumentTransactionFingerprint returns a deterministic SHA-256
// fingerprint for a recoverable transaction request. Location identities are
// trimmed, sorted, and deduplicated so ByRef aliases and argument ordering do
// not change the fingerprint. Metadata is adapter-defined canonical data; the
// caller must encode it deterministically and must not include secrets unless
// hashing them is acceptable for its threat model.
//
// The operation ID is intentionally not part of this fingerprint: adapters
// bind the caller-supplied ID to this request fingerprint in their durable
// registry. Reusing an ID with a different fingerprint must be rejected.
func ComputeHostArgumentTransactionFingerprint(input HostArgumentTransactionFingerprintInput) (string, error) {
	coordinator := strings.TrimSpace(input.CoordinatorIdentity)
	domain := strings.TrimSpace(input.DomainIdentity)
	kind := strings.TrimSpace(input.OperationKind)
	if coordinator == "" || domain == "" || kind == "" {
		return "", fmt.Errorf("%w: coordinator, domain, and operation kind are required", ErrInvalidHostArgumentLocation)
	}
	if len(input.Locations) == 0 {
		return "", fmt.Errorf("%w: at least one transaction location is required", ErrInvalidHostArgumentLocation)
	}

	identities := make([]string, 0, len(input.Locations))
	seen := make(map[string]struct{}, len(input.Locations))
	for _, location := range input.Locations {
		identity := strings.TrimSpace(location.Identity())
		if identity == "" || isNilInterface(location.Handle()) {
			return "", fmt.Errorf("%w: every location requires an identity and opaque handle", ErrInvalidHostArgumentLocation)
		}
		if _, exists := seen[identity]; exists {
			continue
		}
		seen[identity] = struct{}{}
		identities = append(identities, identity)
	}
	sort.Strings(identities)

	hash := sha256.New()
	writeFingerprintField := func(value []byte) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write(value)
	}
	writeFingerprintField([]byte("govba-host-transaction-fingerprint-v1"))
	writeFingerprintField([]byte(coordinator))
	writeFingerprintField([]byte(domain))
	writeFingerprintField([]byte(kind))
	var count [8]byte
	binary.BigEndian.PutUint64(count[:], uint64(len(identities)))
	_, _ = hash.Write(count[:])
	for _, identity := range identities {
		writeFingerprintField([]byte(identity))
	}
	writeFingerprintField(input.Metadata)
	return hex.EncodeToString(hash.Sum(nil)), nil
}
