package govba

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func TestWALRegistryBeginLookupAndResolveAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operations.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}

	id, err := NewHostArgumentTransactionOperationID("wal-e2e-operation")
	if err != nil {
		t.Fatal(err)
	}
	location, err := NewHostArgumentLocation("sheet1!A1", "opaque-cell-A1")
	if err != nil {
		t.Fatal(err)
	}
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity:      "workbook-1",
		OperationKind:       "invoke",
		Locations:           []HostArgumentLocation{location},
		Metadata:            []byte("module=Module1;procedure=UpdateCell"),
	})
	if err != nil {
		t.Fatal(err)
	}

	prepared, created, err := request.Reserve(registry)
	if err != nil {
		t.Fatal(err)
	}
	if !created || prepared.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("reserve = (%+v, created=%t), want newly created Prepared", prepared, created)
	}
	decided, err := registry.CompareAndTransition(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided,
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !decided.CommitDecisionRecorded {
		t.Fatal("CommitDecided transition did not persist its monotonic decision marker")
	}

	lookup, err := NewHostArgumentTransactionRegistryStatusLookup(registry)
	if err != nil {
		t.Fatal(err)
	}
	got, err := request.Lookup(lookup, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != decided {
		t.Fatalf("lookup = %+v, want exact durable state %+v", got, decided)
	}

	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	registry, err = OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()

	lookup, err = NewHostArgumentTransactionRegistryStatusLookup(registry)
	if err != nil {
		t.Fatal(err)
	}
	afterReopen, err := request.Lookup(lookup, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if afterReopen != decided {
		t.Fatalf("lookup after reopen = %+v, want %+v", afterReopen, decided)
	}

	resolver, err := NewHostArgumentTransactionRegistryResolver(registry)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := request.Resolve(resolver, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if resolved != decided {
		t.Fatalf("explicit Resolve = %+v, want %+v", resolved, decided)
	}

	// Both read APIs must remain observational: neither may advance the
	// CommitDecided operation or publish a result token.
	stillDecided, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if stillDecided != decided {
		t.Fatalf("read APIs mutated registry: before=%+v after=%+v", decided, stillDecided)
	}

	committed, err := registry.CompareAndTransition(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted,
		"result-token-1",
	)
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		!committed.CommitDecisionRecorded || committed.ResultToken != "result-token-1" {
		t.Fatalf("committed state = %+v", committed)
	}
	terminal, err := request.Lookup(lookup, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if terminal != committed {
		t.Fatalf("terminal lookup = %+v, want %+v", terminal, committed)
	}
}

func TestWALRegistryConcurrentDuplicateReservationHasSingleWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent-operations.wal")
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()

	id, err := NewHostArgumentTransactionOperationID("concurrent-duplicate-operation")
	if err != nil {
		t.Fatal(err)
	}
	location, err := NewHostArgumentLocation("sheet1!A1", "opaque-cell-A1")
	if err != nil {
		t.Fatal(err)
	}
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity:      "workbook-concurrency-test",
		OperationKind:       "invoke",
		Locations:           []HostArgumentLocation{location},
		Metadata:            []byte("module=Module1;procedure=UpdateCell"),
	})
	if err != nil {
		t.Fatal(err)
	}

	const callers = 32
	type reservationResult struct {
		record  any
		created bool
		err     error
	}
	results := make(chan reservationResult, callers)
	start := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(callers)
	var workers sync.WaitGroup
	workers.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer workers.Done()
			ready.Done()
			<-start
			record, created, reserveErr := request.Reserve(registry)
			results <- reservationResult{record: record, created: created, err: reserveErr}
		}()
	}
	ready.Wait()
	close(start)
	workers.Wait()
	close(results)

	createdCount := 0
	var canonical any
	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent Reserve returned error: %v", result.err)
		}
		if result.created {
			createdCount++
		}
		if canonical == nil {
			canonical = result.record
			continue
		}
		if !reflect.DeepEqual(result.record, canonical) {
			t.Fatalf("concurrent callers observed different records: first=%+v next=%+v", canonical, result.record)
		}
	}
	if createdCount != 1 {
		t.Fatalf("successful initial reservations = %d, want exactly one", createdCount)
	}

	persisted, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(persisted, canonical) {
		t.Fatalf("persisted record = %+v, want shared reservation %+v", persisted, canonical)
	}
	if persisted.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("persisted state = %+v, want Prepared", persisted.State)
	}

	// Reusing an operation ID for a different request must never be treated
	// as an idempotent retry. The original durable reservation must remain intact.
	conflictingRequest, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity:      "workbook-concurrency-test",
		OperationKind:       "invoke",
		Locations:           []HostArgumentLocation{location},
		Metadata:            []byte("module=Module1;procedure=DeleteWorkbook"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := conflictingRequest.Reserve(registry); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("Reserve with reused ID and different request = %v, want fingerprint mismatch", err)
	}
	unchanged, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(unchanged, persisted) {
		t.Fatalf("conflicting retry mutated original reservation: before=%+v after=%+v", persisted, unchanged)
	}
}
