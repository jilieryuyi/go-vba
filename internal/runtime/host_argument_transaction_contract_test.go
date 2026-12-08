package runtime

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// contractCoordinator is deliberately small: it models the minimum public
// Host transaction contract without depending on interpreter internals.
type contractCoordinator struct {
	values   map[string]Variant
	versions map[string]uint64
}

func (c *contractCoordinator) Identity() string { return "runtime-contract-coordinator" }

func (c *contractCoordinator) Begin(_ context.Context, _ string, locations []HostArgumentTransactionLocation) (HostArgumentTransaction, error) {
	allowed := make(map[string]bool, len(locations))
	snapshot := make(map[string]uint64, len(locations))
	for _, location := range locations {
		if location.Identity == "" || allowed[location.Identity] {
			return nil, fmt.Errorf("invalid or duplicate location %q", location.Identity)
		}
		allowed[location.Identity] = true
		snapshot[location.Identity] = c.versions[location.Identity]
	}
	return &contractTransaction{owner: c, allowed: allowed, snapshot: snapshot, staged: make(map[string]Variant)}, nil
}

type contractTransaction struct {
	owner    *contractCoordinator
	allowed  map[string]bool
	snapshot map[string]uint64
	staged   map[string]Variant
	terminal bool
	closed   bool
	closeErr error
}

func (tx *contractTransaction) Read(_ context.Context, location HostArgumentTransactionLocation) (Variant, error) {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] {
		return Variant{}, errors.New("invalid transaction read")
	}
	value, ok := tx.owner.values[location.Identity]
	if !ok {
		return Empty(), nil
	}
	return value.Clone(), nil
}

func (tx *contractTransaction) Stage(_ context.Context, location HostArgumentTransactionLocation, value Variant) error {
	if tx.terminal || tx.closed || !tx.allowed[location.Identity] {
		return errors.New("invalid transaction stage")
	}
	tx.staged[location.Identity] = value.Clone()
	return nil
}

func (tx *contractTransaction) Commit(_ context.Context) error {
	if tx.terminal || tx.closed {
		return errors.New("transaction already terminal")
	}
	// Validate the complete snapshot before publishing any write.
	for identity := range tx.staged {
		if tx.owner.versions[identity] != tx.snapshot[identity] {
			tx.terminal = true
			return ErrHostArgumentTransactionConflict
		}
	}
	for identity, value := range tx.staged {
		tx.owner.values[identity] = value.Clone()
		tx.owner.versions[identity]++
	}
	tx.terminal = true
	return nil
}

func (tx *contractTransaction) Rollback(_ context.Context) error {
	if tx.terminal || tx.closed {
		return errors.New("transaction already terminal")
	}
	tx.staged = nil
	tx.terminal = true
	return nil
}

func (tx *contractTransaction) Close() error {
	if tx.closed {
		return nil
	}
	if tx.closeErr != nil {
		err := tx.closeErr
		tx.closeErr = nil
		return err
	}
	tx.closed = true
	return nil
}

func TestHostTransactionContractCommitPublishesAllStagedLocations(t *testing.T) {
	coordinator := &contractCoordinator{
		values: map[string]Variant{"A": Long(1), "B": Long(2)},
		versions: map[string]uint64{"A": 1, "B": 1},
	}
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "A"}, {Identity: "B"}})
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: "A"}, Long(10)); err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: "B"}, Long(20)); err != nil { t.Fatal(err) }
	if err := tx.Commit(context.Background()); err != nil { t.Fatal(err) }
	for identity, want := range map[string]int64{"A": 10, "B": 20} {
		got, _ := coordinator.values[identity].Int64()
		if got != want { t.Fatalf("%s = %d, want %d", identity, got, want) }
	}
	if err := tx.Close(); err != nil { t.Fatal(err) }
}

func TestHostTransactionContractConflictPublishesNoPartialWrites(t *testing.T) {
	coordinator := &contractCoordinator{
		values: map[string]Variant{"A": Long(1), "B": Long(2)},
		versions: map[string]uint64{"A": 1, "B": 1},
	}
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "A"}, {Identity: "B"}})
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: "A"}, Long(10)); err != nil { t.Fatal(err) }
	if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: "B"}, Long(20)); err != nil { t.Fatal(err) }
	// Simulate a concurrent writer changing only B after the snapshot.
	coordinator.values["B"] = Long(200)
	coordinator.versions["B"]++
	if err := tx.Commit(context.Background()); !errors.Is(err, ErrHostArgumentTransactionConflict) {
		t.Fatalf("Commit error = %v, want transaction conflict", err)
	}
	if got, _ := coordinator.values["A"].Int64(); got != 1 {
		t.Fatalf("A = %d; conflict must not publish any staged write", got)
	}
	if got, _ := coordinator.values["B"].Int64(); got != 200 {
		t.Fatalf("B = %d; concurrent value must remain intact", got)
	}
	if err := tx.Close(); err != nil { t.Fatal(err) }
}

func TestHostTransactionContractRollbackDiscardsEveryStagedWrite(t *testing.T) {
	coordinator := &contractCoordinator{
		values: map[string]Variant{"A": Long(1), "B": Long(2)},
		versions: map[string]uint64{"A": 1, "B": 1},
	}
	tx, err := coordinator.Begin(context.Background(), "book", []HostArgumentTransactionLocation{{Identity: "A"}, {Identity: "B"}})
	if err != nil { t.Fatal(err) }
	for identity, value := range map[string]Variant{"A": Long(10), "B": Long(20)} {
		if err := tx.Stage(context.Background(), HostArgumentTransactionLocation{Identity: identity}, value); err != nil { t.Fatal(err) }
	}
	if err := tx.Rollback(context.Background()); err != nil { t.Fatal(err) }
	if err := tx.Close(); err != nil { t.Fatal(err) }
	for identity, want := range map[string]int64{"A": 1, "B": 2} {
		got, _ := coordinator.values[identity].Int64()
		if got != want { t.Fatalf("%s = %d after Rollback, want %d", identity, got, want) }
	}
}
