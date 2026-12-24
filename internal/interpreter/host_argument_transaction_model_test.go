package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// memoryHostTransactionStore is a test-only executable model of the proposed
// Host multi-location transaction contract. It deliberately does not implement
// or imply a production adapter API.
type memoryHostTransactionStore struct {
	mu               sync.RWMutex
	values           map[string]int
	locationVersions map[string]uint64
	failBegin        error
	failRead         map[string]error
	failStage        map[string]error
	failCommit       error
	failRollback     error
	failClose        error
}

type memoryHostTransactionState uint8

const (
	memoryHostTransactionActive memoryHostTransactionState = iota
	memoryHostTransactionCommitted
	memoryHostTransactionCommitFailed
	memoryHostTransactionRolledBack
	memoryHostTransactionRollbackFailed
	memoryHostTransactionClosed
)

func (s memoryHostTransactionState) String() string {
	switch s {
	case memoryHostTransactionActive:
		return "Active"
	case memoryHostTransactionCommitted:
		return "Committed"
	case memoryHostTransactionCommitFailed:
		return "CommitFailed"
	case memoryHostTransactionRolledBack:
		return "RolledBack"
	case memoryHostTransactionRollbackFailed:
		return "RollbackFailed"
	case memoryHostTransactionClosed:
		return "Closed"
	default:
		return "Unknown"
	}
}

type memoryHostTransaction struct {
	store           *memoryHostTransactionStore
	snapshot        map[string]int
	snapshotVersions map[string]uint64
	readSet         map[string]struct{}
	staged          map[string]int
	closed          bool
	state           memoryHostTransactionState
	terminalState   memoryHostTransactionState
	resourceClosed  bool
	savepoints      map[int]map[string]int
	savepointStack  []int
	nextSavepoint   int
}


type memoryHostTransactionPanicError struct {
	Value        any
	CleanupError error
}

func (e *memoryHostTransactionPanicError) Error() string {
	if e.CleanupError != nil {
		return fmt.Sprintf("transaction callback panicked: %v (cleanup: %v)", e.Value, e.CleanupError)
	}
	return fmt.Sprintf("transaction callback panicked: %v", e.Value)
}

func (e *memoryHostTransactionPanicError) Unwrap() []error {
	causes := make([]error, 0, 2)
	if cause, ok := e.Value.(error); ok {
		causes = append(causes, cause)
	}
	if e.CleanupError != nil {
		causes = append(causes, e.CleanupError)
	}
	return causes
}

// runMemoryHostTransaction is a test-only lifecycle harness. It never swallows
// a panic: it attempts rollback and close, then re-panics with the original
// payload and any cleanup failures attached.
func runMemoryHostTransaction(tx *memoryHostTransaction, callback func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			var cleanup []error
			if tx != nil && !tx.closed {
				if rollbackErr := tx.rollback(); rollbackErr != nil {
					cleanup = append(cleanup, rollbackErr)
				}
			}
			if tx != nil && tx.closed && !tx.resourceClosed {
				if closeErr := tx.close(); closeErr != nil {
					cleanup = append(cleanup, closeErr)
				}
			}
			panic(&memoryHostTransactionPanicError{
				Value: recovered, CleanupError: errors.Join(cleanup...),
			})
		}
	}()

	if tx == nil {
		return errors.New("transaction is nil")
	}
	if callback == nil {
		err = errors.New("transaction callback is nil")
	} else {
		err = callback()
	}
	if err == nil {
		err = tx.commit()
	} else if !tx.closed {
		err = errors.Join(err, tx.rollback())
	}
	if tx.closed && !tx.resourceClosed {
		err = errors.Join(err, tx.close())
	}
	return err
}

func newMemoryHostTransactionStore(initial map[string]int) *memoryHostTransactionStore {
	values := make(map[string]int, len(initial))
	for key, value := range initial {
		values[key] = value
	}
	versions := make(map[string]uint64, len(values))
	for key := range values {
		versions[key] = 0
	}
	return &memoryHostTransactionStore{values: values, locationVersions: versions}
}

func (s *memoryHostTransactionStore) begin() *memoryHostTransaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := make(map[string]int, len(s.values))
	snapshotVersions := make(map[string]uint64, len(s.values))
	for key, value := range s.values {
		snapshot[key] = value
		snapshotVersions[key] = s.locationVersions[key]
	}
	return &memoryHostTransaction{store: s, snapshot: snapshot, snapshotVersions: snapshotVersions, readSet: make(map[string]struct{}), staged: make(map[string]int), savepoints: make(map[int]map[string]int), savepointStack: make([]int, 0)}
}

func (s *memoryHostTransactionStore) beginChecked() (*memoryHostTransaction, error) {
	if s.failBegin != nil {
		return nil, s.failBegin
	}
	return s.begin(), nil
}

func (s *memoryHostTransactionStore) externalWrite(key string, value int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	s.locationVersions[key]++
}

func (tx *memoryHostTransaction) read(key string) (int, error) {
	if tx.closed {
		return 0, errors.New("transaction is closed")
	}
	if err := tx.store.failRead[key]; err != nil {
		return 0, err
	}
	if value, exists := tx.staged[key]; exists {
		return value, nil
	}
	value, exists := tx.snapshot[key]
	if !exists {
		return 0, errors.New("unknown transaction location")
	}
	// Transactions created by older/custom test fixtures may omit the
	// optional read set. Reads remain valid and must not panic on a zero-value map.
	if tx.readSet == nil {
		tx.readSet = make(map[string]struct{})
	}
	tx.readSet[key] = struct{}{}
	return value, nil
}

func (s *memoryHostTransactionStore) readAll() map[string]int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]int, len(s.values))
	for key, value := range s.values {
		result[key] = value
	}
	return result
}

func (tx *memoryHostTransaction) stage(key string, value int) error {
	if tx.closed {
		return errors.New("transaction is closed")
	}
	if err := tx.store.failStage[key]; err != nil {
		return err
	}
	if _, exists := tx.snapshot[key]; !exists {
		return errors.New("unknown transaction location")
	}
	tx.staged[key] = value
	return nil
}

