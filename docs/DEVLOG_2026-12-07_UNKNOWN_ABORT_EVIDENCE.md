# 2026-12-07 — Require evidence to abort an Unknown transaction

## Problem

The generic registry CAS API allowed `Unknown -> Aborted` without carrying any evidence. This contradicted the recovery contract: an Unknown outcome is not proof that publication did not happen. A caller could accidentally mark a committed operation as aborted if it lacked the commit-decision marker (for example, when reconciling a legacy or incomplete record).

## Changes

- Removed `Unknown -> Aborted` from generic `CompareAndTransition`.
- Added the optional `HostArgumentTransactionUnknownAbortResolver` capability. Its dedicated method requires both an evidence authority and a durable evidence reference.
- The in-memory implementation validates and persists the evidence fields atomically with the `Aborted` transition, rejects missing evidence, rejects non-Unknown states, and still refuses abort when `CommitDecisionRecorded` is true.
- Added regression coverage proving generic CAS cannot abort Unknown, failed attempts leave the record unchanged, missing evidence is rejected, and evidence-backed reconciliation retains the audit reference.

## Adapter contract

A durable implementation must persist `AbortEvidenceAuthority`, `AbortEvidenceReference`, and the state transition in one atomic storage transaction. Evidence must come from an authoritative Host transaction log or equivalent; a caller-generated string is not proof.

## Verification

Changes and tests were committed to `main`. No local Go test execution is claimed; Actions runner allocation and actual job steps must be checked independently.

## Follow-up invariant

The idempotent Begin response validator now also rejects an `Aborted` resolution unless both audit evidence fields are present. This closes the second entry point where a coordinator could otherwise return an unaudited terminal abort even though the registry CAS path requires evidence. Added tests for missing, partial, and complete evidence.
