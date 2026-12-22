# 2026-12-22 — AIX/Solaris WAL lease ACL and durability audit

## Scope and current main checkpoint

- Branch: `main`.
- Source baseline: `aa482cf277e6a7d02b60c61cc3a18201641bd53b` (AIX/Solaris WAL lease cleanup regressions), following the BSD/AIX/Solaris no-replace syscall audit.
- This is a source-contract audit only. Per the current development instruction, CI/workflow results are intentionally ignored and are not used to gate or claim completion.

## Findings

- `verifyAIXSolarisWALWriterLeaseDirectory` checks that the directory is a directory, that its owner is the effective UID, and that group/world write mode bits are clear.
- The helper explicitly does not inspect extended ACL entries. Therefore the owner/mode check is not proof that an inherited or explicitly granted ACL cannot authorize another principal to mutate the directory. The trusted-directory assumption must remain explicit; do not describe the ACL boundary as fully verified.
- AIX directory-entry durability is intentionally reported as unsupported: `syncWALSnapshotDirectory` returns without attempting directory `Sync` on AIX, and `walSnapshotDirectorySyncSupported` reports false. This is a capability limitation, not a successful directory durability barrier.
- Solaris follows the Unix directory-sync path and attempts directory `Sync`; errors are propagated. This remains an attempted platform capability, not a claim about power-loss behavior on every filesystem or storage stack.
- The AIX/Solaris marker remover opens the marker relative to the pinned directory, validates regular-file identity and single-link status, then uses descriptor-relative `Unlinkat`. The available generated syscall surface reviewed for these targets exposes ordinary `Renameat`, not a verified atomic no-replace quarantine primitive. Do not substitute ordinary rename: it can overwrite an existing quarantine destination.
- The latest grouped tests cover rejection of an unsupported quarantine hook and hard-link aliases. They do not establish extended-ACL behavior, native AIX/Solaris execution, or power-loss durability.

## Incremental plan and progress

- [x] Reconcile AIX/Solaris directory owner/mode enforcement with its documented ACL limitation.
- [x] Reconcile the AIX no-directory-fsync capability report with the shared WAL lease/snapshot durability contract.
- [x] Reconcile Solaris directory-sync error propagation with the Unix implementation.
- [x] Confirm the current AIX/Solaris cleanup path fails closed when asked to use an unsupported atomic-quarantine hook; preserve the grouped tests in the existing Unix fallback WAL test file.
- [ ] Establish authoritative AIX and Solaris extended-ACL inspection/verification APIs and define whether the package can reliably reject ACL grants that weaken the trusted-directory boundary. Add tests only when the target API and semantics can be exercised deterministically.
- [ ] Establish native AIX/Solaris directory-sync semantics and filesystem guarantees; keep AIX's unsupported capability explicit unless a supported, verified primitive is identified.
- [ ] Close or formally bound the marker-entry check-to-`Unlinkat` race. Do not claim race-free removal without a native atomic no-replace primitive or an equivalent handle-bound delete contract.
- [ ] Add native AIX/Solaris execution to the validation strategy when an appropriate runner is available; cross-compilation alone is not native behavior evidence.

## Status

- ACL and durability source audit: complete for the current implementation surface.
- Implementation: no production change justified by this audit; no speculative syscall, unsafe fallback, or ACL claim was added.
- Tests: existing grouped AIX/Solaris regressions retained; no duplicate test or new test file added.
- Overall slice: **3/6 plan items completed (50%)**; remaining items require platform API/semantics evidence and a demonstrable safe implementation path.
