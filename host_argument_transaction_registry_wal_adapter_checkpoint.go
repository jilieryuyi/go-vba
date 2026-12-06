package govba

// Checkpoint snapshots the durable Registry history and truncates its active
// WAL. It is serialized with Registry operations across instances sharing the
// same journal path.
func (r *WALHostArgumentTransactionOperationRegistry) Checkpoint() (uint64, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	sequence, err := r.wal.Checkpoint()
	if err != nil {
		return 0, err
	}
	if err := r.refreshLocked(); err != nil {
		return 0, err
	}
	return sequence, nil
}
