package interpreter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// collidingAutomationIdentity deliberately formats distinct comparable values
// identically. Adapter identities are equality keys, not display strings.
type collidingAutomationIdentity int

func (collidingAutomationIdentity) Format(state fmt.State, verb rune) {
	_, _ = fmt.Fprint(state, "same-identity")
}

type automationEventIdentityCollisionReference struct {
	identity any
}

func (r *automationEventIdentityCollisionReference) Read() (runtime.Variant, error) {
	return runtime.Long(1), nil
}

func (r *automationEventIdentityCollisionReference) Write(runtime.Variant) error {
	return nil
}

func (r *automationEventIdentityCollisionReference) AutomationEventReferenceIdentity() any {
	return r.identity
}

func TestAutomationEventStagedReferenceIdentityDoesNotUseFormattedHostIdentity(t *testing.T) {
	first := &automationEventIdentityCollisionReference{identity: collidingAutomationIdentity(1)}
	distinct := &automationEventIdentityCollisionReference{identity: collidingAutomationIdentity(2)}
	thirdAlias := &automationEventIdentityCollisionReference{identity: collidingAutomationIdentity(1)}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "distinct", Passing: ast.ByRef},
		{Name: "thirdAlias", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: first},
		{Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: distinct},
		{Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: thirdAlias},
	}

	staged, err := automationEventStagedReferences("Source", "Changed", parameters, source)
	if err != nil {
				t.Fatalf("stage event references: %v", err)
			}
	if staged[0] == nil || staged[1] == nil || staged[2] == nil {
		t.Fatal("expected writable staged references for all arguments")
	}
	identityOf := func(reference runtime.ArgumentReference) string {
		identified, ok := reference.(interface{ ArgumentReferenceIdentity() string })
		if !ok {
			t.Fatal("staged reference does not expose its invocation identity")
		}
		return identified.ArgumentReferenceIdentity()
	}
	firstIdentity := identityOf(staged[0])
	distinctIdentity := identityOf(staged[1])
	aliasIdentity := identityOf(staged[2])
	if firstIdentity == distinctIdentity {
		t.Fatalf("distinct host locations share staged identity %q", firstIdentity)
	}
	if firstIdentity != aliasIdentity {
		t.Fatalf("aliased host locations have identities %q and %q", firstIdentity, aliasIdentity)
	}

	if err := staged[0].Write(runtime.Long(9)); err != nil {
		t.Fatalf("write first staged alias: %v", err)
	}
	gotAlias, err := staged[2].Read()
	if err != nil {
		t.Fatalf("read third staged alias: %v", err)
	}
	if value, _ := gotAlias.Int64(); value != 9 {
		t.Fatalf("third alias sees %v; want shared value 9", gotAlias)
	}
	gotDistinct, err := staged[1].Read()
	if err != nil {
		t.Fatalf("read distinct staged reference: %v", err)
	}
	if value, _ := gotDistinct.Int64(); value != 1 {
		t.Fatalf("distinct reference sees %v; want independent value 1", gotDistinct)
	}
}


type typedNilAutomationIdentity struct{}

func TestAutomationEventReferenceKeyRejectsTypedNilStableIdentity(t *testing.T) {
	var nilIdentity *typedNilAutomationIdentity
	first := &automationEventIdentityCollisionReference{identity: nilIdentity}
	second := &automationEventIdentityCollisionReference{identity: nilIdentity}

	firstKey, firstOK := automationEventReferenceKeyFor(first)
	secondKey, secondOK := automationEventReferenceKeyFor(second)
	if !firstOK || !secondOK {
		t.Fatal("comparable reference handles should remain usable as fallback identities")
	}
	if firstKey.kind != 2 || secondKey.kind != 2 {
		t.Fatalf("typed-nil stable identity was accepted: kinds %d and %d", firstKey.kind, secondKey.kind)
	}
	if firstKey == secondKey {
		t.Fatal("distinct reference handles with typed-nil stable identities were merged")
	}
}


