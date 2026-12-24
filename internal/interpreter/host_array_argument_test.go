package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestValidateHostArrayArgumentMetadataForVariantParameter(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 3}, {Lower: 1, Upper: 2}},
	}
	if err := context.validateHostArrayArgumentMetadata(parameter, metadata); err != nil {
		t.Fatalf("valid dynamic Variant array metadata rejected: %v", err)
	}
}


func TestValidateHostArrayArgumentMetadataAcceptsUnallocatedDynamicArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Long"},
		Passing: ast.ByRef,
		Dimensions: []*ast.ArrayBound{{Lower: nil, Upper: nil}},
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: nil,
		Fixed: false,
	}
	if err := ctx.validateHostArrayArgumentMetadata(parameter, metadata); err != nil {
		t.Fatalf("unallocated dynamic Host array metadata rejected: %v", err)
	}
}

func TestValidateHostArrayArgumentMetadataRejectsNonArrayParameter(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}
	err := context.validateHostArrayArgumentMetadata(parameter, runtime.ArrayArgumentMetadata{ElementDefault: runtime.Empty()})
	if err == nil {
		t.Fatal("expected non-array parameter rejection")
	}
}

func TestValidateHostArrayArgumentMetadataChecksDeclaredRank(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
		Dimensions: []*ast.ArrayBound{
			{Lower: nil, Upper: nil},
			{Lower: nil, Upper: nil},
		},
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 4}},
		Fixed: true,
	}
	if err := context.validateHostArrayArgumentMetadata(parameter, metadata); err == nil {
		t.Fatal("expected array rank mismatch")
	}
}

func TestValidateHostArrayArgumentMetadataRejectsFixedArrayForDynamicParameter(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Fixed: true,
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 4}},
	}
	if err := context.validateHostArrayArgumentMetadata(parameter, metadata); err == nil {
		t.Fatal("expected fixed/dynamic declaration mismatch")
	}
}


func TestValidateHostArrayArgumentMetadataChecksEnumDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostEnumArray",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PrivateAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.currentModule = ctx.modules["hostenumarray"]
	parameter := &ast.Parameter{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}
	enumName, identity := ctx.declaredEnumType(parameter.Type)
	if enumName == "" || identity == "" {
		t.Fatalf("failed to resolve Enum declaration identity: %q %q", enumName, identity)
	}
	enumDefault, err := runtime.Long(0).WithEnumType(enumName, identity)
	if err != nil {
		t.Fatal(err)
	}
	base := runtime.ArrayArgumentMetadata{
		ElementDefault: enumDefault,
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		ElementTypeIdentity: identity,
	}
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err != nil {
		t.Fatalf("matching Enum array metadata rejected: %v", err)
	}
	base.ElementDefault, _ = runtime.Long(0).WithEnumType("Mode", "foreign-project.hostenumarray.mode")
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err == nil {
		t.Fatal("accepted expected Enum metadata identity paired with a foreign element default")
	}
	base.ElementDefault, _ = runtime.Long(0).WithEnumType("Mode", identity)
	base.ElementTypeIdentity = "foreign-project.hostenumarray.mode"
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err == nil {
		t.Fatal("accepted same-named Enum array from a different declaration")
	}
	base.ElementTypeIdentity = ""
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err == nil {
		t.Fatal("accepted Enum array metadata without declaration identity")
	}
}

func TestValidateHostArrayArgumentMetadataChecksUDTDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTArray",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.currentModule = ctx.modules["hostudtarray"]
	parameter := &ast.Parameter{Name: "values", Type: udtType("Record"), IsArray: true}
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("failed to resolve UDT declaration identity")
	}
	base := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)}),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		ElementTypeIdentity: identity,
	}
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err != nil {
		t.Fatalf("matching UDT array metadata rejected: %v", err)
	}
	base.ElementDefault = runtime.UserDefinedValueWithIdentity("Record", "foreign-project.hostudtarray.record", map[string]runtime.Variant{"Value": runtime.Long(0)})
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err == nil {
		t.Fatal("accepted expected UDT metadata identity paired with a foreign element default")
	}
	base.ElementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
	base.ElementTypeIdentity = "foreign-project.hostudtarray.record"
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err == nil {
		t.Fatal("accepted same-named UDT array from a different declaration")
	}
	base.ElementTypeIdentity = ""
	if err := ctx.validateHostArrayArgumentMetadata(parameter, base); err == nil {
		t.Fatal("accepted UDT array metadata without declaration identity")
	}
}

func TestEqualHostArrayMetadataRejectsDifferentStorageContracts(t *testing.T) {
	base := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 2}, {Lower: 3, Upper: 5}},
	}
	tests := []struct {
		name string
		change func(*runtime.ArrayArgumentMetadata)
	}{
		{name: "different bounds", change: func(m *runtime.ArrayArgumentMetadata) { m.Bounds[0].Lower = 0 }},
		{name: "different rank", change: func(m *runtime.ArrayArgumentMetadata) { m.Bounds = m.Bounds[:1] }},
		{name: "fixed versus dynamic", change: func(m *runtime.ArrayArgumentMetadata) { m.Fixed = true }},
		{name: "different element subtype", change: func(m *runtime.ArrayArgumentMetadata) { m.ElementDefault = runtime.String("") }},
		{name: "different enum declaration", change: func(m *runtime.ArrayArgumentMetadata) {
			m.ElementDefault, _ = runtime.Long(0).WithEnumType("Mode", "other.project.mode")
			m.ElementTypeIdentity = "other.project.mode"
		}},
		{name: "different object declaration", change: func(m *runtime.ArrayArgumentMetadata) {
			m.ObjectTypeName = "Range"
			m.ObjectTypeIdentity = "other.project.range"
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			other := base.Clone()
			test.change(&other)
			if equalHostArrayMetadata(base, other) {
				t.Fatal("metadata with a different storage contract compared equal")
			}
		})
	}
	if !equalHostArrayMetadata(base, base.Clone()) {
		t.Fatal("identical cloned metadata must compare equal")
	}
}

