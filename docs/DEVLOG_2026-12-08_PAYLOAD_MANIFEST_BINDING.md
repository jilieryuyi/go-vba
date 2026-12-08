# Staged payload and immutable manifest binding

Date: 2026-12-08

## Problem

The typed replay payload and immutable mutation manifest were previously published through separate APIs. Callers had to coordinate their order and ensure recovery never consumed an unverified pair. A process could stop after the payload was durable but before the manifest existed.

## API changes

- `StageHostArgumentTransactionPayloadWithManifest` validates the structured payload and request binding, derives the manifest from the exact ordered mutation list, persists the payload first, then publishes the manifest.
- `LoadHostArgumentTransactionPayloadWithManifest` loads and strictly decodes the payload, loads the manifest, and verifies the exact mutation list before returning recovery data.

The payload-first order is intentional. A crash between the two writes leaves a payload-only state; retrying the same stage call is idempotent and finishes the manifest. The existing immutable staging store rejects different bytes for the same operation. A manifest is never published before its replay payload.

This is a recoverable two-store protocol, not a cross-store atomic transaction. The API makes the safe order explicit and makes recovery validate the pair before any Host mutation can be applied.

## Tests added

- Round-trip through reopened payload and manifest stores.
- Identical restaging is idempotent.
- Simulated crash after payload publication is repaired by retry.
- A manifest describing a different mutation set is rejected before recovery receives the payload.

Commits: `7209ec6f1825626d16bed23f965cb998c5db6506` and `574aaae9c2ef7726cc9b5a3b5e8ad147350cf0d4`.

## Validation

Changes were committed via GitHub's file API. No Go compiler or test runner was executed. Formatting, compilation, focused tests, full tests, race detector, and Windows validation remain outstanding.

## Next

Inject failures at each publication boundary and add subprocess restart tests. Then implement a concrete Office adapter that produces this typed payload and consumes the verified payload/manifest pair without re-executing VBA.
