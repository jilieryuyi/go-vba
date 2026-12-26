package runtime

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type automationDispatchReferenceStub struct {
	identity any
	value *Variant
	reads int
	writes int
	revision uint64
	failWrite bool
	failWriteAt int
	mutateBeforeFailure bool
}

func (r *automationDispatchReferenceStub) Read() (Variant, error) {
	r.reads++
	return r.value.Clone(), nil
}

func (r *automationDispatchReferenceStub) Write(value Variant) error {
	r.writes++
	if r.failWrite || r.failWriteAt == r.writes {
		if r.mutateBeforeFailure {
			*r.value = value.Clone()
			r.revision++
		}
		return errors.New("write rejected")
	}
	*r.value = value.Clone()
	r.revision++
	return nil
}

func (r *automationDispatchReferenceStub) DispatchReferenceIdentity() any {
	return r.identity
}

func (r *automationDispatchReferenceStub) DispatchReferenceVersion() (uint64, error) {
	return r.revision, nil
}

func (r *automationDispatchReferenceStub) ReadDispatchReferenceSnapshot() (Variant, uint64, error) {
	r.reads++
	return r.value.Clone(), r.revision, nil
}

func TestBindAutomationDispatchReferencesSharesAliasedCell(t *testing.T) {
	storage := Long(10)
	first := &automationDispatchReferenceStub{identity: "sheet/A1", value: &storage}
	alias := &automationDispatchReferenceStub{identity: "sheet/A1", value: &storage}
	args := []DispatchArgument{
		{Name: "left", ByReference: true, Reference: first},
		{Name: "right", ByReference: true, Reference: alias},
	}
	set, err := BindAutomationDispatchReferences(args, []AutomationVARTYPE{AutomationVTI4, AutomationVTI4})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Bindings()) != 1 {
		t.Fatalf("unique bindings = %d, want 1", len(set.Bindings()))
	}
	if set.ByArgument[0] != set.ByArgument[1] {
		t.Fatal("aliased argument slots do not share one binding")
	}
	if first.reads != 1 || alias.reads != 0 {
		t.Fatalf("alias reads = (%d, %d), want (1, 0)", first.reads, alias.reads)
	}
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil {
		t.Fatal(err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatal(err)
	}
	if got, _ := storage.Int64(); got != 42 {
		t.Fatalf("shared caller storage = %d, want 42", got)
	}
	if first.writes != 1 || alias.writes != 0 {
		t.Fatalf("alias writes = (%d, %d), want (1, 0)", first.writes, alias.writes)
	}
}

func TestBindAutomationDispatchReferencesValidatesTypeAndReference(t *testing.T) {
	value := Long(1)
	ref := &automationDispatchReferenceStub{identity: "typed", value: &value}
	_, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "x", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTBSTR},
	)
	if err == nil {
		t.Fatal("incompatible declared VARTYPE unexpectedly accepted")
	}
	_, err = BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "x", ByReference: true}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err == nil {
		t.Fatal("ByRef argument without a reference unexpectedly accepted")
	}
}

func TestAutomationDispatchReferenceSetDiscardDoesNotWriteBack(t *testing.T) {
	value := Long(3)
	ref := &automationDispatchReferenceStub{identity: "discard", value: &value}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "x", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatal(err)
	}
	if err := set.Discard(); err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 3 || ref.writes != 0 {
		t.Fatalf("discard changed caller value to %d or wrote %d times", got, ref.writes)
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack after Discard unexpectedly succeeded")
	}
}

func TestAutomationDispatchReferenceSetCompensatesEarlierWrites(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &automationDispatchReferenceStub{identity: "first", value: &firstValue}
	second := &automationDispatchReferenceStub{identity: "second", value: &secondValue, failWriteAt: 1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly succeeded after adapter write failure")
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first write was not compensated: got %d, want 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("failing write changed second value: got %d, want 2", got)
	}
	if first.writes != 2 {
		t.Fatalf("first reference writes = %d, want initial write and compensation", first.writes)
	}
}

func TestBindAutomationDispatchReferencesRejectsAliasVARTYPEConflict(t *testing.T) {
	storage := Long(1)
	first := &automationDispatchReferenceStub{identity: "same-location", value: &storage}
	second := &automationDispatchReferenceStub{identity: "same-location", value: &storage}
	_, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "a", ByReference: true, Reference: first},
			{Name: "b", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTVariant},
	)
	if err == nil {
		t.Fatal("aliased arguments with incompatible VARTYPE contracts unexpectedly accepted")
	}
}


type panickingAutomationDispatchReference struct {
	value Variant
}

func (r *panickingAutomationDispatchReference) Read() (Variant, error) { return r.value.Clone(), nil }
func (r *panickingAutomationDispatchReference) Write(value Variant) error { r.value = value.Clone(); return nil }
func (r *panickingAutomationDispatchReference) DispatchReferenceIdentity() any { panic("identity unavailable") }

func TestBindAutomationDispatchReferencesContainsIdentityCallbackPanic(t *testing.T) {
	ref := &panickingAutomationDispatchReference{value: Long(1)}
	_, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "x", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err == nil {
		t.Fatal("identity callback panic unexpectedly escaped or was accepted")
	}
}



type blockingAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	entered chan struct{}
	release chan struct{}
}

func (r *blockingAutomationDispatchReference) Write(value Variant) error {
	select { case r.entered <- struct{}{}: default: }
	<-r.release
	return r.automationDispatchReferenceStub.Write(value)
}

func TestAutomationDispatchReferenceSetSerializesConcurrentWriteBack(t *testing.T) {
	value := Long(1)
	ref := &blockingAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "concurrent-writeback", value: &value},
		entered: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(9)}); err != nil { t.Fatal(err) }

	firstDone := make(chan error, 1)
	go func() { firstDone <- set.WriteBack() }()
	<-ref.entered

	secondStarted := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		close(secondStarted)
		secondDone <- set.WriteBack()
	}()
	<-secondStarted
	close(ref.release)

	if err := <-firstDone; err != nil { t.Fatalf("first WriteBack: %v", err) }
	if err := <-secondDone; err == nil || !strings.Contains(err.Error(), "set is closed") {
		t.Fatalf("second concurrent WriteBack error = %v, want closed-set error", err)
	}
	if ref.writes != 1 { t.Fatalf("host writes = %d, want exactly one", ref.writes) }
	if got, _ := value.Int64(); got != 9 { t.Fatalf("caller value = %d, want 9", got) }
}


func TestAutomationDispatchReferenceSetSerializesWriteBackAgainstDiscard(t *testing.T) {
	value := Long(1)
	ref := &blockingAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "writeback-discard", value: &value},
		entered: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(8)}); err != nil { t.Fatal(err) }

	writeDone := make(chan error, 1)
	go func() { writeDone <- set.WriteBack() }()
	<-ref.entered

	discardStarted := make(chan struct{})
	discardDone := make(chan error, 1)
	go func() { close(discardStarted); discardDone <- set.Discard() }()
	<-discardStarted
	close(ref.release)

	if err := <-writeDone; err != nil { t.Fatalf("WriteBack: %v", err) }
	if err := <-discardDone; err == nil || !strings.Contains(err.Error(), "set is closed") {
		t.Fatalf("Discard error = %v, want closed-set error after WriteBack wins", err)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWrittenBack {
		t.Fatalf("final outcome = %s, want written_back", status.Outcome)
	}
	if ref.writes != 1 { t.Fatalf("host writes = %d, want 1", ref.writes) }
}


type blockNthAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	blockAt int
	calls int
	entered chan struct{}
	release chan struct{}
}

func (r *blockNthAutomationDispatchReference) Write(value Variant) error {
	r.calls++
	if r.calls == r.blockAt {
		close(r.entered)
		<-r.release
	}
	return r.automationDispatchReferenceStub.Write(value)
}

