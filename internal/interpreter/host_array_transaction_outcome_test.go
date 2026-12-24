package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type outcomeHostArrayProperties struct {
	values map[string]runtime.Variant
	writes map[string]int
	events []string
	compensationErr error
}

func (h *outcomeHostArrayProperties) ReadMember(name string) (runtime.Variant, error) {
	value, ok := h.values[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("unknown property %s", name)
	}
	return value.Clone(), nil
}

func (h *outcomeHostArrayProperties) LetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	key := strings.ToLower(name)
	h.writes[key]++
	h.events = append(h.events, fmt.Sprintf("%s#%d", key, h.writes[key]))
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(h.values[key]); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return false, err
	}
	h.values[key] = next
	if key == "b" && h.writes[key] == 1 {
		return true, errors.New("Host setter reported failure after publishing B")
	}
	if key == "b" && h.writes[key] == 2 && h.compensationErr != nil {
		return true, h.compensationErr
	}
	return true, nil
}

func newOutcomeHostArrayProperties(t *testing.T) *outcomeHostArrayProperties {
	t.Helper()
	values := make(map[string]runtime.Variant, 2)
	for _, name := range []string{"a", "b"} {
		value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
		if err != nil {
			t.Fatal(err)
		}
		if err := value.SetArrayAt([]int64{0}, runtime.Long(17)); err != nil {
			t.Fatal(err)
		}
		values[name] = value
	}
	return &outcomeHostArrayProperties{values: values, writes: make(map[string]int)}
}