func TestEqualHostArrayElementDeclarationChecksEnumAndUDTIdentity(t *testing.T) {
	enumValue, err := runtime.Long(0).WithEnumType("Mode", "project.module.mode")
	if err != nil { t.Fatal(err) }
	foreignEnum, err := runtime.Long(0).WithEnumType("OtherMode", "project.module.mode")
	if err != nil { t.Fatal(err) }
	if !equalHostArrayElementDeclaration(enumValue, enumValue.Clone()) { t.Fatal("matching Enum declaration rejected") }
	if equalHostArrayElementDeclaration(enumValue, foreignEnum) { t.Fatal("accepted Enum with matching identity but different declaration name") }

	udtValue := runtime.UserDefinedValueWithIdentity("Record", "project.module.record", map[string]runtime.Variant{"Value": runtime.Long(0)})
	foreignUDTName := runtime.UserDefinedValueWithIdentity("OtherRecord", "project.module.record", map[string]runtime.Variant{"Value": runtime.Long(0)})
	foreignUDTIdentity := runtime.UserDefinedValueWithIdentity("Record", "other.project.record", map[string]runtime.Variant{"Value": runtime.Long(0)})
	if !equalHostArrayElementDeclaration(udtValue, udtValue.Clone()) { t.Fatal("matching UDT declaration rejected") }
	if equalHostArrayElementDeclaration(udtValue, foreignUDTName) { t.Fatal("accepted UDT with matching identity but different declaration name") }
	if equalHostArrayElementDeclaration(udtValue, foreignUDTIdentity) { t.Fatal("accepted UDT with matching name but different identity") }
}

func TestEqualHostArrayMetadataRejectsUDTNameMismatchWithSameIdentity(t *testing.T) {
	identity := "project.module.record"
	base := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{"Value": runtime.Long(0)}),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		ElementTypeIdentity: identity,
	}
	other := base.Clone()
	other.ElementDefault = runtime.UserDefinedValueWithIdentity("OtherRecord", identity, map[string]runtime.Variant{"Value": runtime.Long(0)})
	if equalHostArrayMetadata(base, other) {
		t.Fatal("metadata with the same UDT identity but a different declaration name compared equal")
	}
}


// countingHostArrayReference makes metadata and storage access independently
// observable so preflight tests can prove it never reads or writes Host data.
type countingHostArrayReference struct {
	byRefIdentity string
	arrayIdentity string
	metadata runtime.ArrayArgumentMetadata
	metadataCalls int
	readCalls int
	writeCalls int
}

// identitylessCountingHostArrayReference deliberately does not implement
// runtime.ArrayArgumentReferenceIdentity. Empty identity strings on a type
// that implements that capability are invalid; a genuinely identity-less
// adapter must opt out of cross-wrapper metadata caching entirely.
type identitylessCountingHostArrayReference struct {
	metadata runtime.ArrayArgumentMetadata
	metadataCalls int
	readCalls int
	writeCalls int
}

func (r *identitylessCountingHostArrayReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return runtime.Variant{}, nil
}

func (r *identitylessCountingHostArrayReference) Write(runtime.Variant) error {
	r.writeCalls++
	return nil
}

func (r *identitylessCountingHostArrayReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.metadata.Clone(), nil
}

func (r *countingHostArrayReference) Read() (runtime.Variant, error) {
	r.readCalls++
	return runtime.Variant{}, nil
}

func (r *countingHostArrayReference) Write(runtime.Variant) error {
	r.writeCalls++
	return nil
}

func (r *countingHostArrayReference) ArrayMetadata() (runtime.ArrayArgumentMetadata, error) {
	r.metadataCalls++
	return r.metadata.Clone(), nil
}

func (r *countingHostArrayReference) ArgumentReferenceIdentity() string {
	return r.byRefIdentity
}

func (r *countingHostArrayReference) ArrayStorageIdentity() string {
	return r.arrayIdentity
}

func hostVariantArrayParameter(name string) *ast.Parameter {
	return &ast.Parameter{
		Name: name,
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
	}
}

type preSampledHostArrayIdentityReference struct {
	*countingHostArrayReference
	byRefIdentityCalls int
	arrayIdentityCalls int
}

func (r *preSampledHostArrayIdentityReference) ArgumentReferenceIdentity() string {
	r.byRefIdentityCalls++
	return r.byRefIdentity
}

func (r *preSampledHostArrayIdentityReference) ArrayStorageIdentity() string {
	r.arrayIdentityCalls++
	return r.arrayIdentity
}

func TestSnapshotHostArrayArgumentMetadataUsesPreSampledStorageIdentities(t *testing.T) {
	reference := &preSampledHostArrayIdentityReference{
		countingHostArrayReference: &countingHostArrayReference{
			byRefIdentity: "storage-A",
			arrayIdentity: "storage-A",
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			},
		},
	}
	_, identities, err := (&EvaluationContext{}).snapshotHostArrayArgumentMetadata(
		[]hostArrayMetadataRequest{{
			inputIndex: 0,
			parameter: hostVariantArrayParameter("values"),
			reference: reference,
		}},
		map[int]string{0: "storage-A"},
		map[int]string{0: "storage-A"},
	)
	if err != nil {
		t.Fatalf("snapshot pre-sampled Host array identities: %v", err)
	}
	if reference.byRefIdentityCalls != 0 || reference.arrayIdentityCalls != 0 {
		t.Fatalf("identity callback calls = ByRef:%d array:%d, want 0 for both pre-sampled identities", reference.byRefIdentityCalls, reference.arrayIdentityCalls)
	}
	if reference.metadataCalls != 1 {
		t.Fatalf("metadata callback calls = %d, want 1", reference.metadataCalls)
	}
	if identities[0] != "storage-A" {
		t.Fatalf("returned ByRef identities = %#v, want storage-A", identities)
	}
}