func TestAutomationDispatchReferenceSetSerializesConcurrentCompensationRetries(t *testing.T) {
	value := Long(5)
	first := &blockNthAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{
			identity: "retry-serialization", value: &value, failWriteAt: 2,
		},
		blockAt: 3, entered: make(chan struct{}), release: make(chan struct{}),
	}
	secondValue := Long(6)
	second := &automationDispatchReferenceStub{identity: "retry-trigger", value: &secondValue, failWriteAt: 1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for i, value := range []int32{50, 60} {
		if err := set.ByArgument[i].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: value}); err != nil { t.Fatal(err) }
	}
	if err := set.WriteBack(); err == nil { t.Fatal("WriteBack unexpectedly succeeded") }
	if status := set.Status(); status.PendingCompensations != 1 { t.Fatalf("pending compensations = %d, want 1", status.PendingCompensations) }

	first.failWriteAt = 0
	retryOne := make(chan error, 1)
	go func() { retryOne <- set.RetryCompensation() }()
	<-first.entered

	retryTwoStarted := make(chan struct{})
	retryTwo := make(chan error, 1)
	go func() { close(retryTwoStarted); retryTwo <- set.RetryCompensation() }()
	<-retryTwoStarted
	close(first.release)

	if err := <-retryOne; err != nil { t.Fatalf("first retry: %v", err) }
	if err := <-retryTwo; err != nil { t.Fatalf("second retry: %v", err) }
	if first.calls != 3 { t.Fatalf("reference Write callbacks = %d, want 3 (forward, failed compensation, one successful retry)", first.calls) }
	if got, _ := value.Int64(); got != 5 { t.Fatalf("restored value = %d, want 5", got) }
	if status := set.Status(); status.PendingCompensations != 0 || !status.CompensationComplete {
		t.Fatalf("final compensation status = %+v, want complete", status)
	}
}

func TestAutomationDispatchReferenceSetReportsCompensationFailure(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	// The first reference accepts its forward write but rejects the
	// compensation write that follows the second reference's failure.
	first := &automationDispatchReferenceStub{identity: "first", value: &firstValue, failWriteAt: 2}
	second := &automationDispatchReferenceStub{identity: "second", value: &secondValue, failWriteAt: 1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}
	writeErr := set.WriteBack()
	if writeErr == nil {
		t.Fatal("WriteBack unexpectedly succeeded despite write and compensation failures")
	}
	if !strings.Contains(writeErr.Error(), "compensation failures") ||
		!strings.Contains(writeErr.Error(), "write rejected") {
		t.Fatalf("WriteBack error = %v, want original write and compensation failures", writeErr)
	}
	if got, _ := firstValue.Int64(); got != 100 {
		t.Fatalf("first caller value after failed compensation = %d, want visible partial value 100", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second caller value after rejected write = %d, want original value 2", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write attempts = (%d, %d), want (2, 2) including failed-target compensation", first.writes, second.writes)
	}
	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("retry failed compensation: %v", err)
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first caller value after compensation retry = %d, want original value 1", got)
	}
	if first.writes != 3 {
		t.Fatalf("first reference writes after retry = %d, want 3", first.writes)
	}
	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("idempotent compensation retry: %v", err)
	}
	if first.writes != 3 {
		t.Fatalf("completed compensation repeated: writes=%d, want 3", first.writes)
	}
}


type orderedAutomationDispatchReference struct {
	identity string
	name string
	value *Variant
	writes int
	failAt map[int]bool
	order *[]string
}

func (r *orderedAutomationDispatchReference) Read() (Variant, error) {
	return r.value.Clone(), nil
}

func (r *orderedAutomationDispatchReference) Write(value Variant) error {
	r.writes++
	*r.order = append(*r.order, r.name)
	if r.failAt[r.writes] {
		return errors.New("write rejected")
	}
	*r.value = value.Clone()
	return nil
}

func (r *orderedAutomationDispatchReference) DispatchReferenceIdentity() any {
	return r.identity
}

func TestAutomationDispatchReferenceSetRetriesMultipleCompensationsInReverseOrder(t *testing.T) {
	firstValue, secondValue, thirdValue := Long(1), Long(2), Long(3)
	var order []string
	first := &orderedAutomationDispatchReference{
		identity: "ordered-first", name: "first", value: &firstValue,
		failAt: map[int]bool{2: true}, order: &order,
	}
	second := &orderedAutomationDispatchReference{
		identity: "ordered-second", name: "second", value: &secondValue,
		failAt: map[int]bool{2: true}, order: &order,
	}
	third := &orderedAutomationDispatchReference{
		identity: "ordered-third", name: "third", value: &thirdValue,
		failAt: map[int]bool{1: true}, order: &order,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
			{Name: "third", ByReference: true, Reference: third},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly succeeded after third reference rejected its write")
	}
	if got, want := strings.Join(order, ","), "first,second,third,third,second,first"; got != want {
		t.Fatalf("write/compensation order = %q, want %q", got, want)
	}
	if got, _ := firstValue.Int64(); got != 100 {
		t.Fatalf("first value after failed compensation = %d, want 100", got)
	}
	if got, _ := secondValue.Int64(); got != 101 {
		t.Fatalf("second value after failed compensation = %d, want 101", got)
	}
	if got, _ := thirdValue.Int64(); got != 3 {
		t.Fatalf("third value after rejected forward write = %d, want 3", got)
	}

	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("retry multiple compensations: %v", err)
	}
	if got, want := strings.Join(order, ","), "first,second,third,third,second,first,second,first"; got != want {
		t.Fatalf("retry order = %q, want %q", got, want)
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first value after retry = %d, want 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second value after retry = %d, want 2", got)
	}
	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("completed compensation retry: %v", err)
	}
	if got, want := strings.Join(order, ","), "first,second,third,third,second,first,second,first"; got != want {
		t.Fatalf("idempotent retry changed write order to %q, want %q", got, want)
	}
}


type lifecycleAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	valid bool
}

func (r *lifecycleAutomationDispatchReference) ValidateDispatchReference() error {
	if !r.valid {
		return errors.New("reference scope has expired")
	}
	return nil
}

func TestAutomationDispatchReferenceSetDoesNotRetryExpiredReference(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &lifecycleAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{
			identity: "lifecycle-first", value: &firstValue, failWriteAt: 2,
		},
		valid: true,
	}
	second := &automationDispatchReferenceStub{
		identity: "lifecycle-second", value: &secondValue, failWriteAt: 1,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly succeeded")
	}
	if first.writes != 2 {
		t.Fatalf("initial write/compensation attempts = %d, want 2", first.writes)
	}

	first.valid = false
	if err := set.RetryCompensation(); err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("RetryCompensation error = %v, want expired-reference diagnostic", err)
	}
	if first.writes != 2 {
		t.Fatalf("expired reference was invoked during retry: writes=%d, want 2", first.writes)
	}
	if got, _ := firstValue.Int64(); got != 100 {
		t.Fatalf("expired reference storage unexpectedly changed to %d, want 100", got)
	}

	first.valid = true
	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("retry after reference becomes valid: %v", err)
	}
	if first.writes != 3 {
		t.Fatalf("valid retry writes = %d, want 3", first.writes)
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("restored value = %d, want 1", got)
	}
}


func TestAutomationDispatchReferenceSetCompensatesPartiallyFailedCurrentWrite(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &automationDispatchReferenceStub{identity: "first", value: &firstValue}
	second := &automationDispatchReferenceStub{
		identity: "second", value: &secondValue, failWriteAt: 1, mutateBeforeFailure: true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}

	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly succeeded after partial host mutation")
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first caller value = %d, want 1 after compensation", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("partially written caller value = %d, want 2 after compensation", got)
	}
	if first.writes != 2 {
		t.Fatalf("first reference writes = %d, want forward write and compensation", first.writes)
	}
	if second.writes != 2 {
		t.Fatalf("failing reference writes = %d, want failed write and compensation", second.writes)
	}
}


func TestBindAutomationDispatchReferencesRejectsExpiredReferenceBeforeSnapshot(t *testing.T) {
	value := Long(7)
	ref := &lifecycleAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "expired-before-bind", value: &value},
		valid: false,
	}
	_, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("Bind error = %v, want expired-reference diagnostic", err)
	}
	if ref.reads != 0 {
		t.Fatalf("expired reference was read %d times, want 0", ref.reads)
	}
}

func TestAutomationDispatchReferenceSetRejectsReferenceExpiredAfterBind(t *testing.T) {
	value := Long(7)
	ref := &lifecycleAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "expires-after-bind", value: &value},
		valid: true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatal(err)
	}
	ref.valid = false
	if err := set.WriteBack(); err == nil || !strings.Contains(err.Error(), "reference is no longer valid") {
		t.Fatalf("WriteBack error = %v, want expired-reference diagnostic", err)
	}
	if ref.writes != 0 {
		t.Fatalf("expired reference received %d writes, want 0", ref.writes)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("expired reference storage changed to %d, want 7", got)
	}
}

