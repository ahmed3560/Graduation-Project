# Phase 1, tasks 1.8 to 1.10: work report

Date: 2026-12-04
Branch: `dev`, 4 local commits (not pushed yet)

## Summary

Tasks 1.8 (OpenAPI skeleton), 1.9 (CORS and dev proxy) and 1.10 (frontend unblockers) are done, one commit each. Before them, a separate commit holds the uncommitted 1.5–1.7 work and the 1.6 leftovers. `go vet ./...`, `go test ./...` and `npm run build` passed before every commit. CI has not run on these commits yet because they are not pushed.

| Commit    | Task      | Content                                                                 |
| --------- | --------- | ----------------------------------------------------------------------- |
| `ea786c9` | 1.5–1.7   | `internal/db`, `internal/httpx`, `/readyz`, CI, plus the 1.6 leftovers   |
| `ae30406` | 1.8       | OpenAPI skeleton, error code table, spec lint in CI                     |
| `95721c8` | 1.9       | CORS config and middleware, Vite dev proxy                              |
| `5fa034f` | 1.10      | Prism mock, generated TypeScript types, stale-types check in CI         |

## Before the tasks

### Fixing `cmd/api` so it compiles

`health.go` and `health_test.go` were written against a `main.go` that did not exist yet:

- `healthz` was defined in both `main.go` and `health.go`. The old copy in `main.go` was removed.
- The tests call `newRouter(...)`, which did not exist. The router setup moved out of `run()` into `newRouter`, so the tests check the same router the server uses.
- Nothing served `/readyz`. `run()` now opens the pool with `db.New` and passes it to the router.

One consequence: the API now refuses to start if the database is unreachable, because `db.New` pings before returning.

### 1.6 leftovers (in `ea786c9`)

- **Error body:** errors can carry an optional `fields` map (field name → code) for 422 validation errors. New helper: `httpx.WriteFieldErrors`.
- **List envelope:** `httpx.List[T]` and `httpx.NewList(items, cursor)` give `{"items": [...], "next_cursor": "..." | null}`. Nil items are sent as `[]`, and an empty cursor is sent as `null`.
- **Error codes:** `httpx.CodeNotFound` and `httpx.CodeMethodNotAllowed` replace the inline strings in `main.go`.
- **Default logger:** `main()` calls `slog.SetDefault(logger)`.
- Tests were added for `WriteFieldErrors` and `NewList`.

## Task 1.8: OpenAPI skeleton (`ae30406`)

**`backend/api/openapi.yaml`** (OpenAPI 3.1):

- `info`, MIT license, and `servers: [{url: /api}]`.
- `bearerAuth` (HTTP bearer, JWT) applies globally. `/healthz` and `/readyz` opt out with `security: []`.
- Shared schemas:
  - `Error`: matches the real response, `{"error": {code, message, fields?}}`.
  - `ListEnvelope`: `items` array plus `next_cursor` (string or null).
  - `Status`: `{"status": "ok"}`.
- Shared parameters:
  - `Idempotency-Key` (header, uuid)
  - `X-Org-Id` (header, uuid)
  - `cursor` (query)
  - `limit` (query, default 25, 1–100)
- Shared header: `X-Request-ID`.
- Paths:
  - `/healthz` → 200.
  - `/readyz` → 200, or 503 with `Error` (`db_unavailable`).
  - Both override `servers` to `/`, so they sit at the root, outside `/api`.

**`backend/api/error-codes.md`**: a table of every code in use today:

| Code                 | Status |
| -------------------- | ------ |
| `invalid_json`       | 400    |
| `not_found`          | 404    |
| `method_not_allowed` | 405    |
| `body_too_large`     | 413    |
| `internal_error`     | 500    |
| `db_unavailable`     | 503    |

**Lint:**

- A new CI job, `api-spec`, runs `npx @redocly/cli@2.87.0 lint backend/api/openapi.yaml`.
- The same check runs locally with `make api-lint`.
- The result is valid with 7 warnings, which are expected for a skeleton:
  - 5 × `no-unused-components`: the shared parameters and the list envelope are not used yet.
  - 2 × `operation-4xx-response`: the probes have no 4xx responses.
- I kept the recommended ruleset so the 4xx rule still applies to future endpoints.

## Task 1.9: CORS and dev proxy (`95721c8`)

### Config

`CORS_ALLOWED_ORIGINS` goes into `cfg.CORS.AllowedOrigins`. It is a comma-separated list with default `http://localhost:5173`.

- Every entry must be `*` or `scheme://host[:port]`:
  - The scheme must be http or https.
  - Nothing may follow the host or port: no path (not even a trailing `/`), query, fragment or user info.
  - The port must be 1–65535.
  - Entries are trimmed and lowercased.