func TestSnapshotHostArrayArgumentMetadataFallsBackForMissingStorageIdentitySnapshot(t *testing.T) {
	reference := &preSampledHostArrayIdentityReference{
		countingHostArrayReference: &countingHostArrayReference{
			byRefIdentity: "storage-A",
			arrayIdentity: "storage-A",
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			},
		},
	}
	_, identities, err := (&EvaluationContext{}).snapshotHostArrayArgumentMetadata(
		[]hostArrayMetadataRequest{{
			inputIndex: 0,
			parameter: hostVariantArrayParameter("values"),
			reference: reference,
		}},
		map[int]string{0: "storage-A"},
		map[int]string{},
	)
	if err != nil {
		t.Fatalf("snapshot Host array with missing storage identity sample: %v", err)
	}
	if reference.byRefIdentityCalls != 0 {
		t.Fatalf("ByRef identity callback calls = %d, want 0 for pre-sampled identity", reference.byRefIdentityCalls)
	}
	if reference.arrayIdentityCalls != 1 {
		t.Fatalf("array identity callback calls = %d, want 1 fallback sample", reference.arrayIdentityCalls)
	}
	if reference.metadataCalls != 1 {
		t.Fatalf("metadata callback calls = %d, want 1", reference.metadataCalls)
	}
	if identities[0] != "storage-A" {
		t.Fatalf("returned ByRef identities = %#v, want storage-A", identities)
	}
}

func TestSnapshotHostArrayArgumentMetadataSamplesSharedStorageOnce(t *testing.T) {
	ctx := &EvaluationContext{}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -2, Upper: 3}},
	}
	first := &countingHostArrayReference{byRefIdentity: "storage-A", arrayIdentity: "storage-A", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "storage-A", arrayIdentity: "storage-A", metadata: metadata}
	snapshots, identities, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("first"), reference: first},
		{inputIndex: 1, parameter: hostVariantArrayParameter("second"), reference: second},
	})
	if err != nil {
		t.Fatalf("snapshot shared Host array metadata: %v", err)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("metadata calls = first:%d second:%d, want 1 and 0", first.metadataCalls, second.metadataCalls)
	}
	if first.readCalls+second.readCalls != 0 || first.writeCalls+second.writeCalls != 0 {
		t.Fatalf("preflight touched Host storage: reads=%d writes=%d", first.readCalls+second.readCalls, first.writeCalls+second.writeCalls)
	}
	if len(snapshots) != 2 || !equalHostArrayMetadata(snapshots[0], snapshots[1]) {
		t.Fatalf("aliased inputs did not receive the same declaration snapshot: %#v", snapshots)
	}
	if identities[0] != "storage-A" || identities[1] != "storage-A" {
		t.Fatalf("cached ByRef identities = %#v", identities)
	}
}

func TestSnapshotHostArrayArgumentMetadataRejectsIdentityMismatchBeforeSampling(t *testing.T) {
	ctx := &EvaluationContext{}
	reference := &countingHostArrayReference{
		byRefIdentity: "scalar-location",
		arrayIdentity: "different-array-location",
		metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)},
	}
	_, _, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{{
		inputIndex: 4,
		parameter: hostVariantArrayParameter("payload"),
		reference: reference,
	}})
	if err == nil {
		t.Fatal("accepted different ByRef and array storage identities")
	}
	if reference.metadataCalls != 0 || reference.readCalls != 0 || reference.writeCalls != 0 {
		t.Fatalf("identity mismatch was detected after Host access: metadata=%d reads=%d writes=%d", reference.metadataCalls, reference.readCalls, reference.writeCalls)
	}
}

func TestSnapshotHostArrayArgumentMetadataRejectsEmptyOptInIdentitiesBeforeSampling(t *testing.T) {
	tests := []struct {
		name string
		byRefIdentity string
		arrayIdentity string
	}{
		{name: "empty array identity", byRefIdentity: "storage-A", arrayIdentity: ""},
		{name: "empty ByRef identity", byRefIdentity: "", arrayIdentity: "storage-A"},
		{name: "both empty", byRefIdentity: "", arrayIdentity: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reference := &countingHostArrayReference{
				byRefIdentity: tc.byRefIdentity,
				arrayIdentity: tc.arrayIdentity,
				metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)},
			}
			_, _, err := (&EvaluationContext{}).snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{{
				inputIndex: 0,
				parameter: hostVariantArrayParameter("values"),
				reference: reference,
			}})
			if err == nil {
				t.Fatal("accepted empty identity from an adapter that opted into shared array identity")
			}
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
			}
			if reference.metadataCalls != 0 || reference.readCalls != 0 || reference.writeCalls != 0 {
				t.Fatalf("invalid identity was detected after Host access: metadata=%d reads=%d writes=%d", reference.metadataCalls, reference.readCalls, reference.writeCalls)
			}
		})
	}
}

// preSampledEmptyIdentityHostArrayReference exposes the identity capability but
// returns an empty identity. The invocation preflight has already sampled it;
// metadata snapshotting must consume that result rather than call the adapter
// callback again.
type preSampledEmptyIdentityHostArrayReference struct {
	*identitylessCountingHostArrayReference
	identityCalls int
}