type panicNilDispatchReference struct {
	value Variant
}

func (reference *panicNilDispatchReference) Read() (Variant, error) { return reference.value.Clone(), nil }
func (reference *panicNilDispatchReference) Write(value Variant) error { reference.value = value.Clone(); return nil }
func (reference *panicNilDispatchReference) DispatchReferenceIdentity() any { panic(nil) }

func TestBindAutomationDispatchReferencesConvertsNilIdentityPanic(t *testing.T) {
	ref := &panicNilDispatchReference{value: Long(1)}
	_, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "x", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err == nil {
		t.Fatal("nil identity callback panic unexpectedly escaped or was accepted")
	}
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("identity panic error %T does not expose DispatchReferenceCallbackPanicError: %v", err, err)
	}
}


func TestAutomationDispatchReferenceSetPreflightsAllLifecyclesBeforeWriteBack(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &automationDispatchReferenceStub{identity: "preflight-first", value: &firstValue}
	second := &lifecycleAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{
			identity: "preflight-second", value: &secondValue,
		},
		valid: true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}

	// The second destination expires after binding but before writeback.
	// Preflight must detect this before the first destination is mutated.
	second.valid = false
	if err := set.WriteBack(); err == nil || !strings.Contains(err.Error(), "preflight Automation ByRef argument 1") {
		t.Fatalf("WriteBack error = %v, want second destination preflight failure", err)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("writes after failed preflight = (%d, %d), want (0, 0)", first.writes, second.writes)
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first caller value = %d, want unchanged value 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second caller value = %d, want unchanged value 2", got)
	}

	// A preflight failure performs no publication and leaves the set usable.
	second.valid = true
	if err := set.WriteBack(); err != nil {
		t.Fatalf("WriteBack after destination becomes valid: %v", err)
	}
	if got, _ := firstValue.Int64(); got != 100 {
		t.Fatalf("first caller value after retry = %d, want 100", got)
	}
	if got, _ := secondValue.Int64(); got != 101 {
		t.Fatalf("second caller value after retry = %d, want 101", got)
	}
}


type panickingReadDispatchReference struct {
	// Embed only the base DispatchReference contract. Embedding the concrete
	// test stub would also promote ReadDispatchReferenceSnapshot, causing Bind
	// to use that optional fast path instead of the panicking Read callback.
	DispatchReference
}

func (r *panickingReadDispatchReference) Read() (Variant, error) {
	panic(errors.New("read callback exploded"))
}

type panickingWriteDispatchReference struct {
	*automationDispatchReferenceStub
	panicAt int
}

func (r *panickingWriteDispatchReference) Write(value Variant) error {
	r.writes++
	if r.mutateBeforeFailure {
		*r.value = value.Clone()
	}
	if r.failWrite || r.failWriteAt == r.writes {
		return errors.New("write rejected")
	}
	if r.writes == r.panicAt {
		panic(errors.New("write callback exploded"))
	}
	*r.value = value.Clone()
	return nil
}

func TestBindAutomationDispatchReferencesContainsReadCallbackPanic(t *testing.T) {
	ref := &panickingReadDispatchReference{
		DispatchReference: &automationDispatchReferenceStub{
			identity: "panic-read", value: func() *Variant { v := Long(5); return &v }(),
		},
	}
	_, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "x", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference.Read" {
		t.Fatalf("Bind error = %T %v, want contained Read callback panic", err, err)
	}
}

func TestAutomationDispatchReferenceSetCompensatesWriteCallbackPanic(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &automationDispatchReferenceStub{identity: "panic-write-first", value: &firstValue}
	secondBase := &automationDispatchReferenceStub{
		identity: "panic-write-second", value: &secondValue, mutateBeforeFailure: true,
	}
	second := &panickingWriteDispatchReference{automationDispatchReferenceStub: secondBase, panicAt: 1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(90 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}
	err = set.WriteBack()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference.Write" {
		t.Fatalf("WriteBack error = %T %v, want contained Write callback panic", err, err)
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first value after compensation = %d, want 1", got)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("partially mutated second value after compensation = %d, want 2", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("write counts = (%d, %d), want forward+compensation for both", first.writes, second.writes)
	}
}


func TestAutomationDispatchReferenceSetRetryCompensationContainsWritePanic(t *testing.T) {
	firstValue, secondValue, thirdValue := Long(1), Long(2), Long(3)
	first := &automationDispatchReferenceStub{identity: "retry-panic-first", value: &firstValue}
	secondBase := &automationDispatchReferenceStub{
		identity: "retry-panic-second", value: &secondValue, mutateBeforeFailure: true, failWriteAt: 2,
	}
	second := &panickingWriteDispatchReference{automationDispatchReferenceStub: secondBase, panicAt: 3}
	third := &automationDispatchReferenceStub{
		identity: "retry-panic-third", value: &thirdValue, failWriteAt: 1,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
			{Name: "third", ByReference: true, Reference: third},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(70 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly succeeded")
	}
	if second.writes != 2 {
		t.Fatalf("second reference writes = %d, want forward write and panicking compensation", second.writes)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second value after panicking compensation = %d, want restored value 2", got)
	}

	err = set.RetryCompensation()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference.Write" {
		t.Fatalf("RetryCompensation error = %T %v, want contained Write callback panic", err, err)
	}
	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("RetryCompensation after transient panic: %v", err)
	}
	if got, _ := secondValue.Int64(); got != 2 {
		t.Fatalf("second value after retry = %d, want 2", got)
	}
}


func TestAutomationDispatchReferenceSetStatusTracksWriteBackAndCompensation(t *testing.T) {
	t.Run("written-back", func(t *testing.T) {
		value := Long(1)
		ref := &automationDispatchReferenceStub{identity: "status-written", value: &value}
		set, err := BindAutomationDispatchReferences(
			[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
			[]AutomationVARTYPE{AutomationVTI4},
		)
		if err != nil { t.Fatal(err) }
		if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetBound || !status.CompensationComplete {
			t.Fatalf("bound status = %+v", status)
		}
		if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(9)}); err != nil { t.Fatal(err) }
		if err := set.WriteBack(); err != nil { t.Fatal(err) }
		if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWrittenBack || !status.CompensationComplete {
			t.Fatalf("written-back status = %+v", status)
		}
	})

	t.Run("discarded", func(t *testing.T) {
		value := Long(2)
		ref := &automationDispatchReferenceStub{identity: "status-discarded", value: &value}
		set, err := BindAutomationDispatchReferences(
			[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
			[]AutomationVARTYPE{AutomationVTI4},
		)
		if err != nil { t.Fatal(err) }
		if err := set.Discard(); err != nil { t.Fatal(err) }
		if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetDiscarded || !status.CompensationComplete {
			t.Fatalf("discarded status = %+v", status)
		}
	})

	t.Run("retry-compensation", func(t *testing.T) {
		firstValue, secondValue := Long(3), Long(4)
		first := &automationDispatchReferenceStub{identity: "status-first", value: &firstValue}
		second := &automationDispatchReferenceStub{identity: "status-second", value: &secondValue, failWrite: true}
		set, err := BindAutomationDispatchReferences(
			[]DispatchArgument{
				{Name: "first", ByReference: true, Reference: first},
				{Name: "second", ByReference: true, Reference: second},
			},
			[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
		)
		if err != nil { t.Fatal(err) }
		for _, binding := range set.Bindings() {
			if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(90 + binding.ArgumentIndex)}); err != nil { t.Fatal(err) }
		}
		if err := set.WriteBack(); err == nil { t.Fatal("WriteBack unexpectedly succeeded") }
		if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.CompensationComplete || status.PendingCompensations == 0 {
			t.Fatalf("failed status = %+v", status)
		}
		second.failWrite = false
		if err := set.RetryCompensation(); err != nil { t.Fatal(err) }
		if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || !status.CompensationComplete || status.PendingCompensations != 0 {
			t.Fatalf("compensated status = %+v", status)
		}
		if got, _ := firstValue.Int64(); got != 3 { t.Fatalf("first value = %d, want 3", got) }
		if got, _ := secondValue.Int64(); got != 4 { t.Fatalf("second value = %d, want 4", got) }
	})
}


