# AGENTS.md

Guidance for coding agents (OpenInspect, Claude Code, Codex, OpenCode) working in this
repository. Humans: read it too; it is the shortest accurate description of how we work.

## What this is

Acme Commerce, a fictional e-commerce backend: two Go microservices in one repository.

| Path | What it is |
|---|---|
| `api/*.yaml` | OpenAPI 3 specs. **The source of truth for every endpoint.** |
| `services/inventory` | Product catalog and stock reservations (port 8081) |
| `services/orders` | Accepts orders, reserves stock through inventory (port 8080) |
| `pkg/httpx` | Shared HTTP plumbing: logging, spec serving, request validation, timeouts |
| `test/e2e` | End-to-end tests against `docker compose` (build tag `e2e`) |

It is a Go workspace (`go.work`); each directory above with a `go.mod` is its own module.

## The gate

Run `make check` before every commit. No `make` on your machine? Run
`./scripts/check.sh`; it is the same gate. It regenerates code, runs golangci-lint and the unit
tests with the race detector. The pre-commit hook (`make hooks`) runs it too.

- Never commit with `--no-verify`.
- Never add `//nolint`. The linter config forbids it; fix the code instead.
- Never edit `.golangci.yml` to make a finding go away. If a rule is wrong, say so in the PR.
- If you touch more than one service, also run `make test-integration` (needs Docker).

## How to change the API

1. Edit the spec in `api/`.
2. Run `make generate`. Server interfaces, models and the inventory client are generated
   into `internal/api` and `internal/inventoryclient` with oapi-codegen.
3. Implement the new method in `internal/server`. The compiler tells you what is missing.
4. Never edit `*.gen.go` by hand. CI fails when generated code is stale.

Requests are validated against the spec before they reach a handler, so put validation
rules (required fields, minimums, enums) in the spec, not in handler code.

Every service serves its own spec at `/openapi.json` and `/swagger.json`.

## Conventions

- Use the libraries we already use: chi (routing), oapi-codegen (API), caarlos0/env
  (config), testify (tests), log/slog (logging). Ask before adding a dependency; the
  linter allowlists modules (depguard).
- Configuration comes from environment variables only, parsed into a `config` struct.
- No string building for URLs, JSON or SQL. Use the generated client, `encoding/json`
  and `net/url`.
- Wrap errors with context: `fmt.Errorf("reserve %s: %w", sku, err)`. Use sentinel errors
  and `errors.Is`, not string matching.
- Tests: table-driven, `t.Parallel()`, testify `require` for preconditions and `assert`
  for checks. Every bug fix comes with a test that fails before the fix.

## Pull requests

- One issue per pull request. Reference it: `Fixes #12`.
- Keep the diff small. No drive-by refactors.
- Describe what you changed, how you tested it, and anything you were unsure about.

## Run it

```bash
make up                                   # both services via docker compose
curl localhost:8081/products
curl -X POST localhost:8080/orders -H 'Content-Type: application/json' \
  -d '{"customer_id":"cus_42","items":[{"sku":"ACME-ANVIL","quantity":2}]}'
curl localhost:8080/openapi.json
```
