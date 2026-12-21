package interpreter

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func beginAtomicTestTransaction(t *testing.T, coordinator *atomicHostTransactionCoordinator, identities ...string) (*atomicHostTransaction, map[string]runtime.HostArgumentTransactionLocation) {
	t.Helper()
	locations := make([]runtime.HostArgumentTransactionLocation, 0, len(identities))
	byIdentity := make(map[string]runtime.HostArgumentTransactionLocation, len(identities))
	for _, identity := range identities {
		location := runtime.HostArgumentTransactionLocation{Identity: identity, Handle: "opaque:" + identity}
		locations = append(locations, location)
		byIdentity[identity] = location
	}
	raw, err := coordinator.Begin(context.Background(), "workbook-1", locations)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	tx, ok := raw.(*atomicHostTransaction)
	if !ok {
		t.Fatalf("transaction type = %T, want *atomicHostTransaction", raw)
	}
	return tx, byIdentity
}

func commitConcurrently(first, second *atomicHostTransaction) []error {
	start := make(chan struct{})
	errs := make([]error, 2)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		<-start
		errs[0] = first.Commit(context.Background())
	}()
	go func() {
		defer workers.Done()
		<-start
		errs[1] = second.Commit(context.Background())
	}()
	close(start)
	workers.Wait()
	return errs
}

func TestAtomicHostTransactionsConcurrentDisjointCommits(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{
			"sheet1!A1": runtime.Long(1),
			"sheet1!B1": runtime.Long(2),
		},
		versions: map[string]uint64{
			"sheet1!A1": 1,
			"sheet1!B1": 1,
		},
	}
	first, firstLocations := beginAtomicTestTransaction(t, coordinator, "sheet1!A1")
	second, secondLocations := beginAtomicTestTransaction(t, coordinator, "sheet1!B1")
	if err := first.Stage(context.Background(), firstLocations["sheet1!A1"], runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := second.Stage(context.Background(), secondLocations["sheet1!B1"], runtime.Long(22)); err != nil {
		t.Fatal(err)
	}

	errs := commitConcurrently(first, second)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("disjoint transaction %d failed to commit: %v", i+1, err)
		}
	}
	if got, _ := coordinator.values["sheet1!A1"].Int64(); got != 11 {
		t.Fatalf("A1 = %d, want 11", got)
	}
	if got, _ := coordinator.values["sheet1!B1"].Int64(); got != 22 {
		t.Fatalf("B1 = %d, want 22", got)
	}
	if coordinator.versions["sheet1!A1"] != 2 || coordinator.versions["sheet1!B1"] != 2 {
		t.Fatalf("location versions = %#v, want both locations at version 2", coordinator.versions)
	}
}

func TestAtomicHostTransactionsConcurrentOverlappingCommitsHaveSingleWinner(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"sheet1!A1": runtime.Long(1)},
		versions: map[string]uint64{"sheet1!A1": 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: "opaque:sheet1!A1"}
	firstRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil {
		t.Fatal(err)
	}
	first, firstOK := firstRaw.(*atomicHostTransaction)
	second, secondOK := secondRaw.(*atomicHostTransaction)
	if !firstOK || !secondOK {
		t.Fatalf("transaction types = %T and %T, want *atomicHostTransaction", firstRaw, secondRaw)
	}
	if err := first.Stage(context.Background(), location, runtime.Long(11)); err != nil {
		t.Fatal(err)
	}
	if err := second.Stage(context.Background(), location, runtime.Long(22)); err != nil {
		t.Fatal(err)
	}

	errs := commitConcurrently(first, second)
	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
			continue
		}
		if !strings.Contains(err.Error(), "transaction conflict") {
			t.Fatalf("unexpected commit error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful overlapping commits = %d, want exactly one; errors: %v", successes, errs)
	}
	got, _ := coordinator.values["sheet1!A1"].Int64()
	if got != 11 && got != 22 {
		t.Fatalf("committed value = %d, want one complete winner (11 or 22)", got)
	}
	if coordinator.versions["sheet1!A1"] != 2 {
		t.Fatalf("location version = %d, want exactly 2", coordinator.versions["sheet1!A1"])
	}
	if coordinator.commitCalls != 2 {
		t.Fatalf("commit calls = %d, want 2", coordinator.commitCalls)
	}
}

