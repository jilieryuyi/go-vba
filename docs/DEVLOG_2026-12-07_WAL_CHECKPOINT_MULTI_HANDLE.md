# 2026-12-07 — Checkpoint and multi-handle coordination

Added a regression test for a WAL handle that was opened before another handle checkpoints the shared journal. The test verifies that:
- the checkpoint handle observes a record appended by the other handle;
- checkpoint truncation does not reset the global sequence;
- the pre-existing writer handle refreshes the published snapshot before its next append;
- a second record is assigned the next sequence and is visible through the checkpoint handle.

This exercises the path-level process-local mutex across snapshot publication, WAL truncation, and subsequent appends from stale-but-open handles.

Validation remains pending because the repository's GitHub Actions jobs are completing without runner assignment or step records. No test execution result is available.
