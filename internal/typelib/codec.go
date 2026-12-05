package typelib

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

const snapshotSchemaVersion = 1

// snapshotEnvelope versions the portable JSON representation independently of
// the in-memory Go structs. Future schema migrations can be added here without
// coupling Windows COM adapters to persistence details.
type snapshotEnvelope struct {
	SchemaVersion int             `json:"schema_version"`
	Library       json.RawMessage `json:"library"`
}

type encodedValue struct {
	Type string          `json:"$go_vba_typelib_value"`
	Data json.RawMessage `json:"data"`
}

// MarshalLibrary serializes a validated Type Library snapshot. Automation
// constant/default values use tagged scalar encodings so integer widths and
// float precision survive JSON round trips instead of silently becoming
// float64. Unsupported opaque values return an error rather than being lost.
func MarshalLibrary(library *Library) ([]byte, error) {
	if err := library.Validate(); err != nil {
		return nil, err
	}
	snapshot := library.Clone()
	if err := visitLibraryValues(snapshot, func(slot *any) error {
		encoded, err := encodeSnapshotValue(*slot)
		if err != nil {
			return err
		}
		*slot = encoded
		return nil
	}); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("type library snapshot: encode library: %w", err)
	}
	result, err := json.Marshal(snapshotEnvelope{SchemaVersion: snapshotSchemaVersion, Library: payload})
	if err != nil {
		return nil, fmt.Errorf("type library snapshot: encode envelope: %w", err)
	}
	return result, nil
}

// UnmarshalLibrary restores a portable Type Library snapshot and validates
// its structural invariants before returning it to a provider or runtime.
func UnmarshalLibrary(data []byte) (*Library, error) {
	var envelope snapshotEnvelope
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return nil, fmt.Errorf("type library snapshot: decode envelope: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("type library snapshot: unexpected trailing JSON value")
		}
		return nil, fmt.Errorf("type library snapshot: trailing data: %w", err)
	}
	if envelope.SchemaVersion != snapshotSchemaVersion {
		return nil, fmt.Errorf("type library snapshot: unsupported schema version %d", envelope.SchemaVersion)
	}
	if len(envelope.Library) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Library), []byte("null")) {
		return nil, fmt.Errorf("type library snapshot: library payload is empty")
	}
	var library Library
	if err := json.Unmarshal(envelope.Library, &library); err != nil {
		return nil, fmt.Errorf("type library snapshot: decode library: %w", err)
	}
	if err := visitLibraryValues(&library, func(slot *any) error {
		decoded, err := decodeSnapshotValue(*slot)
		if err != nil {
			return err
		}
		*slot = decoded
		return nil
	}); err != nil {
		return nil, err
	}
	if err := library.Validate(); err != nil {
		return nil, fmt.Errorf("type library snapshot: invalid library: %w", err)
	}
	return library.Clone(), nil
}

func visitLibraryValues(library *Library, visit func(*any) error) error {
	if library == nil {
		return fmt.Errorf("type library is nil")
	}
	for i := range library.Constants {
		if err := visit(&library.Constants[i].Value); err != nil {
			return fmt.Errorf("constant %q: %w", library.Constants[i].Name, err)
		}
		for j := range library.Constants[i].Parameters {
			if err := visit(&library.Constants[i].Parameters[j].Default); err != nil {
				return fmt.Errorf("constant %q parameter %q: %w", library.Constants[i].Name, library.Constants[i].Parameters[j].Name, err)
			}
		}
	}
	for i := range library.Variables {
		if err := visit(&library.Variables[i].Value); err != nil {
			return fmt.Errorf("variable %q: %w", library.Variables[i].Name, err)
		}
	}
	for i := range library.Types {
		typ := &library.Types[i]
		for j := range typ.Variables {
			if err := visit(&typ.Variables[j].Value); err != nil {
				return fmt.Errorf("type %q variable %q: %w", typ.Name, typ.Variables[j].Name, err)
			}
		}
		for j := range typ.Members {
			member := &typ.Members[j]
			if err := visit(&member.Value); err != nil {
				return fmt.Errorf("type %q member %q: %w", typ.Name, member.Name, err)
			}
			for k := range member.Parameters {
				if err := visit(&member.Parameters[k].Default); err != nil {
					return fmt.Errorf("type %q member %q parameter %q: %w", typ.Name, member.Name, member.Parameters[k].Name, err)
				}
			}
		}
	}
	return nil
}