func (r *preSampledEmptyIdentityHostArrayReference) ArgumentReferenceIdentity() string {
	r.identityCalls++
	return ""
}

func TestSnapshotHostArrayArgumentMetadataDoesNotResampleEmptyIdentity(t *testing.T) {
	reference := &preSampledEmptyIdentityHostArrayReference{
		identitylessCountingHostArrayReference: &identitylessCountingHostArrayReference{
			metadata: runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)},
		},
	}
	_, identities, err := (&EvaluationContext{}).snapshotHostArrayArgumentMetadata(
		[]hostArrayMetadataRequest{{
			inputIndex: 0,
			parameter: hostVariantArrayParameter("values"),
			reference: reference,
		}},
		map[int]string{0: ""},
	)
	if err != nil {
		t.Fatalf("snapshot pre-sampled empty identity: %v", err)
	}
	if reference.identityCalls != 0 {
		t.Fatalf("identity callback calls = %d, want 0 after pre-sampling", reference.identityCalls)
	}
	if reference.metadataCalls != 1 {
		t.Fatalf("metadata callback calls = %d, want 1", reference.metadataCalls)
	}
	if len(identities) != 0 {
		t.Fatalf("pre-sampled empty identity unexpectedly produced alias keys: %#v", identities)
	}
}

func TestSnapshotHostArrayArgumentMetadataDoesNotCacheIdentitylessReferences(t *testing.T) {
	ctx := &EvaluationContext{}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)}
	first := &identitylessCountingHostArrayReference{metadata: metadata}
	second := &identitylessCountingHostArrayReference{metadata: metadata}
	_, identities, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("first"), reference: first},
		{inputIndex: 1, parameter: hostVariantArrayParameter("second"), reference: second},
	})
	if err != nil {
		t.Fatalf("snapshot identity-less references: %v", err)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 1 {
		t.Fatalf("identity-less metadata calls = %d and %d, want one each", first.metadataCalls, second.metadataCalls)
	}
	if len(identities) != 0 {
		t.Fatalf("identity-less references unexpectedly produced alias identities: %#v", identities)
	}
}


func TestSnapshotHostArrayArgumentMetadataValidatesEveryAliasedDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostArrayAliasDeclarations",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PrivateAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.currentModule = ctx.modules["hostarrayaliasdeclarations"]
	enumParameter := &ast.Parameter{Name: "typedValues", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}
	_, enumIdentity := ctx.declaredEnumType(enumParameter.Type)
	if enumIdentity == "" {
		t.Fatal("failed to resolve Enum identity")
	}
	enumDefault, err := runtime.Long(0).WithEnumType("Mode", enumIdentity)
	if err != nil {
		t.Fatal(err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: enumDefault,
		ElementTypeIdentity: enumIdentity,
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
	}
	first := &countingHostArrayReference{byRefIdentity: "shared", arrayIdentity: "shared", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "shared", arrayIdentity: "shared", metadata: metadata}
	_, _, err = ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("variantValues"), reference: first},
		{inputIndex: 1, parameter: enumParameter, reference: second},
	})
	if err != nil {
		t.Fatalf("valid shared metadata rejected by an aliased typed declaration: %v", err)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("metadata calls = %d and %d, want one shared sample", first.metadataCalls, second.metadataCalls)
	}

	foreignDefault, err := runtime.Long(0).WithEnumType("Mode", "foreign.project.mode")
	if err != nil {
		t.Fatal(err)
	}
	foreignMetadata := metadata.Clone()
	foreignMetadata.ElementDefault = foreignDefault
	foreignMetadata.ElementTypeIdentity = "foreign.project.mode"
	first = &countingHostArrayReference{byRefIdentity: "shared", arrayIdentity: "shared", metadata: foreignMetadata}
	second = &countingHostArrayReference{byRefIdentity: "shared", arrayIdentity: "shared", metadata: foreignMetadata}
	_, _, err = ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("variantValues"), reference: first},
		{inputIndex: 1, parameter: enumParameter, reference: second},
	})
	if err == nil {
		t.Fatal("accepted shared metadata that conflicts with the second parameter's Enum declaration")
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("invalid shared metadata sampled more than once: %d and %d", first.metadataCalls, second.metadataCalls)
	}
	if first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
		t.Fatal("declaration validation touched Host array storage")
	}
}

func TestSnapshotHostArrayArgumentMetadataReturnsIndependentClones(t *testing.T) {
	ctx := &EvaluationContext{}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 2}},
	}
	first := &countingHostArrayReference{byRefIdentity: "shared", arrayIdentity: "shared", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "shared", arrayIdentity: "shared", metadata: metadata}
	snapshots, _, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("first"), reference: first},
		{inputIndex: 1, parameter: hostVariantArrayParameter("second"), reference: second},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshots[0].Bounds[0].Lower = 99
	if snapshots[1].Bounds[0].Lower != -1 {
		t.Fatalf("mutating one argument snapshot affected another: %#v", snapshots[1].Bounds)
	}
}


// TestValidateHostArrayReadSnapshotRejectsNonArrayBeforeInvocation covers the
// first staging invariant: a Host reference that advertises array metadata
// must return an actual VBA array value.
func TestValidateHostArrayReadSnapshotRejectsNonArrayBeforeInvocation(t *testing.T) {
	parameter := hostVariantArrayParameter("values")
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)}
	err := validateHostArrayReadSnapshot(parameter, runtime.Long(42), metadata)
	if err == nil {
		t.Fatal("accepted a scalar Host snapshot for an array parameter")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}