func (tx *memoryHostTransaction) commit() error {
	if tx.closed {
		return errors.New("transaction is closed")
	}
	if len(tx.savepointStack) != 0 {
		return errors.New("cannot commit with active nested savepoints")
	}
	tx.store.mu.Lock()
	defer tx.store.mu.Unlock()
	if tx.store.failCommit != nil {
		tx.closed = true
		tx.state = memoryHostTransactionCommitFailed
		return tx.store.failCommit
	}
	validateVersion := func(key string) error {
		version := tx.snapshotVersions[key]
		if tx.store.locationVersions[key] != version {
			return errors.New("transaction snapshot conflict: " + key)
		}
		return nil
	}
	for key := range tx.readSet {
		if err := validateVersion(key); err != nil {
			tx.closed = true
			tx.state = memoryHostTransactionCommitFailed
			return err
		}
	}
	// The active staged overlay is the write set. Do not retain write
	// conflicts from writes that were discarded by a nested savepoint rollback.
	for key := range tx.staged {
		if _, alreadyRead := tx.readSet[key]; alreadyRead {
			continue
		}
		if err := validateVersion(key); err != nil {
			tx.closed = true
			tx.state = memoryHostTransactionCommitFailed
			return err
		}
	}
	for key, value := range tx.staged {
		tx.store.values[key] = value
	}
	if len(tx.staged) > 0 {
		for key := range tx.staged {
			tx.store.locationVersions[key]++
		}
	}
	tx.closed = true
	tx.state = memoryHostTransactionCommitted
	return nil
}

func (tx *memoryHostTransaction) rollback() error {
	if tx.closed {
		return errors.New("transaction is closed")
	}
	tx.staged = nil
	tx.savepoints = nil
	tx.savepointStack = nil
	tx.closed = true
	if err := tx.store.failRollback; err != nil {
		tx.state = memoryHostTransactionRollbackFailed
		return err
	}
	tx.state = memoryHostTransactionRolledBack
	return nil
}

// close releases transaction resources after either Commit or Rollback. A
// close error does not change whether Commit already published its writes.


// savepoint snapshots only the transaction's staged overlay. A nested call
// therefore shares the outer read snapshot while retaining a local rollback
// boundary for its own writes.
func (tx *memoryHostTransaction) savepoint() (int, error) {
	if tx.closed {
		return 0, errors.New("transaction is closed")
	}
	tx.nextSavepoint++
	id := tx.nextSavepoint
	copy := make(map[string]int, len(tx.staged))
	for key, value := range tx.staged {
		copy[key] = value
	}
	tx.savepoints[id] = copy
	tx.savepointStack = append(tx.savepointStack, id)
	return id, nil
}

func (tx *memoryHostTransaction) rollbackTo(id int) error {
	if tx.closed {
		return errors.New("transaction is closed")
	}
	snapshot, exists := tx.savepoints[id]
	if !exists {
		return errors.New("unknown transaction savepoint")
	}
	if len(tx.savepointStack) == 0 || tx.savepointStack[len(tx.savepointStack)-1] != id {
		return errors.New("transaction savepoints must be rolled back in LIFO order")
	}
	tx.staged = make(map[string]int, len(snapshot))
	for key, value := range snapshot {
		tx.staged[key] = value
	}
	delete(tx.savepoints, id)
	tx.savepointStack = tx.savepointStack[:len(tx.savepointStack)-1]
	return nil
}

func (tx *memoryHostTransaction) releaseSavepoint(id int) error {
	if tx.closed {
		return errors.New("transaction is closed")
	}
	if _, exists := tx.savepoints[id]; !exists {
		return errors.New("unknown transaction savepoint")
	}
	if len(tx.savepointStack) == 0 || tx.savepointStack[len(tx.savepointStack)-1] != id {
		return errors.New("transaction savepoints must be released in LIFO order")
	}
	delete(tx.savepoints, id)
	tx.savepointStack = tx.savepointStack[:len(tx.savepointStack)-1]
	return nil
}

func (tx *memoryHostTransaction) close() error {
	if tx.state == memoryHostTransactionActive || !tx.closed {
		return errors.New("cannot close an active transaction")
	}
	if tx.state == memoryHostTransactionClosed || tx.resourceClosed {
		return errors.New("transaction resources already closed")
	}
	tx.terminalState = tx.state
	tx.resourceClosed = true
	tx.state = memoryHostTransactionClosed
	return tx.store.failClose
}

func TestMemoryHostTransactionPublishesAllLocationsAtOneCommitBoundary(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 2})
	tx := store.begin()
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("second", 20); err != nil {
		t.Fatal(err)
	}

	before := store.readAll()
	if !reflect.DeepEqual(before, map[string]int{"first": 1, "second": 2}) {
		t.Fatalf("staged values became visible before Commit: %#v", before)
	}
	if err := tx.commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	after := store.readAll()
	if !reflect.DeepEqual(after, map[string]int{"first": 10, "second": 20}) {
		t.Fatalf("commit did not publish all staged values: %#v", after)
	}
}

func TestMemoryHostTransactionRollbackDiscardsEveryStagedLocation(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 2})
	tx := store.begin()
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("second", 20); err != nil {
		t.Fatal(err)
	}
	if err := tx.rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if got, want := store.readAll(), map[string]int{"first": 1, "second": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback changed Host state: got %#v, want %#v", got, want)
	}
	if err := tx.stage("first", 99); err == nil {
		t.Fatal("Stage after Rollback unexpectedly succeeded")
	}
}

func TestMemoryHostTransactionCommitFailurePublishesNoLocation(t *testing.T) {
	commitFailure := errors.New("atomic commit rejected")
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 2})
	store.failCommit = commitFailure
	tx := store.begin()
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("second", 20); err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); !errors.Is(err, commitFailure) {
		t.Fatalf("Commit error = %v, want original failure", err)
	}
	if got, want := store.readAll(), map[string]int{"first": 1, "second": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("failed Commit partially published values: got %#v, want %#v", got, want)
	}
}

