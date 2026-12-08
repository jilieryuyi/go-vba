package govba

import (
	"bytes"
	"encoding/json"
	"errors"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"
)

const HostArgumentTransactionPayloadSchemaVersion uint32 = 1

var (
	ErrHostArgumentTransactionPayloadInvalid = errors.New("govba: invalid Host argument transaction payload")
	ErrHostArgumentTransactionPayloadVersion = errors.New("govba: unsupported Host argument transaction payload schema")
)

// HostArgumentTransactionMutationKind describes one staged Host-side action.
// The payload is declarative: adapters interpret these actions; GoVBA does not
// execute them or assume a particular Office object model.
type HostArgumentTransactionMutationKind string

const (
	HostArgumentTransactionMutationSetValue HostArgumentTransactionMutationKind = "set-value"
	HostArgumentTransactionMutationSetProperty HostArgumentTransactionMutationKind = "set-property"
	HostArgumentTransactionMutationDeleteProperty HostArgumentTransactionMutationKind = "delete-property"
	HostArgumentTransactionMutationInvoke HostArgumentTransactionMutationKind = "invoke"
)

// HostArgumentTransactionValueKind tags a JSON-encoded Variant-like value.
// Object and array representations are adapter-defined and must be versioned
// by the adapter. Object references must be stable adapter identities, never
// raw process pointers or native interface addresses.
type HostArgumentTransactionValueKind string

const (
	HostArgumentTransactionValueEmpty HostArgumentTransactionValueKind = "empty"
	HostArgumentTransactionValueNull HostArgumentTransactionValueKind = "null"
	HostArgumentTransactionValueBoolean HostArgumentTransactionValueKind = "boolean"
	HostArgumentTransactionValueInteger HostArgumentTransactionValueKind = "integer"
	HostArgumentTransactionValueFloat HostArgumentTransactionValueKind = "float"
	HostArgumentTransactionValueDecimal HostArgumentTransactionValueKind = "decimal"
	HostArgumentTransactionValueString HostArgumentTransactionValueKind = "string"
	HostArgumentTransactionValueDate HostArgumentTransactionValueKind = "date"
	HostArgumentTransactionValueError HostArgumentTransactionValueKind = "error"
	HostArgumentTransactionValueArray HostArgumentTransactionValueKind = "array"
	HostArgumentTransactionValueUDT HostArgumentTransactionValueKind = "udt"
	HostArgumentTransactionValueObjectReference HostArgumentTransactionValueKind = "object-reference"
)

// HostArgumentTransactionValue carries a tagged, adapter-serialized value.
// Data is JSON whose shape is defined by the selected Kind and adapter schema.
type HostArgumentTransactionValue struct {
	Kind HostArgumentTransactionValueKind `json:"kind"`
	Data json.RawMessage `json:"data"`
}

// HostArgumentTransactionMutation is one ordered Host mutation. DependsOn
// contains sequence numbers that must have completed before this mutation.
// Dependencies must refer only to earlier mutations, making cycles impossible.
// HostArgumentTransactionStateCondition describes an observed state without
// embedding Host-specific values in the transaction protocol. Exists=false
// represents an absent property/location and requires an empty digest.
type HostArgumentTransactionStateCondition struct {
	Exists bool `json:"exists"`
	SHA256 string `json:"sha256,omitempty"`
}

// HostArgumentTransactionMutation carries the expected state on both sides
// of a write. Recovery may apply only from ExpectedBefore, may treat
// ExpectedAfter as already applied, and must stop on any third state.
type HostArgumentTransactionMutation struct {
	ExpectedBefore *HostArgumentTransactionStateCondition `json:"expected_before,omitempty"`
	ExpectedAfter *HostArgumentTransactionStateCondition `json:"expected_after,omitempty"`
	Sequence uint64 `json:"sequence"`
	Kind HostArgumentTransactionMutationKind `json:"kind"`
	LocationIdentity string `json:"location_identity"`
	Member string `json:"member,omitempty"`
	Value *HostArgumentTransactionValue `json:"value,omitempty"`
	DependsOn []uint64 `json:"depends_on,omitempty"`
}