func TestAtomicHostTransactionsConcurrentPartiallyOverlappingSetsCommitAtomically(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{
			"sheet1!A1": runtime.Long(1),
			"sheet1!B1": runtime.Long(2),
			"sheet1!C1": runtime.Long(3),
		},
		versions: map[string]uint64{
			"sheet1!A1": 1,
			"sheet1!B1": 1,
			"sheet1!C1": 1,
		},
	}
	first, firstLocations := beginAtomicTestTransaction(t, coordinator, "sheet1!A1", "sheet1!B1")
	second, secondLocations := beginAtomicTestTransaction(t, coordinator, "sheet1!B1", "sheet1!C1")

	for _, stage := range []struct {
		tx       *atomicHostTransaction
		location runtime.HostArgumentTransactionLocation
		value    int64
	}{
		{first, firstLocations["sheet1!A1"], 10},
		{first, firstLocations["sheet1!B1"], 20},
		{second, secondLocations["sheet1!B1"], 200},
		{second, secondLocations["sheet1!C1"], 300},
	} {
		if err := stage.tx.Stage(context.Background(), stage.location, runtime.Long(int32(stage.value))); err != nil {
			t.Fatalf("stage %s: %v", stage.location.Identity, err)
		}
	}

	errs := commitConcurrently(first, second)
	successes := 0
	winner := -1
	for i, err := range errs {
		if err == nil {
			successes++
			winner = i
			continue
		}
		if !strings.Contains(err.Error(), "transaction conflict") {
			t.Fatalf("transaction %d returned unexpected error: %v", i+1, err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful commits = %d, want exactly one; errors: %v", successes, errs)
	}

	got := map[string]int64{}
	for identity, value := range coordinator.values {
		number, err := value.Int64()
		if err != nil {
			t.Fatalf("read committed %s: %v", identity, err)
		}
		got[identity] = number
	}
	want := map[int]map[string]int64{
		0: {"sheet1!A1": 10, "sheet1!B1": 20, "sheet1!C1": 3},
		1: {"sheet1!A1": 1, "sheet1!B1": 200, "sheet1!C1": 300},
	}
	if !reflect.DeepEqual(got, want[winner]) {
		t.Fatalf("published values = %#v, want complete transaction %d: %#v", got, winner+1, want[winner])
	}
	wantVersions := map[int]map[string]uint64{
		0: {"sheet1!A1": 2, "sheet1!B1": 2, "sheet1!C1": 1},
		1: {"sheet1!A1": 1, "sheet1!B1": 2, "sheet1!C1": 2},
	}
	if !reflect.DeepEqual(coordinator.versions, wantVersions[winner]) {
		t.Fatalf("published versions = %#v, want complete winning transaction %d: %#v", coordinator.versions, winner+1, wantVersions[winner])
	}
}


// concurrentContractCoordinator is a race-safe test adapter that exercises
// the public concurrency promise across independent transaction instances.
// Unlike atomicHostTransactionCoordinator, every shared field is protected so
// the race detector can observe the adapter contract rather than fixture races.
type concurrentContractCoordinator struct {
	mu sync.Mutex
	values map[string]runtime.Variant
	versions map[string]uint64
	beginCalls int
	commitCalls int
	closeCalls int
}

type concurrentContractTransaction struct {
	owner *concurrentContractCoordinator
	snapshot map[string]runtime.Variant
	versions map[string]uint64
	allowed map[string]bool
	staged map[string]runtime.Variant
	terminal bool
	closed bool
}

func (c *concurrentContractCoordinator) Identity() string { return "concurrent-contract-coordinator" }

func (c *concurrentContractCoordinator) Begin(_ context.Context, _ string, locations []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.beginCalls++
	tx := &concurrentContractTransaction{
		owner: c, snapshot: make(map[string]runtime.Variant, len(locations)),
		versions: make(map[string]uint64, len(locations)),
		allowed: make(map[string]bool, len(locations)),
		staged: make(map[string]runtime.Variant),
	}
	for _, location := range locations {
		if location.Identity == "" || tx.allowed[location.Identity] {
			return nil, fmt.Errorf("invalid or duplicate location %q", location.Identity)
		}
		tx.allowed[location.Identity] = true
		tx.snapshot[location.Identity] = c.values[location.Identity].Clone()
		tx.versions[location.Identity] = c.versions[location.Identity]
	}
	return tx, nil
}

func (tx *concurrentContractTransaction) Read(_ context.Context, location runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] {
		return runtime.Variant{}, fmt.Errorf("invalid transaction read %q", location.Identity)
	}
	if value, ok := tx.staged[location.Identity]; ok {
		return value.Clone(), nil
	}
	return tx.snapshot[location.Identity].Clone(), nil
}

func (tx *concurrentContractTransaction) Stage(_ context.Context, location runtime.HostArgumentTransactionLocation, value runtime.Variant) error {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] {
		return fmt.Errorf("invalid transaction stage %q", location.Identity)
	}
	tx.staged[location.Identity] = value.Clone()
	return nil
}