func TestMemoryHostTransactionConcurrentObserversSeeOnlyCompleteSnapshots(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 1})
	tx := store.begin()
	if err := tx.stage("first", 2); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("second", 2); err != nil {
		t.Fatal(err)
	}

	var invalid atomic.Bool
	var observations atomic.Int64
	stop := make(chan struct{})
	var observers sync.WaitGroup
	for i := 0; i < 4; i++ {
		observers.Add(1)
		go func() {
			defer observers.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				snapshot := store.readAll()
				first, second := snapshot["first"], snapshot["second"]
				if !((first == 1 && second == 1) || (first == 2 && second == 2)) {
					invalid.Store(true)
				}
				observations.Add(1)
			}
		}()
	}
	for observations.Load() < 100 {
		runtime.Gosched()
	}
	if err := tx.commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	for observations.Load() < 200 {
		runtime.Gosched()
	}
	close(stop)
	observers.Wait()
	if invalid.Load() {
		t.Fatal("observer saw a partially committed multi-location snapshot")
	}
	if got := store.readAll(); !reflect.DeepEqual(got, map[string]int{"first": 2, "second": 2}) {
		t.Fatalf("final snapshot = %#v, want both locations committed", got)
	}
}

func TestMemoryHostTransactionReadsFromOneBeginSnapshot(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 1})
	tx := store.begin()
	store.externalWrite("first", 9)
	store.externalWrite("second", 9)

	first, err := tx.read("first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := tx.read("second")
	if err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 1 {
		t.Fatalf("transaction mixed or refreshed its read view: first=%d second=%d, want 1/1", first, second)
	}
	if err := tx.stage("first", 2); err != nil {
		t.Fatal(err)
	}
	if got, err := tx.read("first"); err != nil || got != 2 {
		t.Fatalf("read-your-writes = %d, %v; want 2, nil", got, err)
	}
}

func TestMemoryHostTransactionRejectsStaleSnapshotWithoutPartialCommit(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 1})
	tx := store.begin()
	if err := tx.stage("first", 2); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("second", 2); err != nil {
		t.Fatal(err)
	}
	store.externalWrite("second", 9)
	if err := tx.commit(); err == nil || !strings.HasPrefix(err.Error(), "transaction snapshot conflict:") {
		t.Fatalf("Commit error = %v, want transaction snapshot conflict", err)
	}
	if got, want := store.readAll(), map[string]int{"first": 1, "second": 9}; !reflect.DeepEqual(got, want) {
		t.Fatalf("stale transaction partially overwrote Host state: got %#v, want %#v", got, want)
	}
}

func TestMemoryHostTransactionCommitAndRollbackAreTerminal(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1})
	committed := store.begin()
	if err := committed.stage("first", 2); err != nil {
		t.Fatal(err)
	}
	if err := committed.commit(); err != nil {
		t.Fatal(err)
	}
	if err := committed.commit(); err == nil {
		t.Fatal("second Commit unexpectedly succeeded")
	}
	if err := committed.rollback(); err == nil {
		t.Fatal("Rollback after Commit unexpectedly succeeded")
	}
	if err := committed.stage("first", 3); err == nil {
		t.Fatal("Stage after Commit unexpectedly succeeded")
	}

	rolledBack := store.begin()
	if err := rolledBack.rollback(); err != nil {
		t.Fatal(err)
	}
	if err := rolledBack.rollback(); err == nil {
		t.Fatal("second Rollback unexpectedly succeeded")
	}
	if err := rolledBack.commit(); err == nil {
		t.Fatal("Commit after Rollback unexpectedly succeeded")
	}
}

func TestMemoryHostTransactionRollbackFailurePreservesPrimaryAndCleanupErrors(t *testing.T) {
	primaryFailure := errors.New("VBA invocation failed")
	rollbackFailure := errors.New("Host rollback failed")
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 2})
	store.failRollback = rollbackFailure
	tx := store.begin()
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	rollbackErr := tx.rollback()
	aggregate := errors.Join(primaryFailure, rollbackErr)
	if !errors.Is(aggregate, primaryFailure) || !errors.Is(aggregate, rollbackFailure) {
		t.Fatalf("aggregate error %v does not preserve primary and rollback causes", aggregate)
	}
	if got, want := store.readAll(), map[string]int{"first": 1, "second": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback failure exposed staged writes in this model: got %#v, want %#v", got, want)
	}
	if err := tx.close(); err != nil {
		t.Fatalf("close after rollback: %v", err)
	}
}

func TestMemoryHostTransactionCloseFailureDoesNotUndoSuccessfulCommit(t *testing.T) {
	closeFailure := errors.New("Host transaction close failed")
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 2})
	store.failClose = closeFailure
	tx := store.begin()
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("second", 20); err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := tx.close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close error = %v, want original close failure", err)
	}
	if got, want := store.readAll(), map[string]int{"first": 10, "second": 20}; !reflect.DeepEqual(got, want) {
		t.Fatalf("close failure changed committed state: got %#v, want %#v", got, want)
	}
	if err := tx.close(); err == nil {
		t.Fatal("second Close unexpectedly succeeded")
	}
}

func TestMemoryHostTransactionBeginReadAndStageFailuresAreContained(t *testing.T) {
	beginFailure := errors.New("begin rejected")
	store := newMemoryHostTransactionStore(map[string]int{"first": 1})
	store.failBegin = beginFailure
	if tx, err := store.beginChecked(); tx != nil || !errors.Is(err, beginFailure) {
		t.Fatalf("Begin = (%v, %v), want (nil, begin failure)", tx, err)
	}

	readFailure := errors.New("snapshot read failed")
	stageFailure := errors.New("stage rejected")
	store.failBegin = nil
	store.failRead = map[string]error{"first": readFailure}
	store.failStage = map[string]error{"first": stageFailure}
	tx, err := store.beginChecked()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.read("first"); !errors.Is(err, readFailure) {
		t.Fatalf("Read error = %v, want injected read failure", err)
	}
	if err := tx.stage("first", 2); !errors.Is(err, stageFailure) {
		t.Fatalf("Stage error = %v, want injected stage failure", err)
	}
	if got, want := store.readAll(), map[string]int{"first": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("failed Read/Stage changed Host state: got %#v, want %#v", got, want)
	}
	if err := tx.rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryHostTransactionStagesDuplicateLogicalLocationOnce(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"canonical-location": 1})
	tx := store.begin()
	// Two alias wrappers resolve to the same canonical location key. Staging
	// through the second alias replaces the first staged value, not a sibling
	// Host location or a second commit entry.
	if err := tx.stage("canonical-location", 10); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("canonical-location", 20); err != nil {
		t.Fatal(err)
	}
	if got, err := tx.read("canonical-location"); err != nil || got != 20 {
		t.Fatalf("canonical alias read = %d, %v; want 20, nil", got, err)
	}
	if err := tx.commit(); err != nil {
		t.Fatal(err)
	}
	if got, want := store.readAll(), map[string]int{"canonical-location": 20}; !reflect.DeepEqual(got, want) {
		t.Fatalf("duplicate alias staging produced unexpected locations: got %#v, want %#v", got, want)
	}
}