func TestAutomationEventReferenceKeyRejectsTypedNilDispatchReference(t *testing.T) {
	var nilReference *automationEventIdentityCollisionReference
	var reference runtime.DispatchReference = nilReference

	if !isNilAutomationDispatchReference(reference) {
		t.Fatal("typed-nil DispatchReference must be treated as nil")
	}
	if _, ok := automationEventReferenceKeyFor(reference); ok {
		t.Fatal("typed-nil DispatchReference must not produce an identity key")
	}
}

func TestAutomationEventWriteBackReportsTypedNilDispatchReference(t *testing.T) {
	var nilReference *automationEventIdentityCollisionReference
	var reference runtime.DispatchReference = nilReference
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	source := []runtime.AutomationEventArgument{{
		Name: "value", Value: runtime.Long(1), ByReference: true,
		Direction: "inout", Reference: reference,
	}}
	updated := []HostCallArgument{{Value: runtime.Long(2)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected typed-nil reference write-back to fail")
	}
	if !strings.Contains(err.Error(), "nil Automation reference") {
		t.Fatalf("unexpected error: %v", err)
	}
}


type automationEventWriteBackReference struct {
	name string
	value runtime.Variant
	writes *[]string
	failValue int64
	failCount int
}

func (r *automationEventWriteBackReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *automationEventWriteBackReference) Write(value runtime.Variant) error {
	number, _ := value.Int64()
	*r.writes = append(*r.writes, fmt.Sprintf("%s:%d", r.name, number))
	if r.failCount > 0 && number == r.failValue {
		r.failCount--
		return fmt.Errorf("%s rejected %d", r.name, number)
	}
	r.value = value.Clone()
	return nil
}

func (r *automationEventWriteBackReference) AutomationEventReferenceIdentity() any {
	return r.name
}

func TestAutomationEventWriteBackRollsBackFailedAndPriorWritesInReverseOrder(t *testing.T) {
	var writes []string
	first := &automationEventWriteBackReference{name: "first", value: runtime.Long(1), writes: &writes}
	second := &automationEventWriteBackReference{name: "second", value: runtime.Long(2), writes: &writes, failValue: 20, failCount: 1}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(2), ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(10)}, {Value: runtime.Long(20)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected second write-back to fail")
	}
	if got, _ := first.value.Int64(); got != 1 {
		t.Fatalf("first reference = %d; want rollback to 1", got)
	}
	if got, _ := second.value.Int64(); got != 2 {
		t.Fatalf("second reference = %d; want rollback to 2", got)
	}
	want := []string{"first:10", "second:20", "second:2", "first:1"}
	if len(writes) != len(want) {
		t.Fatalf("write sequence = %v; want %v", writes, want)
	}
	for i := range want {
		if writes[i] != want[i] {
			t.Fatalf("write sequence = %v; want %v", writes, want)
		}
	}
}


func TestAutomationEventWriteBackReportsRollbackFailure(t *testing.T) {
	var writes []string
	first := &automationEventWriteBackReference{name: "first", value: runtime.Long(1), writes: &writes, failValue: 1, failCount: 1}
	second := &automationEventWriteBackReference{name: "second", value: runtime.Long(2), writes: &writes, failValue: 20, failCount: 1}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(2), ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(10)}, {Value: runtime.Long(20)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected write-back and rollback failure")
	}
	if !strings.Contains(err.Error(), "rollback incomplete") || !strings.Contains(err.Error(), "first rejected 1") {
		t.Fatalf("rollback failure was not preserved: %v", err)
	}
	want := []string{"first:10", "second:20", "second:2", "first:1"}
	if len(writes) != len(want) {
		t.Fatalf("write sequence = %v; want %v", writes, want)
	}
	for i := range want {
		if writes[i] != want[i] {
			t.Fatalf("write sequence = %v; want %v", writes, want)
		}
	}
}


type automationEventSharedStorage struct {
	value runtime.Variant
	reads int
	writes int
	writeValues []int64
	failNextWrite bool
}

type automationEventSharedReference struct {
	identity string
	storage *automationEventSharedStorage
}

func (r *automationEventSharedReference) Read() (runtime.Variant, error) {
	r.storage.reads++
	return r.storage.value.Clone(), nil
}