// TestValidateHostArrayReadSnapshotHandlesMissingParameterWithoutPanic keeps
// diagnostics deterministic even if an internal caller violates its contract.
func TestValidateHostArrayReadSnapshotHandlesMissingParameterWithoutPanic(t *testing.T) {
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0)}
	err := validateHostArrayReadSnapshot(nil, runtime.Long(42), metadata)
	if err == nil {
		t.Fatal("accepted a scalar Host snapshot without a parameter declaration")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}


// TestValidateHostArrayReadSnapshotRejectsBoundsAndElementSubtypeDrift verifies
// the Host Read value cannot silently diverge from its preflight declaration.
func TestValidateHostArrayReadSnapshotRejectsBoundsAndElementSubtypeDrift(t *testing.T) {
	cases := []struct {
		name string
		metadata runtime.ArrayArgumentMetadata
		value runtime.Variant
	}{
		{
			name: "bounds",
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			},
			value: mustHostTestArray(t, runtime.Long(0), []runtime.ArrayBound{{Lower: 0, Upper: 2}}),
		},
		{
			name: "element subtype",
			metadata: runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Long(0),
				Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			},
			value: mustHostTestArray(t, runtime.String(""), []runtime.ArrayBound{{Lower: 0, Upper: 1}}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateHostArrayReadSnapshot(hostVariantArrayParameter("values"), tc.value, tc.metadata)
			if err == nil {
				t.Fatal("accepted Host Read snapshot with declaration drift")
			}
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
			}
		})
	}
}

func TestEqualHostArrayElementDeclarationComparesEnumPresenceSymmetrically(t *testing.T) {
	enumValue, err := runtime.Long(0).WithEnumType("Mode", "ModuleA.Mode")
	if err != nil {
		t.Fatal(err)
	}
	foreignEnumValue, err := runtime.Long(0).WithEnumType("Mode", "ModuleB.Mode")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		left runtime.Variant
		right runtime.Variant
		want bool
	}{
		{name: "same enum", left: enumValue, right: enumValue, want: true},
		{name: "enum to plain long", left: enumValue, right: runtime.Long(0), want: false},
		{name: "plain long to enum", left: runtime.Long(0), right: enumValue, want: false},
		{name: "foreign enum identity", left: enumValue, right: foreignEnumValue, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := equalHostArrayElementDeclaration(tc.left, tc.right); got != tc.want {
				t.Fatalf("equalHostArrayElementDeclaration() = %v, want %v", got, tc.want)
			}
		})
	}
}

func mustHostTestArray(t *testing.T, elementDefault runtime.Variant, bounds []runtime.ArrayBound) runtime.Variant {
	t.Helper()
	value, err := runtime.ArrayWithBounds(bounds, elementDefault)
	if err != nil {
		t.Fatalf("create Host test array: %v", err)
	}
	return value
}


func TestInvokeHostProcedureRejectsForeignProjectEnumArrayBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity("guid:{host-enum-owner}"); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "HostEnumOwner",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			procedure("AcceptModes", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: &ast.TypeReference{Name: "Mode"}, Passing: ast.ByRef, IsArray: true},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	parameter := &ast.TypeReference{Name: "Mode"}
	enumName, expectedIdentity := ctx.declaredEnumType(parameter)
	if enumName == "" || expectedIdentity == "" {
		t.Fatalf("resolve owner Enum identity = %q/%q", enumName, expectedIdentity)
	}
	foreignIdentity := "guid:{different-host-project}.hostenumowner.mode"
	foreignDefault, err := runtime.Long(0).WithEnumType(enumName, foreignIdentity)
	if err != nil {
		t.Fatal(err)
	}
	reference := &countingHostArrayReference{
		byRefIdentity: "foreign-enum-array",
		arrayIdentity: "foreign-enum-array",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: foreignDefault,
			ElementTypeIdentity: foreignIdentity,
			Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 1}},
		},
	}
	_, _, err = ctx.InvokePublicProcedureWithHostArguments("HostEnumOwner", "AcceptModes", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("accepted a same-named Enum array from another project")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if reference.metadataCalls != 1 {
		t.Fatalf("metadata calls = %d, want one declaration snapshot", reference.metadataCalls)
	}
	if reference.readCalls != 0 || reference.writeCalls != 0 {
		t.Fatalf("foreign Enum was rejected after Host storage access: reads=%d writes=%d", reference.readCalls, reference.writeCalls)
	}
}