func TestMemoryHostNestedInvocationRollbackPreservesOuterStaging(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"outer": 1, "inner": 1, "untouched": 1})
	tx := store.begin()
	if err := tx.stage("outer", 10); err != nil {
		t.Fatal(err)
	}
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("inner", 20); err != nil {
		t.Fatal(err)
	}
	// The nested invocation fails, but its error is handled by the outer VBA
	// procedure. Roll back only the nested overlay, not the outer staged write.
	if err := tx.rollbackTo(savepoint); err != nil {
		t.Fatal(err)
	}
	if got, err := tx.read("outer"); err != nil || got != 10 {
		t.Fatalf("outer staged value lost after nested rollback: got %d, err %v", got, err)
	}
	if got, err := tx.read("inner"); err != nil || got != 1 {
		t.Fatalf("nested staged value survived nested rollback: got %d, err %v", got, err)
	}
	if err := tx.stage("untouched", 30); err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"outer": 10, "inner": 1, "untouched": 30}
	if got := store.readAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("outer commit after handled nested failure = %#v, want %#v", got, want)
	}
}

func TestMemoryHostNestedInvocationSuccessReleasesSavepointAndKeepsWrites(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"outer": 1, "inner": 1})
	tx := store.begin()
	if err := tx.stage("outer", 10); err != nil {
		t.Fatal(err)
	}
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("inner", 20); err != nil {
		t.Fatal(err)
	}
	if err := tx.releaseSavepoint(savepoint); err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"outer": 10, "inner": 20}
	if got := store.readAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("successful nested invocation writes = %#v, want %#v", got, want)
	}
}

func TestMemoryHostNestedSavepointsEnforceLIFOAndIsolateEachInvocation(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"outer": 1, "middle": 1, "inner": 1})
	tx := store.begin()
	if err := tx.stage("outer", 10); err != nil {
		t.Fatal(err)
	}
	outerSavepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("middle", 20); err != nil {
		t.Fatal(err)
	}
	innerSavepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("inner", 30); err != nil {
		t.Fatal(err)
	}

	if err := tx.releaseSavepoint(outerSavepoint); err == nil {
		t.Fatal("out-of-order outer savepoint release unexpectedly succeeded")
	}
	if err := tx.rollbackTo(outerSavepoint); err == nil {
		t.Fatal("out-of-order outer savepoint rollback unexpectedly succeeded")
	}
	if got, err := tx.read("inner"); err != nil || got != 30 {
		t.Fatalf("rejected out-of-order operation changed inner staging: %d, %v", got, err)
	}

	if err := tx.rollbackTo(innerSavepoint); err != nil {
		t.Fatal(err)
	}
	if got, err := tx.read("middle"); err != nil || got != 20 {
		t.Fatalf("middle staging lost after inner rollback: %d, %v", got, err)
	}
	if got, err := tx.read("inner"); err != nil || got != 1 {
		t.Fatalf("inner staging survived its rollback: %d, %v", got, err)
	}

	// A subsequent nested call succeeds; releasing its savepoint retains writes.
	nextSavepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("inner", 40); err != nil {
		t.Fatal(err)
	}
	if err := tx.releaseSavepoint(nextSavepoint); err != nil {
		t.Fatal(err)
	}
	if err := tx.releaseSavepoint(outerSavepoint); err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); err != nil {
		t.Fatal(err)
	}

	want := map[string]int{"outer": 10, "middle": 20, "inner": 40}
	if got := store.readAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("nested savepoint final state = %#v, want %#v", got, want)
	}
}

func TestMemoryHostTransactionRejectsCommitWithActiveSavepoint(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	if err := tx.stage("value", 2); err != nil {
		t.Fatal(err)
	}
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); err == nil {
		t.Fatal("Commit with an active nested savepoint unexpectedly succeeded")
	}
	if got, _ := tx.read("value"); got != 2 {
		t.Fatalf("rejected Commit changed staged value: got %d, want 2", got)
	}
	if err := tx.releaseSavepoint(savepoint); err != nil {
		t.Fatal(err)
	}
	if err := tx.commit(); err != nil {
		t.Fatal(err)
	}
	if got := store.readAll()["value"]; got != 2 {
		t.Fatalf("final committed value = %d, want 2", got)
	}
}

func TestMemoryHostOuterRollbackAbortsAllActiveNestedSavepoints(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"outer": 1, "inner": 1})
	tx := store.begin()
	if err := tx.stage("outer", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.savepoint(); err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("inner", 20); err != nil {
		t.Fatal(err)
	}
	if err := tx.rollback(); err != nil {
		t.Fatal(err)
	}
	if got, want := store.readAll(), map[string]int{"outer": 1, "inner": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("outer rollback with active nested savepoints changed Host state: got %#v, want %#v", got, want)
	}
	if err := tx.close(); err != nil {
		t.Fatalf("Close after outer rollback: %v", err)
	}
	if err := tx.commit(); err == nil {
		t.Fatal("Commit after outer rollback unexpectedly succeeded")
	}
}

type memoryTransactionLocation struct {
	coordinatorID string
	domainID      string
	canonicalKey  string
}

