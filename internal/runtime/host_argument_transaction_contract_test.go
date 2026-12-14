package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// contractCoordinator is a reference adapter used only by public Runtime
// contract tests. Its mutex protects the shared Host state, while each
// transaction owns an immutable snapshot and private staging buffers.
type contractCoordinator struct {
	mu       sync.Mutex
	values   map[string]Variant
	versions map[string]uint64
	arrays   map[string]Variant
	metadata map[string]ArrayArgumentMetadata
}

func (c *contractCoordinator) Identity() string { return "runtime-contract-coordinator" }

func (c *contractCoordinator) Begin(_ context.Context, _ string, locations []HostArgumentTransactionLocation) (HostArgumentTransaction, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	allowed := make(map[string]bool, len(locations))
	snapshotVersions := make(map[string]uint64, len(locations))
	snapshotValues := make(map[string]Variant, len(locations))
	snapshotArrays := make(map[string]Variant, len(locations))
	snapshotMetadata := make(map[string]ArrayArgumentMetadata, len(locations))
	for _, location := range locations {
		if location.Identity == "" || allowed[location.Identity] {
			return nil, fmt.Errorf("invalid or duplicate location %q", location.Identity)
		}
		identity := location.Identity
		allowed[identity] = true
		snapshotVersions[identity] = c.versions[identity]
		if value, ok := c.values[identity]; ok { snapshotValues[identity] = value.Clone() }
		if value, ok := c.arrays[identity]; ok { snapshotArrays[identity] = value.Clone() }
		if metadata, ok := c.metadata[identity]; ok { snapshotMetadata[identity] = metadata.Clone() }
	}
	return &contractTransaction{
		owner:c, allowed:allowed, versions:snapshotVersions,
		values:snapshotValues, arrays:snapshotArrays, metadata:snapshotMetadata,
		staged:make(map[string]Variant), stagedArrays:make(map[string]Variant),
		stagedMetadata:make(map[string]ArrayArgumentMetadata),
	}, nil
}

type contractTransaction struct {
	owner *contractCoordinator
	allowed map[string]bool
	versions map[string]uint64
	values map[string]Variant
	arrays map[string]Variant
	metadata map[string]ArrayArgumentMetadata
	staged map[string]Variant
	stagedArrays map[string]Variant
	stagedMetadata map[string]ArrayArgumentMetadata
	terminal bool
	closed bool
}

func (tx *contractTransaction) Read(_ context.Context, location HostArgumentTransactionLocation) (Variant, error) {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] { return Variant{}, errors.New("invalid transaction read") }
	value, ok := tx.values[location.Identity]
	if !ok { return Empty(), nil }
	return value.Clone(), nil
}

func (tx *contractTransaction) Stage(_ context.Context, location HostArgumentTransactionLocation, value Variant) error {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] { return errors.New("invalid transaction stage") }
	if _, exists := tx.stagedArrays[location.Identity]; exists {
		return errors.New("transaction location already staged as an array")
	}
	tx.staged[location.Identity] = value.Clone()
	return nil
}

func (tx *contractTransaction) ReadArray(_ context.Context, location HostArgumentTransactionLocation) (Variant, ArrayArgumentMetadata, error) {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] { return Variant{}, ArrayArgumentMetadata{}, errors.New("invalid array transaction read") }
	value, ok := tx.arrays[location.Identity]
	if !ok { return Empty(), ArrayArgumentMetadata{}, nil }
	return value.Clone(), tx.metadata[location.Identity].Clone(), nil
}

func (tx *contractTransaction) StageArray(_ context.Context, location HostArgumentTransactionLocation, value Variant, metadata ArrayArgumentMetadata) error {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] { return errors.New("invalid array transaction stage") }
	identity := location.Identity
	if _, exists := tx.staged[identity]; exists {
		return errors.New("transaction location already staged as a scalar")
	}
	if err := metadata.ValidateValue(value); err != nil {
		return fmt.Errorf("invalid atomic array replacement: %w", err)
	}
	tx.stagedArrays[identity] = value.Clone()
	tx.stagedMetadata[identity] = metadata.Clone()
	return nil
}

func (tx *contractTransaction) Commit(_ context.Context) error {
	if tx.terminal || tx.closed { return errors.New("transaction already terminal") }
	tx.owner.mu.Lock()
	defer tx.owner.mu.Unlock()
	for identity := range tx.staged {
		if tx.owner.versions[identity] != tx.versions[identity] {
			tx.terminal = true
			return ErrHostArgumentTransactionConflict
		}
	}
	for identity := range tx.stagedArrays {
		if tx.owner.versions[identity] != tx.versions[identity] {
			tx.terminal = true
			return ErrHostArgumentTransactionConflict
		}
	}
	// Validate all scalar and array locations before publishing any change.
	for identity, value := range tx.staged { tx.owner.values[identity] = value.Clone() }
	for identity, value := range tx.stagedArrays {
		tx.owner.arrays[identity] = value.Clone()
		tx.owner.metadata[identity] = tx.stagedMetadata[identity].Clone()
	}
	changed := make(map[string]bool, len(tx.staged)+len(tx.stagedArrays))
	for identity := range tx.staged { changed[identity] = true }
	for identity := range tx.stagedArrays { changed[identity] = true }
	for identity := range changed { tx.owner.versions[identity]++ }
	tx.terminal = true
	return nil
}