func TestAutomationDispatchReferenceSetStagesAllValuesBeforeCallerWriteback(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &automationDispatchReferenceStub{identity: "stage-first", value: &firstValue}
	second := &automationDispatchReferenceStub{identity: "stage-second", value: &secondValue}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100 + binding.ArgumentIndex)}); err != nil {
			t.Fatal(err)
		}
	}

	secondCell := set.ByArgument[1].Cell
	set.ByArgument[1].Cell = nil
	if err := set.WriteBack(); err == nil || !strings.Contains(err.Error(), "read final Automation ByRef argument 1") {
		t.Fatalf("WriteBack error = %v, want second cell preparation failure", err)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("caller writes after preparation failure = (%d, %d), want (0, 0)", first.writes, second.writes)
	}
	if got, _ := firstValue.Int64(); got != 1 {
		t.Fatalf("first caller value = %d, want unchanged value 1", got)
	}
	status := set.Status()
	if status.Outcome != AutomationDispatchReferenceSetBound || !status.CompensationComplete || status.PendingCompensations != 0 {
		t.Fatalf("status after preparation failure = %+v, want open bound set without compensation", status)
	}

	// Restore the temporarily unavailable cell and retry. Since preparation
	// did not close the set or publish any caller value, the retry is clean.
	set.ByArgument[1].Cell = secondCell
	if err := set.WriteBack(); err != nil {
		t.Fatalf("WriteBack retry after preparation failure: %v", err)
	}
	if first.writes != 1 || second.writes != 1 {
		t.Fatalf("caller writes after retry = (%d, %d), want (1, 1)", first.writes, second.writes)
	}
	if got, _ := firstValue.Int64(); got != 100 {
		t.Fatalf("first caller value after retry = %d, want 100", got)
	}
	if got, _ := secondValue.Int64(); got != 101 {
		t.Fatalf("second caller value after retry = %d, want 101", got)
	}
}


func TestAutomationDispatchReferenceSetRejectsCallerRevisionChangedDuringInvoke(t *testing.T) {
	value := Long(5)
	reference := &automationDispatchReferenceStub{identity: "revision-protected", value: &value}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatal(err)
	}

	// Simulate another host-side writer changing the caller variable after
	// the COM argument snapshot but before Invoke result publication.
	value = Long(42)
	reference.revision++
	if err := set.WriteBack(); err == nil || !strings.Contains(err.Error(), "changed during Invoke") {
		t.Fatalf("WriteBack error = %v, want optimistic-concurrency conflict", err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("concurrent caller value = %d, want preserved value 42", got)
	}
	if reference.writes != 0 {
		t.Fatalf("caller write callbacks = %d, want zero after revision conflict", reference.writes)
	}
	status := set.Status()
	if status.Outcome != AutomationDispatchReferenceSetBound || status.PendingCompensations != 0 {
		t.Fatalf("status after revision conflict = %+v, want open bound set without compensation", status)
	}
}


func TestBindAutomationDispatchReferencesUsesAtomicCallerSnapshot(t *testing.T) {
	value := Long(17)
	reference := &automationDispatchReferenceStub{identity: "atomic-snapshot", value: &value, revision: 8}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	binding := set.ByArgument[0]
	if !binding.hasVersion || binding.initialVersion != 8 {
		t.Fatalf("captured revision = (%d, %v), want (8, true)", binding.initialVersion, binding.hasVersion)
	}
	if reference.reads != 1 {
		t.Fatalf("snapshot reads = %d, want exactly one atomic read", reference.reads)
	}
	if got, _ := binding.initial.Int64(); got != 17 {
		t.Fatalf("captured initial value = %d, want 17", got)
	}
}


func TestBindAutomationDispatchReferencesRejectsInvalidBaseTypeBeforeCallbacks(t *testing.T) {
	value := Long(5)
	ref := &panickingAutomationDispatchReference{value: value}
	tests := []struct {
		name string
		baseType AutomationVARTYPE
	}{
		{name: "already ByRef", baseType: AutomationVTI4 | AutomationVTByRef},
		{name: "unsupported typed array", baseType: AutomationVTArray | AutomationVTI4},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := BindAutomationDispatchReferences(
				[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
				[]AutomationVARTYPE{test.baseType},
			)
			if err == nil || !strings.Contains(err.Error(), "unsupported base VARTYPE") {
				t.Fatalf("Bind error = %v, want unsupported base VARTYPE", err)
			}
			if strings.Contains(err.Error(), "identity callback") {
				t.Fatalf("invalid VARTYPE reached identity callback: %v", err)
			}
		})
	}
}

func TestBindAutomationDispatchReferencesIgnoresBaseTypeForByValArguments(t *testing.T) {
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", Value: Long(5)}},
		[]AutomationVARTYPE{AutomationVTI4 | AutomationVTByRef},
	)
	if err != nil {
		t.Fatalf("ByVal argument should not validate an unused ByRef base type: %v", err)
	}
	if len(set.Bindings()) != 0 {
		t.Fatalf("ByVal argument unexpectedly created reference bindings: %#v", set.Bindings())
	}
}


type versionedLeaseAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	revisionOnBegin *uint64
	begins int
	closes int
}

type versionedLeaseAutomationDispatchReferenceLease struct {
	reference *versionedLeaseAutomationDispatchReference
}

func (r *versionedLeaseAutomationDispatchReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	r.begins++
	// Simulate a concurrent writer winning after the unlocked preflight but
	// before this adapter obtains its exclusive lease.
	if r.revisionOnBegin != nil {
		(*r.revisionOnBegin)++
		*r.automationDispatchReferenceStub.value = Long(42)
	}
	return &versionedLeaseAutomationDispatchReferenceLease{reference:r}, nil
}

func (l *versionedLeaseAutomationDispatchReferenceLease) DispatchReferenceVersion() (uint64, error) {
	return l.reference.revision, nil
}

func (l *versionedLeaseAutomationDispatchReferenceLease) WriteDispatchReference(value Variant) error {
	return l.reference.Write(value)
}

func (l *versionedLeaseAutomationDispatchReferenceLease) Close() error {
	l.reference.closes++
	return nil
}

func TestAutomationDispatchReferenceSetChecksRevisionAfterLeaseAcquisition(t *testing.T) {
	value := Long(5)
	reference := &versionedLeaseAutomationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{
			identity:"versioned-lease-race", value:&value, revision:11,
		},
	}
	reference.revisionOnBegin = &reference.revision
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(99)}); err != nil { t.Fatal(err) }

	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "changed before leased write") {
		t.Fatalf("WriteBack error = %v, want locked revision conflict", err)
	}
	if reference.writes != 0 {
		t.Fatalf("caller writes = %d, want zero after locked revision conflict", reference.writes)
	}
	if reference.begins != 1 || reference.closes != 1 {
		t.Fatalf("lease begin/close = (%d, %d), want (1, 1)", reference.begins, reference.closes)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("caller storage = %d, want concurrent value 42 preserved", got)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 0 {
		t.Fatalf("status after revision conflict = %+v, want terminal write-back failure without compensation", status)
	}
}


type unversionedLeaseAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	closes int
}

type unversionedLeaseAutomationDispatchReferenceLease struct {
	reference *unversionedLeaseAutomationDispatchReference
}

func (r *unversionedLeaseAutomationDispatchReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	return &unversionedLeaseAutomationDispatchReferenceLease{reference:r}, nil
}
func (l *unversionedLeaseAutomationDispatchReferenceLease) WriteDispatchReference(value Variant) error {
	return l.reference.Write(value)
}
func (l *unversionedLeaseAutomationDispatchReferenceLease) Close() error {
	l.reference.closes++
	return nil
}

func TestAutomationDispatchReferenceSetRejectsVersionedLeaseWithoutLockedRevision(t *testing.T) {
	value := Long(6)
	reference := &unversionedLeaseAutomationDispatchReference{
		automationDispatchReferenceStub:&automationDispatchReferenceStub{
			identity:"missing-locked-revision", value:&value, revision:4,
		},
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(88)}); err != nil { t.Fatal(err) }
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "does not expose its locked revision") {
		t.Fatalf("WriteBack error = %v, want missing locked revision diagnostic", err)
	}
	if reference.writes != 0 || reference.closes != 1 {
		t.Fatalf("writes/closes = (%d, %d), want (0, 1)", reference.writes, reference.closes)
	}
	if got, _ := value.Int64(); got != 6 {
		t.Fatalf("caller storage = %d, want unchanged value 6", got)
	}
}


