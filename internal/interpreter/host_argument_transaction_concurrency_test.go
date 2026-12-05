package interpreter

import (
	"sync"
	"testing"
)

func TestMemoryHostTransactionsConcurrentDisjointCommits(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{
		"sheet1!A1": 1,
		"sheet1!B1": 2,
	})
	first := store.begin()
	second := store.begin()
	if err := first.stage("sheet1!A1", 11); err != nil {
		t.Fatal(err)
	}
	if err := second.stage("sheet1!B1", 22); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errs := make([]error, 2)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		<-start
		errs[0] = first.commit()
	}()
	go func() {
		defer workers.Done()
		<-start
		errs[1] = second.commit()
	}()
	close(start)
	workers.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("disjoint transaction %d failed to commit: %v", i+1, err)
		}
	}
	if got, want := store.readAll(), map[string]int{
		"sheet1!A1": 11,
		"sheet1!B1": 22,
	}; !equalIntMaps(got, want) {
		t.Fatalf("concurrent disjoint commits = %#v, want %#v", got, want)
	}
}

func TestMemoryHostTransactionsConcurrentOverlappingCommitsHaveSingleWinner(t *testing.T) {
	store := newMemoryHostTransactionStore(map[string]int{"sheet1!A1": 1})
	first := store.begin()
	second := store.begin()
	if err := first.stage("sheet1!A1", 11); err != nil {
		t.Fatal(err)
	}
	if err := second.stage("sheet1!A1", 22); err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errs := make([]error, 2)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		<-start
		errs[0] = first.commit()
	}()
	go func() {
		defer workers.Done()
		<-start
		errs[1] = second.commit()
	}()
	close(start)
	workers.Wait()

	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful overlapping commits = %d, want exactly one; errors: %v", successes, errs)
	}
	got := store.readAll()["sheet1!A1"]
	if got != 11 && got != 22 {
		t.Fatalf("committed value = %d, want one complete winner (11 or 22)", got)
	}
	if store.locationVersions["sheet1!A1"] != 1 {
		t.Fatalf("location version = %d, want exactly one committed version", store.locationVersions["sheet1!A1"])
	}
}

func equalIntMaps(left, right map[string]int) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}