func encodeSnapshotValue(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	var typeName string
	switch typed := value.(type) {
	case AutomationValue:
		if err := typed.Validate(); err != nil {
			return nil, fmt.Errorf("invalid Automation VARIANT: %w", err)
		}
		typeName = "automation-variant"
	case string:
		typeName = "string"
	case bool:
		typeName = "bool"
	case int:
		typeName = "int"
	case int8:
		typeName = "int8"
	case int16:
		typeName = "int16"
	case int32:
		typeName = "int32"
	case int64:
		typeName = "int64"
	case uint:
		typeName = "uint"
	case uint8:
		typeName = "uint8"
	case uint16:
		typeName = "uint16"
	case uint32:
		typeName = "uint32"
	case uint64:
		typeName = "uint64"
	case float32:
		typeName = "float32"
	case float64:
		typeName = "float64"
	case time.Time:
		typeName = "time"
	default:
		return nil, fmt.Errorf("unsupported opaque value type %T; provide a portable scalar value", value)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode %s value: %w", typeName, err)
	}
	return encodedValue{Type: typeName, Data: data}, nil
}

func decodeSnapshotValue(value any) (any, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return value, nil
	}
	typeValue, tagged := fields["$go_vba_typelib_value"]
	if !tagged {
		return value, nil
	}
	if len(fields) != 2 {
		return nil, fmt.Errorf("malformed tagged value envelope")
	}
	typeName, ok := typeValue.(string)
	if !ok {
		return nil, fmt.Errorf("tagged value type must be a string")
	}
	dataValue, exists := fields["data"]
	if !exists || dataValue == nil {
		return nil, fmt.Errorf("tagged value payload is missing or null")
	}
	raw, err := json.Marshal(dataValue)
	if err != nil {
		return nil, fmt.Errorf("encode tagged value payload: %w", err)
	}
	var target any
	switch typeName {
	case "automation-variant":
		target = new(AutomationValue)
	case "string":
		target = new(string)
	case "bool":
		target = new(bool)
	case "int":
		target = new(int)
	case "int8":
		target = new(int8)
	case "int16":
		target = new(int16)
	case "int32":
		target = new(int32)
	case "int64":
		target = new(int64)
	case "uint":
		target = new(uint)
	case "uint8":
		target = new(uint8)
	case "uint16":
		target = new(uint16)
	case "uint32":
		target = new(uint32)
	case "uint64":
		target = new(uint64)
	case "float32":
		target = new(float32)
	case "float64":
		target = new(float64)
	case "time":
		target = new(time.Time)
	default:
		return nil, fmt.Errorf("unknown tagged value type %q", typeName)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return nil, fmt.Errorf("decode %s value: %w", typeName, err)
	}
	switch typed := target.(type) {
	case *AutomationValue:
		if err := typed.Validate(); err != nil {
			return nil, fmt.Errorf("invalid Automation VARIANT: %w", err)
		}
		return *typed, nil
	case *string:
		return *typed, nil
	case *bool:
		return *typed, nil
	case *int:
		return *typed, nil
	case *int8:
		return *typed, nil
	case *int16:
		return *typed, nil
	case *int32:
		return *typed, nil
	case *int64:
		return *typed, nil
	case *uint:
		return *typed, nil
	case *uint8:
		return *typed, nil
	case *uint16:
		return *typed, nil
	case *uint32:
		return *typed, nil
	case *uint64:
		return *typed, nil
	case *float32:
		return *typed, nil
	case *float64:
		return *typed, nil
	case *time.Time:
		return *typed, nil
	default:
		return nil, fmt.Errorf("unsupported tagged value target %T", target)
	}
}