// snapshotOnlyLeaseDispatchReference intentionally implements the atomic
// snapshot capability without the separate DispatchReferenceVersion method.
type snapshotOnlyLeaseDispatchReference struct {
	identity string
	value Variant
	revision uint64
	writes int
	closes int
	bumpRevisionOnBegin bool
}

type snapshotOnlyLeaseDispatchReferenceLease struct {
	reference *snapshotOnlyLeaseDispatchReference
}

func (r *snapshotOnlyLeaseDispatchReference) Read() (Variant, error) {
	return r.value.Clone(), nil
}
func (r *snapshotOnlyLeaseDispatchReference) Write(value Variant) error {
	r.writes++
	r.value = value.Clone()
	r.revision++
	return nil
}
func (r *snapshotOnlyLeaseDispatchReference) DispatchReferenceIdentity() any {
	return r.identity
}
func (r *snapshotOnlyLeaseDispatchReference) ReadDispatchReferenceSnapshot() (Variant, uint64, error) {
	return r.value.Clone(), r.revision, nil
}
func (r *snapshotOnlyLeaseDispatchReference) BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error) {
	if r.bumpRevisionOnBegin {
		r.revision++
		r.value = Long(33)
	}
	return &snapshotOnlyLeaseDispatchReferenceLease{reference:r}, nil
}
func (l *snapshotOnlyLeaseDispatchReferenceLease) DispatchReferenceVersion() (uint64, error) {
	return l.reference.revision, nil
}
func (l *snapshotOnlyLeaseDispatchReferenceLease) WriteDispatchReference(value Variant) error {
	return l.reference.Write(value)
}
func (l *snapshotOnlyLeaseDispatchReferenceLease) Close() error {
	l.reference.closes++
	return nil
}

func TestAutomationDispatchReferenceSetSupportsSnapshotOnlyRevisionLease(t *testing.T) {
	reference := &snapshotOnlyLeaseDispatchReference{
		identity:"snapshot-only", value:Long(12), revision:7,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(24)}); err != nil { t.Fatal(err) }
	if err := set.WriteBack(); err != nil { t.Fatalf("WriteBack with snapshot-only provider: %v", err) }
	if got, _ := reference.value.Int64(); got != 24 {
		t.Fatalf("caller value = %d, want 24", got)
	}
	if reference.writes != 1 || reference.closes != 1 {
		t.Fatalf("writes/closes = (%d, %d), want (1, 1)", reference.writes, reference.closes)
	}
}


func TestAutomationDispatchReferenceSetRejectsStaleSnapshotOnlyLeaseRevision(t *testing.T) {
	reference := &snapshotOnlyLeaseDispatchReference{
		identity:"snapshot-only-stale", value:Long(12), revision:7, bumpRevisionOnBegin:true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name:"value", ByReference:true, Reference:reference}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	if err := set.ByArgument[0].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:int32(24)}); err != nil { t.Fatal(err) }
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "changed before leased write") {
		t.Fatalf("WriteBack error = %v, want stale locked snapshot revision conflict", err)
	}
	if reference.writes != 0 || reference.closes != 1 {
		t.Fatalf("writes/closes = (%d, %d), want (0, 1)", reference.writes, reference.closes)
	}
	if got, _ := reference.value.Int64(); got != 33 {
		t.Fatalf("concurrent caller value = %d, want 33", got)
	}
}


type validatingAutomationDispatchReference struct {
	*automationDispatchReferenceStub
	validationErr error
	panicValidation bool
	validations int
	validatedValues []Variant
}

func (r *validatingAutomationDispatchReference) ValidateDispatchReferenceWrite(value Variant) error {
	r.validations++
	r.validatedValues = append(r.validatedValues, value.Clone())
	if r.panicValidation { panic("validator panic") }
	return r.validationErr
}

func TestAutomationDispatchReferenceWriteValidatorPreflightsAllDestinations(t *testing.T) {
	firstValue, secondValue := Long(1), Long(2)
	first := &automationDispatchReferenceStub{identity: "validator-first", value: &firstValue}
	second := &validatingAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "validator-second", value: &secondValue},
		validationErr: errors.New("destination is read-only"),
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, binding := range set.Bindings() {
		if err := binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10 + index)}); err != nil { t.Fatal(err) }
	}
	if err := set.WriteBack(); err == nil || !strings.Contains(err.Error(), "destination rejected value") {
		t.Fatalf("WriteBack error = %v, want destination preflight rejection", err)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("writes after failed preflight = (%d, %d), want (0, 0)", first.writes, second.writes)
	}
	if second.validations != 1 { t.Fatalf("validator calls = %d, want 1", second.validations) }
	if len(second.validatedValues) != 1 {
		t.Fatalf("validated values = %d, want 1", len(second.validatedValues))
	}
	if got, err := second.validatedValues[0].Int64(); err != nil || got != 11 {
		t.Fatalf("validator received value %v (%v), want staged Long 11", second.validatedValues[0], err)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetBound || !status.CompensationComplete {
		t.Fatalf("status = %+v, want Bound with no compensation", status)
	}
}

func TestAutomationDispatchReferenceWriteValidatorContainsPanic(t *testing.T) {
	value := Long(3)
	ref := &validatingAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{identity: "validator-panic", value: &value},
		panicValidation: true,
	}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{{Name: "value", ByReference: true, Reference: ref}},
		[]AutomationVARTYPE{AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	var panicErr *DispatchReferenceCallbackPanicError
	if err := set.WriteBack(); !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference write validation" {
		t.Fatalf("WriteBack error = %T %v, want contained validator panic", err, err)
	}
	if ref.writes != 0 { t.Fatalf("writes = %d, want 0", ref.writes) }
}


type batchDispatchReferenceDomain struct {
	identity any
	order uint64
	acquireOrder *[]uint64
	closeOrder *[]uint64
	failAcquire bool
	panicAcquire bool
	acquires int
	closes int
	versionReads int
	writes int
	closeError bool
	panicClose bool
	bumpRevisionOnAcquire *batchDispatchReference
}

type batchDispatchReference struct {
	domain *batchDispatchReferenceDomain
	value *Variant
	revision uint64
	failWriteAt int
	panicWriteAt int
	writeAttempts int
	batchIdentityCalls int
	driftBatchIdentity bool
}

func (r *batchDispatchReference) Read() (Variant, error) { return r.value.Clone(), nil }
func (r *batchDispatchReference) Write(value Variant) error {
	r.domain.writes++
	r.writeAttempts++
	if r.failWriteAt > 0 && r.writeAttempts == r.failWriteAt {
		return errors.New("injected batch reference write failure")
	}
	*r.value = value.Clone()
	r.revision++
	if r.panicWriteAt > 0 && r.writeAttempts == r.panicWriteAt {
		panic("injected batch reference write panic")
	}
	return nil
}
func (r *batchDispatchReference) DispatchReferenceIdentity() any { return r }
func (r *batchDispatchReference) DispatchReferenceVersion() (uint64, error) { return r.revision, nil }
func (r *batchDispatchReference) ReadDispatchReferenceSnapshot() (Variant, uint64, error) {
	return r.value.Clone(), r.revision, nil
}
func (r *batchDispatchReference) DispatchReferenceWriteBatchIdentity() any {
	r.batchIdentityCalls++
	if r.driftBatchIdentity && r.batchIdentityCalls > 1 {
		return "drifted-domain"
	}
	return r.domain.identity
}
func (r *batchDispatchReference) DispatchReferenceWriteBatchOrder() uint64 {
	return r.domain.order
}
func (r *batchDispatchReference) BeginDispatchReferenceWriteBatch(references []DispatchReference) (DispatchReferenceWriteBatchLease, error) {
	r.domain.acquires++
	if r.domain.acquireOrder != nil { *r.domain.acquireOrder = append(*r.domain.acquireOrder, r.domain.order) }
	if r.domain.bumpRevisionOnAcquire != nil {
		r.domain.bumpRevisionOnAcquire.revision++
		*r.domain.bumpRevisionOnAcquire.value = Long(99)
		r.domain.bumpRevisionOnAcquire = nil
	}
	for _, reference := range references {
		candidate, ok := reference.(*batchDispatchReference)
		if !ok || candidate.domain != r.domain {
			return nil, errors.New("reference belongs to another batch domain")
		}
	}
	lease := &batchDispatchReferenceLease{domain: r.domain}
	if r.domain.panicAcquire { panic("injected batch acquisition panic") }
	if r.domain.failAcquire { return lease, errors.New("injected batch acquisition failure") }
	return lease, nil
}