func (r *automationEventSharedReference) Write(value runtime.Variant) error {
	number, _ := value.Int64()
	r.storage.writes++
	r.storage.writeValues = append(r.storage.writeValues, number)
	r.storage.value = value.Clone()
	if r.storage.failNextWrite {
		r.storage.failNextWrite = false
		return fmt.Errorf("simulated partial write failure")
	}
	return nil
}

func (r *automationEventSharedReference) AutomationEventReferenceIdentity() any {
	return r.identity
}

func TestAutomationEventWriteBackCommitsAliasedWrappersOnce(t *testing.T) {
	storage := &automationEventSharedStorage{value: runtime.Long(5)}
	first := &automationEventSharedReference{identity: "same-location", storage: storage}
	second := &automationEventSharedReference{identity: "same-location", storage: storage}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(5), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(5), ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(10)}, {Value: runtime.Long(20)}}

	if err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated); err != nil {
		t.Fatalf("write-back failed: %v", err)
	}
	if storage.reads != 1 {
		t.Fatalf("shared location was snapshotted %d times; want 1", storage.reads)
	}
	if storage.writes != 1 {
		t.Fatalf("shared location was written %d times; want 1", storage.writes)
	}
	if got, _ := storage.value.Int64(); got != 20 {
		t.Fatalf("shared location = %d; want final alias value 20", got)
	}
	if len(storage.writeValues) != 1 || storage.writeValues[0] != 20 {
		t.Fatalf("write values = %v; want [20]", storage.writeValues)
	}
}


func TestAutomationEventWriteBackRollsBackAliasedWrappersOnce(t *testing.T) {
	storage := &automationEventSharedStorage{value: runtime.Long(5), failNextWrite: true}
	first := &automationEventSharedReference{identity: "same-location", storage: storage}
	second := &automationEventSharedReference{identity: "same-location", storage: storage}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(5), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(5), ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(10)}, {Value: runtime.Long(20)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil {
		t.Fatal("expected partial write failure")
	}
	if storage.reads != 1 {
		t.Fatalf("shared location was snapshotted %d times; want 1", storage.reads)
	}
	if storage.writes != 2 {
		t.Fatalf("shared location received %d writes; want failed update plus one rollback", storage.writes)
	}
	if got, _ := storage.value.Int64(); got != 5 {
		t.Fatalf("shared location = %d after rollback; want 5", got)
	}
	want := []int64{20, 5}
	if len(storage.writeValues) != len(want) {
		t.Fatalf("write values = %v; want %v", storage.writeValues, want)
	}
	for i := range want {
		if storage.writeValues[i] != want[i] {
			t.Fatalf("write values = %v; want %v", storage.writeValues, want)
		}
	}
}


type automationEventLifecycleReference struct {
	value runtime.Variant
	identity string
	checks int
	expireAt int
	reads int
	writes int
}