func (tx *concurrentContractTransaction) Commit(_ context.Context) error {
	if tx.terminal || tx.closed {
		return errors.New("transaction already terminal or closed")
	}
	tx.owner.mu.Lock()
	defer tx.owner.mu.Unlock()
	for identity, version := range tx.versions {
		if tx.owner.versions[identity] != version {
			tx.terminal = true
			return fmt.Errorf("%w at %q", runtime.ErrHostArgumentTransactionConflict, identity)
		}
	}
	for identity, value := range tx.staged {
		tx.owner.values[identity] = value.Clone()
		tx.owner.versions[identity]++
	}
	tx.owner.commitCalls++
	tx.terminal = true
	return nil
}

func (tx *concurrentContractTransaction) Rollback(context.Context) error {
	if tx.terminal || tx.closed {
		return errors.New("transaction already terminal or closed")
	}
	tx.terminal = true
	return nil
}

func (tx *concurrentContractTransaction) Close() error {
	tx.owner.mu.Lock()
	defer tx.owner.mu.Unlock()
	if tx.closed {
		return errors.New("transaction already closed")
	}
	tx.closed = true
	tx.owner.closeCalls++
	return nil
}

func TestHostTransactionCoordinatorSupportsConcurrentIndependentLifecycles(t *testing.T) {
	const transactionCount = 48
	coordinator := &concurrentContractCoordinator{
		values: make(map[string]runtime.Variant, transactionCount),
		versions: make(map[string]uint64, transactionCount),
	}
	for i := 0; i < transactionCount; i++ {
		identity := fmt.Sprintf("cell-%02d", i)
		coordinator.values[identity] = runtime.Long(int32(i))
		coordinator.versions[identity] = 1
	}

	start := make(chan struct{})
	errs := make(chan error, transactionCount)
	var workers sync.WaitGroup
	for i := 0; i < transactionCount; i++ {
		identity := fmt.Sprintf("cell-%02d", i)
		workers.Add(1)
		go func(identity string, increment int64) {
			defer workers.Done()
			<-start
			location := runtime.HostArgumentTransactionLocation{Identity: identity, Handle: "opaque:" + identity}
			raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
			if err != nil {
				errs <- fmt.Errorf("Begin %s: %w", identity, err)
				return
			}
			tx := raw.(*concurrentContractTransaction)
			value, err := tx.Read(context.Background(), location)
			if err == nil {
				var current int64
				current, err = value.Int64()
				if err == nil {
					err = tx.Stage(context.Background(), location, runtime.Long(int32(current+increment)))
				}
			}
			if err == nil {
				err = tx.Commit(context.Background())
			} else {
				_ = tx.Rollback(context.Background())
			}
			closeErr := tx.Close()
			if err != nil || closeErr != nil {
				errs <- fmt.Errorf("transaction %s: %w", identity, errors.Join(err, closeErr))
				return
			}
			errs <- nil
		}(identity, int64(100))
	}
	close(start)
	workers.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}

	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if coordinator.beginCalls != transactionCount || coordinator.commitCalls != transactionCount || coordinator.closeCalls != transactionCount {
		t.Fatalf("Begin/Commit/Close calls = %d/%d/%d, want %d each",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.closeCalls, transactionCount)
	}
	for i := 0; i < transactionCount; i++ {
		identity := fmt.Sprintf("cell-%02d", i)
		got, err := coordinator.values[identity].Int64()
		if err != nil {
			t.Fatalf("read %s: %v", identity, err)
		}
		if want := int64(i) + 100; got != want {
			t.Errorf("%s = %d, want %d", identity, got, want)
		}
		if coordinator.versions[identity] != 2 {
			t.Errorf("%s version = %d, want 2", identity, coordinator.versions[identity])
		}
	}
}