// HostArgumentTransactionPayload is the versioned, replayable transaction
// description produced by a Host adapter after VBA execution. It deliberately
// stores stable identities and serialized values, not Go pointers, COM
// interface pointers, closures, or live Variant objects.
type HostArgumentTransactionPayload struct {
	SchemaVersion uint32 `json:"schema_version"`
	AdapterIdentity string `json:"adapter_identity"`
	OperationID string `json:"operation_id"`
	Fingerprint string `json:"fingerprint"`
	Mutations []HostArgumentTransactionMutation `json:"mutations"`
}

// Validate checks payload identity against the immutable operation request
// and validates ordering, references, dependencies, and tagged value encoding.
func (p HostArgumentTransactionPayload) Validate(request HostArgumentTransactionOperationRequest) error {
	if err := request.Validate(); err != nil { return err }
	if p.SchemaVersion != HostArgumentTransactionPayloadSchemaVersion {
		return fmt.Errorf("%w: got %d, supported %d", ErrHostArgumentTransactionPayloadVersion, p.SchemaVersion, HostArgumentTransactionPayloadSchemaVersion)
	}
	if strings.TrimSpace(p.AdapterIdentity) == "" || p.AdapterIdentity != request.CoordinatorIdentity || p.OperationID != string(request.OperationID) || p.Fingerprint != request.Fingerprint {
		return fmt.Errorf("%w: adapter or operation identity does not match request", ErrHostArgumentTransactionPayloadInvalid)
	}
	if len(p.Mutations) == 0 { return fmt.Errorf("%w: at least one mutation is required", ErrHostArgumentTransactionPayloadInvalid) }
	knownLocations := make(map[string]struct{}, len(request.Locations))
	for _, location := range request.Locations { knownLocations[strings.TrimSpace(location.Identity())] = struct{}{} }
	seen := make(map[uint64]struct{}, len(p.Mutations))
	for i, mutation := range p.Mutations {
		if mutation.Sequence == 0 || (i > 0 && mutation.Sequence <= p.Mutations[i-1].Sequence) {
			return fmt.Errorf("%w: mutation sequence must be positive and strictly increasing", ErrHostArgumentTransactionPayloadInvalid)
		}
		seen[mutation.Sequence] = struct{}{}
		if _, ok := knownLocations[strings.TrimSpace(mutation.LocationIdentity)]; !ok {
			return fmt.Errorf("%w: mutation %d references an unknown location", ErrHostArgumentTransactionPayloadInvalid, mutation.Sequence)
		}
		switch mutation.Kind {
		case HostArgumentTransactionMutationSetValue:
			if mutation.Value == nil { return fmt.Errorf("%w: set-value mutation requires a value", ErrHostArgumentTransactionPayloadInvalid) }
		case HostArgumentTransactionMutationSetProperty, HostArgumentTransactionMutationDeleteProperty, HostArgumentTransactionMutationInvoke:
			if strings.TrimSpace(mutation.Member) == "" { return fmt.Errorf("%w: member is required for %q", ErrHostArgumentTransactionPayloadInvalid, mutation.Kind) }
			if mutation.Kind == HostArgumentTransactionMutationDeleteProperty && mutation.Value != nil {
				return fmt.Errorf("%w: delete-property must not carry a value", ErrHostArgumentTransactionPayloadInvalid)
			}
			if mutation.Kind != HostArgumentTransactionMutationDeleteProperty && mutation.Value == nil {
				return fmt.Errorf("%w: mutation %q requires a value", ErrHostArgumentTransactionPayloadInvalid, mutation.Kind)
			}
		default:
			return fmt.Errorf("%w: unknown mutation kind %q", ErrHostArgumentTransactionPayloadInvalid, mutation.Kind)
		}
		if mutation.Value != nil {
			if err := validateHostArgumentTransactionValue(*mutation.Value); err != nil { return err }
		}
		if mutation.ExpectedBefore == nil || mutation.ExpectedAfter == nil {
			return fmt.Errorf("%w: mutation %d requires before and after state conditions", ErrHostArgumentTransactionPayloadInvalid, mutation.Sequence)
		}
		if err := validateHostArgumentTransactionStateCondition(*mutation.ExpectedBefore); err != nil { return err }
		if err := validateHostArgumentTransactionStateCondition(*mutation.ExpectedAfter); err != nil { return err }
		if *mutation.ExpectedBefore == *mutation.ExpectedAfter {
			return fmt.Errorf("%w: mutation %d must change the observed state", ErrHostArgumentTransactionPayloadInvalid, mutation.Sequence)
		}
		for _, dependency := range mutation.DependsOn {
			if dependency >= mutation.Sequence {
				return fmt.Errorf("%w: dependency %d must precede mutation %d", ErrHostArgumentTransactionPayloadInvalid, dependency, mutation.Sequence)
			}
			if _, ok := seen[dependency]; !ok {
				return fmt.Errorf("%w: dependency %d does not exist before mutation %d", ErrHostArgumentTransactionPayloadInvalid, dependency, mutation.Sequence)
			}
		}
		dependencies := append([]uint64(nil), mutation.DependsOn...)
		sort.Slice(dependencies, func(i, j int) bool { return dependencies[i] < dependencies[j] })
		for j := 1; j < len(dependencies); j++ {
			if dependencies[j] == dependencies[j-1] { return fmt.Errorf("%w: duplicate dependency %d", ErrHostArgumentTransactionPayloadInvalid, dependencies[j]) }
		}
	}
	return nil
}