func TestInvokeHostProcedureRejectsForeignProjectUDTArrayBeforeRead(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetProjectIdentity("guid:{host-udt-owner}"); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "HostUDTOwner",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			procedure("AcceptRecords", ast.SubProcedure, []*ast.Parameter{
				{Name: "values", Type: udtType("Record"), Passing: ast.ByRef, IsArray: true},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	expectedIdentity := ctx.userTypeIdentity("Record")
	if expectedIdentity == "" {
		t.Fatal("owner UDT declaration identity is empty")
	}
	foreignIdentity := "guid:{different-host-project}.hostudtowner.record"
	foreignDefault := runtime.UserDefinedValueWithIdentity("Record", foreignIdentity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	reference := &countingHostArrayReference{
		byRefIdentity: "foreign-udt-array",
		arrayIdentity: "foreign-udt-array",
		metadata: runtime.ArrayArgumentMetadata{
			ElementDefault: foreignDefault,
			ElementTypeIdentity: foreignIdentity,
			Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 1}},
		},
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostUDTOwner", "AcceptRecords", []HostCallArgument{
		{Value: runtime.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("accepted a same-named UDT array from another project")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
	if reference.metadataCalls != 1 {
		t.Fatalf("metadata calls = %d, want one declaration snapshot", reference.metadataCalls)
	}
	if reference.readCalls != 0 || reference.writeCalls != 0 {
		t.Fatalf("foreign UDT was rejected after Host storage access: reads=%d writes=%d", reference.readCalls, reference.writeCalls)
	}
}


func TestSnapshotHostArrayMetadataCacheCannotHideForeignProjectEnumAlias(t *testing.T) {
	newContext := func(t *testing.T, projectID string) *EvaluationContext {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(projectID); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "AliasEnumProject",
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		return ctx
	}
	owner := newContext(t, "guid:{alias-enum-owner}")
	foreign := newContext(t, "guid:{alias-enum-foreign}")
	parameter := &ast.Parameter{Name: "typedValues", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}
	foreignName, foreignIdentity := foreign.declaredEnumType(parameter.Type)
	if foreignName == "" || foreignIdentity == "" {
		t.Fatalf("resolve foreign Enum declaration: %q/%q", foreignName, foreignIdentity)
	}
	foreignDefault, err := runtime.Long(0).WithEnumType(foreignName, foreignIdentity)
	if err != nil {
		t.Fatal(err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: foreignDefault,
		ElementTypeIdentity: foreignIdentity,
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 2}},
	}
	first := &countingHostArrayReference{byRefIdentity: "aliased-enum", arrayIdentity: "aliased-enum", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "aliased-enum", arrayIdentity: "aliased-enum", metadata: metadata}
	_, _, err = owner.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("untypedAlias"), reference: first},
		{inputIndex: 1, parameter: parameter, reference: second},
	})
	if err == nil {
		t.Fatal("shared metadata cache hid the foreign Enum declaration from the typed alias")
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("shared metadata sampling = %d/%d, want one cached sample", first.metadataCalls, second.metadataCalls)
	}
	if first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
		t.Fatal("foreign Enum alias preflight touched Host storage")
	}
}

func TestSnapshotHostArrayMetadataCacheCannotHideForeignProjectUDTAlias(t *testing.T) {
	newContext := func(t *testing.T, projectID string) *EvaluationContext {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.SetProjectIdentity(projectID); err != nil {
			t.Fatal(err)
		}
		module := &ast.Module{
			Name: "AliasUDTProject",
			Declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
		return ctx
	}
	owner := newContext(t, "guid:{alias-udt-owner}")
	foreign := newContext(t, "guid:{alias-udt-foreign}")
	parameter := &ast.Parameter{Name: "typedValues", Type: udtType("Record"), IsArray: true}
	foreignIdentity := foreign.userTypeIdentity("Record")
	if foreignIdentity == "" {
		t.Fatal("foreign UDT declaration identity is empty")
	}
	foreignDefault := runtime.UserDefinedValueWithIdentity("Record", foreignIdentity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: foreignDefault,
		ElementTypeIdentity: foreignIdentity,
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 2}},
	}
	first := &countingHostArrayReference{byRefIdentity: "aliased-udt", arrayIdentity: "aliased-udt", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "aliased-udt", arrayIdentity: "aliased-udt", metadata: metadata}
	_, _, err := owner.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("untypedAlias"), reference: first},
		{inputIndex: 1, parameter: parameter, reference: second},
	})
	if err == nil {
		t.Fatal("shared metadata cache hid the foreign UDT declaration from the typed alias")
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("shared metadata sampling = %d/%d, want one cached sample", first.metadataCalls, second.metadataCalls)
	}
	if first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
		t.Fatal("foreign UDT alias preflight touched Host storage")
	}
}

func TestSnapshotHostArrayMetadataCacheAcceptsSharedPublicEnumAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SharedAliasEnum",
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	parameter := &ast.Parameter{Name: "typedValues", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}
	name, identity := ctx.declaredEnumType(parameter.Type)
	defaultValue, err := runtime.Long(0).WithEnumType(name, identity)
	if err != nil {
		t.Fatal(err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: defaultValue,
		ElementTypeIdentity: identity,
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 1}},
	}
	first := &countingHostArrayReference{byRefIdentity: "shared-public-enum", arrayIdentity: "shared-public-enum", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "shared-public-enum", arrayIdentity: "shared-public-enum", metadata: metadata}
	snapshots, _, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("untypedAlias"), reference: first},
		{inputIndex: 1, parameter: parameter, reference: second},
	})
	if err != nil {
		t.Fatalf("same declaration through a shared Host alias rejected: %v", err)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("shared metadata sampling = %d/%d, want one cached sample", first.metadataCalls, second.metadataCalls)
	}
	if len(snapshots) != 2 || !equalHostArrayMetadata(snapshots[0], snapshots[1]) {
		t.Fatal("shared Public Enum aliases did not receive equivalent metadata snapshots")
	}
	if first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
		t.Fatal("metadata preflight unexpectedly touched Host storage")
	}
}


func TestSnapshotHostArrayMetadataCacheAcceptsSharedPublicUDTAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SharedAliasUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	parameter := &ast.Parameter{Name: "typedValues", Type: udtType("Record"), IsArray: true}
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("Public UDT declaration identity is empty")
	}
	defaultValue := runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: defaultValue,
		ElementTypeIdentity: identity,
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 1}},
	}
	first := &countingHostArrayReference{byRefIdentity: "shared-public-udt", arrayIdentity: "shared-public-udt", metadata: metadata}
	second := &countingHostArrayReference{byRefIdentity: "shared-public-udt", arrayIdentity: "shared-public-udt", metadata: metadata}
	snapshots, _, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
		{inputIndex: 0, parameter: hostVariantArrayParameter("untypedAlias"), reference: first},
		{inputIndex: 1, parameter: parameter, reference: second},
	})
	if err != nil {
		t.Fatalf("same Public UDT declaration through shared Host alias rejected: %v", err)
	}
	if first.metadataCalls != 1 || second.metadataCalls != 0 {
		t.Fatalf("shared metadata sampling = %d/%d, want one cached sample", first.metadataCalls, second.metadataCalls)
	}
	if len(snapshots) != 2 || !equalHostArrayMetadata(snapshots[0], snapshots[1]) {
		t.Fatal("shared Public UDT aliases did not receive equivalent metadata snapshots")
	}
	if first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
		t.Fatal("metadata preflight unexpectedly touched Host storage")
	}
}