func TestHostTransactionSnapshotRemainsStableAcrossExternalWrite(t *testing.T) {
	const identity = "sheet1!A1"
	coordinator := &concurrentContractCoordinator{
		values: map[string]runtime.Variant{identity: runtime.Long(7)},
		versions: map[string]uint64{identity: 1},
	}
	location := runtime.HostArgumentTransactionLocation{Identity: identity, Handle: "opaque:" + identity}
	raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	tx := raw.(*concurrentContractTransaction)

	// A competing Host writer publishes after Begin has captured the snapshot.
	coordinator.mu.Lock()
	coordinator.values[identity] = runtime.Long(99)
	coordinator.versions[identity]++
	coordinator.mu.Unlock()

	first, err := tx.Read(context.Background(), location)
	if err != nil {
		t.Fatalf("first snapshot Read: %v", err)
	}
	second, err := tx.Read(context.Background(), location)
	if err != nil {
		t.Fatalf("repeated snapshot Read: %v", err)
	}
	for label, value := range map[string]runtime.Variant{"first": first, "second": second} {
		got, conversionErr := value.Int64()
		if conversionErr != nil {
			t.Fatalf("%s Read conversion: %v", label, conversionErr)
		}
		if got != 7 {
			t.Errorf("%s snapshot Read = %d, want original value 7", label, got)
		}
	}
	if err := tx.Stage(context.Background(), location, runtime.Long(11)); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if err := tx.Commit(context.Background()); !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("Commit error = %v, want ErrHostArgumentTransactionConflict", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	got, err := coordinator.values[identity].Int64()
	if err != nil {
		t.Fatalf("read final Host value: %v", err)
	}
	if got != 99 {
		t.Fatalf("final Host value = %d, want competing writer's value 99", got)
	}
	if coordinator.versions[identity] != 2 {
		t.Fatalf("final version = %d, want 2 (only external write)", coordinator.versions[identity])
	}
	if coordinator.commitCalls != 0 {
		t.Fatalf("successful commit calls = %d, want 0", coordinator.commitCalls)
	}
	if coordinator.closeCalls != 1 {
		t.Fatalf("Close calls = %d, want 1", coordinator.closeCalls)
	}
}


func TestHostTransactionReadSetValidationPreventsWriteSkew(t *testing.T) {
	const (
		leftID = "sheet1!A1"
		rightID = "sheet1!B1"
	)
	coordinator := &concurrentContractCoordinator{
		values: map[string]runtime.Variant{
			leftID: runtime.Long(1),
			rightID: runtime.Long(1),
		},
		versions: map[string]uint64{
			leftID: 1,
			rightID: 1,
		},
	}
	left := runtime.HostArgumentTransactionLocation{Identity: leftID, Handle: "opaque:" + leftID}
	right := runtime.HostArgumentTransactionLocation{Identity: rightID, Handle: "opaque:" + rightID}

	// Both transactions read the same two-location snapshot. Each stages a
	// write to a different location, reproducing the classic write-skew shape:
	// if both commits succeed, the invariant (A1 != 0 || B1 != 0) is violated.
	begin := func() *concurrentContractTransaction {
		raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{left, right})
		if err != nil {
			t.Fatalf("Begin: %v", err)
		}
		return raw.(*concurrentContractTransaction)
	}
	first, second := begin(), begin()
	for name, tx := range map[string]*concurrentContractTransaction{"first": first, "second": second} {
		for _, location := range []runtime.HostArgumentTransactionLocation{left, right} {
			value, err := tx.Read(context.Background(), location)
			if err != nil {
				t.Fatalf("%s Read %s: %v", name, location.Identity, err)
			}
			got, err := value.Int64()
			if err != nil || got != 1 {
				t.Fatalf("%s snapshot %s = %d, err %v; want 1", name, location.Identity, got, err)
			}
		}
	}
	if err := first.Stage(context.Background(), left, runtime.Long(0)); err != nil {
		t.Fatalf("first Stage: %v", err)
	}
	if err := second.Stage(context.Background(), right, runtime.Long(0)); err != nil {
		t.Fatalf("second Stage: %v", err)
	}

	if err := first.Commit(context.Background()); err != nil {
		t.Fatalf("first Commit: %v", err)
	}
	if err := second.Commit(context.Background()); !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("second Commit error = %v, want read-set conflict", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	leftValue, err := coordinator.values[leftID].Int64()
	if err != nil {
		t.Fatalf("read final A1: %v", err)
	}
	rightValue, err := coordinator.values[rightID].Int64()
	if err != nil {
		t.Fatalf("read final B1: %v", err)
	}
	if leftValue == 0 && rightValue == 0 {
		t.Fatalf("write skew violated invariant: both locations became zero")
	}
	if leftValue != 0 || rightValue != 1 {
		t.Fatalf("final values A1/B1 = %d/%d, want one atomic winner (0/1)", leftValue, rightValue)
	}
	if coordinator.versions[leftID] != 2 || coordinator.versions[rightID] != 1 {
		t.Fatalf("final versions = A1:%d B1:%d, want A1:2 B1:1", coordinator.versions[leftID], coordinator.versions[rightID])
	}
	if coordinator.commitCalls != 1 || coordinator.closeCalls != 2 {
		t.Fatalf("successful commits/closes = %d/%d, want 1/2", coordinator.commitCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionSnapshotPreventsReadSkewAcrossLocations(t *testing.T) {
	const leftID = "sheet1!A1"
	const rightID = "sheet1!B1"
	coordinator := &concurrentContractCoordinator{
		values: map[string]runtime.Variant{leftID: runtime.Long(1), rightID: runtime.Long(1)},
		versions: map[string]uint64{leftID: 1, rightID: 1},
	}
	left := runtime.HostArgumentTransactionLocation{Identity: leftID, Handle: "opaque:" + leftID}
	right := runtime.HostArgumentTransactionLocation{Identity: rightID, Handle: "opaque:" + rightID}

	raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{left, right})
	if err != nil { t.Fatalf("Begin: %v", err) }
	tx := raw.(*concurrentContractTransaction)

	// Publish a logically atomic two-location Host update after Begin. A
	// transaction that reads live storage instead of its shared snapshot could
	// otherwise observe a mixed pair that never existed as a committed state.
	coordinator.mu.Lock()
	coordinator.values[leftID] = runtime.Long(2)
	coordinator.values[rightID] = runtime.Long(2)
	coordinator.versions[leftID]++
	coordinator.versions[rightID]++
	coordinator.mu.Unlock()

	leftValue, err := tx.Read(context.Background(), left)
	if err != nil { t.Fatalf("Read A1: %v", err) }
	rightValue, err := tx.Read(context.Background(), right)
	if err != nil { t.Fatalf("Read B1: %v", err) }
	gotLeft, err := leftValue.Int64()
	if err != nil { t.Fatalf("convert A1: %v", err) }
	gotRight, err := rightValue.Int64()
	if err != nil { t.Fatalf("convert B1: %v", err) }
	if gotLeft != 1 || gotRight != 1 {
		t.Fatalf("snapshot pair = (%d,%d), want the single Begin snapshot (1,1)", gotLeft, gotRight)
	}
	if err := tx.Commit(context.Background()); !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("read-only Commit error = %v, want conflict after snapshot changed", err)
	}
	if err := tx.Close(); err != nil { t.Fatalf("Close: %v", err) }

	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	finalLeft, _ := coordinator.values[leftID].Int64()
	finalRight, _ := coordinator.values[rightID].Int64()
	if finalLeft != 2 || finalRight != 2 {
		t.Fatalf("published Host pair = (%d,%d), want competing atomic update (2,2)", finalLeft, finalRight)
	}
	if coordinator.versions[leftID] != 2 || coordinator.versions[rightID] != 2 {
		t.Fatalf("versions = (%d,%d), want (2,2)", coordinator.versions[leftID], coordinator.versions[rightID])
	}
	if coordinator.commitCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("successful commits/closes = %d/%d, want 0/1", coordinator.commitCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionConcurrentOverlappingCommitsHaveSingleWinner(t *testing.T) {
	const identity = "sheet1!A1"
	location := runtime.HostArgumentTransactionLocation{Identity: identity, Handle: "opaque:" + identity}
	coordinator := &concurrentContractCoordinator{
		values: map[string]runtime.Variant{identity: runtime.Long(1)},
		versions: map[string]uint64{identity: 1},
	}
	begin := func() *concurrentContractTransaction {
		raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
		if err != nil { t.Fatalf("Begin: %v", err) }
		tx, ok := raw.(*concurrentContractTransaction)
		if !ok { t.Fatalf("transaction type = %T, want *concurrentContractTransaction", raw) }
		return tx
	}
	first, second := begin(), begin()
	if err := first.Stage(context.Background(), location, runtime.Long(11)); err != nil { t.Fatalf("first Stage: %v", err) }
	if err := second.Stage(context.Background(), location, runtime.Long(22)); err != nil { t.Fatalf("second Stage: %v", err) }

	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for _, tx := range []*concurrentContractTransaction{first, second} {
		workers.Add(1)
		go func(tx *concurrentContractTransaction) {
			defer workers.Done()
			<-start
			results <- tx.Commit(context.Background())
		}(tx)
	}
	close(start)
	workers.Wait()
	close(results)

	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, runtime.ErrHostArgumentTransactionConflict):
			conflicts++
		default:
			t.Fatalf("unexpected Commit error: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successful commits/conflicts = %d/%d, want exactly 1/1", successes, conflicts)
	}
	if err := first.Close(); err != nil { t.Fatalf("first Close: %v", err) }
	if err := second.Close(); err != nil { t.Fatalf("second Close: %v", err) }

	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	got, err := coordinator.values[identity].Int64()
	if err != nil { t.Fatalf("read committed value: %v", err) }
	if got != 11 && got != 22 { t.Fatalf("committed value = %d, want one complete winner (11 or 22)", got) }
	if coordinator.versions[identity] != 2 {
		t.Fatalf("committed version = %d, want exactly 2", coordinator.versions[identity])
	}
	if coordinator.beginCalls != 2 || coordinator.commitCalls != 1 || coordinator.closeCalls != 2 {
		t.Fatalf("Begin/Commit/Close calls = %d/%d/%d, want 2/1/2", coordinator.beginCalls, coordinator.commitCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionRejectsOperationsAfterTerminalStateAndClose(t *testing.T) {
	const identity = "sheet1!A1"
	location := runtime.HostArgumentTransactionLocation{Identity: identity, Handle: "opaque:" + identity}
	newTransaction := func() *concurrentContractTransaction {
		coordinator := &concurrentContractCoordinator{
			values: map[string]runtime.Variant{identity: runtime.Long(1)},
			versions: map[string]uint64{identity: 1},
		}
		raw, err := coordinator.Begin(context.Background(), "workbook-1", []runtime.HostArgumentTransactionLocation{location})
		if err != nil { t.Fatalf("Begin: %v", err) }
		return raw.(*concurrentContractTransaction)
	}
	assertInactive := func(name string, tx *concurrentContractTransaction) {
		t.Helper()
		if _, err := tx.Read(context.Background(), location); err == nil { t.Errorf("%s: Read after terminal/close unexpectedly succeeded", name) }
		if err := tx.Stage(context.Background(), location, runtime.Long(2)); err == nil { t.Errorf("%s: Stage after terminal/close unexpectedly succeeded", name) }
		if err := tx.Commit(context.Background()); err == nil { t.Errorf("%s: Commit after terminal/close unexpectedly succeeded", name) }
		if err := tx.Rollback(context.Background()); err == nil { t.Errorf("%s: Rollback after terminal/close unexpectedly succeeded", name) }
	}

	committed := newTransaction()
	if err := committed.Commit(context.Background()); err != nil { t.Fatalf("Commit: %v", err) }
	assertInactive("committed", committed)
	if err := committed.Close(); err != nil { t.Fatalf("Close committed: %v", err) }
	assertInactive("committed and closed", committed)
	if err := committed.Close(); err == nil { t.Fatal("second Close unexpectedly succeeded") }

	rolledBack := newTransaction()
	if err := rolledBack.Rollback(context.Background()); err != nil { t.Fatalf("Rollback: %v", err) }
	assertInactive("rolled back", rolledBack)
	if err := rolledBack.Close(); err != nil { t.Fatalf("Close rolled back: %v", err) }
	assertInactive("rolled back and closed", rolledBack)

	conflicted := newTransaction()
	conflicted.owner.mu.Lock()
	conflicted.owner.versions[identity]++
	conflicted.owner.mu.Unlock()
	if err := conflicted.Commit(context.Background()); !errors.Is(err, runtime.ErrHostArgumentTransactionConflict) {
		t.Fatalf("conflicting Commit error = %v, want typed conflict", err)
	}
	assertInactive("conflicted", conflicted)
	if err := conflicted.Close(); err != nil { t.Fatalf("Close conflicted: %v", err) }
	assertInactive("conflicted and closed", conflicted)
}


type canceledScopeCleanupTransaction struct {
	rollbackCalls int
	commitCalls   int
	closeCalls    int
	rollbackErr   error
	rollbackCtxErr error
}

func (*canceledScopeCleanupTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (*canceledScopeCleanupTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	return nil
}
func (tx *canceledScopeCleanupTransaction) Commit(context.Context) error {
	tx.commitCalls++
	return nil
}
func (tx *canceledScopeCleanupTransaction) Rollback(ctx context.Context) error {
	tx.rollbackCalls++
	tx.rollbackCtxErr = ctx.Err()
	return tx.rollbackErr
}
func (tx *canceledScopeCleanupTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestHostArgumentTransactionScopeRollsBackWithCancellationDetachedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	transaction := &canceledScopeCleanupTransaction{}
	scope := &hostArgumentTransactionScope{
		ctx:         ctx,
		transaction: transaction,
		state:       hostArgumentTransactionActive,
	}
	primary := errors.New("ByRef invocation canceled")
	err := scope.finish(primary)
	if !errors.Is(err, primary) {
		t.Fatalf("finish error = %v, want primary cancellation cause", err)
	}
	if transaction.rollbackCalls != 1 || transaction.rollbackCtxErr != nil {
		t.Fatalf("Rollback calls/context error = %d/%v, want 1/nil despite canceled invocation context",
			transaction.rollbackCalls, transaction.rollbackCtxErr)
	}
	if transaction.commitCalls != 0 {
		t.Fatalf("Commit calls = %d, want 0 after canceled invocation", transaction.commitCalls)
	}
	if transaction.closeCalls != 1 {
		t.Fatalf("Close calls = %d, want 1 after rollback", transaction.closeCalls)
	}
	if !scope.rollbackSucceeded || !scope.closeSucceeded || scope.state != hostArgumentTransactionRolledBack {
		t.Fatalf("scope cleanup outcome = state:%d rollback:%v close:%v, want RolledBack/true/true",
			scope.state, scope.rollbackSucceeded, scope.closeSucceeded)
	}
}


type retryableScopeCloseTransaction struct {
	closeCalls int
	closeErrors []error
}

func (*retryableScopeCloseTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (*retryableScopeCloseTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	return nil
}
func (*retryableScopeCloseTransaction) Commit(context.Context) error { return nil }
func (*retryableScopeCloseTransaction) Rollback(context.Context) error { return nil }
func (tx *retryableScopeCloseTransaction) Close() error {
	index := tx.closeCalls
	tx.closeCalls++
	if index < len(tx.closeErrors) {
		return tx.closeErrors[index]
	}
	return nil
}

func TestHostArgumentTransactionScopeRetriesFailedCloseObligationUntilSuccess(t *testing.T) {
	firstCloseFailure := errors.New("initial Host transaction Close failed")
	retryCloseFailure := errors.New("Host transaction Close retry failed")
	transaction := &retryableScopeCloseTransaction{
		closeErrors: []error{firstCloseFailure, retryCloseFailure},
	}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: transaction,
		state:       hostArgumentTransactionActive,
	}
	primary := errors.New("ByRef staging failed")
	finishErr := scope.finish(primary)
	if !errors.Is(finishErr, primary) || !errors.Is(finishErr, firstCloseFailure) {
		t.Fatalf("finish error = %v, want primary and initial Close failures", finishErr)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("failed Close did not transfer a retryable cleanup obligation")
	}
	if err := retry(); !errors.Is(err, retryCloseFailure) {
		t.Fatalf("first retry error = %v, want retry Close failure", err)
	}
	if scope.closeSucceeded {
		t.Fatal("scope marked Close successful after failed retry")
	}
	if err := retry(); err != nil {
		t.Fatalf("second retry after transient failure: %v", err)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("successful retry outcome: closeSucceeded=%v closeErr=%v", scope.closeSucceeded, scope.closeErr)
	}
	if err := retry(); err != nil {
		t.Fatalf("idempotent retry after success: %v", err)
	}
	if transaction.closeCalls != 3 {
		t.Fatalf("Close calls = %d, want initial attempt plus two retries", transaction.closeCalls)
	}
}


type blockingRetryScopeCloseTransaction struct {
	closeCalls int
	retryEntered chan struct{}
	releaseRetry chan struct{}
}

func (*blockingRetryScopeCloseTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (*blockingRetryScopeCloseTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	return nil
}
func (*blockingRetryScopeCloseTransaction) Commit(context.Context) error { return nil }
func (*blockingRetryScopeCloseTransaction) Rollback(context.Context) error { return nil }
func (tx *blockingRetryScopeCloseTransaction) Close() error {
	tx.closeCalls++
	switch tx.closeCalls {
	case 1:
		return errors.New("initial Close failed")
	case 2:
		close(tx.retryEntered)
		<-tx.releaseRetry
		return errors.New("first retry Close failed")
	default:
		return nil
	}
}

func TestHostArgumentTransactionScopeSerializesConcurrentCloseRetries(t *testing.T) {
	transaction := &blockingRetryScopeCloseTransaction{
		retryEntered: make(chan struct{}),
		releaseRetry: make(chan struct{}),
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: transaction,
		state: hostArgumentTransactionActive,
	}
	primary := errors.New("ByRef execution failed")
	if err := scope.finish(primary); !errors.Is(err, primary) {
		t.Fatalf("finish error = %v, want primary execution error", err)
	}
	retry := scope.retryCloseAfterFailure()
	if retry == nil {
		t.Fatal("initial Close failure did not provide retry callback")
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- retry() }()
	<-transaction.retryEntered

	secondStarted := make(chan struct{})
	secondResult := make(chan error, 1)
	go func() {
		close(secondStarted)
		secondResult <- retry()
	}()
	<-secondStarted
	close(transaction.releaseRetry)

	if err := <-firstResult; err == nil {
		t.Fatal("first concurrent retry unexpectedly succeeded")
	}
	if err := <-secondResult; err != nil {
		t.Fatalf("serialized second retry: %v", err)
	}
	if err := retry(); err != nil {
		t.Fatalf("retry after concurrent success should be idempotent: %v", err)
	}
	if transaction.closeCalls != 3 {
		t.Fatalf("Close calls = %d, want initial attempt plus two serialized retries", transaction.closeCalls)
	}
	if !scope.closeSucceeded || scope.closeErr != nil {
		t.Fatalf("final Close outcome: succeeded=%v error=%v, want true/nil", scope.closeSucceeded, scope.closeErr)
	}
}


type terminalOutcomeScopeTransaction struct {
	commitCalls int
	rollbackCalls int
	closeCalls int
	commitErr error
	rollbackPanic any
	closeErr error
}

func (*terminalOutcomeScopeTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (*terminalOutcomeScopeTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	return nil
}
func (tx *terminalOutcomeScopeTransaction) Commit(context.Context) error {
	tx.commitCalls++
	return tx.commitErr
}
func (tx *terminalOutcomeScopeTransaction) Rollback(context.Context) error {
	tx.rollbackCalls++
	if tx.rollbackPanic != nil {
		panic(tx.rollbackPanic)
	}
	return nil
}
func (tx *terminalOutcomeScopeTransaction) Close() error {
	tx.closeCalls++
	return tx.closeErr
}

func TestHostArgumentTransactionScopeDoesNotRollbackUnknownCommitOutcome(t *testing.T) {
	commitCause := errors.New("adapter lost connection after publication")
	commitErr := fmt.Errorf("%w: %w", runtime.ErrHostArgumentCommitOutcomeUnknown, commitCause)
	closeErr := errors.New("Close after unknown Commit failed")
	transaction := &terminalOutcomeScopeTransaction{
		commitErr: commitErr,
		closeErr: closeErr,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: transaction,
		state: hostArgumentTransactionActive,
	}

	if err := scope.commit(); !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown-outcome sentinel", err)
	}
	finishErr := scope.finish(commitErr)
	if !errors.Is(finishErr, runtime.ErrHostArgumentCommitOutcomeUnknown) ||
		!errors.Is(finishErr, commitCause) || !errors.Is(finishErr, closeErr) {
		t.Fatalf("finish error = %v, want unknown Commit cause and Close failure", finishErr)
	}
	if transaction.commitCalls != 1 || transaction.rollbackCalls != 0 || transaction.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 1/0/1",
			transaction.commitCalls, transaction.rollbackCalls, transaction.closeCalls)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(finishErr, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", finishErr)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitOutcomeUnknown ||
		!transactionErr.Outcome.CommitOutcomeUnknown ||
		!transactionErr.Outcome.CloseAttempted ||
		transactionErr.Outcome.CloseSucceeded ||
		!errors.Is(transactionErr.Outcome.CloseError, closeErr) {
		t.Fatalf("unknown Commit outcome snapshot = %+v", transactionErr.Outcome)
	}
}

func TestHostArgumentTransactionScopePreservesRollbackPanicAndCloseFailure(t *testing.T) {
	primary := errors.New("ByRef invocation failed")
	rollbackPanic := errors.New("Rollback adapter panic")
	closeErr := errors.New("Close after Rollback panic failed")
	transaction := &terminalOutcomeScopeTransaction{
		rollbackPanic: rollbackPanic,
		closeErr: closeErr,
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: transaction,
		state: hostArgumentTransactionActive,
	}

	finishErr := scope.finish(primary)
	for _, cause := range []error{primary, rollbackPanic, closeErr} {
		if !errors.Is(finishErr, cause) {
			t.Errorf("finish error %v does not preserve cause %v", finishErr, cause)
		}
	}
	if transaction.commitCalls != 0 || transaction.rollbackCalls != 1 || transaction.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/1",
			transaction.commitCalls, transaction.rollbackCalls, transaction.closeCalls)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(finishErr, &transactionErr) {
		t.Fatalf("finish error type = %T, want *HostArgumentTransactionError", finishErr)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!transactionErr.Outcome.RollbackAttempted ||
		transactionErr.Outcome.RollbackSucceeded ||
		!errors.Is(transactionErr.Outcome.RollbackError, rollbackPanic) ||
		!transactionErr.Outcome.CloseAttempted ||
		transactionErr.Outcome.CloseSucceeded ||
		!errors.Is(transactionErr.Outcome.CloseError, closeErr) {
		t.Fatalf("Rollback panic/Close failure snapshot = %+v", transactionErr.Outcome)
	}
}