func (r *automationEventLifecycleReference) Read() (runtime.Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *automationEventLifecycleReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func (r *automationEventLifecycleReference) AutomationEventReferenceIdentity() any {
	return r.identity
}

func (r *automationEventLifecycleReference) ValidateDispatchReference() error {
	r.checks++
	if r.expireAt > 0 && r.checks >= r.expireAt {
		return fmt.Errorf("event reference scope expired")
	}
	return nil
}

func TestAutomationEventWriteBackRejectsExpiredReferenceBeforeSnapshot(t *testing.T) {
	ref := &automationEventLifecycleReference{value: runtime.Long(1), identity: "event-expired-before-snapshot", expireAt: 1}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	source := []runtime.AutomationEventArgument{{Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: ref}}
	updated := []HostCallArgument{{Value: runtime.Long(2)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("write-back error = %v, want expired-reference diagnostic", err)
	}
	if ref.reads != 0 || ref.writes != 0 {
		t.Fatalf("expired reference calls = reads %d, writes %d; want (0, 0)", ref.reads, ref.writes)
	}
}

func TestAutomationEventWriteBackRejectsReferenceExpiredAfterSnapshot(t *testing.T) {
	ref := &automationEventLifecycleReference{value: runtime.Long(1), identity: "event-expires-before-write", expireAt: 2}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	source := []runtime.AutomationEventArgument{{Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: ref}}
	updated := []HostCallArgument{{Value: runtime.Long(2)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("write-back error = %v, want expired-reference diagnostic", err)
	}
	if ref.reads != 1 || ref.writes != 0 {
		t.Fatalf("reference calls = reads %d, writes %d; want (1, 0)", ref.reads, ref.writes)
	}
	if got, _ := ref.value.Int64(); got != 1 {
		t.Fatalf("expired reference storage changed to %d, want 1", got)
	}
}


func TestAutomationEventStagingOnlyCreatesWritableReferencesForPresentByRefArguments(t *testing.T) {
	cases := []struct {
		name      string
		passing   ast.PassingMode
		missing   bool
		direction string
		byRef     bool
		want      bool
	}{
		{name: "ByRef inout", passing: ast.ByRef, direction: "inout", byRef: true, want: true},
		{name: "ByRef out", passing: ast.ByRef, direction: "out", byRef: true, want: true},
		{name: "ByVal host reference", passing: ast.ByVal, direction: "inout", byRef: true},
		{name: "missing optional ByRef", passing: ast.ByRef, missing: true, direction: "inout", byRef: true},
		{name: "input-only ByRef", passing: ast.ByRef, direction: "in", byRef: true},
		{name: "host says not by reference", passing: ast.ByRef, direction: "inout"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			reference := &automationEventIdentityCollisionReference{identity: "shared"}
			parameters := []*ast.Parameter{{Name: "value", Passing: test.passing, Optional: test.missing}}
			source := []runtime.AutomationEventArgument{{
				Name: "value", Value: runtime.Long(7), Missing: test.missing,
				ByReference: test.byRef, Direction: test.direction, Reference: reference,
			}}
			staged, err := automationEventStagedReferences("Source", "Changed", parameters, source)
			if err != nil { t.Fatalf("stage event references: %v", err) }
			if (staged[0] != nil) != test.want {
				t.Fatalf("staged reference = %v, want present=%v", staged[0] != nil, test.want)
			}
		})
	}
}


func TestAutomationEventStagingRejectsExpiredReferenceBeforeHandlerInvocation(t *testing.T) {
	ref := &automationEventLifecycleReference{
		value: runtime.Long(1), identity: "event-expired-before-handler", expireAt: 1,
	}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	source := []runtime.AutomationEventArgument{{
		Name: "value", Value: runtime.Long(1), ByReference: true,
		Direction: "inout", Reference: ref,
	}}
	staged, err := automationEventStagedReferences("Widget", "Changed", parameters, source)
	if err == nil || !strings.Contains(err.Error(), "before handler invocation") {
		t.Fatalf("staging error = %v, want expired-reference preflight error", err)
	}
	if staged != nil {
		t.Fatalf("staged references = %v, want nil on preflight failure", staged)
	}
	if ref.reads != 0 || ref.writes != 0 {
		t.Fatalf("expired reference accessed: reads=%d writes=%d; want neither", ref.reads, ref.writes)
	}
}


func TestAutomationEventWriteBackRejectsIncompleteResultsBeforeAccessingReferences(t *testing.T) {
	ref := &automationEventLifecycleReference{
		value: runtime.Long(1), identity: "event-incomplete-writeback",
	}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	source := []runtime.AutomationEventArgument{{
		Name: "value", Value: runtime.Long(1), ByReference: true,
		Direction: "inout", Reference: ref,
	}}

	err := writeBackAutomationEventArguments("Widget", "Changed", parameters, source, nil)
	if err == nil || !strings.Contains(err.Error(), "expected 1") {
		t.Fatalf("write-back error = %v, want incomplete-result diagnostic", err)
	}
	if ref.reads != 0 || ref.writes != 0 {
		t.Fatalf("reference accessed after result-count mismatch: reads=%d writes=%d; want neither", ref.reads, ref.writes)
	}
}


func TestAutomationEventStagingPreflightsAllReferencesBeforeCreatingStagedSet(t *testing.T) {
	first := &automationEventLifecycleReference{
		value: runtime.Long(1), identity: "event-first-valid",
	}
	second := &automationEventLifecycleReference{
		value: runtime.Long(2), identity: "event-second-expired", expireAt: 1,
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(2), ByReference: true, Direction: "inout", Reference: second},
	}

	staged, err := automationEventStagedReferences("Widget", "Changed", parameters, source)
	if err == nil || !strings.Contains(err.Error(), "parameter second") {
		t.Fatalf("staging error = %v, want second-reference preflight failure", err)
	}
	if staged != nil {
		t.Fatalf("staged references = %v, want nil after late preflight failure", staged)
	}
	if first.checks != 1 || second.checks != 1 {
		t.Fatalf("lifecycle checks = (%d, %d), want (1, 1)", first.checks, second.checks)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("references accessed during staging: first=(%d,%d), second=(%d,%d); want no reads or writes",
			first.reads, first.writes, second.reads, second.writes)
	}
}


func TestAutomationEventWriteBackPreflightsAllReferencesBeforeSnapshots(t *testing.T) {
	first := &automationEventLifecycleReference{
		value: runtime.Long(1), identity: "writeback-first-valid",
	}
	second := &automationEventLifecycleReference{
		value: runtime.Long(2), identity: "writeback-second-expired", expireAt: 1,
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(1), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(2), ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{
		{Name: "first", Value: runtime.Long(10)},
		{Name: "second", Value: runtime.Long(20)},
	}

	err := writeBackAutomationEventArguments("Widget", "Changed", parameters, source, updated)
	if err == nil || !strings.Contains(err.Error(), "parameter second") {
		t.Fatalf("write-back error = %v, want second-reference preflight failure", err)
	}
	if first.checks != 1 || second.checks != 1 {
		t.Fatalf("lifecycle checks = (%d, %d), want (1, 1)", first.checks, second.checks)
	}
	if first.reads != 0 || first.writes != 0 || second.reads != 0 || second.writes != 0 {
		t.Fatalf("references accessed before complete preflight: first=(%d,%d), second=(%d,%d); want no reads or writes",
			first.reads, first.writes, second.reads, second.writes)
	}
}


type automationEventLifecycleSharedReference struct {
	identity string
	storage *automationEventSharedStorage
	checks int
	expireAt int
}

func (r *automationEventLifecycleSharedReference) Read() (runtime.Variant, error) {
	r.storage.reads++
	return r.storage.value.Clone(), nil
}

func (r *automationEventLifecycleSharedReference) Write(value runtime.Variant) error {
	r.storage.writes++
	r.storage.value = value.Clone()
	return nil
}

func (r *automationEventLifecycleSharedReference) AutomationEventReferenceIdentity() any {
	return r.identity
}

func (r *automationEventLifecycleSharedReference) ValidateDispatchReference() error {
	r.checks++
	if r.expireAt > 0 && r.checks >= r.expireAt {
		return fmt.Errorf("event reference scope expired")
	}
	return nil
}

func TestAutomationEventWriteBackPreflightsEveryAliasedWrapperBeforeSnapshot(t *testing.T) {
	storage := &automationEventSharedStorage{value: runtime.Long(5)}
	first := &automationEventLifecycleSharedReference{
		identity: "same-lifecycle-location", storage: storage,
	}
	second := &automationEventLifecycleSharedReference{
		identity: "same-lifecycle-location", storage: storage,
		expireAt: 1,
	}
	parameters := []*ast.Parameter{
		{Name: "first", Passing: ast.ByRef},
		{Name: "second", Passing: ast.ByRef},
	}
	source := []runtime.AutomationEventArgument{
		{Name: "first", Value: runtime.Long(5), ByReference: true, Direction: "inout", Reference: first},
		{Name: "second", Value: runtime.Long(5), ByReference: true, Direction: "inout", Reference: second},
	}
	updated := []HostCallArgument{{Value: runtime.Long(10)}, {Value: runtime.Long(20)}}

	err := writeBackAutomationEventArguments("Source", "Changed", parameters, source, updated)
	if err == nil || !strings.Contains(err.Error(), "parameter second") {
		t.Fatalf("write-back error = %v, want expired second wrapper", err)
	}
	if first.checks != 1 || second.checks != 1 {
		t.Fatalf("lifecycle checks = (%d, %d), want both wrappers checked once", first.checks, second.checks)
	}
	if storage.reads != 0 || storage.writes != 0 {
		t.Fatalf("shared storage accessed before all wrappers passed: reads=%d writes=%d", storage.reads, storage.writes)
	}
}