func TestMultiTargetHostArrayTransactionsCompensateCommittedErrorOutcome(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2)",
		"Erase obj.A, obj.B",
	} {
		t.Run(statement, func(t *testing.T) {
			host := newOutcomeHostArrayProperties(t)
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(statement))
			if err == nil || !strings.Contains(err.Error(), "after publishing B") {
				t.Fatalf("execution error = %v, want post-publication Host error", err)
			}
			if got, want := strings.Join(host.events, ","), "a#1,b#1,b#2,a#2"; got != want {
				t.Fatalf("Host write/compensation order = %q, want %q", got, want)
			}
			assertHostArrayPropertyRestored(t, host.values["a"], "a")
			assertHostArrayPropertyRestored(t, host.values["b"], "b")
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
			for _, value := range host.values {
				if err := runtime.CloseOwnedObjectReferences(value); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}


type outcomeIndexedHostArrayProperties struct {
	values map[int64]runtime.Variant
	writes map[int64]int
	events []string
}

func (h *outcomeIndexedHostArrayProperties) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Item") || len(arguments) != 1 {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	index, err := arguments[0].Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	value, ok := h.values[index]
	if !ok {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	return value.Clone(), nil
}

func (h *outcomeIndexedHostArrayProperties) LetMemberWithArgumentsWithOutcome(name string, arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	if !strings.EqualFold(name, "Item") || len(arguments) != 1 {
		return false, ErrUnsupportedMember
	}
	index, err := arguments[0].Int64()
	if err != nil {
		return false, err
	}
	h.writes[index]++
	h.events = append(h.events, fmt.Sprintf("%d#%d", index, h.writes[index]))
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(h.values[index]); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return false, err
	}
	h.values[index] = next
	if index == 1 && h.writes[index] == 1 {
		return true, errors.New("indexed Host setter reported failure after publishing Item(1)")
	}
	return true, nil
}

func TestIndexedHostArrayTransactionsCompensateCommittedErrorOutcome(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.Item(0)(0 To 2), obj.Item(1)(0 To 2)",
		"Erase obj.Item(0), obj.Item(1)",
	} {
		t.Run(statement, func(t *testing.T) {
			values := make(map[int64]runtime.Variant, 2)
			for index := int64(0); index < 2; index++ {
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
				if err != nil {
					t.Fatal(err)
				}
				if err := value.SetArrayAt([]int64{0}, runtime.Long(17)); err != nil {
					t.Fatal(err)
				}
				values[index] = value
			}
			host := &outcomeIndexedHostArrayProperties{values: values, writes: make(map[int64]int)}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(statement))
			if err == nil || !strings.Contains(err.Error(), "after publishing Item(1)") {
				t.Fatalf("execution error = %v, want indexed post-publication Host error", err)
			}
			if got, want := strings.Join(host.events, ","), "0#1,1#1,1#2,0#2"; got != want {
				t.Fatalf("indexed Host write/compensation order = %q, want %q", got, want)
			}
			for index, value := range host.values {
				assertHostArrayPropertyRestored(t, value, fmt.Sprintf("Item(%d)", index))
			}
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
			for _, value := range host.values {
				if err := runtime.CloseOwnedObjectReferences(value); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}


type outcomeSetHost struct { value runtime.Variant; calls int }
func (h *outcomeSetHost) ReadMember(name string) (runtime.Variant, error) { return h.value.Clone(), nil }
func (h *outcomeSetHost) SetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
 h.calls++; h.value = value.Clone(); return true, errors.New("Property Set published before failure")
}
func TestHostMemberPropertySetCommittedErrorIsMarked(t *testing.T) {
 host := &outcomeSetHost{value: runtime.Nothing()}
 ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
 cell, err := hostMemberCell(ctx, host, "Value"); if err != nil { t.Fatal(err) }
 err = cell.writeValue(runtime.Long(7), ast.SetAssignment)
 if !errors.Is(err, errAssignmentCommitted) { t.Fatalf("Set error = %v, want committed marker", err) }
 if host.calls != 1 { t.Fatalf("Set calls = %d, want 1", host.calls) }
 if got, _ := host.value.Int64(); got != 7 { t.Fatalf("published Set value = %d, want 7", got) }
 if err := ctx.Close(); err != nil { t.Fatal(err) }
}

type indexedOutcomeSetHost struct { value runtime.Variant; calls int }
func (h *indexedOutcomeSetHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) { return h.value.Clone(), nil }
func (h *indexedOutcomeSetHost) SetMemberWithArgumentsWithOutcome(name string, arguments []runtime.Variant, value runtime.Variant) (bool, error) {
 h.calls++; h.value = value.Clone(); return true, errors.New("indexed Property Set published before failure")
}
func TestIndexedHostPropertySetCommittedErrorIsMarked(t *testing.T) {
 host := &indexedOutcomeSetHost{value: runtime.Nothing()}
 ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
 cell, err := indexedMemberCell(ctx, host, "Item", []runtime.Variant{runtime.Long(3)}); if err != nil { t.Fatal(err) }
 err = cell.writeValue(runtime.Long(9), ast.SetAssignment)
 if !errors.Is(err, errAssignmentCommitted) { t.Fatalf("indexed Set error = %v, want committed marker", err) }
 if host.calls != 1 { t.Fatalf("indexed Set calls = %d, want 1", host.calls) }
 if got, _ := host.value.Int64(); got != 9 { t.Fatalf("published indexed Set value = %d, want 9", got) }
 if err := ctx.Close(); err != nil { t.Fatal(err) }
}


// A Set outcome of (false, nil) is contradictory: the adapter claims that no
// publication occurred but also reports success. The interpreter must reject
// this contract violation rather than silently treating the assignment as done.
type noCommitOutcomeSetHost struct {
	calls int
}

func (h *noCommitOutcomeSetHost) ReadMember(name string) (runtime.Variant, error) {
	return runtime.Nothing(), nil
}

func (h *noCommitOutcomeSetHost) SetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	h.calls++
	return false, nil
}

func TestHostMemberPropertySetRejectsNoCommitWithoutError(t *testing.T) {
	host := &noCommitOutcomeSetHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cell, err := hostMemberCell(ctx, host, "Value")
	if err != nil {
		t.Fatal(err)
	}
	err = cell.writeValue(runtime.Long(7), ast.SetAssignment)
	if !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("Set error = %v, want ErrInvalidAssignment", err)
	}
	if errors.Is(err, errAssignmentCommitted) {
		t.Fatalf("Set error = %v, must not carry committed marker", err)
	}
	if host.calls != 1 {
		t.Fatalf("Set calls = %d, want 1", host.calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
}

type noCommitIndexedOutcomeSetHost struct {
	calls int
}

func (h *noCommitIndexedOutcomeSetHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	return runtime.Nothing(), nil
}

func (h *noCommitIndexedOutcomeSetHost) SetMemberWithArgumentsWithOutcome(name string, arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	h.calls++
	return false, nil
}

func TestIndexedHostPropertySetRejectsNoCommitWithoutError(t *testing.T) {
	host := &noCommitIndexedOutcomeSetHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cell, err := indexedMemberCell(ctx, host, "Item", []runtime.Variant{runtime.Long(3)})
	if err != nil {
		t.Fatal(err)
	}
	err = cell.writeValue(runtime.Long(9), ast.SetAssignment)
	if !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("indexed Set error = %v, want ErrInvalidAssignment", err)
	}
	if errors.Is(err, errAssignmentCommitted) {
		t.Fatalf("indexed Set error = %v, must not carry committed marker", err)
	}
	if host.calls != 1 {
		t.Fatalf("indexed Set calls = %d, want 1", host.calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
}


type outcomeSetResultHost struct {
	committed bool
	writeErr  error
	calls     int
}

func (h *outcomeSetResultHost) ReadMember(name string) (runtime.Variant, error) {
	return runtime.Nothing(), nil
}

func (h *outcomeSetResultHost) SetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	h.calls++
	return h.committed, h.writeErr
}

type outcomeIndexedSetResultHost struct {
	committed bool
	writeErr  error
	calls     int
}

func (h *outcomeIndexedSetResultHost) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	return runtime.Nothing(), nil
}

func (h *outcomeIndexedSetResultHost) SetMemberWithArgumentsWithOutcome(name string, arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	h.calls++
	return h.committed, h.writeErr
}

func TestHostMemberPropertySetOutcomeMatrix(t *testing.T) {
	writeErr := errors.New("Host rejected Set without publishing")
	for _, test := range []struct {
		name      string
		committed bool
		writeErr  error
		wantErr   error
		wantMark  bool
	}{
		{name: "committed", committed: true},
		{name: "not committed", writeErr: writeErr, wantErr: writeErr},
		{name: "committed with error", committed: true, writeErr: writeErr, wantErr: writeErr, wantMark: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &outcomeSetResultHost{committed: test.committed, writeErr: test.writeErr}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			cell, err := hostMemberCell(ctx, host, "Value")
			if err != nil {
				t.Fatal(err)
			}
			err = cell.writeValue(runtime.Long(11), ast.SetAssignment)
			if test.wantErr == nil && err != nil {
				t.Fatalf("Set error = %v, want nil", err)
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("Set error = %v, want %v", err, test.wantErr)
			}
			if got := errors.Is(err, errAssignmentCommitted); got != test.wantMark {
				t.Fatalf("committed marker = %v, want %v (error %v)", got, test.wantMark, err)
			}
			if host.calls != 1 {
				t.Fatalf("Set calls = %d, want 1", host.calls)
			}
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIndexedHostPropertySetOutcomeMatrix(t *testing.T) {
	writeErr := errors.New("indexed Host rejected Set without publishing")
	for _, test := range []struct {
		name      string
		committed bool
		writeErr  error
		wantErr   error
		wantMark  bool
	}{
		{name: "committed", committed: true},
		{name: "not committed", writeErr: writeErr, wantErr: writeErr},
		{name: "committed with error", committed: true, writeErr: writeErr, wantErr: writeErr, wantMark: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &outcomeIndexedSetResultHost{committed: test.committed, writeErr: test.writeErr}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			cell, err := indexedMemberCell(ctx, host, "Item", []runtime.Variant{runtime.Long(4)})
			if err != nil {
				t.Fatal(err)
			}
			err = cell.writeValue(runtime.Long(12), ast.SetAssignment)
			if test.wantErr == nil && err != nil {
				t.Fatalf("indexed Set error = %v, want nil", err)
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("indexed Set error = %v, want %v", err, test.wantErr)
			}
			if got := errors.Is(err, errAssignmentCommitted); got != test.wantMark {
				t.Fatalf("indexed committed marker = %v, want %v (error %v)", got, test.wantMark, err)
			}
			if host.calls != 1 {
				t.Fatalf("indexed Set calls = %d, want 1", host.calls)
			}
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMultiTargetHostArrayTransactionsReportCommittedCompensationErrorAndContinue(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2)",
		"Erase obj.A, obj.B",
	} {
		t.Run(statement, func(t *testing.T) {
			host := newOutcomeHostArrayProperties(t)
			compensationErr := errors.New("Host reported error after publishing compensation for B")
			host.compensationErr = compensationErr
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(statement))
			if err == nil || !strings.Contains(err.Error(), "after publishing B") || !errors.Is(err, compensationErr) {
				t.Fatalf("transaction error = %v, want commit and committed-compensation errors", err)
			}
			if got, want := strings.Join(host.events, ","), "a#1,b#1,b#2,a#2"; got != want {
				t.Fatalf("Host write/compensation order = %q, want %q", got, want)
			}
			assertHostArrayPropertyRestored(t, host.values["a"], "a")
			assertHostArrayPropertyRestored(t, host.values["b"], "b")
			if err := ctx.Close(); err != nil {
				t.Fatal(err)
			}
			for _, value := range host.values {
				if err := runtime.CloseOwnedObjectReferences(value); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

var errHostArrayObjectReleaseOnce = errors.New("Host array object Release failed once")

func cloneObjectReferenceIDs(ids map[string]int) map[string]int {
	clone := make(map[string]int, len(ids))
	for id, count := range ids {
		if count != 0 {
			clone[id] = count
		}
	}
	return clone
}

type hostArrayObjectReferenceState struct {
	active            int
	clones            int
	releases          int
	failReleaseOnce   bool
	failReleaseIDs    map[string]bool
	failedReleaseIDs  map[string]bool
	failCloneIDs      map[string]bool
	failedCloneIDs    map[string]bool
	activeIDs         map[string]int
	releaseAttempts   int
	releaseAttemptsByID map[string]int
}

type hostArrayObjectReference struct {
	state  *hostArrayObjectReferenceState
	id     string
	closed bool
}

func (o *hostArrayObjectReference) CloneAutomationObjectReference() (runtime.Object, error) {
	if o.state.failCloneIDs[o.id] && !o.state.failedCloneIDs[o.id] {
		if o.state.failedCloneIDs == nil {
			o.state.failedCloneIDs = make(map[string]bool)
		}
		o.state.failedCloneIDs[o.id] = true
		return nil, fmt.Errorf("injected object-reference clone failure for %s", o.id)
	}
	o.state.active++
	o.state.clones++
	if o.state.activeIDs == nil {
		o.state.activeIDs = make(map[string]int)
	}
	o.state.activeIDs[o.id]++
	return &hostArrayObjectReference{state: o.state, id: o.id}, nil
}

func (o *hostArrayObjectReference) Close() error {
	if o.closed {
		return nil
	}
	o.state.releaseAttempts++
	if o.state.releaseAttemptsByID == nil {
		o.state.releaseAttemptsByID = make(map[string]int)
	}
	o.state.releaseAttemptsByID[o.id]++
	if o.state.failReleaseOnce {
		o.state.failReleaseOnce = false
		return errHostArrayObjectReleaseOnce
	}
	if o.state.failReleaseIDs[o.id] && !o.state.failedReleaseIDs[o.id] {
		o.state.failedReleaseIDs[o.id] = true
		return errHostArrayObjectReleaseOnce
	}
	o.closed = true
	o.state.active--
	if o.state.activeIDs != nil {
		o.state.activeIDs[o.id]--
		if o.state.activeIDs[o.id] == 0 {
			delete(o.state.activeIDs, o.id)
		}
	}
	o.state.releases++
	return nil
}

type objectBearingOutcomeHostArrays struct {
	values map[string]runtime.Variant
	writes map[string]int
	state  *hostArrayObjectReferenceState
}

func (h *objectBearingOutcomeHostArrays) ReadMember(name string) (runtime.Variant, error) {
	value, ok := h.values[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	return runtime.CloneOwnedObjectReferences(value)
}

func (h *objectBearingOutcomeHostArrays) LetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	key := strings.ToLower(name)
	h.writes[key]++
	next, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil {
		return false, err
	}
	if err := runtime.CloseOwnedObjectReferences(h.values[key]); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return false, err
	}
	h.values[key] = next
	if key == "b" && h.writes[key] == 1 {
		return true, errors.New("object-bearing Host setter failed after publishing B")
	}
	if key == "b" && h.writes[key] == 2 {
		return true, errors.New("object-bearing Host compensation failed after publishing B")
	}
	return true, nil
}

func newObjectBearingOutcomeHostArrays(t *testing.T) *objectBearingOutcomeHostArrays {
	t.Helper()
	state := &hostArrayObjectReferenceState{}
	values := make(map[string]runtime.Variant, 2)
	for _, name := range []string{"a", "b"} {
		initial, err := runtime.ArrayWithBounds(
			[]runtime.ArrayBound{{Lower: 0, Upper: 1}},
			runtime.ObjectValue(&hostArrayObjectReference{state: state, id: name + "-default"}),
		)
		if err != nil {
			t.Fatal(err)
		}
		for index := int64(0); index <= 1; index++ {
			if err := initial.SetArrayAt([]int64{index}, runtime.ObjectValue(&hostArrayObjectReference{state: state, id: fmt.Sprintf("%s-%d", name, index)})); err != nil {
				t.Fatal(err)
			}
		}
		owned, cloneErr := runtime.CloneOwnedObjectReferences(initial)
		closeErr := runtime.CloseOwnedObjectReferences(initial)
		if err := errors.Join(cloneErr, closeErr); err != nil {
			t.Fatalf("clone and release temporary initial array: %v", err)
		}
		values[name] = owned
	}
	return &objectBearingOutcomeHostArrays{
		values: values,
		writes: make(map[string]int),
		state:  state,
	}
}

func TestMultiTargetHostArrayTransactionsReleaseObjectSnapshotsAfterCommittedCompensationErrors(t *testing.T) {
	for _, statement := range []string{
		"ReDim obj.A(0 To 2), obj.B(0 To 2)",
		"Erase obj.A, obj.B",
	} {
		t.Run(statement, func(t *testing.T) {
			host := newObjectBearingOutcomeHostArrays(t)
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(statement))
			if err == nil ||
				!strings.Contains(err.Error(), "failed after publishing B") ||
				!strings.Contains(err.Error(), "compensation failed after publishing B") {
				t.Fatalf("transaction error = %v, want commit and compensation errors", err)
			}
			stageIDs := []string{fmt.Sprintf("after Execute: active=%d IDs=%v", host.state.active, cloneObjectReferenceIDs(host.state.activeIDs))}
			if got, want := host.writes["a"], 2; got != want {
				t.Fatalf("A writes = %d, want commit plus compensation (%d)", got, want)
			}
			if got, want := host.writes["b"], 2; got != want {
				t.Fatalf("B writes = %d, want commit plus compensation (%d)", got, want)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("context Close: %v", err)
			}
			stageIDs = append(stageIDs, fmt.Sprintf("after context Close: active=%d IDs=%v", host.state.active, cloneObjectReferenceIDs(host.state.activeIDs)))
			for name, value := range host.values {
				if err := runtime.CloseOwnedObjectReferences(value); err != nil {
					t.Fatalf("close Host property %s: %v", name, err)
				}
			}
			stageIDs = append(stageIDs, fmt.Sprintf("after Host property close: active=%d IDs=%v", host.state.active, cloneObjectReferenceIDs(host.state.activeIDs)))
			if host.state.active != 0 {
				t.Fatalf("object reference leases still active=%d (clones=%d releases=%d, remaining IDs=%v, stages=%v)", host.state.active, host.state.clones, host.state.releases, host.state.activeIDs, stageIDs)
			}
			if host.state.clones != host.state.releases {
				t.Fatalf("object reference clone/release mismatch: clones=%d releases=%d", host.state.clones, host.state.releases)
			}
		})
	}
}





// A transient Host proxy must transfer a failed partial-clone rollback to the
// Context. The proxy variable itself is not registered in Environment.values,
// so a variable-local retry queue would be abandoned during teardown.
func TestCurrentOwnedHostArrayReadRetainsPartialCloneRollbackInContext(t *testing.T) {
	state := &hostArrayObjectReferenceState{
		failReleaseOnce: true,
	}
	source, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 1}},
		runtime.Nothing(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(&hostArrayObjectReference{state: state, id: "first"})); err != nil {
		t.Fatal(err)
	}
	if err := source.SetArrayAt([]int64{1}, runtime.ObjectValue(&hostArrayObjectReference{state: state, id: "second"})); err != nil {
		t.Fatal(err)
	}
	// Inject only after fixture construction, so the failure exercises the
	// currentOwnedValue snapshot clone rather than SetArrayAt's element retain.
	state.failCloneIDs = map[string]bool{"second": true}

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	proxy := &variable{
		proxyContext:     ctx,
		ownerEnvironment: ctx.Variables,
		readValue: func() (runtime.Variant, error) {
			return source, nil
		},
	}
	if _, err := proxy.currentOwnedValue(); err == nil || !strings.Contains(err.Error(), "injected object-reference clone failure for second") {
		t.Fatalf("currentOwnedValue error = %v, want injected partial-clone failure", err)
	}
	if got := len(ctx.pendingCloneCleanup); got != 1 {
		t.Fatalf("pending Context clone rollback entries = %d, want 1", got)
	}
	if ctx.pendingCloneCleanup[0].cleanup == nil || ctx.pendingCloneCleanup[0].token == nil {
		t.Fatal("pending Context clone rollback must retain its handle and dependency token")
	}
	if got := state.active; got != 1 {
		t.Fatalf("active references after failed rollback = %d, want 1 retained for retry", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry partial-clone rollback: %v", err)
	}
	if got := len(ctx.pendingCloneCleanup); got != 0 {
		t.Fatalf("pending Context clone rollback entries after Close = %d, want 0", got)
	}
	if got := state.active; got != 0 {
		t.Fatalf("active references after Context.Close = %d, want 0", got)
	}
	if got := state.clones; got != state.releases {
		t.Fatalf("object reference clone/release mismatch: clones=%d releases=%d", got, state.releases)
	}
}

func TestCurrentOwnedHostArrayReadRetriesSourceReleaseFailure(t *testing.T) {
	host := newObjectBearingOutcomeHostArrays(t)
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}

	// ReadMember returns an owned object graph. currentOwnedValue must close
	// that source after taking its independent transaction snapshot. A failed
	// source Release must be transferred to the EvaluationContext's tracked
	// Variant cleanup queue because this transient member proxy is not stored
	// in Environment.values and its private variable queue is not a teardown
	// owner.
	// Target the leaf that previously remained active after teardown so
	// the regression is deterministic and its retry count is attributable.
	host.state.failReleaseIDs = map[string]bool{"a-1": true}
	host.state.failedReleaseIDs = make(map[string]bool)
	err := ctx.Execute(parseStatementsForContext("Erase obj.A"))
	if !errors.Is(err, errHostArrayObjectReleaseOnce) {
		t.Fatalf("Erase error = %v, want transient source-read Release failure", err)
	}
	if got := host.writes["a"]; got != 0 {
		t.Fatalf("Host writes after failed source cleanup = %d, want no commit", got)
	}
	if got := len(ctx.pendingVariantCleanup); got != 1 {
		t.Fatalf("pending context Variant cleanup entries = %d, want 1 retained source graph", got)
	}
	if ctx.pendingVariantCleanup[0].token == nil {
		t.Fatal("pending source graph cleanup has no tracked dependency token")
	}
	// Preserve the per-ID ownership state before teardown so a later failure
	// distinguishes source-read cleanup from Context.Close retry behavior.
	afterExecuteActive := host.state.active
	afterExecuteIDs := cloneObjectReferenceIDs(host.state.activeIDs)
	// Do not assert an aggregate count before teardown: the proxy read cache
	// owns a separate snapshot in addition to the failed temporary graph. The
	// post-Close identity set below verifies that both context-owned graphs
	// were released without touching any Host-owned property leaf.
	if err := ctx.Close(); err != nil {
		afterFailedCloseActive := host.state.active
		afterFailedCloseIDs := cloneObjectReferenceIDs(host.state.activeIDs)
		t.Fatalf("context Close should retry failed source-read Release: %v (after Execute: active=%d IDs=%v; after failed Close: active=%d IDs=%v; pending Variant cleanup=%d; release attempts=%v)", err, afterExecuteActive, afterExecuteIDs, afterFailedCloseActive, afterFailedCloseIDs, len(ctx.pendingVariantCleanup), host.state.releaseAttemptsByID)
	}
	// Context teardown owns only the transient Property Get result; the two
	// Host property arrays remain alive until the explicit Host teardown below.
	// Each array contains its default object plus two indexed objects.
	if got, want := host.state.active, 6; got != want {
		t.Fatalf("active object references after Context.Close = %d, want %d Host-owned references only (IDs=%v, pending Variant cleanup=%d, release attempts=%v; after Execute: active=%d IDs=%v)", got, want, host.state.activeIDs, len(ctx.pendingVariantCleanup), host.state.releaseAttemptsByID, afterExecuteActive, afterExecuteIDs)
	}
	wantIDs := map[string]int{
		"a-default": 1, "a-0": 1, "a-1": 1,
		"b-default": 1, "b-0": 1, "b-1": 1,
	}
	if len(host.state.activeIDs) != len(wantIDs) {
		t.Fatalf("active object IDs after Context.Close = %v, want only Host-owned IDs %v (after Execute: active=%d IDs=%v)", host.state.activeIDs, wantIDs, afterExecuteActive, afterExecuteIDs)
	}
	for id, want := range wantIDs {
		if got := host.state.activeIDs[id]; got != want {
			t.Fatalf("active object ID %q after Context.Close = %d, want %d (all IDs=%v, release attempts=%v; after Execute: active=%d IDs=%v)", id, got, want, host.state.activeIDs, host.state.releaseAttemptsByID, afterExecuteActive, afterExecuteIDs)
		}
	}
	if got := len(ctx.pendingVariantCleanup); got != 0 {
		t.Fatalf("pending Context Variant cleanup entries after Close = %d, want 0", got)
	}
	if !host.state.failedReleaseIDs["a-1"] {
		t.Fatal("the targeted a-1 Release failure was not exercised")
	}
	if got := host.state.releaseAttemptsByID["a-1"]; got < 2 {
		t.Fatalf("a-1 Release attempts after Context.Close = %d, want at least the failed attempt and its retry", got)
	}
	for name, value := range host.values {
		if err := runtime.CloseOwnedObjectReferences(value); err != nil {
			t.Fatalf("close Host property %s: %v", name, err)
		}
	}
	afterHostTeardownActive := host.state.active
	afterHostTeardownIDs := cloneObjectReferenceIDs(host.state.activeIDs)
	if afterHostTeardownActive != 0 {
		t.Fatalf("active object references after retry and Host teardown = %d (IDs=%v; after Execute: active=%d IDs=%v)", afterHostTeardownActive, afterHostTeardownIDs, afterExecuteActive, afterExecuteIDs)
	}
	if host.state.clones != host.state.releases {
		t.Fatalf("object reference clone/release mismatch: clones=%d releases=%d (after Host teardown: active=%d IDs=%v; after Execute: active=%d IDs=%v)", host.state.clones, host.state.releases, afterHostTeardownActive, afterHostTeardownIDs, afterExecuteActive, afterExecuteIDs)
	}
}



func TestHostArrayReplacementRetainsOldObjectGraphWhenReleaseFails(t *testing.T) {
	host := newObjectBearingOutcomeHostArrays(t)
	// Inject a transient Release failure while the Host is replacing property A.
	host.state.failReleaseOnce = true
	replacement, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.ObjectValue(&hostArrayObjectReference{state: host.state}),
	)
	if err != nil {
		t.Fatal(err)
	}
	committed, writeErr := host.LetMemberWithOutcome("A", replacement)
	if committed || !errors.Is(writeErr, errHostArrayObjectReleaseOnce) {
		t.Fatalf("first replacement outcome = (%v, %v), want not-committed Release error", committed, writeErr)
	}
	// The Host must retain the old property value and its failed leaf so a
	// subsequent cleanup attempt can finish it; the rejected new snapshot is
	// independently released by the setter.
	if got := host.state.active; got == 0 {
		t.Fatal("all object references were released; failed old property lease was lost")
	}
	committed, writeErr = host.LetMemberWithOutcome("A", replacement)
	if writeErr != nil || !committed {
		t.Fatalf("retry replacement outcome = (%v, %v), want committed", committed, writeErr)
	}
	for name, value := range host.values {
		if err := runtime.CloseOwnedObjectReferences(value); err != nil {
			t.Fatalf("close Host value %s: %v", name, err)
		}
	}
	if got := host.state.active; got != 0 {
		t.Fatalf("active object references after retry and teardown = %d, want 0", got)
	}
	if host.state.clones != host.state.releases {
		t.Fatalf("object reference clone/release mismatch after retry: clones=%d releases=%d", host.state.clones, host.state.releases)
	}
	if host.state.releaseAttempts <= host.state.releases {
		t.Fatalf("release attempts = %d, successful releases = %d; want a retried failed Release", host.state.releaseAttempts, host.state.releases)
	}
}


func TestHostArrayReplacementRetriesEveryFailedObjectLeafIndependently(t *testing.T) {
	host := newObjectBearingOutcomeHostArrays(t)
	assertActiveIDs := func(stage string, want map[string]int) {
		t.Helper()
		if len(host.state.activeIDs) != len(want) {
			t.Fatalf("%s active IDs = %v, want %v", stage, host.state.activeIDs, want)
		}
		for id, count := range want {
			if got := host.state.activeIDs[id]; got != count {
				t.Fatalf("%s active ID %q count = %d, want %d (all IDs: %v)", stage, id, got, count, host.state.activeIDs)
			}
		}
	}
	host.state.failReleaseIDs = map[string]bool{"a-1": true, "a-default": true}
	host.state.failedReleaseIDs = make(map[string]bool)
	replacement, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(99),
	)
	if err != nil {
		t.Fatal(err)
	}
	committed, writeErr := host.LetMemberWithOutcome("A", replacement)
	if committed || !errors.Is(writeErr, errHostArrayObjectReleaseOnce) {
		t.Fatalf("replacement outcome = (%v, %v), want not-committed with multiple Release errors", committed, writeErr)
	}
	if len(host.state.failedReleaseIDs) != 2 {
		t.Fatalf("independently failed object leaves = %d, want 2 (%v)", len(host.state.failedReleaseIDs), host.state.failedReleaseIDs)
	}
	if host.state.active == 0 {
		t.Fatal("failed object-reference leaves were not retained for retry")
	}
	assertActiveIDs("after first failed replacement", map[string]int{
		"a-1": 1, "a-default": 1,
		"b-0": 1, "b-1": 1, "b-default": 1,
	})
	// The second replacement retries the two failed leaves while already
	// released siblings remain closed and are never released a second time.
	committed, writeErr = host.LetMemberWithOutcome("A", replacement)
	if !committed || writeErr != nil {
		t.Fatalf("replacement retry outcome = (%v, %v), want committed", committed, writeErr)
	}
	assertActiveIDs("after successful replacement retry", map[string]int{
		"b-0": 1, "b-1": 1, "b-default": 1,
	})
	for name, value := range host.values {
		if err := runtime.CloseOwnedObjectReferences(value); err != nil {
			t.Fatalf("close Host value %s: %v", name, err)
		}
	}
	if host.state.active != 0 {
		t.Fatalf("active object references after retry and teardown = %d, want 0; remaining IDs = %v", host.state.active, host.state.activeIDs)
	}
	if host.state.clones != host.state.releases {
		t.Fatalf("clone/release mismatch = %d/%d", host.state.clones, host.state.releases)
	}
	if host.state.releaseAttempts-host.state.releases != 2 {
		t.Fatalf("extra Release attempts = %d, want exactly 2 failed attempts", host.state.releaseAttempts-host.state.releases)
	}
}


func TestHostArrayReplacementRetriesNestedUDTArrayObjectLeaves(t *testing.T) {
	state := &hostArrayObjectReferenceState{
		failedReleaseIDs: make(map[string]bool),
	}
	makeNode := func(directID, childPrefix string) runtime.Variant {
		children, err := runtime.ArrayWithBounds(
			[]runtime.ArrayBound{{Lower: -1, Upper: 1}},
			runtime.ObjectValue(&hostArrayObjectReference{state: state, id: childPrefix + "-default"}),
		)
		if err != nil {
			t.Fatal(err)
		}
		for index := int64(-1); index <= 1; index++ {
			if err := children.SetArrayAt([]int64{index}, runtime.ObjectValue(&hostArrayObjectReference{
				state: state,
				id:    fmt.Sprintf("%s-%d", childPrefix, index),
			})); err != nil {
				t.Fatal(err)
			}
		}
		node := runtime.UserDefinedValueWithIdentity("Node", "project-a:module-a:Node", map[string]runtime.Variant{
			"Direct":   runtime.ObjectValue(&hostArrayObjectReference{state: state, id: directID}),
			"Children": children,
		})
		// UDT construction clones field Variants without transferring the
		// source array's owned element references.
		if err := runtime.CloseOwnedObjectReferences(children); err != nil {
			t.Fatalf("close temporary child array for %s: %v", directID, err)
		}
		return node
	}

	defaultNode := makeNode("default-direct", "default-child")
	initial, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 2, Upper: 2}},
		defaultNode,
	)
	if err != nil {
		t.Fatal(err)
	}
	elementNode := makeNode("element-direct", "element-child")
	if err := initial.SetArrayAt([]int64{2}, elementNode); err != nil {
		t.Fatal(err)
	}
	// SetArrayAt retains an independent object graph. Release the temporary
	// source node instead of leaking its nested array leaves.
	if err := runtime.CloseOwnedObjectReferences(elementNode); err != nil {
		t.Fatalf("close temporary nested element node: %v", err)
	}
	owned, err := runtime.CloneOwnedObjectReferences(initial)
	if err != nil {
		t.Fatalf("clone nested Host array ownership: %v", err)
	}
	// The Host receives the independent clone; the construction-time source
	// array is no longer needed and must relinquish its own nested references.
	if err := runtime.CloseOwnedObjectReferences(initial); err != nil {
		t.Fatalf("close source nested Host array: %v", err)
	}
	// Inject failures only after all construction-time source leases have been
	// released. The replacement transaction must own the first failing retry.
	state.failReleaseIDs = map[string]bool{"default-direct": true, "element-child-1": true}
	host := &objectBearingOutcomeHostArrays{
		values: map[string]runtime.Variant{"a": owned},
		writes: make(map[string]int),
		state:  state,
	}
	replacement, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(99),
	)
	if err != nil {
		t.Fatal(err)
	}

	committed, writeErr := host.LetMemberWithOutcome("A", replacement)
	if committed || !errors.Is(writeErr, errHostArrayObjectReleaseOnce) {
		t.Fatalf("nested replacement outcome = (%v, %v), want retained old value and Release error", committed, writeErr)
	}
	if len(state.failedReleaseIDs) != 2 {
		t.Fatalf("independently failed nested object leaves = %d (%v), want 2", len(state.failedReleaseIDs), state.failedReleaseIDs)
	}
	if !state.failedReleaseIDs["default-direct"] || !state.failedReleaseIDs["element-child-1"] {
		t.Fatalf("failed nested leaves = %v, want default-direct and element-child-1", state.failedReleaseIDs)
	}

	committed, writeErr = host.LetMemberWithOutcome("A", replacement)
	if !committed || writeErr != nil {
		t.Fatalf("nested replacement retry outcome = (%v, %v), want committed", committed, writeErr)
	}
	if err := runtime.CloseOwnedObjectReferences(host.values["a"]); err != nil {
		t.Fatalf("close replacement Host value: %v", err)
	}
	if state.active != 0 {
		t.Fatalf("active nested object references after retry and teardown = %d, want 0; remaining IDs = %v", state.active, state.activeIDs)
	}
	if state.clones != state.releases {
		t.Fatalf("nested clone/release mismatch = %d/%d", state.clones, state.releases)
	}
	if state.releaseAttempts-state.releases != 2 {
		t.Fatalf("extra nested Release attempts = %d, want exactly 2 failed attempts", state.releaseAttempts-state.releases)
	}
}