type batchDispatchReferenceLease struct {
	domain *batchDispatchReferenceDomain
}

func (l *batchDispatchReferenceLease) DispatchReferenceVersion(reference DispatchReference) (uint64, error) {
	l.domain.versionReads++
	candidate, ok := reference.(*batchDispatchReference)
	if !ok || candidate.domain != l.domain {
		return 0, errors.New("reference belongs to another batch domain")
	}
	return candidate.revision, nil
}
func (l *batchDispatchReferenceLease) WriteDispatchReference(reference DispatchReference, value Variant) error {
	candidate, ok := reference.(*batchDispatchReference)
	if !ok || candidate.domain != l.domain {
		return errors.New("reference belongs to another batch domain")
	}
	return candidate.Write(value)
}
func (l *batchDispatchReferenceLease) Close() error {
	l.domain.closes++
	if l.domain.closeOrder != nil { *l.domain.closeOrder = append(*l.domain.closeOrder, l.domain.order) }
	if l.domain.panicClose { panic("injected batch lease close panic") }
	if l.domain.closeError { return errors.New("injected batch lease close failure") }
	return nil
}


type crossSetBatchDomain struct {
	identity string
	order uint64
	mu sync.Mutex
	entered chan struct{}
	release chan struct{}
	attempted chan struct{}
	acquired chan struct{}
	once sync.Once
	active int
	maxActive int
	acquisitions int
}

type crossSetBatchReference struct {
	domain *crossSetBatchDomain
	identity string
	value *Variant
}

func (r *crossSetBatchReference) Read() (Variant, error) { return r.value.Clone(), nil }
func (r *crossSetBatchReference) Write(value Variant) error {
	*r.value = value.Clone()
	return nil
}
func (r *crossSetBatchReference) DispatchReferenceIdentity() any { return r.identity }
func (r *crossSetBatchReference) DispatchReferenceWriteBatchIdentity() any { return r.domain.identity }
func (r *crossSetBatchReference) DispatchReferenceWriteBatchOrder() uint64 { return r.domain.order }
func (r *crossSetBatchReference) BeginDispatchReferenceWriteBatch(references []DispatchReference) (DispatchReferenceWriteBatchLease, error) {
	if r.domain.attempted != nil {
		select { case r.domain.attempted <- struct{}{}: default: }
	}
	r.domain.mu.Lock()
	if r.domain.acquired != nil {
		select { case r.domain.acquired <- struct{}{}: default: }
	}
	r.domain.acquisitions++
	r.domain.active++
	if r.domain.active > r.domain.maxActive { r.domain.maxActive = r.domain.active }
	if r.domain.entered != nil {
		r.domain.once.Do(func() { close(r.domain.entered); <-r.domain.release })
	}
	for _, reference := range references {
		candidate, ok := reference.(*crossSetBatchReference)
		if !ok || candidate.domain != r.domain {
			r.domain.active--
			r.domain.mu.Unlock()
			return nil, errors.New("cross-set reference belongs to another domain")
		}
	}
	return &crossSetBatchLease{domain: r.domain}, nil
}

type crossSetBatchLease struct { domain *crossSetBatchDomain }
func (l *crossSetBatchLease) DispatchReferenceVersion(reference DispatchReference) (uint64, error) {
	candidate, ok := reference.(*crossSetBatchReference)
	if !ok || candidate.domain != l.domain { return 0, errors.New("reference belongs to another domain") }
	return 0, nil
}
func (l *crossSetBatchLease) WriteDispatchReference(reference DispatchReference, value Variant) error {
	candidate, ok := reference.(*crossSetBatchReference)
	if !ok || candidate.domain != l.domain { return errors.New("reference belongs to another domain") }
	return candidate.Write(value)
}
func (l *crossSetBatchLease) Close() error {
	l.domain.active--
	l.domain.mu.Unlock()
	return nil
}

func TestAutomationDispatchReferenceDifferentSetsShareAdapterBatchDomainLock(t *testing.T) {
	shared := &crossSetBatchDomain{
		identity: "same-host-storage", order: 10,
		entered: make(chan struct{}), release: make(chan struct{}),
		attempted: make(chan struct{}, 2), acquired: make(chan struct{}, 2),
	}
	otherOne := &crossSetBatchDomain{identity: "set-one-other", order: 20}
	otherTwo := &crossSetBatchDomain{identity: "set-two-other", order: 30}
	sharedValue := Long(1)
	oneOtherValue, twoOtherValue := Long(2), Long(3)
	setOne, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "shared", ByReference: true, Reference: &crossSetBatchReference{domain: shared, identity: "shared/one", value: &sharedValue}},
			{Name: "other", ByReference: true, Reference: &crossSetBatchReference{domain: otherOne, identity: "one/other", value: &oneOtherValue}},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	setTwo, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "shared", ByReference: true, Reference: &crossSetBatchReference{domain: shared, identity: "shared/two", value: &sharedValue}},
			{Name: "other", ByReference: true, Reference: &crossSetBatchReference{domain: otherTwo, identity: "two/other", value: &twoOtherValue}},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for _, item := range []struct{ binding *AutomationDispatchReferenceBinding; value int32 }{
		{setOne.ByArgument[0], 10}, {setOne.ByArgument[1], 20},
		{setTwo.ByArgument[0], 30}, {setTwo.ByArgument[1], 40},
	} {
		if err := item.binding.Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: item.value}); err != nil { t.Fatal(err) }
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- setOne.WriteBack() }()
	<-shared.entered
	// Consume the first provider attempt/acquisition, then prove the second
	// set reaches the provider but cannot acquire the domain while it is held.
	<-shared.attempted
	<-shared.acquired
	secondDone := make(chan error, 1)
	go func() { secondDone <- setTwo.WriteBack() }()
	<-shared.attempted
	select {
	case <-shared.acquired:
		t.Fatal("second set acquired the shared storage domain before the first lease was released")
	case <-secondDone:
		t.Fatal("second set completed while the first set still held the shared storage domain")
	case <-time.After(20 * time.Millisecond):
	}
	close(shared.release)
	<-shared.acquired

	if err := <-firstDone; err != nil { t.Fatalf("first set WriteBack: %v", err) }
	if err := <-secondDone; err != nil { t.Fatalf("second set WriteBack: %v", err) }
	if shared.acquisitions != 2 { t.Fatalf("shared-domain acquisitions = %d, want 2", shared.acquisitions) }
	if shared.maxActive != 1 { t.Fatalf("simultaneous shared-domain leases = %d, want 1", shared.maxActive) }
	if got, _ := sharedValue.Int64(); got != 30 { t.Fatalf("shared caller storage = %d, want second serialized write 30", got) }
}

func TestAutomationDispatchReferenceSetUsesOneBatchLeaseAndPreflightsAllRevisions(t *testing.T) {
	domain := &batchDispatchReferenceDomain{identity: "shared-environment", order: 1}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain: domain, value: &firstValue}
	second := &batchDispatchReference{domain: domain, value: &secondValue}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{10, 20} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: value}); err != nil { t.Fatal(err) }
	}
	if err := set.WriteBack(); err != nil { t.Fatalf("batch WriteBack: %v", err) }
	if domain.acquires != 1 || domain.closes != 1 { t.Fatalf("batch lease acquire/close = %d/%d, want 1/1", domain.acquires, domain.closes) }
	if domain.versionReads != 2 { t.Fatalf("locked revision reads = %d, want 2", domain.versionReads) }
	if domain.writes != 2 { t.Fatalf("writes = %d, want 2", domain.writes) }
	if got, _ := firstValue.Int64(); got != 10 { t.Fatalf("first value = %d, want 10", got) }
	if got, _ := secondValue.Int64(); got != 20 { t.Fatalf("second value = %d, want 20", got) }
}

