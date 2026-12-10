# Verified Unknown-to-Committed recovery — follow-up

Date: 2026-12-11

- Added registry record round-trip coverage for committed Host evidence and rejection of an evidence epoch that differs from the operation's recovery epoch.
- New evidence fields use `omitempty`, preserving the serialized shape of legacy records when no Host commit evidence is present. Evidence-bearing Committed records remain explicit and fail closed for readers that do not understand the added fields.
- Added a cancellation check after acquiring the Registry lock and immediately before the durable WAL append.
- Latest relevant commits: `b9609f7` (legacy JSON shape), `00e5302` (cancellation), `6060656` (record tests).
- Latest Actions run `48597257348` failed on both Linux and Windows jobs within approximately three seconds. The jobs endpoint exposes no steps/logs and the run has no uploaded artifacts. This is not enough evidence to attribute the failure to source, formatting, checkout, or runner provisioning. Validation remains unresolved.
