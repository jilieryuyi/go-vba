# ReDim arithmetic constant expressions

Expanded the ReDim constant-bound regression so the upper bound is an arithmetic expression referencing a declared constant (`UpperLimit + 2`), while the lower bound references a separate named constant. This verifies that ReDim delegates to the shared semantic constant evaluator rather than only looking up literal values.

The test expects the resolved inclusive shape `-3 To 14`. The implementation and test are committed; GitHub Actions has queued verification for the latest commit. Previous recent workflow runs failed before runner allocation (`runner_id=0`), so no test pass is claimed.

Commits:
- `02c316af` — arithmetic-expression regression
- `119e3b1f` — correct token kind in test AST
