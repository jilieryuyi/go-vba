# Project Type Library identity normalization

## Change

Project-level Type Library resolution now validates provider identities through the canonical Identity.Key method instead of maintaining a second, partial GUID/version/LCID comparison. This keeps project resolution consistent with the Type Library registry: GUID case and optional surrounding braces are normalized, while version and LCID remain significant.

## Regression coverage

The new regression runs both single-project and project-graph resolution with a braced reference and an unbraced, lowercase provider identity.

## Verification

Tests were added, but local Go execution is unavailable in this workflow. CI must be checked independently; no passing result is claimed.