- `*` is refused when `APP_ENV=production`.
- `Config.String()` now includes the origins.
- The variable is documented in `backend/.env.example`.
- Tests cover:
  - the default value
  - list parsing with trimming and lowercasing
  - IPv6 origins
  - 10 kinds of invalid entry
  - `*` allowed outside production and refused in production

### Middleware: `httpx.CORS(origins)`

- Allowed methods: GET, POST, PUT, PATCH, DELETE, OPTIONS.
- Allowed headers: `Authorization`, `Content-Type`, `Idempotency-Key`, `X-Org-Id`.
- Exposed headers: `X-Request-ID`, `Retry-After`.
- `Vary: Origin` is always sent. Preflights also vary on `Access-Control-Request-Method` and `Access-Control-Request-Headers`.
- A preflight (OPTIONS with `Access-Control-Request-Method`) is answered with 204 before routing, so chi never sends a 405 for it.
- An allowed origin is echoed in `Access-Control-Allow-Origin`. With `*`, the request's own origin is echoed.
- A disallowed origin gets no CORS headers. The request is still served, and the browser does the blocking.
- It is mounted right after `RequestID` in `newRouter`. `newRouter` now takes the origins as a third argument.

**Not in the handoff, my choices:**

- `Access-Control-Max-Age: 600`.
- A preflight from a disallowed origin gets a 204 with no CORS headers, instead of the router's 405.
- A plain `OPTIONS` request without `Access-Control-Request-Method` still goes to the router.

**Tests** (`internal/httpx/cors_test.go`, plus one router-level test in `cmd/api`):

- A preflight from the allowed origin returns 204 with the full set of headers and does not reach the handler.
- A preflight from another origin gets no `Access-Control-Allow-*` headers.
- A simple GET echoes the origin and exposes `X-Request-ID`.
- A GET from another origin is served, without CORS headers.
- The wildcard echoes any origin.
- A plain OPTIONS passes through to the router.
- Through the real router, `OPTIONS /healthz` preflight returns 204, not 405.

### Frontend

- **`web/vite.config.ts`**: proxies `/api` to `VITE_PROXY_TARGET` (default `http://localhost:8080`) and strips the `/api` prefix.
- **`web/.env.example`**: adds `VITE_API_BASE_URL=/api` and `VITE_PROXY_TARGET=http://localhost:8080`.
- **`web/src/vite-env.d.ts`**: adds a type for `VITE_API_BASE_URL`.

## Task 1.10: Frontend unblockers (`5fa034f`)

**Mock server:**

| Command           | Where                          |
| ----------------- | ------------------------------ |
| `npm run mock`    | in `web/`, works without make  |
| `make mock`       | in `backend/`                  |

Both run `@stoplight/prism-cli@5.16.0` on port 4010. To develop against the mock, set `VITE_PROXY_TARGET=http://localhost:4010`.

**Generated types:**

- `openapi-typescript@7.13.0` is a pinned web devDependency.
- `npm run api:types` (or `make api-types`) writes `web/src/api/generated/schema.d.ts`.
- The generated file is committed.

**CI:** the web job regenerates the types and fails if `web/src/api/generated` changed or has untracked files. Regenerating locally after the commit produced no diff.

**Proof:** with Prism and the Vite dev server running (`VITE_PROXY_TARGET=http://localhost:4010`), a browser `fetch` returned:

```
/api/healthz → 200 application/json {"status":"ok"}
/api/readyz  → 200 application/json {"status":"ok"}
```

## Differences from the handoff

- **Missing documents:** `docs/backend-planv2.md` and `data-model.md` do not exist in the repo. The work followed the handoff text alone, and the note at the top of `data-model.md` was skipped.
- **Earlier work:** tasks 1.5–1.7 were not committed, although the handoff calls them done. They went into their own commit (`ea786c9`) so they would not mix with the 1.8 commit.
- **`Error` schema:** it wraps the fields in `error` to match the real response, not with code and message at the top level.

## Open items

- **Push:** nothing is pushed, so CI (spec lint, stale types, `go test -race` against Postgres) has not run on these commits.
- **Race detector:** `go test -race` cannot run locally because there is no C compiler. Installing gcc and setting `CGO_ENABLED=1` would enable it. CI already runs it.
- **Database test:** `TestReadyz_RealDatabase` was skipped locally because `TEST_DATABASE_URL` is not set. CI sets it.
- **`npm audit`:** it reports esbuild under Vite 5 (moderate) and react-router 6 (high). Both predate this work.
- **`.claude/launch.json`:** created to start the mock and Vite for the proof, and not committed. Keep it or delete it.
- **Line endings:** the repo uses `core.autocrlf=true`. A Go file checked out with CRLF line endings shows up in `gofmt -l` even when its formatting is fine.