func validateHostArgumentTransactionValue(value HostArgumentTransactionValue) error {
	switch value.Kind {
	case HostArgumentTransactionValueEmpty, HostArgumentTransactionValueNull:
		if len(bytes.TrimSpace(value.Data)) != 0 && !bytes.Equal(bytes.TrimSpace(value.Data), []byte("null")) {
			return fmt.Errorf("%w: %q value must have null or omitted data", ErrHostArgumentTransactionPayloadInvalid, value.Kind)
		}
	case HostArgumentTransactionValueBoolean, HostArgumentTransactionValueInteger, HostArgumentTransactionValueFloat,
		HostArgumentTransactionValueDecimal, HostArgumentTransactionValueString, HostArgumentTransactionValueDate,
		HostArgumentTransactionValueError, HostArgumentTransactionValueArray, HostArgumentTransactionValueUDT,
		HostArgumentTransactionValueObjectReference:
		if len(value.Data) == 0 || !json.Valid(value.Data) {
			return fmt.Errorf("%w: %q value requires valid JSON data", ErrHostArgumentTransactionPayloadInvalid, value.Kind)
		}
	default:
		return fmt.Errorf("%w: unknown value kind %q", ErrHostArgumentTransactionPayloadInvalid, value.Kind)
	}
	return nil
}

// MarshalHostArgumentTransactionPayload validates and serializes the payload.
// encoding/json preserves struct field order; adapter-defined RawMessage
// objects should be generated canonically by the adapter.
func MarshalHostArgumentTransactionPayload(request HostArgumentTransactionOperationRequest, payload HostArgumentTransactionPayload) ([]byte, error) {
	if err := payload.Validate(request); err != nil { return nil, err }
	data, err := json.Marshal(payload)
	if err != nil { return nil, fmt.Errorf("%w: encode: %v", ErrHostArgumentTransactionPayloadInvalid, err) }
	return data, nil
}

// UnmarshalHostArgumentTransactionPayload strictly decodes one payload and
// rejects unknown fields, trailing data, schema mismatches, and request mismatch.
func UnmarshalHostArgumentTransactionPayload(request HostArgumentTransactionOperationRequest, data []byte) (HostArgumentTransactionPayload, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var payload HostArgumentTransactionPayload
	if err := decoder.Decode(&payload); err != nil { return payload, fmt.Errorf("%w: decode: %v", ErrHostArgumentTransactionPayloadInvalid, err) }
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil { return payload, fmt.Errorf("%w: trailing JSON value", ErrHostArgumentTransactionPayloadInvalid) }
		return payload, fmt.Errorf("%w: trailing data: %v", ErrHostArgumentTransactionPayloadInvalid, err)
	}
	if err := payload.Validate(request); err != nil { return payload, err }
	return payload, nil
}


// HostArgumentTransactionMutationDisposition is the safe recovery decision
// derived from a fresh Host state observation.
type HostArgumentTransactionMutationDisposition string

const (
	HostArgumentTransactionMutationApply HostArgumentTransactionMutationDisposition = "apply"
	HostArgumentTransactionMutationAlreadyApplied HostArgumentTransactionMutationDisposition = "already-applied"
	HostArgumentTransactionMutationConflict HostArgumentTransactionMutationDisposition = "conflict"
)