func TestAutomationDispatchReferenceSetRejectsStaleBatchBeforeAnyWrite(t *testing.T) {
	domain := &batchDispatchReferenceDomain{identity: "shared-environment", order: 1}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain: domain, value: &firstValue}
	second := &batchDispatchReference{domain: domain, value: &secondValue}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{10, 20} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: value}); err != nil { t.Fatal(err) }
	}
	domain.bumpRevisionOnAcquire = second
	if err := set.WriteBack(); err == nil { t.Fatal("stale batch WriteBack unexpectedly succeeded") }
	if domain.acquires != 1 || domain.closes != 1 { t.Fatalf("batch lease acquire/close = %d/%d, want 1/1", domain.acquires, domain.closes) }
	if domain.versionReads != 2 { t.Fatalf("locked revision reads = %d, want all 2 destinations checked", domain.versionReads) }
	if domain.writes != 0 { t.Fatalf("writes before stale revision rejection = %d, want 0", domain.writes) }
	if got, _ := firstValue.Int64(); got != 1 { t.Fatalf("first value changed before complete revision validation: %d", got) }
	if got, _ := secondValue.Int64(); got != 99 { t.Fatalf("intervening second value = %d, want 99", got) }
}


func TestAutomationDispatchReferenceSetCoordinatesMultipleBatchDomainsInStableOrder(t *testing.T) {
	var acquired []uint64
	late := &batchDispatchReferenceDomain{identity: "late", order: 20, acquireOrder: &acquired}
	early := &batchDispatchReferenceDomain{identity: "early", order: 10, acquireOrder: &acquired}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain: late, value: &firstValue}
	second := &batchDispatchReference{domain: early, value: &secondValue}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: value}); err != nil { t.Fatal(err) }
	}
	if err := set.WriteBack(); err != nil { t.Fatalf("cross-domain WriteBack: %v", err) }
	if len(acquired) != 2 || acquired[0] != 10 || acquired[1] != 20 {
		t.Fatalf("domain acquisition order = %v, want [10 20]", acquired)
	}
	if late.closes != 1 || early.closes != 1 { t.Fatalf("domain lease closes = %d/%d, want 1/1", late.closes, early.closes) }
	if late.writes != 1 || early.writes != 1 { t.Fatalf("domain writes = %d/%d, want 1/1", late.writes, early.writes) }
	if got, _ := firstValue.Int64(); got != 11 { t.Fatalf("first value = %d, want 11", got) }
	if got, _ := secondValue.Int64(); got != 22 { t.Fatalf("second value = %d, want 22", got) }
}


func TestAutomationDispatchReferenceSetReleasesPartiallyAcquiredDomainsInReverseOrder(t *testing.T) {
	var acquired, closed []uint64
	first := &batchDispatchReferenceDomain{identity: "first", order: 10, acquireOrder: &acquired, closeOrder: &closed}
	second := &batchDispatchReferenceDomain{identity: "second", order: 20, acquireOrder: &acquired, closeOrder: &closed, failAcquire: true, closeError: true}
	firstValue, secondValue := Long(1), Long(2)
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: &batchDispatchReference{domain:first, value:&firstValue}},
			{Name: "second", ByReference: true, Reference: &batchDispatchReference{domain:second, value:&secondValue}},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "injected batch acquisition failure") || !strings.Contains(err.Error(), "injected batch lease close failure") {
		t.Fatalf("WriteBack error=%v, want both acquisition and partial-lease close failures", err)
	}
	if len(acquired) != 2 || acquired[0] != 10 || acquired[1] != 20 { t.Fatalf("acquisition order = %v", acquired) }
	if len(closed) != 2 || closed[0] != 20 || closed[1] != 10 { t.Fatalf("release order = %v, want [20 10]", closed) }
	if first.closes != 1 || second.closes != 1 { t.Fatalf("partial lease close counts = %d/%d, want 1/1", first.closes, second.closes) }
	if first.writes != 0 || second.writes != 0 { t.Fatalf("writes occurred before all leases acquired: %d/%d", first.writes, second.writes) }
	if got, _ := firstValue.Int64(); got != 1 { t.Fatalf("first value changed: %d", got) }
}


func TestAutomationDispatchReferenceBatchAcquirePanicReleasesEarlierLeases(t *testing.T) {
	var acquired, closed []uint64
	first := &batchDispatchReferenceDomain{identity: "panic-first", order: 10, acquireOrder: &acquired, closeOrder: &closed}
	second := &batchDispatchReferenceDomain{identity: "panic-second", order: 20, acquireOrder: &acquired, closeOrder: &closed, panicAcquire: true}
	firstValue, secondValue := Long(1), Long(2)
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: &batchDispatchReference{domain: first, value: &firstValue}},
			{Name: "second", ByReference: true, Reference: &batchDispatchReference{domain: second, value: &secondValue}},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: value}); err != nil { t.Fatal(err) }
	}
	err = set.WriteBack()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference.BeginBatchWrite" {
		t.Fatalf("WriteBack error = %v, want contained BeginBatchWrite panic", err)
	}
	if len(acquired) != 2 || acquired[0] != 10 || acquired[1] != 20 {
		t.Fatalf("acquisition order = %v, want [10 20]", acquired)
	}
	if len(closed) != 1 || closed[0] != 10 {
		t.Fatalf("released domains = %v, want only previously acquired domain [10]", closed)
	}
	if first.closes != 1 || second.closes != 0 {
		t.Fatalf("close counts = %d/%d, want 1/0", first.closes, second.closes)
	}
	if first.writes != 0 || second.writes != 0 {
		t.Fatalf("writes occurred after acquisition panic: %d/%d", first.writes, second.writes)
	}
	if got, _ := firstValue.Int64(); got != 1 { t.Fatalf("first value changed to %d, want 1", got) }
	if got, _ := secondValue.Int64(); got != 2 { t.Fatalf("second value changed to %d, want 2", got) }
}