// validateMemoryTransactionLocations models all-or-nothing capability
// negotiation before Begin: one coordinator and one transaction domain only.
func validateMemoryTransactionLocations(locations []memoryTransactionLocation) ([]string, error) {
	if len(locations) == 0 {
		return nil, errors.New("transaction requires at least one location")
	}
	coordinatorID, domainID := locations[0].coordinatorID, locations[0].domainID
	if coordinatorID == "" || domainID == "" {
		return nil, errors.New("transaction capability identity is incomplete")
	}
	unique := make([]string, 0, len(locations))
	seen := make(map[string]struct{}, len(locations))
	for _, location := range locations {
		if location.coordinatorID != coordinatorID || location.domainID != domainID {
			return nil, errors.New("locations span multiple transaction coordinators or domains")
		}
		if location.canonicalKey == "" {
			return nil, errors.New("transaction location identity is empty")
		}
		if _, exists := seen[location.canonicalKey]; exists {
			continue
		}
		seen[location.canonicalKey] = struct{}{}
		unique = append(unique, location.canonicalKey)
	}
	return unique, nil
}

func TestMemoryHostTransactionRejectsCoordinatorAndDomainMismatch(t *testing.T) {
	cases := []struct {
		name      string
		locations []memoryTransactionLocation
	}{
		{
			name: "different coordinators",
			locations: []memoryTransactionLocation{
				{coordinatorID: "coordinator-a", domainID: "domain-1", canonicalKey: "a"},
				{coordinatorID: "coordinator-b", domainID: "domain-1", canonicalKey: "b"},
			},
		},
		{
			name: "different transaction domains",
			locations: []memoryTransactionLocation{
				{coordinatorID: "coordinator-a", domainID: "domain-1", canonicalKey: "a"},
				{coordinatorID: "coordinator-a", domainID: "domain-2", canonicalKey: "b"},
			},
		},
		{
			name: "missing domain identity",
			locations: []memoryTransactionLocation{
				{coordinatorID: "coordinator-a", domainID: "domain-1", canonicalKey: "a"},
				{coordinatorID: "coordinator-a", domainID: "", canonicalKey: "b"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if keys, err := validateMemoryTransactionLocations(tc.locations); err == nil {
				t.Fatalf("validation unexpectedly accepted locations %#v: keys=%v", tc.locations, keys)
			}
		})
	}
}

func TestMemoryHostTransactionNegotiationDeduplicatesAliasesWithinOneDomain(t *testing.T) {
	locations := []memoryTransactionLocation{
		{coordinatorID: "coordinator-a", domainID: "domain-1", canonicalKey: "shared"},
		{coordinatorID: "coordinator-a", domainID: "domain-1", canonicalKey: "shared"},
		{coordinatorID: "coordinator-a", domainID: "domain-1", canonicalKey: "other"},
	}
	got, err := validateMemoryTransactionLocations(locations)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"shared", "other"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("negotiated canonical locations = %#v, want %#v", got, want)
	}
}


// memoryHostTransactionCoordinator is the next-step reference model for
// capability negotiation. It is intentionally test-only until the public
// adapter contract and Session integration are reviewed.
type memoryHostTransactionCoordinator struct {
	id         string
	domainID   string
	store      *memoryHostTransactionStore
	beginCalls int
}

func (c *memoryHostTransactionCoordinator) beginForLocations(locations []memoryTransactionLocation) (*memoryHostTransaction, []string, error) {
	if c == nil || c.store == nil {
		return nil, nil, errors.New("transaction coordinator is unavailable")
	}
	keys, err := validateMemoryTransactionLocations(locations)
	if err != nil {
		return nil, nil, err
	}
	for _, location := range locations {
		if location.coordinatorID != c.id || location.domainID != c.domainID {
			return nil, nil, errors.New("location does not belong to this transaction coordinator domain")
		}
	}
	if c.store.failBegin != nil {
		return nil, nil, c.store.failBegin
	}
	c.store.mu.RLock()
	snapshot := make(map[string]int, len(keys))
	snapshotVersions := make(map[string]uint64, len(keys))
	for _, key := range keys {
		value, exists := c.store.values[key]
		if !exists {
			c.store.mu.RUnlock()
			return nil, nil, errors.New("unknown transaction location: " + key)
		}
		snapshot[key] = value
		snapshotVersions[key] = c.store.locationVersions[key]
	}
	c.store.mu.RUnlock()
	c.beginCalls++
	return &memoryHostTransaction{
		store: c.store, snapshot: snapshot, snapshotVersions: snapshotVersions,
		readSet: make(map[string]struct{}), staged: make(map[string]int),
		savepoints: make(map[int]map[string]int),
		savepointStack: make([]int, 0),
	}, keys, nil
}

func TestMemoryHostCoordinatorBeginsOneScopedTransactionForCanonicalLocations(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{
		"first": 1, "second": 2, "unrelated": 99,
	})
	coordinator := &memoryHostTransactionCoordinator{
		id: "coordinator-a", domainID: "domain-a", store: store,
	}
	locations := []memoryTransactionLocation{
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "first"},
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "first"},
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "second"},
	}
	tx, keys, err := coordinator.beginForLocations(locations)
	if err != nil {
		t.Fatalf("begin scoped transaction: %v", err)
	}
	if coordinator.beginCalls != 1 {
		t.Fatalf("Begin calls = %d, want exactly one", coordinator.beginCalls)
	}
	if !reflect.DeepEqual(keys, []string{"first", "second"}) {
		t.Fatalf("canonical transaction locations = %#v, want [first second]", keys)
	}
	if len(tx.snapshot) != 2 {
		t.Fatalf("transaction snapshot contains %d locations, want only 2 requested locations", len(tx.snapshot))
	}
	if _, exists := tx.snapshot["unrelated"]; exists {
		t.Fatal("transaction snapshot captured an unrelated Host location")
	}
	if got, err := tx.read("first"); err != nil || got != 1 {
		t.Fatalf("first snapshot = %d, %v; want 1, nil", got, err)
	}
	if _, err := tx.read("unrelated"); err == nil {
		t.Fatal("transaction unexpectedly read a location outside its declared scope")
	}
}

func TestMemoryHostCoordinatorRejectsMixedDomainBeforeBegin(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1, "second": 2})
	coordinator := &memoryHostTransactionCoordinator{
		id: "coordinator-a", domainID: "domain-a", store: store,
	}
	locations := []memoryTransactionLocation{
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "first"},
		{coordinatorID: "coordinator-a", domainID: "domain-b", canonicalKey: "second"},
	}
	if tx, _, err := coordinator.beginForLocations(locations); err == nil || tx != nil {
		t.Fatalf("mixed-domain Begin = (%v, %v), want rejection before transaction creation", tx, err)
	}
	if coordinator.beginCalls != 0 {
		t.Fatalf("Begin was called %d times for a rejected mixed-domain set, want 0", coordinator.beginCalls)
	}
	if got, want := store.readAll(), map[string]int{"first": 1, "second": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rejected negotiation changed Host state: got %#v, want %#v", got, want)
	}
}