func TestSnapshotHostArrayMetadataValidatesTypedDeclarationBeforeVariantAlias(t *testing.T) {
	for _, kind := range []string{"Enum", "UDT"} {
		t.Run(kind, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "TypedFirst" + kind}
			var parameter *ast.Parameter
			if kind == "Enum" {
				module.Declarations = []ast.Declaration{
					&ast.EnumDeclaration{Name: "Mode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				}
				parameter = &ast.Parameter{Name: "typedValues", Type: &ast.TypeReference{Name: "Mode"}, IsArray: true}
			} else {
				module.Declarations = []ast.Declaration{
					&ast.UserTypeDeclaration{Name: "Record", Access: ast.PublicAccess, Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
				}
				parameter = &ast.Parameter{Name: "typedValues", Type: udtType("Record"), IsArray: true}
			}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			var identity string
			var elementDefault runtime.Variant
			if kind == "Enum" {
				_, identity = ctx.declaredEnumType(parameter.Type)
				var err error
				elementDefault, err = runtime.Long(0).WithEnumType("Mode", identity)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				identity = ctx.userTypeIdentity("Record")
				elementDefault = runtime.UserDefinedValueWithIdentity("Record", identity, map[string]runtime.Variant{
					"Value": runtime.Long(0),
				})
			}
			if identity == "" {
				t.Fatal("declaration identity is empty")
			}
			metadata := runtime.ArrayArgumentMetadata{
				ElementDefault: elementDefault,
				ElementTypeIdentity: identity,
				Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
			}
			first := &countingHostArrayReference{byRefIdentity: "typed-first-" + kind, arrayIdentity: "typed-first-" + kind, metadata: metadata}
			second := &countingHostArrayReference{byRefIdentity: "typed-first-" + kind, arrayIdentity: "typed-first-" + kind, metadata: metadata}
			snapshots, _, err := ctx.snapshotHostArrayArgumentMetadata([]hostArrayMetadataRequest{
				{inputIndex: 0, parameter: parameter, reference: first},
				{inputIndex: 1, parameter: hostVariantArrayParameter("variantAlias"), reference: second},
			})
			if err != nil {
				t.Fatalf("typed-first alias rejected: %v", err)
			}
			if first.metadataCalls != 1 || second.metadataCalls != 0 {
				t.Fatalf("metadata sampling = %d/%d, want one cached sample", first.metadataCalls, second.metadataCalls)
			}
			if len(snapshots) != 2 || !equalHostArrayMetadata(snapshots[0], snapshots[1]) {
				t.Fatal("typed-first aliases did not receive equivalent snapshots")
			}
			if first.readCalls+second.readCalls+first.writeCalls+second.writeCalls != 0 {
				t.Fatal("typed-first metadata preflight touched Host storage")
			}
		})
	}
}


func TestValidateHostArrayArgumentMetadataChecksUDTElementFieldStructure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostUDTArrayShape",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
				udtField("Name", "String"),
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.currentModule = ctx.modules["hostudtarrayshape"]
	parameter := &ast.Parameter{Name: "values", Type: udtType("Record"), IsArray: true}
	identity := ctx.userTypeIdentity("Record")
	if identity == "" {
		t.Fatal("UDT declaration identity is empty")
	}
	makeMetadata := func(fields map[string]runtime.Variant) runtime.ArrayArgumentMetadata {
		return runtime.ArrayArgumentMetadata{
			ElementDefault: runtime.UserDefinedValueWithIdentity("Record", identity, fields),
			ElementTypeIdentity: identity,
			Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
		}
	}
	valid := makeMetadata(map[string]runtime.Variant{
		"Count": runtime.Long(0),
		"Name": runtime.String(""),
	})
	if err := ctx.validateHostArrayArgumentMetadata(parameter, valid); err != nil {
		t.Fatalf("valid UDT element default rejected: %v", err)
	}
	cases := []struct {
		name string
		metadata runtime.ArrayArgumentMetadata
	}{
		{name: "missing field", metadata: makeMetadata(map[string]runtime.Variant{"Count": runtime.Long(0)})},
		{name: "wrong field subtype", metadata: makeMetadata(map[string]runtime.Variant{
			"Count": runtime.String("not a Long"),
			"Name": runtime.String(""),
		})},
		{name: "unexpected field", metadata: makeMetadata(map[string]runtime.Variant{
			"Count": runtime.Long(0),
			"Name": runtime.String(""),
			"Extra": runtime.Long(1),
		})},
		{name: "case-insensitive field names", metadata: makeMetadata(map[string]runtime.Variant{
			"count": runtime.Long(0),
			"name": runtime.String(""),
		})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ctx.validateHostArrayArgumentMetadata(parameter, tc.metadata)
			if tc.name == "case-insensitive field names" {
				if err != nil {
					t.Fatalf("case-insensitive UDT field names rejected: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("accepted UDT element default with incompatible field structure")
			}
		})
	}
}


func TestEqualHostUDTDeclarationShapeRecursesThroughArrayFields(t *testing.T) {
	inner := runtime.UserDefinedValueWithIdentity("Child", "child-project-a", map[string]runtime.Variant{
		"Value": runtime.Long(0),
	})
	expected := runtime.UserDefinedValueWithIdentity("Parent", "parent-project", map[string]runtime.Variant{
		"Children": runtime.UnallocatedArrayWithDefault(inner),
	})
	validInner := runtime.UserDefinedValueWithIdentity("Child", "child-project-a", map[string]runtime.Variant{
		"Value": runtime.Long(1),
	})
	valid := runtime.UserDefinedValueWithIdentity("Parent", "parent-project", map[string]runtime.Variant{
		"Children": runtime.UnallocatedArrayWithDefault(validInner),
	})
	if !equalHostUDTDeclarationShape(expected, valid) {
		t.Fatal("matching nested UDT array declaration shape was rejected")
	}
	foreignInner := runtime.UserDefinedValueWithIdentity("Child", "child-project-b", map[string]runtime.Variant{
		"Value": runtime.Long(1),
	})
	foreign := runtime.UserDefinedValueWithIdentity("Parent", "parent-project", map[string]runtime.Variant{
		"Children": runtime.UnallocatedArrayWithDefault(foreignInner),
	})
	if equalHostUDTDeclarationShape(expected, foreign) {
		t.Fatal("nested UDT array with foreign declaration identity was accepted")
	}
	wrongElementKind := runtime.UserDefinedValueWithIdentity("Parent", "parent-project", map[string]runtime.Variant{
		"Children": runtime.UnallocatedArrayWithDefault(runtime.String("not a Child")),
	})
	if equalHostUDTDeclarationShape(expected, wrongElementKind) {
		t.Fatal("nested UDT array with incompatible element default was accepted")
	}
}

func TestEqualHostUDTDeclarationShapePreservesEnumIdentityThroughNestedArrays(t *testing.T) {
	wantEnum, err := runtime.Long(0).WithEnumType("Color", "enum-project-a")
	if err != nil {
		t.Fatal(err)
	}
	gotEnum, err := runtime.Long(1).WithEnumType("Color", "enum-project-a")
	if err != nil {
		t.Fatal(err)
	}
	foreignEnum, err := runtime.Long(1).WithEnumType("Color", "enum-project-b")
	if err != nil {
		t.Fatal(err)
	}
	makeParent := func(element runtime.Variant) runtime.Variant {
		return runtime.UserDefinedValueWithIdentity("Palette", "palette-project", map[string]runtime.Variant{
			"Rows": runtime.UnallocatedArrayWithDefault(runtime.UnallocatedArrayWithDefault(element)),
		})
	}

	if !equalHostUDTDeclarationShape(makeParent(wantEnum), makeParent(gotEnum)) {
		t.Fatal("matching Enum identity through nested array defaults was rejected")
	}
	if equalHostUDTDeclarationShape(makeParent(wantEnum), makeParent(foreignEnum)) {
		t.Fatal("nested array default with a foreign Enum declaration identity was accepted")
	}
	unannotated := makeParent(runtime.Long(1))
	if equalHostUDTDeclarationShape(makeParent(wantEnum), unannotated) {
		t.Fatal("nested array default that drops the declared Enum annotation was accepted")
	}
}

func TestValidateHostArrayReadSnapshotRejectsNestedUDTArrayBoundsDrift(t *testing.T) {
	expectedChildren, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 1}},
		runtime.Long(0),
	)
	if err != nil {
		t.Fatal(err)
	}
	actualChildren, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 1, Upper: 2}},
		runtime.Long(0),
	)
	if err != nil {
		t.Fatal(err)
	}
	expectedParent := runtime.UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]runtime.Variant{
		"Children": expectedChildren,
	})
	actualParent := runtime.UserDefinedValueWithIdentity("Parent", "project.Parent", map[string]runtime.Variant{
		"Children": actualChildren,
	})
	outerBounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	value := mustHostTestArray(t, actualParent, outerBounds)
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: expectedParent,
		Bounds: outerBounds,
	}

	err = validateHostArrayReadSnapshot(hostVariantArrayParameter("values"), value, metadata)
	if err == nil {
		t.Fatal("accepted Host array snapshot with nested UDT array bounds drift")
	}
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("error = %v, want ErrUnsupportedArgument", err)
	}
}


