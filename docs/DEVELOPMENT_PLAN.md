## 2026-12-22 — Portable recovery-temp unlink race audit

- [x] Re-audit the non-Linux/non-Windows fallback: it captures entry identity, opens without blocking where supported, compares the opened inode, revalidates the recovery root, and checks the final pathname immediately before `os.Remove`.
- [x] Confirm the remaining limitation: `os.Remove(path)` is not an identity-conditional unlink, so a pathname replacement can still occur between the final `Lstat` and removal.
- [ ] Do not claim this fallback is race-free. Investigate a portable quarantine/restore design and its directory-permission/trust assumptions before changing deletion semantics.
- [ ] Add deterministic replacement coverage around any proposed final mutation seam; retain the existing fallback test grouping rather than creating another test file.
- [ ] Execute platform-specific tests once CI runners are assigned.
- Progress: The remaining portable fallback limitation is now explicitly isolated as an open security item; Linux uses descriptor-relative quarantine and Windows uses handle-based deletion.


## 2026-12-22 — Windows recovery-temp durability boundary audit

- [x] Confirm Windows recovery-temp cleanup opens children relative to the pinned directory handle, requests DELETE access, rejects directory/reparse entries, compares the opened file identity with the enumerated identity, and applies deletion to the opened handle.
- [x] Trace directory durability policy: `syncHostArgumentTransactionStoreDirectory` delegates to `syncWALSnapshotDirectory`; the `!unix` implementation is intentionally a no-op and reports `walSnapshotDirectorySyncSupported() == false`.
- [x] Record the distinction: Windows handle-based deletion protects object identity, but the current implementation does not claim power-loss durability for directory-entry removal.
- [ ] Investigate a supported Windows directory metadata flush strategy (including required handle access/flags and filesystem behavior) before enabling it; do not treat `FlushFileBuffers` on a directory as supported without native validation.
- [ ] Add Windows-specific fault-injection coverage only after a real directory-sync operation is selected; retain existing Windows platform test grouping.
- [ ] Run native Windows tests and crash/restart validation when Actions runners are available.
- Progress: Windows identity-safe deletion is implemented and has replacement-after-enumeration coverage; directory-entry durability remains explicitly best-effort pending a verified native flush contract.

## 2026-12-22 — Windows directory-entry durability API contract investigation

- [x] Inspect the documented Win32 FlushFileBuffers contract: it requires a handle with GENERIC_WRITE; the documentation does not establish that an ordinary application may use it on a directory handle to persist a prior child deletion.
- [x] Inspect the documented NtCreateFile access rules: directory opens must not request FILE_WRITE_DATA or FILE_APPEND_DATA, and generic access rights cannot be specified for a directory. These rules do not provide the write-capable directory handle required by the documented Win32 flush contract.
- [x] Inspect NtFlushBuffersFileEx: its documentation describes a synchronous flush operation and reports STATUS_ACCESS_DENIED when the handle lacks write or append access; its FLUSH_FLAGS_FILE_DATA_SYNC_ONLY mode is explicitly invalid for directory handles. The published API page is a kernel-driver interface, not a documented ordinary user-mode directory-flush recipe.
- [x] Conclusion: the available public API contracts do not establish a supported, non-administrative user-mode sequence that durably flushes an arbitrary parent-directory unlink. An observed successful call with an undocumented access mask is insufficient evidence of a supported power-loss guarantee.
- [x] Preserve the current Windows behavior and its explicit best-effort directory-entry durability boundary. Do not add speculative FlushFileBuffers/Native API calls or fault-injection tests for an operation whose supported contract has not been established.
- [ ] Revisit only if Microsoft publishes a compatible user-mode directory-flush contract or a supported Windows primitive is identified and validated on native Windows/filesystem configurations.
- [ ] Run native Windows recovery-temp tests and crash/restart validation when a runner is available; current run #28614 remains queued without job steps or logs.
- Progress: source/API-contract investigation complete; no safe implementation change is justified. Windows handle-bound deletion remains identity-safe, while power-loss durability of the directory-entry removal remains explicitly best-effort.