func TestMemoryHostCoordinatorRejectsUnknownLocationBeforeBegin(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1})
	coordinator := &memoryHostTransactionCoordinator{
		id: "coordinator-a", domainID: "domain-a", store: store,
	}
	locations := []memoryTransactionLocation{
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "missing"},
	}
	if tx, _, err := coordinator.beginForLocations(locations); err == nil || tx != nil {
		t.Fatalf("unknown-location Begin = (%v, %v), want rejection", tx, err)
	}
	if coordinator.beginCalls != 0 {
		t.Fatalf("Begin was called %d times for an unknown location, want 0", coordinator.beginCalls)
	}
}


func TestMemoryHostCoordinatorRejectsForeignCoordinatorAndBeginFailure(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"first": 1})
	coordinator := &memoryHostTransactionCoordinator{
		id: "coordinator-a", domainID: "domain-a", store: store,
	}
	foreign := []memoryTransactionLocation{
		{coordinatorID: "coordinator-b", domainID: "domain-a", canonicalKey: "first"},
	}
	if tx, _, err := coordinator.beginForLocations(foreign); err == nil || tx != nil {
		t.Fatalf("foreign coordinator Begin = (%v, %v), want rejection", tx, err)
	}
	if coordinator.beginCalls != 0 {
		t.Fatalf("Begin called %d times for foreign coordinator, want 0", coordinator.beginCalls)
	}

	beginFailure := errors.New("coordinator Begin failed")
	store.failBegin = beginFailure
	local := []memoryTransactionLocation{
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "first"},
	}
	if tx, _, err := coordinator.beginForLocations(local); tx != nil || !errors.Is(err, beginFailure) {
		t.Fatalf("Begin failure = (%v, %v), want nil transaction and original error", tx, err)
	}
	if coordinator.beginCalls != 0 {
		t.Fatalf("Begin calls after injected failure = %d, want 0 successful begins", coordinator.beginCalls)
	}
	if got, want := store.readAll(), map[string]int{"first": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("failed Begin changed Host state: got %#v, want %#v", got, want)
	}
}


func TestMemoryHostTransactionRollbackToSavepointDropsDiscardedWriteConflict(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("value", 2); err != nil {
		t.Fatal(err)
	}
	if err := tx.rollbackTo(savepoint); err != nil {
		t.Fatal(err)
	}

	// A write discarded by savepoint rollback is no longer in the active
	// write set and must not make a later external update conflict.
	store.externalWrite("value", 3)
	if err := tx.commit(); err != nil {
		t.Fatalf("discarded staged write caused a false conflict: %v", err)
	}
	if got := store.readAll()["value"]; got != 3 {
		t.Fatalf("value after committing without the rolled-back write = %d, want 3", got)
	}
}

func TestMemoryHostTransactionUnrelatedLocationWriteDoesNotCauseConflict(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{
		"first": 1, "second": 2, "unrelated": 3,
	})
	tx := store.begin()
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	// An update outside this transaction's declared/read snapshot must not
	// invalidate it merely because the store has a global activity counter.
	store.externalWrite("unrelated", 30)
	if err := tx.commit(); err != nil {
		t.Fatalf("unrelated location update caused false transaction conflict: %v", err)
	}
	want := map[string]int{"first": 10, "second": 2, "unrelated": 30}
	if got := store.readAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("state after scoped commit = %#v, want %#v", got, want)
	}
}

func TestMemoryHostTransactionDetectsConcurrentWriteToReadSnapshotLocation(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{
		"written": 1, "read-only": 2, "unrelated": 3,
	})
	tx := store.begin()
	if err := tx.stage("written", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.read("read-only"); err != nil {
		t.Fatal(err)
	}
	// A read-only location actually observed by this transaction participates
	// in validation; unrelated locations outside its read/write set do not.
	store.externalWrite("read-only", 20)
	if err := tx.commit(); err == nil {
		t.Fatal("commit succeeded despite a concurrent update to a snapshot location")
	}
	want := map[string]int{"written": 1, "read-only": 20, "unrelated": 3}
	if got := store.readAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("conflicted transaction partially published: got %#v, want %#v", got, want)
	}
}

func TestMemoryHostCoordinatorScopedSnapshotIgnoresUnrelatedConcurrentWrite(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{
		"first": 1, "second": 2, "unrelated": 3,
	})
	coordinator := &memoryHostTransactionCoordinator{
		id: "coordinator-a", domainID: "domain-a", store: store,
	}
	locations := []memoryTransactionLocation{
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "first"},
		{coordinatorID: "coordinator-a", domainID: "domain-a", canonicalKey: "second"},
	}
	tx, _, err := coordinator.beginForLocations(locations)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("first", 10); err != nil {
		t.Fatal(err)
	}
	store.externalWrite("unrelated", 30)
	if err := tx.commit(); err != nil {
		t.Fatalf("unrelated write outside scoped snapshot caused conflict: %v", err)
	}
	want := map[string]int{"first": 10, "second": 2, "unrelated": 30}
	if got := store.readAll(); !reflect.DeepEqual(got, want) {
		t.Fatalf("scoped transaction result = %#v, want %#v", got, want)
	}
}