func (tx *contractTransaction) Rollback(_ context.Context) error {
	if tx.terminal || tx.closed { return errors.New("transaction already terminal") }
	tx.staged = nil
	tx.stagedArrays = nil
	tx.stagedMetadata = nil
	tx.terminal = true
	return nil
}

func (tx *contractTransaction) Close() error {
	if tx.closed { return nil }
	tx.closed = true
	return nil
}

var _ HostArgumentTransaction = (*contractTransaction)(nil)
var _ HostArgumentArrayTransaction = (*contractTransaction)(nil)

func newContractCoordinator() *contractCoordinator {
	return &contractCoordinator{
		values:make(map[string]Variant), versions:make(map[string]uint64),
		arrays:make(map[string]Variant), metadata:make(map[string]ArrayArgumentMetadata),
	}
}

func TestHostTransactionContractCommitPublishesAllStagedLocations(t *testing.T) {
	coordinator := newContractCoordinator()
	coordinator.values["A"], coordinator.values["B"] = Long(1), Long(2)
	coordinator.versions["A"], coordinator.versions["B"] = 1, 1
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"A"},{Identity:"B"}})
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"A"}, Long(10)); err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"B"}, Long(20)); err != nil { t.Fatal(err) }
	if err := tx.Commit(context.Background()); err != nil { t.Fatal(err) }
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	for identity, want := range map[string]int64{"A":10,"B":20} {
		got, _ := coordinator.values[identity].Int64()
		if got != want { t.Fatalf("%s = %d, want %d", identity, got, want) }
	}
	if err := tx.Close(); err != nil { t.Fatal(err) }
}

func TestHostTransactionContractConflictPublishesNoPartialWrites(t *testing.T) {
	coordinator := newContractCoordinator()
	coordinator.values["A"], coordinator.values["B"] = Long(1), Long(2)
	coordinator.versions["A"], coordinator.versions["B"] = 1, 1
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"A"},{Identity:"B"}})
	if err != nil { t.Fatal(err) }
	_ = tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"A"}, Long(10))
	_ = tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"B"}, Long(20))
	coordinator.mu.Lock()
	coordinator.values["B"] = Long(200)
	coordinator.versions["B"]++
	coordinator.mu.Unlock()
	if err := tx.Commit(context.Background()); !errors.Is(err, ErrHostArgumentTransactionConflict) { t.Fatalf("Commit error = %v, want transaction conflict", err) }
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if got, _ := coordinator.values["A"].Int64(); got != 1 { t.Fatalf("A = %d; conflict published a partial write", got) }
	if got, _ := coordinator.values["B"].Int64(); got != 200 { t.Fatalf("B = %d; concurrent value overwritten", got) }
	if err := tx.Close(); err != nil { t.Fatal(err) }
}

func TestHostTransactionContractRollbackDiscardsEveryStagedWrite(t *testing.T) {
	coordinator := newContractCoordinator()
	coordinator.values["A"], coordinator.values["B"] = Long(1), Long(2)
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"A"},{Identity:"B"}})
	if err != nil { t.Fatal(err) }
	_ = tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"A"}, Long(10))
	_ = tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"B"}, Long(20))
	if err := tx.Rollback(context.Background()); err != nil { t.Fatal(err) }
	concrete, ok := tx.(*contractTransaction)
	if !ok { t.Fatalf("Begin returned %T, want *contractTransaction", tx) }
	if len(concrete.staged) != 0 || len(concrete.stagedArrays) != 0 || len(concrete.stagedMetadata) != 0 { t.Fatal("Rollback retained private staging") }
	if err := tx.Close(); err != nil { t.Fatal(err) }
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	for identity, want := range map[string]int64{"A":1,"B":2} {
		got, _ := coordinator.values[identity].Int64()
		if got != want { t.Fatalf("%s = %d after Rollback, want %d", identity, got, want) }
	}
}

