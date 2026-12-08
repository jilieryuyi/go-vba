# Host-boundary metadata for an unhandled three-level VBA error

## Scope

The unhandled Root → Middle → Leaf path already verifies that the Host transaction rolls back tentative ByRef writes. This regression closes the remaining observability gap: the error returned from the Host-backed invocation must remain convertible into the stable VBA-facing error representation.

## Coverage

- Leaf raises error 727 with Source `rollback.leaf` and Description `unhandled leaf failure`.
- Neither Middle nor Root has an active handler, so the original error propagates through both call frames.
- `MapExecutionError` must expose Number=727, Source=`rollback.leaf`, and Description=`unhandled leaf failure`.
- Host ByRef value is restored to its original value; Begin/Rollback/Close occur once; Commit does not occur.
- Statements after the unhandled error do not execute and no active handler state leaks.

## Validation

Test commit: `80c2eb815d2b8ec2373e88975c2ad9ddf86ffb3c`.

GitHub Actions run `47973351627` completed with failure in both Go 1.23 and Windows native Automation jobs. Both jobs returned empty step lists; downloading either job log returned BlobNotFound. This is not enough to attribute the failure to source code. No test pass is claimed.