func TestMemoryHostTransactionLifecycleStatesAreExplicitAndTerminal(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	committed := store.begin()
	if committed.state != memoryHostTransactionActive {
		t.Fatalf("Begin state = %v, want Active", committed.state)
	}
	if err := committed.stage("value", 2); err != nil {
		t.Fatal(err)
	}
	if err := committed.commit(); err != nil {
		t.Fatal(err)
	}
	if committed.state != memoryHostTransactionCommitted {
		t.Fatalf("Commit state = %v, want Committed", committed.state)
	}
	if err := committed.close(); err != nil {
		t.Fatal(err)
	}
	if committed.state != memoryHostTransactionClosed || committed.terminalState != memoryHostTransactionCommitted {
		t.Fatalf("closed committed transaction state/outcome = %v/%v", committed.state, committed.terminalState)
	}
	if err := committed.commit(); err == nil {
		t.Fatal("Commit after Close unexpectedly succeeded")
	}
	if err := committed.rollback(); err == nil {
		t.Fatal("Rollback after Close unexpectedly succeeded")
	}

	rolledBack := store.begin()
	if err := rolledBack.rollback(); err != nil {
		t.Fatal(err)
	}
	if rolledBack.state != memoryHostTransactionRolledBack {
		t.Fatalf("Rollback state = %v, want RolledBack", rolledBack.state)
	}
	if err := rolledBack.close(); err != nil {
		t.Fatal(err)
	}
	if rolledBack.terminalState != memoryHostTransactionRolledBack {
		t.Fatalf("closed rollback outcome = %v, want RolledBack", rolledBack.terminalState)
	}
}

func TestMemoryHostTransactionCommitAndRollbackFailuresHaveDistinctStates(t *testing.T) {
	commitFailure := errors.New("commit rejected")
	commitStore := newMemoryHostTransactionStore(map[string]int{"value": 1})
	commitStore.failCommit = commitFailure
	commitTx := commitStore.begin()
	if err := commitTx.commit(); !errors.Is(err, commitFailure) {
		t.Fatalf("Commit error = %v, want injected failure", err)
	}
	if commitTx.state != memoryHostTransactionCommitFailed {
		t.Fatalf("Commit failure state = %v, want CommitFailed", commitTx.state)
	}
	if err := commitTx.close(); err != nil {
		t.Fatal(err)
	}
	if commitTx.terminalState != memoryHostTransactionCommitFailed {
		t.Fatalf("closed commit failure outcome = %v", commitTx.terminalState)
	}

	rollbackFailure := errors.New("rollback outcome uncertain")
	rollbackStore := newMemoryHostTransactionStore(map[string]int{"value": 1})
	rollbackStore.failRollback = rollbackFailure
	rollbackTx := rollbackStore.begin()
	if err := rollbackTx.rollback(); !errors.Is(err, rollbackFailure) {
		t.Fatalf("Rollback error = %v, want injected failure", err)
	}
	if rollbackTx.state != memoryHostTransactionRollbackFailed {
		t.Fatalf("Rollback failure state = %v, want RollbackFailed", rollbackTx.state)
	}
	if err := rollbackTx.close(); err != nil {
		t.Fatal(err)
	}
	if rollbackTx.terminalState != memoryHostTransactionRollbackFailed {
		t.Fatalf("closed rollback failure outcome = %v", rollbackTx.terminalState)
	}
}


func TestMemoryHostTransactionCannotCloseBeforeTerminalOutcome(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	if err := tx.close(); err == nil {
		t.Fatal("Close on an active transaction unexpectedly succeeded")
	}
	if tx.state != memoryHostTransactionActive || tx.closed {
		t.Fatalf("rejected active Close changed transaction state: state=%s closed=%v", tx.state, tx.closed)
	}
	if err := tx.stage("value", 2); err != nil {
		t.Fatalf("transaction was not usable after rejected Close: %v", err)
	}
	if err := tx.rollback(); err != nil {
		t.Fatal(err)
	}
	if err := tx.close(); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryHostTransactionCloseFailureStillRecordsClosedOutcome(t *testing.T) {
	closeFailure := errors.New("resource release reported failure")
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	store.failClose = closeFailure
	tx := store.begin()
	if err := tx.rollback(); err != nil {
		t.Fatal(err)
	}
	if err := tx.close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close error = %v, want original close failure", err)
	}
	if tx.state != memoryHostTransactionClosed || tx.terminalState != memoryHostTransactionRolledBack || !tx.resourceClosed {
		t.Fatalf("Close failure lost lifecycle outcome: state=%s terminal=%s resourceClosed=%v", tx.state, tx.terminalState, tx.resourceClosed)
	}
	if err := tx.close(); err == nil {
		t.Fatal("Close retry unexpectedly succeeded after a terminal Close attempt")
	}
}


func TestRunMemoryHostTransactionRollsBackAndClosesAfterPanic(t *testing.T) {
	panicCause := errors.New("callback panic")
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = runMemoryHostTransaction(tx, func() error {
			if err := tx.stage("value", 2); err != nil {
				return err
			}
			panic(panicCause)
		})
	}()
	panicErr, ok := recovered.(*memoryHostTransactionPanicError)
	if !ok {
		t.Fatalf("recovered panic = %#v, want *memoryHostTransactionPanicError", recovered)
	}
	if !errors.Is(panicErr, panicCause) {
		t.Fatalf("panic error does not preserve original cause: %v", panicErr)
	}
	if tx.state != memoryHostTransactionClosed || tx.terminalState != memoryHostTransactionRolledBack {
		t.Fatalf("panic cleanup state = %s/%s, want Closed/RolledBack", tx.state, tx.terminalState)
	}
	if got, want := store.readAll(), map[string]int{"value": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("panic cleanup published staged writes: got %#v, want %#v", got, want)
	}
}

func TestRunMemoryHostTransactionPanicPreservesRollbackAndCloseFailures(t *testing.T) {
	panicCause := errors.New("callback panic")
	rollbackFailure := errors.New("rollback failed")
	closeFailure := errors.New("close failed")
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	store.failRollback = rollbackFailure
	store.failClose = closeFailure
	tx := store.begin()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = runMemoryHostTransaction(tx, func() error {
			panic(panicCause)
		})
	}()
	panicErr, ok := recovered.(*memoryHostTransactionPanicError)
	if !ok {
		t.Fatalf("recovered panic = %#v, want structured panic error", recovered)
	}
	for _, cause := range []error{panicCause, rollbackFailure, closeFailure} {
		if !errors.Is(panicErr, cause) {
			t.Errorf("panic error %v does not preserve cause %v", panicErr, cause)
		}
	}
	if tx.state != memoryHostTransactionClosed || tx.terminalState != memoryHostTransactionRollbackFailed {
		t.Fatalf("panic cleanup state = %s/%s, want Closed/RollbackFailed", tx.state, tx.terminalState)
	}
}