func TestHostArrayTransactionContractCommitsValueAndMetadataTogether(t *testing.T) {
	coordinator := newContractCoordinator()
	bounds := []ArrayBound{{Lower:-2, Upper:0}}
	initial, err := ArrayWithBounds(bounds, Long(0))
	if err != nil { t.Fatal(err) }
	_ = initial.SetArrayAt([]int64{-2}, Long(11))
	coordinator.arrays["items"] = initial
	coordinator.metadata["items"] = ArrayArgumentMetadata{ElementDefault:Long(0), Bounds:bounds}
	coordinator.versions["items"] = 7

	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"items"}})
	if err != nil { t.Fatal(err) }
	arrayTx := tx.(HostArgumentArrayTransaction)
	got, metadata, err := arrayTx.ReadArray(context.Background(), HostArgumentTransactionLocation{Identity:"items"})
	if err != nil { t.Fatal(err) }
	got, err = got.ReDim([]ArrayBound{{Lower:-2, Upper:2}}, true)
	if err != nil { t.Fatal(err) }
	if err := got.SetArrayAt([]int64{2}, Long(99)); err != nil { t.Fatal(err) }
	newBounds := []ArrayBound{{Lower:-2, Upper:2}}
	metadata.Bounds = newBounds
	if err := arrayTx.StageArray(context.Background(), HostArgumentTransactionLocation{Identity:"items"}, got, metadata); err != nil { t.Fatal(err) }
	if err := tx.Commit(context.Background()); err != nil { t.Fatal(err) }

	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	publishedBounds, err := coordinator.arrays["items"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if fmt.Sprint(publishedBounds) != fmt.Sprint(newBounds) || fmt.Sprint(coordinator.metadata["items"].Bounds) != fmt.Sprint(newBounds) {
		t.Fatalf("array/metadata bounds = %v/%v, want %v", publishedBounds, coordinator.metadata["items"].Bounds, newBounds)
	}
	value, err := coordinator.arrays["items"].ArrayAt([]int64{2})
	if err != nil { t.Fatal(err) }
	if number, _ := value.Int64(); number != 99 { t.Fatalf("new array element = %d, want 99", number) }
}

func TestHostArrayTransactionContractConflictPublishesNeitherValueNorMetadata(t *testing.T) {
	coordinator := newContractCoordinator()
	bounds := []ArrayBound{{Lower:0, Upper:1}}
	initial, _ := ArrayWithBounds(bounds, Long(0))
	coordinator.arrays["items"] = initial
	coordinator.metadata["items"] = ArrayArgumentMetadata{ElementDefault:Long(0), Bounds:bounds}
	coordinator.versions["items"] = 3
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"items"}})
	if err != nil { t.Fatal(err) }
	arrayTx := tx.(HostArgumentArrayTransaction)
	staged, metadata, err := arrayTx.ReadArray(context.Background(), HostArgumentTransactionLocation{Identity:"items"})
	if err != nil { t.Fatal(err) }
	staged, err = staged.ReDim([]ArrayBound{{Lower:0, Upper:3}}, true)
	if err != nil { t.Fatal(err) }
	metadata.Bounds = []ArrayBound{{Lower:0, Upper:3}}
	if err := arrayTx.StageArray(context.Background(), HostArgumentTransactionLocation{Identity:"items"}, staged, metadata); err != nil { t.Fatal(err) }
	concurrent, _ := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:2}}, Long(5))
	coordinator.mu.Lock()
	coordinator.arrays["items"] = concurrent
	coordinator.metadata["items"] = ArrayArgumentMetadata{ElementDefault:Long(5), Bounds:[]ArrayBound{{Lower:0, Upper:2}}}
	coordinator.versions["items"]++
	coordinator.mu.Unlock()
	if err := tx.Commit(context.Background()); !errors.Is(err, ErrHostArgumentTransactionConflict) { t.Fatalf("Commit error = %v, want conflict", err) }
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	actualBounds, _ := coordinator.arrays["items"].ArrayBounds()
	if fmt.Sprint(actualBounds) != fmt.Sprint([]ArrayBound{{Lower:0, Upper:2}}) ||
		fmt.Sprint(coordinator.metadata["items"].Bounds) != fmt.Sprint([]ArrayBound{{Lower:0, Upper:2}}) {
		t.Fatalf("conflict changed concurrent array/metadata: %v / %v", actualBounds, coordinator.metadata["items"].Bounds)
	}
}

func TestHostTransactionContractConcurrentCommitHasSingleWinner(t *testing.T) {
	coordinator := newContractCoordinator()
	coordinator.values["cell"] = Long(0)
	coordinator.versions["cell"] = 1
	begin := func(value int32) HostArgumentTransaction {
		tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"cell"}})
		if err != nil { t.Fatal(err) }
		if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"cell"}, Long(value)); err != nil { t.Fatal(err) }
		return tx
	}
	first, second := begin(1), begin(2)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, tx := range []HostArgumentTransaction{first, second} {
		go func(tx HostArgumentTransaction) { <-start; results <- tx.Commit(context.Background()) }(tx)
	}
	close(start)
	err1, err2 := <-results, <-results
	wins, conflicts := 0, 0
	for _, err := range []error{err1, err2} {
		if err == nil { wins++ } else if errors.Is(err, ErrHostArgumentTransactionConflict) { conflicts++ } else { t.Fatalf("unexpected Commit error: %v", err) }
	}
	if wins != 1 || conflicts != 1 { t.Fatalf("successful commits/conflicts = %d/%d, want 1/1", wins, conflicts) }
	if err := first.Close(); err != nil { t.Fatal(err) }
	if err := second.Close(); err != nil { t.Fatal(err) }
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if got, _ := coordinator.values["cell"].Int64(); got != 1 && got != 2 { t.Fatalf("published value = %d, want either winner", got) }
}


