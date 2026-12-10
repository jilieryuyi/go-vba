# Session handoff — Recovery Gate directory identity — 2026-12-11

The latest Recovery Gate hardening closes the gate-file replacement window on Windows while the handle is open and rejects symlink/reparse-point gate entries. The post-lock identity check is still not a complete defense against a hostile writer replacing the configured parent directory.

Read `docs/DEVLOG_2026-12-11_RECOVERY_GATE_DIRECTORY_IDENTITY_BOUNDARY.md` before the next implementation.

## Next work

Implement directory-handle-relative resolution end-to-end for the Recovery Lease root, including gate, marker, and fencing-epoch operations. Do not migrate only the gate path: all ownership state must resolve against one pinned root identity.

Keep the trusted-parent-directory limitation explicit until both Unix and Windows implementations have a tested handle-relative design. Do not claim the remaining TOCTOU window is closed by another pathname `Stat` / `SameFile` check.

## Validation state

The current repository handoff reports recent GitHub Actions jobs failing before runner assignment, with no steps or logs. This is infrastructure evidence, not a Go test failure. No passing test result is claimed for the recent Recovery Gate changes or this documentation update.
