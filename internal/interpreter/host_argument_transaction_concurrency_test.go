package interpreter

import (
	"context"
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