func TestHostTransactionContractReadUsesBeginSnapshot(t *testing.T) {
	coordinator := newContractCoordinator()
	coordinator.values["cell"] = Long(10)
	coordinator.versions["cell"] = 4
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"cell"}})
	if err != nil { t.Fatal(err) }
	coordinator.mu.Lock()
	coordinator.values["cell"] = Long(99)
	coordinator.versions["cell"]++
	coordinator.mu.Unlock()
	got, err := tx.Read(context.Background(), HostArgumentTransactionLocation{Identity:"cell"})
	if err != nil { t.Fatal(err) }
	if value, _ := got.Int64(); value != 10 { t.Fatalf("snapshot Read = %d, want original value 10", value) }
	if err := tx.Close(); err != nil { t.Fatal(err) }
}

func TestHostArrayTransactionContractRejectsMismatchedMetadataWithoutStaging(t *testing.T) {
	coordinator := newContractCoordinator()
	bounds := []ArrayBound{{Lower:0, Upper:1}}
	value, err := ArrayWithBounds(bounds, Long(0))
	if err != nil { t.Fatal(err) }
	coordinator.arrays["items"] = value
	coordinator.metadata["items"] = ArrayArgumentMetadata{ElementDefault:Long(0), Bounds:bounds}
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"items"}})
	if err != nil { t.Fatal(err) }
	arrayTx := tx.(HostArgumentArrayTransaction)
	wrongMetadata := ArrayArgumentMetadata{ElementDefault:Long(0), Bounds:[]ArrayBound{{Lower:0, Upper:9}}}
	if err := arrayTx.StageArray(context.Background(), HostArgumentTransactionLocation{Identity:"items"}, value, wrongMetadata); err == nil {
		t.Fatal("StageArray accepted metadata whose bounds differ from the array value")
	}
	if len(tx.(*contractTransaction).stagedArrays) != 0 || len(tx.(*contractTransaction).stagedMetadata) != 0 {
		t.Fatal("rejected StageArray partially mutated private staging")
	}
	if err := tx.Rollback(context.Background()); err != nil { t.Fatal(err) }
	if err := tx.Close(); err != nil { t.Fatal(err) }
}


func TestHostTransactionContractMixedScalarArrayConflictPublishesNeither(t *testing.T) {
	coordinator := newContractCoordinator()
	coordinator.values["scalar"] = Long(1)
	coordinator.versions["scalar"] = 5
	bounds := []ArrayBound{{Lower:-1, Upper:0}}
	array, err := ArrayWithBounds(bounds, Long(0))
	if err != nil { t.Fatal(err) }
	coordinator.arrays["array"] = array
	coordinator.metadata["array"] = ArrayArgumentMetadata{ElementDefault:Long(0), Bounds:bounds}
	coordinator.versions["array"] = 8

	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity:"scalar"},{Identity:"array"}})
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"scalar"}, Long(100)); err != nil { t.Fatal(err) }
	arrayTx := tx.(HostArgumentArrayTransaction)
	staged, metadata, err := arrayTx.ReadArray(context.Background(), HostArgumentTransactionLocation{Identity:"array"})
	if err != nil { t.Fatal(err) }
	staged, err = staged.ReDim([]ArrayBound{{Lower:-1, Upper:2}}, true)
	if err != nil { t.Fatal(err) }
	metadata.Bounds = []ArrayBound{{Lower:-1, Upper:2}}
	if err := arrayTx.StageArray(context.Background(), HostArgumentTransactionLocation{Identity:"array"}, staged, metadata); err != nil { t.Fatal(err) }

	concurrent, err := ArrayWithBounds([]ArrayBound{{Lower:-1, Upper:1}}, Long(7))
	if err != nil { t.Fatal(err) }
	concurrentMetadata := ArrayArgumentMetadata{ElementDefault:Long(7), Bounds:[]ArrayBound{{Lower:-1, Upper:1}}}
	coordinator.mu.Lock()
	coordinator.arrays["array"] = concurrent
	coordinator.metadata["array"] = concurrentMetadata
	coordinator.versions["array"]++
	coordinator.mu.Unlock()

	if err := tx.Commit(context.Background()); !errors.Is(err, ErrHostArgumentTransactionConflict) {
		t.Fatalf("mixed Commit error = %v, want conflict", err)
	}
	if err := tx.Close(); err != nil { t.Fatal(err) }
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if got, _ := coordinator.values["scalar"].Int64(); got != 1 {
		t.Fatalf("scalar published despite array conflict: %d", got)
	}
	actualBounds, err := coordinator.arrays["array"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if fmt.Sprint(actualBounds) != fmt.Sprint(concurrentMetadata.Bounds) ||
		fmt.Sprint(coordinator.metadata["array"].Bounds) != fmt.Sprint(concurrentMetadata.Bounds) {
		t.Fatalf("concurrent array/metadata pair was overwritten: %v / %v", actualBounds, coordinator.metadata["array"].Bounds)
	}
}