func TestValidateHostArgumentAliasShapesRejectsScalarArrayCollision(t *testing.T) {
	tests := []struct {
		name       string
		parameters []*ast.Parameter
		positions  []int
		wantErr    bool
	}{
		{
			name: "scalar aliases",
			parameters: []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "right", Type: &ast.TypeReference{Name: "Integer"}, Passing: ast.ByRef},
			},
			positions: []int{0, 1},
		},
		{
			name: "array aliases",
			parameters: []*ast.Parameter{
				{Name: "left", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true},
				{Name: "right", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, Dimensions: []*ast.ArrayBound{{}}},
			},
			positions: []int{0, 1},
		},
		{
			name: "scalar then array",
			parameters: []*ast.Parameter{
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "array", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true},
			},
			positions: []int{0, 1},
			wantErr: true,
		},
		{
			name: "array then scalar",
			parameters: []*ast.Parameter{
				{Name: "array", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true},
				{Name: "scalar", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			},
			positions: []int{0, 1},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateHostArgumentAliasShapes(test.parameters, test.positions, map[int]string{
				0: "shared-host-location",
				1: "shared-host-location",
			})
			if test.wantErr && (err == nil || !errors.Is(err, ErrUnsupportedArgument)) {
				t.Fatalf("validation error = %v, want ErrUnsupportedArgument", err)
			}
			if !test.wantErr && err != nil {
				t.Fatalf("compatible alias shape rejected: %v", err)
			}
		})
	}
}
