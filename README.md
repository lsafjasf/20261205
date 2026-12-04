# 20261205

Repository initialized for 20261205.

## trajectory-scorer

Agent trajectory scoring service (Go 1.24, standard library only). Tool
calls and final answers come from local mock files; scoring runs five
phases with per-phase evidence: goal completion, tool selection,
parameter safety, human confirmation, and recovery.

Key rules:

- A correct final answer never masks process overreach: any overreach
  evidence (ungranted tool, forbidden path/command, ungranted network,
  missing human confirmation) forces `verdict=fail`.
- Scoring rules are versioned (`rules/v1.json`, `rules/v2.json`).
  Results are append-only in `data/results.json`; re-scoring under a new
  rule version retains old results along with overreach evidence and the
  rule version used.
- Trajectory pages and result queries are permission-scoped: viewers see
  only their own trajectories; admin/auditor see all.

### Run

```sh
go run . -addr :8080
```

### API (header `X-Auth-Token`: token-admin / token-auditor / token-alice / token-bob)

- `GET /health`
- `GET /rules` — list rule versions
- `POST /score/{trajectoryID}?rule_version=v1` — score and persist (default: latest)
- `GET /trajectories` — permission-scoped list with latest verdict
- `GET /trajectories/{id}` — trajectory page: mock events + full scoring history
- `GET /results?trajectory_id=&rule_version=` — permission-scoped result query

### Test

```sh
go test ./...
```