var (
	errContractOperationNotFound = ErrHostArgumentOperationNotFound
	errContractOperationInProgress = errors.New("operation is already in progress")
	errContractOperationFingerprintMismatch = ErrHostArgumentOperationFingerprintMismatch
	errContractOperationAlreadyCompleted = errors.New("operation is already completed")
	errContractOperationOutcomeUnknown = errors.New("operation outcome is unknown")
)

type contractOperationState uint8

const (
	contractOperationReserved contractOperationState = iota
	contractOperationCompleted
	contractOperationUnknown
	contractOperationAborted
)

type contractOperationRecord struct {
	domain      string
	fingerprint string
	state       contractOperationState
}

type contractOperationCoordinator struct {
	*contractCoordinator
	operationMu sync.Mutex
	operations map[string]contractOperationRecord
	reserved chan struct{}
	allowBegin chan struct{}
}

func newContractOperationCoordinator() *contractOperationCoordinator {
	return &contractOperationCoordinator{
		contractCoordinator: newContractCoordinator(),
		operations: make(map[string]contractOperationRecord),
	}
}

func (c *contractOperationCoordinator) BeginOperation(
	ctx context.Context,
	domain string,
	operation HostArgumentTransactionOperation,
	locations []HostArgumentTransactionLocation,
) (HostArgumentTransaction, error) {
	if operation.OperationID == "" || operation.Fingerprint == "" {
		return nil, errors.New("operation ID and fingerprint are required")
	}
	c.operationMu.Lock()
	if existing, ok := c.operations[operation.OperationID]; ok {
		if existing.fingerprint != operation.Fingerprint {
			c.operationMu.Unlock()
			return nil, errContractOperationFingerprintMismatch
		}
		switch existing.state {
		case contractOperationReserved:
			c.operationMu.Unlock()
			return nil, errContractOperationInProgress
		case contractOperationCompleted:
			c.operationMu.Unlock()
			return nil, errContractOperationAlreadyCompleted
		case contractOperationUnknown:
			c.operationMu.Unlock()
			return nil, errContractOperationOutcomeUnknown
		case contractOperationAborted:
			existing.state = contractOperationReserved
			c.operations[operation.OperationID] = existing
		default:
			c.operationMu.Unlock()
			return nil, errors.New("invalid operation ledger state")
		}
	} else {
		c.operations[operation.OperationID] = contractOperationRecord{
			domain: domain,
			fingerprint: operation.Fingerprint,
			state:       contractOperationReserved,
		}
	}
	c.operationMu.Unlock()

	if c.reserved != nil {
		select {
		case c.reserved <- struct{}{}:
		default:
		}
	}
	if c.allowBegin != nil {
		select {
		case <-c.allowBegin:
		case <-ctx.Done():
			c.markOperationUnknown(operation.OperationID)
			return nil, ctx.Err()
		}
	}
	tx, err := c.contractCoordinator.Begin(ctx, domain, locations)
	if err != nil {
		c.markOperationUnknown(operation.OperationID)
		return tx, err
	}
	return &contractOperationTransaction{
		HostArgumentTransaction: tx,
		owner: c,
		operationID: operation.OperationID,
	}, nil
}

func (c *contractOperationCoordinator) LookupOperation(
	ctx context.Context,
	lookup HostArgumentOperationLookup,
) (HostArgumentOperationRecord, error) {
	if err := ctx.Err(); err != nil {
		return HostArgumentOperationRecord{}, err
	}
	c.operationMu.Lock()
	defer c.operationMu.Unlock()
	record, ok := c.operations[lookup.OperationID]
	if !ok || record.domain != lookup.Domain {
		return HostArgumentOperationRecord{}, errContractOperationNotFound
	}
	if record.fingerprint != lookup.Fingerprint {
		return HostArgumentOperationRecord{}, errContractOperationFingerprintMismatch
	}
	var status HostArgumentOperationStatus
	switch record.state {
	case contractOperationReserved:
		status = HostArgumentOperationStatusReserved
	case contractOperationCompleted:
		status = HostArgumentOperationStatusCompleted
	case contractOperationAborted:
		status = HostArgumentOperationStatusAborted
	case contractOperationUnknown:
		status = HostArgumentOperationStatusUnknown
	default:
		return HostArgumentOperationRecord{}, errors.New("invalid operation ledger state")
	}
	return HostArgumentOperationRecord{
		OperationID: lookup.OperationID,
		Fingerprint: record.fingerprint,
		Status: status,
	}, nil
}

