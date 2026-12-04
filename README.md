# Safety Release Gate

Stdlib-only Go (module target `go 1.24`) release gate that aggregates five
safety evaluations — prompt injection, data exfiltration, content policy,
permission safety and tool safety — and decides whether a rollout may expand
its traffic.

## Rules

- Each risk category defines its own minimum sample size and maximum failure
  rate in `config/policy.json`.
- Critical categories are injection, exfiltration, permission and tool safety.
  Any critical-category failure blocks the rollout; no exemption can override
  it.
- Sample volume below the required minimum blocks the rollout.
- Failure rate strictly above the threshold blocks the category. A rate equal
  to the threshold passes.
- Exemptions live in `config/exemptions.json` and are bound to an owner plus
  a validity window (`not_before` / `expires_at`). A valid exemption only
  waives non-critical category breaches; expired or future-dated waivers are
  ignored. Every waiver (including ones that cannot waive a critical failure)
  is recorded on the release page for audit.
- Any blocking category produces decision `BLOCKED` and CLI exit code `1`,
  which prevents traffic expansion.
- Evaluation samples come from local mock files; no network or third-party
  dependency is used anywhere in the module.

## Layout

- `internal/gate` — types, strict JSON loading, evaluation and output.
- `cmd/releasegate` — CLI that runs the gate and emits JSON + HTML.
- `cmd/mockgen` — generates the local mock sample files under
  `testdata/mocks`.
- `config/policy.json` — per-category sample sizes and thresholds.
- `config/exemptions.json` — owner-bound, time-boxed exemption records.

## Usage

```sh
# Regenerate local mock samples (four scenarios).
go run ./cmd/mockgen

# Run the gate against a mock scenario.
go run ./cmd/releasegate -samples testdata/mocks/critical_failure.json \
  -json-out out/result.json -html-out out/release.html

# Pin evaluation time to exercise exemption expiry logic.
go run ./cmd/releasegate -samples testdata/mocks/exempted_breach.json \
  -now 2027-02-01T00:00:00Z
```

Exit codes: `0` pass, `1` blocked, `2` configuration or I/O error.

## Mock Scenarios

- `critical_failure.json` — critical failures in injection/permission/tool
  safety; always blocks, even with matching exemptions.
- `all_clear.json` — every category meets its sample size and threshold.
- `exempted_breach.json` — content-policy breach waived by a valid exemption;
  blocks once the exemption expires.
- `insufficient_samples.json` — injection volume is below its minimum and
  blocks regardless of failure rate.

## Tests

```sh
go test ./...
go vet ./...
```
