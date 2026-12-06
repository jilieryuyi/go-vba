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
		return "", fmt.Errorf("%w: coordinator, domain, and operation kind are required", ErrInvalidHostArgumentTransaction)
	}
	if len(input.Locations) == 0 {
		return "", fmt.Errorf("%w: at least one transaction location is required", ErrInvalidHostArgumentTransaction)
	}

	identities := make([]string, 0, len(input.Locations))
	seen := make(map[string]struct{}, len(input.Locations))
	for _, location := range input.Locations {
		identity := strings.TrimSpace(location.Identity())
		if identity == "" || isNilInterface(location.Handle()) {
			return "", fmt.Errorf("%w: every location requires an identity and opaque handle", ErrInvalidHostArgumentTransaction)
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