func TestRunMemoryHostTransactionAggregatesCallbackCommitAndCloseErrors(t *testing.T) {
	callbackFailure := errors.New("VBA execution failed")
	rollbackFailure := errors.New("Host rollback failed")
	closeFailure := errors.New("Host close failed")
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	store.failRollback = rollbackFailure
	store.failClose = closeFailure
	tx := store.begin()
	err := runMemoryHostTransaction(tx, func() error {
		return callbackFailure
	})
	for _, cause := range []error{callbackFailure, rollbackFailure, closeFailure} {
		if !errors.Is(err, cause) {
			t.Errorf("aggregate error %v does not preserve cause %v", err, cause)
		}
	}
	if tx.state != memoryHostTransactionClosed || tx.terminalState != memoryHostTransactionRollbackFailed {
		t.Fatalf("failure cleanup state = %s/%s, want Closed/RollbackFailed", tx.state, tx.terminalState)
	}
}

func TestRunMemoryHostTransactionCloseFailureDoesNotRetryCommittedWork(t *testing.T) {
	closeFailure := errors.New("Host close failed after commit")
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	store.failClose = closeFailure
	tx := store.begin()
	err := runMemoryHostTransaction(tx, func() error {
		return tx.stage("value", 2)
	})
	if !errors.Is(err, closeFailure) {
		t.Fatalf("run error = %v, want close failure", err)
	}
	if tx.terminalState != memoryHostTransactionCommitted {
		t.Fatalf("terminal outcome = %s, want Committed", tx.terminalState)
	}
	if got, want := store.readAll(), map[string]int{"value": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("close failure changed committed value: got %#v, want %#v", got, want)
	}
}


func TestRunMemoryHostTransactionAggregatesCommitAndCloseFailures(t *testing.T) {
	commitFailure := errors.New("Host commit rejected")
	closeFailure := errors.New("Host close failed")
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	store.failCommit = commitFailure
	store.failClose = closeFailure
	tx := store.begin()
	err := runMemoryHostTransaction(tx, func() error {
		return tx.stage("value", 2)
	})
	if !errors.Is(err, commitFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error %v does not preserve Commit and Close failures", err)
	}
	if tx.state != memoryHostTransactionClosed || tx.terminalState != memoryHostTransactionCommitFailed {
		t.Fatalf("failure cleanup state = %s/%s, want Closed/CommitFailed", tx.state, tx.terminalState)
	}
	if got, want := store.readAll(), map[string]int{"value": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("failed Commit published staged value: got %#v, want %#v", got, want)
	}
}


func TestMemoryHostOuterRollbackDiscardsReleasedNestedWrites(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{
		"outer": 1,
		"nested": 2,
	})
	tx := store.begin()

	if err := tx.stage("outer", 10); err != nil {
		t.Fatal(err)
	}
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("nested", 20); err != nil {
		t.Fatal(err)
	}
	if err := tx.releaseSavepoint(savepoint); err != nil {
		t.Fatal(err)
	}

	// Releasing a nested savepoint merges its writes into the parent
	// transaction; it is not an independent commit boundary.
	if got, err := tx.read("nested"); err != nil || got != 20 {
		t.Fatalf("released nested write = %d, %v; want 20, nil", got, err)
	}
	if err := tx.rollback(); err != nil {
		t.Fatal(err)
	}
	if got, want := store.readAll(), map[string]int{"outer": 1, "nested": 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("outer rollback retained a released nested write: got %#v, want %#v", got, want)
	}
	if tx.state != memoryHostTransactionRolledBack {
		t.Fatalf("outer transaction state = %s, want RolledBack", tx.state)
	}
}


func TestMemoryHostReleasedSavepointHandleCannotBeReused(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	savepoint, err := tx.savepoint()
	if err != nil { t.Fatal(err) }
	if err := tx.stage("value", 2); err != nil { t.Fatal(err) }
	if err := tx.releaseSavepoint(savepoint); err != nil { t.Fatal(err) }
	if err := tx.rollbackTo(savepoint); err == nil {
		t.Fatal("released Savepoint handle was unexpectedly reusable")
	}
	if got, err := tx.read("value"); err != nil || got != 2 {
		t.Fatalf("rejected stale Savepoint changed staged value: got %d, err %v", got, err)
	}
	if err := tx.rollback(); err != nil { t.Fatal(err) }
	if got := store.readAll()["value"]; got != 1 {
		t.Fatalf("outer rollback value = %d, want 1", got)
	}
}


func TestMemoryHostTransactionRollbackToSavepointRetainsSnapshotReadConflict(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tx.read("value"); err != nil || got != 1 {
		t.Fatalf("snapshot read = %d, %v; want 1, nil", got, err)
	}
	if err := tx.rollbackTo(savepoint); err != nil {
		t.Fatal(err)
	}

	// Savepoint rollback discards nested writes, but it cannot erase a
	// snapshot read that already influenced the transaction's decisions.
	store.externalWrite("value", 3)
	if err := tx.commit(); err == nil {
		t.Fatal("savepoint rollback discarded a real snapshot-read conflict")
	}
	if got := store.readAll()["value"]; got != 3 {
		t.Fatalf("conflicted transaction overwrote external value: got %d, want 3", got)
	}
}


func TestMemoryHostTransactionRollbackToSavepointDropsReadYourWritesDependency(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"value": 1})
	tx := store.begin()
	savepoint, err := tx.savepoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.stage("value", 2); err != nil {
		t.Fatal(err)
	}
	if got, err := tx.read("value"); err != nil || got != 2 {
		t.Fatalf("read-your-writes value = %d, %v; want 2, nil", got, err)
	}
	if err := tx.rollbackTo(savepoint); err != nil {
		t.Fatal(err)
	}

	// Reading the staged overlay is not a read of the original snapshot.
	// Once that write is rolled back, neither a write nor a read dependency
	// remains for this key.
	store.externalWrite("value", 3)
	if err := tx.commit(); err != nil {
		t.Fatalf("rolled-back read-your-writes overlay caused a false conflict: %v", err)
	}
	if got := store.readAll()["value"]; got != 3 {
		t.Fatalf("value after committing without the rolled-back overlay = %d, want 3", got)
	}
}
