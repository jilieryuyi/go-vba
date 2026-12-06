package govba

// Checkpoint snapshots the durable Registry history and truncates its active
// WAL. It is serialized with Registry operations across instances sharing the
// same journal path.
func (r *WALHostArgumentTransactionOperationRegistry) Checkpoint() (uint64, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.walCheckpointAndRefresh(); err != nil {
		return 0, err
	}
	return r.walSequence()
}

func (r *WALHostArgumentTransactionOperationRegistry) walCheckpointAndRefresh() error {
	if _, err := r.wal.Checkpoint(); err != nil {
		return err
	}
	return r.refreshLocked()
}

func (r *WALHostArgumentTransactionOperationRegistry) walSequence() (uint64, error) {
	entries, err := r.wal.Entries()
	if err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, nil
	}
	return entries[len(entries)-1].Sequence, nil
}
