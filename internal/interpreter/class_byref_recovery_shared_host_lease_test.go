package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type sharedRecoveryHostState struct {
	value runtime.Variant
	acquires int
	releases int
	writes int
}

type sharedRecoveryHostReference struct {
	state *sharedRecoveryHostState
	releaseFailure error
}

func (r *sharedRecoveryHostReference) Read() (runtime.Variant, error) {
	return r.state.value.Clone(), nil
}

func (r *sharedRecoveryHostReference) Write(value runtime.Variant) error {
	r.state.writes++
	r.state.value = value.Clone()
	return nil
}

func (r *sharedRecoveryHostReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.state.acquires++
	// Each acquisition returns its own lease token even though the references
	// address the same underlying Host location.
	released := false
	return func() error {
		if released {
			return errors.New("lease token released more than once")
		}
		r.state.releases++
		if r.releaseFailure != nil {
			err := r.releaseFailure
			r.releaseFailure = nil
			return err
		}
		released = true
		return nil
	}, nil
}

func TestByRefRecoveryUsesIndependentLeaseTokensForSharedHostState(t *testing.T) {
	releaseFailure := errors.New("first shared-state lease release failed")
	state := &sharedRecoveryHostState{value: runtime.Long(100)}
	first := &sharedRecoveryHostReference{state: state, releaseFailure: releaseFailure}
	second := &sharedRecoveryHostReference{state: state}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "SharedHostRecoveryLease"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{
				id: 1, argumentIndex: 0, reference: first, original: runtime.Long(10),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: first,
			},
			{
				id: 2, argumentIndex: 1, reference: second, original: runtime.Long(20),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: second,
			},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("shared-state batch error = %v, want first lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 1 || !tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("retained shared-state task = %+v, want only first task with completed restore and held lease", tasks)
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 2 {
		t.Fatalf("shared Host counts after batch = acquire %d, write %d, release %d; want 2/2/2",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value after ordered restores = %d, want 20", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry first lease token: %v", err)
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 3 {
		t.Fatalf("shared Host counts after retry = acquire %d, write %d, release %d; want 2/2/3",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value changed during lease-only retry = %d, want 20", got)
	}
}


func TestByRefRecoveryRetainsAllFailedIndependentLeasesForSharedHostState(t *testing.T) {
	firstReleaseFailure := errors.New("first shared-state recovery lease release failed")
	secondReleaseFailure := errors.New("second shared-state recovery lease release failed")
	state := &sharedRecoveryHostState{value: runtime.Long(900)}
	first := &sharedRecoveryHostReference{state: state, releaseFailure: firstReleaseFailure}
	second := &sharedRecoveryHostReference{state: state, releaseFailure: secondReleaseFailure}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "SharedHostRecoveryMultipleLeaseFailures"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{
				id: 1, argumentIndex: 0, reference: first, original: runtime.Long(10),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: first,
			},
			{
				id: 2, argumentIndex: 1, reference: second, original: runtime.Long(20),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: second,
			},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, firstReleaseFailure) || !errors.Is(err, secondReleaseFailure) {
		t.Fatalf("shared-state batch error = %v, want both independent lease release failures", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained task count = %d, want 2", len(tasks))
	}
	for index, task := range tasks {
		if task.ID != uint64(index+1) || !task.RestoreCompleted || !task.RecoveryLeaseHeld ||
			task.FailureKind != HostByRefCompensationFailureReleaseError {
			t.Fatalf("retained task %d = %+v, want completed restore with independently held failed-release lease", index+1, task)
		}
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 2 {
		t.Fatalf("shared Host counts after first batch = acquire %d, write %d, release %d; want 2/2/2",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value after ordered restores = %d, want 20", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry both retained shared-state lease tokens: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after lease retries = %d, want 0", got)
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 4 {
		t.Fatalf("shared Host counts after retry = acquire %d, write %d, release %d; want 2/2/4",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value changed during lease-only retries = %d, want 20", got)
	}
}