func TestAutomationDispatchReferenceSetCompensatesAcrossDomainsAndRetainsRetry(t *testing.T) {
	var acquired, closed []uint64
	firstDomain := &batchDispatchReferenceDomain{identity:"first", order:10, acquireOrder:&acquired, closeOrder:&closed}
	secondDomain := &batchDispatchReferenceDomain{identity:"second", order:20, acquireOrder:&acquired, closeOrder:&closed}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain:firstDomain, value:&firstValue, failWriteAt:2}
	second := &batchDispatchReference{domain:secondDomain, value:&secondValue, failWriteAt:1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first", ByReference:true, Reference:first},
			{Name:"second", ByReference:true, Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	if err := set.WriteBack(); err == nil { t.Fatal("expected injected cross-domain write/compensation failure") }
	status := set.Status()
	if status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 1 {
		t.Fatalf("status after failed compensation = %+v", status)
	}
	if got, _ := firstValue.Int64(); got != 11 { t.Fatalf("first domain should retain the failed compensation value 11, got %d", got) }
	if got, _ := secondValue.Int64(); got != 2 { t.Fatalf("second domain value = %d, want restored 2", got) }
	if first.writeAttempts != 2 || second.writeAttempts != 2 {
		t.Fatalf("write attempts after rollback = %d/%d, want 2/2", first.writeAttempts, second.writeAttempts)
	}
	if err := set.RetryCompensation(); err != nil { t.Fatalf("retry compensation: %v", err) }
	if got, _ := firstValue.Int64(); got != 1 { t.Fatalf("first domain after retry = %d, want original 1", got) }
	if status = set.Status(); status.PendingCompensations != 0 || !status.CompensationComplete {
		t.Fatalf("compensation retry did not clear pending work: %+v", status)
	}
}


func TestAutomationDispatchReferenceBatchCloseFailureRetainsAllPublishedCompensations(t *testing.T) {
	var acquired, closed []uint64
	firstDomain := &batchDispatchReferenceDomain{identity:"close-first", order:10, acquireOrder:&acquired, closeOrder:&closed}
	secondDomain := &batchDispatchReferenceDomain{identity:"close-second", order:20, acquireOrder:&acquired, closeOrder:&closed, closeError:true}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain:firstDomain, value:&firstValue}
	second := &batchDispatchReference{domain:secondDomain, value:&secondValue}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first", ByReference:true, Reference:first},
			{Name:"second", ByReference:true, Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	err = set.WriteBack()
	if err == nil || !strings.Contains(err.Error(), "injected batch lease close failure") {
		t.Fatalf("WriteBack error=%v, want batch lease close failure", err)
	}
	status := set.Status()
	if status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 2 {
		t.Fatalf("status after close failure = %+v, want failed with two pending compensations", status)
	}
	if len(set.compensationPending) != 2 || set.compensationPending[0].ArgumentIndex != 1 || set.compensationPending[1].ArgumentIndex != 0 {
		t.Fatalf("deferred compensation order = %+v, want reverse argument order [1 0]", set.compensationPending)
	}
	if got, _ := firstValue.Int64(); got != 11 { t.Fatalf("first published value=%d, want 11 before retry", got) }
	if got, _ := secondValue.Int64(); got != 22 { t.Fatalf("second published value=%d, want 22 before retry", got) }
	if len(closed) != 2 || closed[0] != 20 || closed[1] != 10 {
		t.Fatalf("lease close order=%v, want [20 10]", closed)
	}
	if err := set.RetryCompensation(); err != nil { t.Fatalf("RetryCompensation: %v", err) }
	if got, _ := firstValue.Int64(); got != 1 { t.Fatalf("first restored value=%d, want 1", got) }
	if got, _ := secondValue.Int64(); got != 2 { t.Fatalf("second restored value=%d, want 2", got) }
	if status = set.Status(); status.PendingCompensations != 0 || !status.CompensationComplete {
		t.Fatalf("status after retry = %+v, want complete compensation", status)
	}
}

func TestAutomationDispatchReferenceBatchClosePanicRetainsCompensations(t *testing.T) {
	firstDomain := &batchDispatchReferenceDomain{identity:"panic-first", order:10}
	secondDomain := &batchDispatchReferenceDomain{identity:"panic-second", order:20, panicClose:true}
	firstValue, secondValue := Long(3), Long(4)
	first := &batchDispatchReference{domain:firstDomain, value:&firstValue}
	second := &batchDispatchReference{domain:secondDomain, value:&secondValue}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first", ByReference:true, Reference:first},
			{Name:"second", ByReference:true, Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{33, 44} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	err = set.WriteBack()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference batch lease Close" {
		t.Fatalf("WriteBack error=%T %v, want contained batch close panic", err, err)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 2 {
		t.Fatalf("status after close panic = %+v, want failed with two pending compensations", status)
	}
	if err := set.RetryCompensation(); err != nil { t.Fatalf("RetryCompensation: %v", err) }
	if got, _ := firstValue.Int64(); got != 3 { t.Fatalf("first restored value=%d, want 3", got) }
	if got, _ := secondValue.Int64(); got != 4 { t.Fatalf("second restored value=%d, want 4", got) }
}


func TestAutomationDispatchReferenceBatchPinsResolvedDomainAcrossCommit(t *testing.T) {
	firstDomain := &batchDispatchReferenceDomain{identity:"pinned-first", order:10}
	secondDomain := &batchDispatchReferenceDomain{identity:"pinned-second", order:20}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain:firstDomain, value:&firstValue, driftBatchIdentity:true}
	second := &batchDispatchReference{domain:secondDomain, value:&secondValue, driftBatchIdentity:true}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first", ByReference:true, Reference:first},
			{Name:"second", ByReference:true, Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{101, 202} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	if err := set.WriteBack(); err != nil { t.Fatalf("WriteBack with stable domain snapshot: %v", err) }
	if first.batchIdentityCalls != 1 || second.batchIdentityCalls != 1 {
		t.Fatalf("batch identity callbacks = %d/%d, want exactly one discovery call per reference", first.batchIdentityCalls, second.batchIdentityCalls)
	}
	if got, _ := firstValue.Int64(); got != 101 { t.Fatalf("first value=%d, want 101", got) }
	if got, _ := secondValue.Int64(); got != 202 { t.Fatalf("second value=%d, want 202", got) }
}


func TestAutomationDispatchReferenceBatchWritePanicIsContainedAndCompensated(t *testing.T) {
	firstDomain := &batchDispatchReferenceDomain{identity:"panic-write-first", order:10}
	secondDomain := &batchDispatchReferenceDomain{identity:"panic-write-second", order:20}
	firstValue, secondValue := Long(1), Long(2)
	first := &batchDispatchReference{domain:firstDomain, value:&firstValue}
	second := &batchDispatchReference{domain:secondDomain, value:&secondValue, panicWriteAt:1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first", ByReference:true, Reference:first},
			{Name:"second", ByReference:true, Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	err = set.WriteBack()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference batch write" {
		t.Fatalf("WriteBack error=%T %v, want contained batch write panic", err, err)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 0 {
		t.Fatalf("status after compensated write panic = %+v, want failed with complete compensation", status)
	}
	if got, _ := firstValue.Int64(); got != 1 { t.Fatalf("first value after rollback=%d, want 1", got) }
	if got, _ := secondValue.Int64(); got != 2 { t.Fatalf("second value after rollback=%d, want 2", got) }
	if firstDomain.closes != 1 || secondDomain.closes != 1 { t.Fatalf("lease closes=%d/%d, want 1/1", firstDomain.closes, secondDomain.closes) }
}

func TestAutomationDispatchReferenceBatchCompensationPanicRemainsRetryable(t *testing.T) {
	firstDomain := &batchDispatchReferenceDomain{identity:"panic-comp-first", order:10}
	secondDomain := &batchDispatchReferenceDomain{identity:"panic-comp-second", order:20}
	firstValue, secondValue := Long(3), Long(4)
	first := &batchDispatchReference{domain:firstDomain, value:&firstValue, panicWriteAt:2}
	second := &batchDispatchReference{domain:secondDomain, value:&secondValue, failWriteAt:1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name:"first", ByReference:true, Reference:first},
			{Name:"second", ByReference:true, Reference:second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for index, value := range []int32{33, 44} {
		if err := set.ByArgument[index].Cell.Write(AutomationValue{VARTYPE:AutomationVTI4, Value:value}); err != nil { t.Fatal(err) }
	}
	err = set.WriteBack()
	var panicErr *DispatchReferenceCallbackPanicError
	if !errors.As(err, &panicErr) || panicErr.Operation != "DispatchReference batch write" {
		t.Fatalf("WriteBack error=%T %v, want compensation write panic", err, err)
	}
	if status := set.Status(); status.Outcome != AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 1 {
		t.Fatalf("status after compensation panic = %+v, want one retryable compensation", status)
	}
	if err := set.RetryCompensation(); err != nil { t.Fatalf("RetryCompensation after panic: %v", err) }
	if got, _ := firstValue.Int64(); got != 3 { t.Fatalf("first restored value=%d, want 3", got) }
	if got, _ := secondValue.Int64(); got != 4 { t.Fatalf("second value=%d, want 4", got) }
	if status := set.Status(); status.PendingCompensations != 0 || !status.CompensationComplete {
		t.Fatalf("status after retry=%+v, want complete", status)
	}
}


func TestAutomationDispatchReferenceSetSerializesRetryAgainstWriteBackCompensation(t *testing.T) {
	value := Long(5)
	first := &blockNthAutomationDispatchReference{
		automationDispatchReferenceStub: &automationDispatchReferenceStub{
			identity: "writeback-retry-serialization", value: &value, failWriteAt: 2,
		},
		blockAt: 2, entered: make(chan struct{}), release: make(chan struct{}),
	}
	secondValue := Long(6)
	second := &automationDispatchReferenceStub{identity: "writeback-retry-trigger", value: &secondValue, failWriteAt: 1}
	set, err := BindAutomationDispatchReferences(
		[]DispatchArgument{
			{Name: "first", ByReference: true, Reference: first},
			{Name: "second", ByReference: true, Reference: second},
		},
		[]AutomationVARTYPE{AutomationVTI4, AutomationVTI4},
	)
	if err != nil { t.Fatal(err) }
	for i, staged := range []int32{50, 60} {
		if err := set.ByArgument[i].Cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: staged}); err != nil { t.Fatal(err) }
	}

	writeDone := make(chan error, 1)
	go func() { writeDone <- set.WriteBack() }()
	<-first.entered // WriteBack is inside the failing compensation callback.

	retryStarted := make(chan struct{})
	retryDone := make(chan error, 1)
	go func() { close(retryStarted); retryDone <- set.RetryCompensation() }()
	<-retryStarted
	close(first.release)

	if err := <-writeDone; err == nil { t.Fatal("WriteBack unexpectedly succeeded") }
	if err := <-retryDone; err != nil { t.Fatalf("RetryCompensation after WriteBack: %v", err) }
	if first.calls != 3 { t.Fatalf("reference Write callbacks = %d, want 3 (forward, failed compensation, successful retry)", first.calls) }
	if got, _ := value.Int64(); got != 5 { t.Fatalf("restored caller value = %d, want 5", got) }
	if status := set.Status(); status.PendingCompensations != 0 || !status.CompensationComplete {
		t.Fatalf("final compensation status = %+v, want complete", status)
	}
}
