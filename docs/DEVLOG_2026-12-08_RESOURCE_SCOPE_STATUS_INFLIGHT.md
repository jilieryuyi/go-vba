# 2026-12-08 — In-flight Automation resource scope status regression

## Change

Added a deterministic regression for `AutomationResourceScope.Status()` while a cleanup callback is actively blocked. The test observes the scope after the callback signals entry and before it is released; it verifies close-requested/closing state, resource ownership and pending counts, and that cleanup is not reported complete prematurely.

After releasing the callback, the same test verifies the terminal snapshot: no active close, no owned or pending resources, no last close error, and cleanup complete.

This complements the existing status test, which covers initial ownership, a failed cleanup pass, retained retry obligation, and successful retry.

## Validation

The regression is committed to `main`. No Go toolchain execution was available in this session; compilation and test execution remain unverified. GitHub Actions runner allocation has repeatedly failed before job steps, so no passing result is claimed.