func (c *contractOperationCoordinator) markOperationUnknown(operationID string) {
	c.operationMu.Lock()
	defer c.operationMu.Unlock()
	record := c.operations[operationID]
	record.state = contractOperationUnknown
	c.operations[operationID] = record
}

func (c *contractOperationCoordinator) markOperationAborted(operationID string) {
	c.operationMu.Lock()
	defer c.operationMu.Unlock()
	record := c.operations[operationID]
	record.state = contractOperationAborted
	c.operations[operationID] = record
}

func (c *contractOperationCoordinator) markOperationCompleted(operationID string) {
	c.operationMu.Lock()
	defer c.operationMu.Unlock()
	record := c.operations[operationID]
	record.state = contractOperationCompleted
	c.operations[operationID] = record
}

type contractOperationTransaction struct {
	HostArgumentTransaction
	owner *contractOperationCoordinator
	operationID string
}

func (tx *contractOperationTransaction) Commit(ctx context.Context) error {
	err := tx.HostArgumentTransaction.Commit(ctx)
	if err == nil {
		tx.owner.markOperationCompleted(tx.operationID)
	} else if errors.Is(err, ErrHostArgumentCommitOutcomeUnknown) {
		tx.owner.markOperationUnknown(tx.operationID)
	}
	return err
}

func (tx *contractOperationTransaction) Rollback(ctx context.Context) error {
	err := tx.HostArgumentTransaction.Rollback(ctx)
	if err == nil {
		tx.owner.markOperationAborted(tx.operationID)
	}
	return err
}

func TestHostOperationContractRejectsDuplicateExecutionOwner(t *testing.T) {
	coordinator := newContractOperationCoordinator()
	coordinator.values["cell"] = Long(1)
	coordinator.versions["cell"] = 1
	operation := HostArgumentTransactionOperation{
		OperationID: "operation-1",
		Fingerprint: "fingerprint-a",
		OperationKind: "vba-procedure-call",
	}
	locations := []HostArgumentTransactionLocation{{Identity:"cell"}}
	first, err := coordinator.BeginOperation(context.Background(), "book", operation, locations)
	if err != nil { t.Fatal(err) }
	if _, err := coordinator.BeginOperation(context.Background(), "book", operation, locations); !errors.Is(err, errContractOperationInProgress) {
		t.Fatalf("same operation retry error = %v, want in-progress", err)
	}
	changed := operation
	changed.Fingerprint = "fingerprint-b"
	if _, err := coordinator.BeginOperation(context.Background(), "book", changed, locations); !errors.Is(err, errContractOperationFingerprintMismatch) {
		t.Fatalf("changed fingerprint error = %v, want mismatch", err)
	}
	if err := first.Rollback(context.Background()); err != nil { t.Fatal(err) }
	if err := first.Close(); err != nil { t.Fatal(err) }
}

func TestHostOperationRecoveryLookupReportsDurableStateWithoutReserving(t *testing.T) {
	coordinator := newContractOperationCoordinator()
	cases := []struct {
		name string
		state contractOperationState
		want HostArgumentOperationStatus
	}{
		{name:"reserved", state:contractOperationReserved, want:HostArgumentOperationStatusReserved},
		{name:"completed", state:contractOperationCompleted, want:HostArgumentOperationStatusCompleted},
		{name:"aborted", state:contractOperationAborted, want:HostArgumentOperationStatusAborted},
		{name:"unknown", state:contractOperationUnknown, want:HostArgumentOperationStatusUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := "lookup-" + tc.name
			coordinator.operationMu.Lock()
			coordinator.operations[id] = contractOperationRecord{domain:"book", fingerprint:"fingerprint", state:tc.state}
			coordinator.operationMu.Unlock()
			got, err := coordinator.LookupOperation(context.Background(), HostArgumentOperationLookup{Domain:"book", OperationID:id, Fingerprint:"fingerprint"})
			if err != nil { t.Fatal(err) }
			if got.OperationID != id || got.Fingerprint != "fingerprint" || got.Status != tc.want {
				t.Fatalf("lookup = %+v, want status %q", got, tc.want)
			}
			if _, err := coordinator.BeginOperation(context.Background(), "book", HostArgumentTransactionOperation{OperationID:id, Fingerprint:"fingerprint"}, nil); tc.state == contractOperationReserved && !errors.Is(err, errContractOperationInProgress) {
				t.Fatalf("lookup mutated reservation state: BeginOperation error = %v", err)
			}
		})
	}
}