func validateHostArgumentTransactionStateCondition(condition HostArgumentTransactionStateCondition) error {
	if !condition.Exists {
		if condition.SHA256 != "" { return fmt.Errorf("%w: absent state must not carry a digest", ErrHostArgumentTransactionPayloadInvalid) }
		return nil
	}
	decoded, err := hex.DecodeString(condition.SHA256)
	if err != nil || len(decoded) != sha256.Size {
		return fmt.Errorf("%w: existing state requires a 32-byte SHA-256 digest", ErrHostArgumentTransactionPayloadInvalid)
	}
	return nil
}

// NewHostArgumentTransactionStateCondition builds a stable condition from
// adapter-canonical bytes. The adapter must define canonical serialization.
func NewHostArgumentTransactionStateCondition(exists bool, canonicalValue []byte) (HostArgumentTransactionStateCondition, error) {
	if !exists {
		if len(canonicalValue) != 0 { return HostArgumentTransactionStateCondition{}, fmt.Errorf("%w: absent state cannot have value bytes", ErrHostArgumentTransactionPayloadInvalid) }
		return HostArgumentTransactionStateCondition{}, nil
	}
	sum := sha256.Sum256(canonicalValue)
	return HostArgumentTransactionStateCondition{Exists: true, SHA256: hex.EncodeToString(sum[:])}, nil
}

// ClassifyHostArgumentTransactionMutation compares a freshly observed Host
// state with the persisted before/after conditions. It never mutates the Host.
func ClassifyHostArgumentTransactionMutation(mutation HostArgumentTransactionMutation, observed HostArgumentTransactionStateCondition) (HostArgumentTransactionMutationDisposition, error) {
	if mutation.ExpectedBefore == nil || mutation.ExpectedAfter == nil {
		return HostArgumentTransactionMutationConflict, fmt.Errorf("%w: mutation has no recovery conditions", ErrHostArgumentTransactionPayloadInvalid)
	}
	if err := validateHostArgumentTransactionStateCondition(observed); err != nil {
		return HostArgumentTransactionMutationConflict, err
	}
	if observed == *mutation.ExpectedAfter { return HostArgumentTransactionMutationAlreadyApplied, nil }
	if observed == *mutation.ExpectedBefore { return HostArgumentTransactionMutationApply, nil }
	return HostArgumentTransactionMutationConflict, nil
}


// HostArgumentTransactionMutationRecoveryDecision is a read-only recovery
// decision for one mutation. Decisions preserve payload order.
type HostArgumentTransactionMutationRecoveryDecision struct {
	Sequence uint64
	Disposition HostArgumentTransactionMutationDisposition
}

// PlanHostArgumentTransactionRecovery classifies every mutation from fresh
// observations. It returns no partial plan if any observation is missing or
// conflicts, so callers cannot accidentally apply only a prefix.
func PlanHostArgumentTransactionRecovery(payload HostArgumentTransactionPayload, observed map[uint64]HostArgumentTransactionStateCondition) ([]HostArgumentTransactionMutationRecoveryDecision, error) {
	if len(payload.Mutations) == 0 { return nil, fmt.Errorf("%w: payload has no mutations", ErrHostArgumentTransactionPayloadInvalid) }
	decisions := make([]HostArgumentTransactionMutationRecoveryDecision, 0, len(payload.Mutations))
	for _, mutation := range payload.Mutations {
		state, ok := observed[mutation.Sequence]
		if !ok { return nil, fmt.Errorf("%w: missing Host observation for mutation %d", ErrHostArgumentTransactionPayloadInvalid, mutation.Sequence) }
		disposition, err := ClassifyHostArgumentTransactionMutation(mutation, state)
		if err != nil { return nil, err }
		if disposition == HostArgumentTransactionMutationConflict {
			return nil, fmt.Errorf("%w: Host state conflicts at mutation %d", ErrHostArgumentTransactionPayloadInvalid, mutation.Sequence)
		}
		decisions = append(decisions, HostArgumentTransactionMutationRecoveryDecision{Sequence: mutation.Sequence, Disposition: disposition})
	}
	return decisions, nil
}