// A UDT property can own an array-valued field even when the property itself
// is not an array. Exercise that inverse nesting shape separately from the
// array-of-UDT regression above so both graph traversal directions are covered.
func TestHostUDTReplacementRetriesNestedArrayObjectLeaves(t *testing.T) {
	state := &hostArrayObjectReferenceState{
		failedReleaseIDs: make(map[string]bool),
	}
	children, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: -1, Upper: 1}},
		runtime.ObjectValue(&hostArrayObjectReference{state: state, id: "udt-child-default"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	for index := int64(-1); index <= 1; index++ {
		if err := children.SetArrayAt([]int64{index}, runtime.ObjectValue(&hostArrayObjectReference{
			state: state,
			id:    fmt.Sprintf("udt-child-%d", index),
		})); err != nil {
			t.Fatal(err)
		}
	}
	initial := runtime.UserDefinedValueWithIdentity("Node", "project-a:module-a:Node", map[string]runtime.Variant{
		"Direct":   runtime.ObjectValue(&hostArrayObjectReference{state: state, id: "udt-direct"}),
		"Children": children,
	})
	// UserDefinedValueWithIdentity cloned the field, so release the temporary
	// array's independently retained element references.
	if err := runtime.CloseOwnedObjectReferences(children); err != nil {
		t.Fatalf("close temporary UDT child array: %v", err)
	}
	owned, err := runtime.CloneOwnedObjectReferences(initial)
	if err != nil {
		t.Fatalf("clone UDT Host property ownership: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(initial); err != nil {
		t.Fatalf("close source UDT Host property: %v", err)
	}
	// Keep fixture setup independent from the injected transaction failure.
	state.failReleaseIDs = map[string]bool{"udt-direct": true, "udt-child-1": true}
	host := &objectBearingOutcomeHostArrays{
		values: map[string]runtime.Variant{"a": owned},
		writes: make(map[string]int),
		state:  state,
	}
	replacement := runtime.Long(42)

	committed, writeErr := host.LetMemberWithOutcome("A", replacement)
	if committed || !errors.Is(writeErr, errHostArrayObjectReleaseOnce) {
		t.Fatalf("UDT replacement outcome = (%v, %v), want retained old UDT and Release error", committed, writeErr)
	}
	if len(state.failedReleaseIDs) != 2 ||
		!state.failedReleaseIDs["udt-direct"] ||
		!state.failedReleaseIDs["udt-child-1"] {
		t.Fatalf("failed UDT object leaves = %v, want independent direct-field and nested-array failures", state.failedReleaseIDs)
	}
	if state.active == 0 {
		t.Fatal("failed UDT object leaves were lost instead of remaining owned for retry")
	}

	committed, writeErr = host.LetMemberWithOutcome("A", replacement)
	if !committed || writeErr != nil {
		t.Fatalf("UDT replacement retry outcome = (%v, %v), want committed", committed, writeErr)
	}
	if err := runtime.CloseOwnedObjectReferences(host.values["a"]); err != nil {
		t.Fatalf("close replacement Host property: %v", err)
	}
	if state.active != 0 {
		t.Fatalf("active UDT object references after retry and teardown = %d, want 0; remaining IDs = %v", state.active, state.activeIDs)
	}
	if state.clones != state.releases {
		t.Fatalf("UDT clone/release mismatch = %d/%d", state.clones, state.releases)
	}
	if state.releaseAttempts-state.releases != 2 {
		t.Fatalf("extra UDT Release attempts = %d, want exactly 2 failed attempts", state.releaseAttempts-state.releases)
	}
}