func TestHostOperationRecoveryLookupRejectsWrongFingerprintAndUnknownDomain(t *testing.T) {
	coordinator := newContractOperationCoordinator()
	coordinator.operationMu.Lock()
	coordinator.operations["operation-lookup"] = contractOperationRecord{domain:"book-a", fingerprint:"fingerprint-a", state:contractOperationUnknown}
	coordinator.operationMu.Unlock()
	if _, err := coordinator.LookupOperation(context.Background(), HostArgumentOperationLookup{Domain:"book-a", OperationID:"operation-lookup", Fingerprint:"fingerprint-b"}); !errors.Is(err, errContractOperationFingerprintMismatch) {
		t.Fatalf("wrong fingerprint lookup error = %v, want mismatch", err)
	}
	if _, err := coordinator.LookupOperation(context.Background(), HostArgumentOperationLookup{Domain:"book-b", OperationID:"operation-lookup", Fingerprint:"fingerprint-a"}); !errors.Is(err, errContractOperationNotFound) {
		t.Fatalf("wrong domain lookup error = %v, want not found", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := coordinator.LookupOperation(ctx, HostArgumentOperationLookup{Domain:"book-a", OperationID:"operation-lookup", Fingerprint:"fingerprint-a"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lookup error = %v, want context.Canceled", err)
	}
}

func TestHostOperationContractSuccessfulRollbackReleasesReservationForRetry(t *testing.T) {
	coordinator := newContractOperationCoordinator()
	coordinator.values["cell"] = Long(1)
	coordinator.versions["cell"] = 1
	operation := HostArgumentTransactionOperation{OperationID:"operation-rolled-back", Fingerprint:"fingerprint-a"}
	locations := []HostArgumentTransactionLocation{{Identity:"cell"}}
	first, err := coordinator.BeginOperation(context.Background(), "book", operation, locations)
	if err != nil { t.Fatal(err) }
	if err := first.Rollback(context.Background()); err != nil { t.Fatal(err) }
	if err := first.Close(); err != nil { t.Fatal(err) }
	second, err := coordinator.BeginOperation(context.Background(), "book", operation, locations)
	if err != nil { t.Fatalf("retry after successful Rollback: %v", err) }
	if err := second.Rollback(context.Background()); err != nil { t.Fatal(err) }
	if err := second.Close(); err != nil { t.Fatal(err) }
}

func TestHostOperationContractCompletedAndUnknownOperationsAreNotReexecuted(t *testing.T) {
	t.Run("completed", func(t *testing.T) {
		coordinator := newContractOperationCoordinator()
		coordinator.values["cell"] = Long(1)
		coordinator.versions["cell"] = 1
		operation := HostArgumentTransactionOperation{OperationID:"operation-completed", Fingerprint:"fingerprint-a"}
		tx, err := coordinator.BeginOperation(context.Background(), "book", operation, []HostArgumentTransactionLocation{{Identity:"cell"}})
		if err != nil { t.Fatal(err) }
		if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity:"cell"}, Long(2)); err != nil { t.Fatal(err) }
		if err := tx.Commit(context.Background()); err != nil { t.Fatal(err) }
		if err := tx.Close(); err != nil { t.Fatal(err) }
		if _, err := coordinator.BeginOperation(context.Background(), "book", operation, []HostArgumentTransactionLocation{{Identity:"cell"}}); !errors.Is(err, errContractOperationAlreadyCompleted) {
			t.Fatalf("completed operation retry error = %v, want already-completed", err)
		}
		coordinator.mu.Lock()
		defer coordinator.mu.Unlock()
		if got, _ := coordinator.values["cell"].Int64(); got != 2 { t.Fatalf("value = %d, want committed value 2", got) }
	})
	t.Run("unknown", func(t *testing.T) {
		coordinator := newContractOperationCoordinator()
		operation := HostArgumentTransactionOperation{OperationID:"operation-unknown", Fingerprint:"fingerprint-a"}
		coordinator.operations[operation.OperationID] = contractOperationRecord{fingerprint:operation.Fingerprint, state:contractOperationUnknown}
		if _, err := coordinator.BeginOperation(context.Background(), "book", operation, []HostArgumentTransactionLocation{{Identity:"cell"}}); !errors.Is(err, errContractOperationOutcomeUnknown) {
			t.Fatalf("unknown operation retry error = %v, want outcome-unknown", err)
		}
	})
}

func TestHostOperationContractConcurrentReservationHasSingleOwner(t *testing.T) {
	coordinator := newContractOperationCoordinator()
	coordinator.values["cell"] = Long(1)
	coordinator.versions["cell"] = 1
	coordinator.reserved = make(chan struct{}, 1)
	coordinator.allowBegin = make(chan struct{})
	operation := HostArgumentTransactionOperation{OperationID:"operation-concurrent", Fingerprint:"fingerprint-a"}
	locations := []HostArgumentTransactionLocation{{Identity:"cell"}}
	firstResult := make(chan error, 1)
	go func() {
		tx, err := coordinator.BeginOperation(context.Background(), "book", operation, locations)
		if err == nil { _ = tx.Rollback(context.Background()); _ = tx.Close() }
		firstResult <- err
	}()
	<-coordinator.reserved
	if _, err := coordinator.BeginOperation(context.Background(), "book", operation, locations); !errors.Is(err, errContractOperationInProgress) {
		t.Fatalf("concurrent duplicate error = %v, want in-progress", err)
	}
	close(coordinator.allowBegin)
	if err := <-firstResult; err != nil { t.Fatalf("first reservation: %v", err) }
}

func TestHostTransactionContractRejectsScalarArrayDoubleStage(t *testing.T) {
	coordinator := newContractCoordinator()
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Long(0))
	if err != nil { t.Fatal(err) }
	coordinator.arrays["shared"] = initial
	coordinator.metadata["shared"] = ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}
	coordinator.versions["shared"] = 1

	t.Run("scalar then array", func(t *testing.T) {
		tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "shared"}})
		if err != nil { t.Fatal(err) }
		if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: "shared"}, Long(7)); err != nil { t.Fatal(err) }
		arrayTx := tx.(HostArgumentArrayTransaction)
		if err := arrayTx.StageArray(context.Background(), HostArgumentTransactionLocation{Identity: "shared"}, initial, ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}); err == nil {
			t.Fatal("accepted one Host location staged through both scalar and array views")
		}
		if err := tx.Rollback(context.Background()); err != nil { t.Fatal(err) }
		if err := tx.Close(); err != nil { t.Fatal(err) }
	})
	t.Run("array then scalar", func(t *testing.T) {
		tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "shared"}})
		if err != nil { t.Fatal(err) }
		arrayTx := tx.(HostArgumentArrayTransaction)
		if err := arrayTx.StageArray(context.Background(), HostArgumentTransactionLocation{Identity: "shared"}, initial, ArrayArgumentMetadata{ElementDefault: Long(0), Bounds: []ArrayBound{{Lower: 0, Upper: 1}}}); err != nil { t.Fatal(err) }
		if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: "shared"}, Long(9)); err == nil {
			t.Fatal("accepted one Host location staged through both array and scalar views")
		}
		if err := tx.Rollback(context.Background()); err != nil { t.Fatal(err) }
		if err := tx.Close(); err != nil { t.Fatal(err) }
	})
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if _, exists := coordinator.values["shared"]; exists { t.Fatal("rejected mixed staging published a scalar value") }
	bounds, err := coordinator.arrays["shared"].ArrayBounds()
	if err != nil { t.Fatal(err) }
	if fmt.Sprint(bounds) != fmt.Sprint([]ArrayBound{{Lower: 0, Upper: 1}}) { t.Fatalf("array bounds changed: %v", bounds) }
}


func TestHostTransactionContractRejectsMixedScalarAndArrayStaging(t *testing.T) {
	coordinator := newContractCoordinator()
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "A"}})
	if err != nil {
		t.Fatal(err)
	}
	location := HostArgumentTransactionLocation{Identity: "A"}
	if err := tx.Stage(context.Background(), location, Long(7)); err != nil {
		t.Fatalf("initial scalar Stage: %v", err)
	}
	arrayValue := Array([]Variant{Long(1)})
	metadata := ArrayArgumentMetadata{Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}
	arrayTx := tx.(HostArgumentArrayTransaction)
	if err := arrayTx.StageArray(context.Background(), location, arrayValue, metadata); err == nil {
		t.Fatal("StageArray succeeded after scalar Stage; mixed storage shapes must be rejected")
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("Rollback after rejected mixed StageArray: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after rejected mixed StageArray: %v", err)
	}
}

func TestHostTransactionContractRejectsMixedArrayAndScalarStaging(t *testing.T) {
	coordinator := newContractCoordinator()
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "A"}})
	if err != nil {
		t.Fatal(err)
	}
	location := HostArgumentTransactionLocation{Identity: "A"}
	arrayValue := Array([]Variant{Long(1)})
	metadata := ArrayArgumentMetadata{Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}
	arrayTx := tx.(HostArgumentArrayTransaction)
	if err := arrayTx.StageArray(context.Background(), location, arrayValue, metadata); err != nil {
		t.Fatalf("initial StageArray: %v", err)
	}
	if err := tx.Stage(context.Background(), location, Long(7)); err == nil {
		t.Fatal("scalar Stage succeeded after StageArray; mixed storage shapes must be rejected")
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatalf("Rollback after rejected mixed Stage: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("Close after rejected mixed Stage: %v", err)
	}
}
