# Backend Build Plan (v2)

Companion to `data-model.md`. The data model says what the database looks like and which rules it enforces. This plan says what to build, in what order, how to prove each piece works, what the frontend needs from each phase, and where the bugs will hide.

**What changed from v1.** The repo has moved on since v1 (re-read from the `dev` branch), and v1 had gaps. Everything new or changed is marked **[v2]** so you can find it. The main changes:

1. `backend/api/openapi.yaml` is now a real task (Phase 1, task 1.8), with generated frontend types, a mock server, and a CI check.
2. A new section, **"What the frontend needs from the backend"**, lists every page, the endpoints behind it, and the gaps between the web app and the plan.
3. Gaps added to the phases: delivery address on orders, order numbers, a one-supplier cart rule, email delivery (invitations and password reset), password reset and email verification, switching between organizations, product images and categories, supplier and rep dashboards, in-app notifications, and refunds.
4. CORS, the API path scheme, and token storage are decided in Phase 1 instead of Phase 8, because the web app cannot talk to the API without them.
5. Migration file names now follow the repo's `golang-migrate` style (`000002_identity`, not `0001_identity`), because `000001_extensions` already exists.
6. `data-model.md` is not in the repo, and `docs/architecture.md` is empty. Both must be committed.

## 0. Where the repo stands [v2]

Read from the `dev` branch (the work is not on `main` yet).

**Done (good quality):**
- `internal/config`: environment-variable settings, all problems reported at once, secrets redacted, tests. `config.LoadDB()` now exists for programs that only need `DATABASE_URL`.
- `cmd/api/main.go`: chi router, panic recovery, `/healthz`, server timeouts, graceful shutdown.
- `cmd/migrate` (with `up`, `down N`, `version`) and `internal/migrator` with tests; `migrations/000001_extensions` (citext) with embedding and a test.
- `cmd/worker/main.go` starts and stops cleanly.
- `Dockerfile` (two-stage, non-root, Go version now matches `go.mod`), `Makefile` with migrate targets, `.golangci.yml`.
- `docker-compose.yml` (postgres with healthcheck, migrate, api, worker) and `backend/.env.example`.
- Web: sign-in, sign-up, cart, and checkout pages (React + TypeScript), all demo-only with no server calls.

**Still open:**
1. `backend/api/openapi.yaml` exists but is **empty**. Same for `.github/workflows/ci.yml` and `deploy.yml`, `deploy/` (compose, nginx, backup script, README), and `docs/architecture.md`.
2. No `internal/db` package, so no connection pool and no `/readyz` (task 1.4). No request ID, access log, body limit, or JSON helpers (1.5, 1.6). The scaffold folders `internal/handler`, `internal/domain`, `internal/middleware`, `internal/cache`, `internal/queue` are empty and are replaced by the layout in section 1.
3. `config.Load()` is still the only entry point for the API; v1 suggested renaming it to `LoadAPI()` for symmetry with `LoadDB()` (optional).
4. `data-model.md` is not in the repo.
5. No real schema yet beyond the extension.

**Web findings that affect the backend:**
- The checkout page collects a **card number, name, expiry, and CVV in our own form**. With Paymob, card details must be typed on Paymob's page, never in ours or sent to our server. That form is replaced by a redirect in Phase 6.
- Checkout offers `cash` and `card` only. The model has three methods: `cash_on_delivery`, `invoice`, `online`.
- Checkout collects a **delivery contact and address** (name, phone, email, city, area, street address, notes). The v1 model has nowhere to store them. See Phase 5.
- Checkout shows an order number like `WSL-123456`. The model has none. See Phase 5.
- Sign-up asks for first name, last name, email, and password (minimum 6 characters) plus a terms checkbox. It has no account type (shop or supplier), no organization details, and no phone. The sign-up and sign-in pages both check `password.length >= 6`; the backend requires 10, and sign-in should not check length at all.
- Sign-up has **Google and Facebook buttons**. Nothing in the plan supports them. Decision needed (see "Decisions needed").
- The cart is a client-side store in `localStorage` holding sample items (delivery, boxes, insurance) that are not products. It is replaced when Phase 4 exists.
- `web/package.json` has only React and the router. No data-fetching library, no OpenAPI type generator, and `src/api/client.ts` and `queryClient.ts` are empty.
- Prices use `number` and `toLocaleString`. The API sends money as strings, so the web needs a decimal-safe helper. Currency is `EGP`.
- The web has empty feature folders for `catalog`, `orders`, `dashboard`, `admin`, `search`, and `notifications`. Those are the screens the backend must feed.

## 1. Conventions for every phase

- **Branches.** One pull request per task into `dev`, CI green before merge. `dev` goes to `main` when a phase is done.
- **Loop.** Short design note, failing test, code, passing test, commit. A task is not done without its test.
- **Layout.** Group code by feature, not by layer: `internal/auth`, `internal/catalog`, `internal/orders`, `internal/payments`, `internal/rfq`, **`internal/notify`** **[v2]**. Each has `handler.go` (HTTP only), `service.go` (business rules), `repo.go` (SQL only), and tests. Shared pieces go in `internal/config`, `internal/httpx` (JSON and error helpers, middleware), `internal/db`, and **`internal/outbox`** (the claim-and-process loop used by the worker for payments, email, and notifications) **[v2]**. Delete the empty scaffold folders.
- **Errors.** Every error response is `{"error": {"code": "insufficient_stock", "message": "...", "fields": {"email": "invalid_email"}}}`. The code is stable and the frontend switches on it. The message is for humans. `fields` is optional and maps field names to codes for form validation errors (422). **[v2]** Keep the list of codes in `backend/api/error-codes.md` so the frontend can translate them (the web has an `i18n` folder, and Arabic is likely).
- **IDs and money.** UUIDv7 generated in Go. Money is `shopspring/decimal` in Go and `numeric(12,2)` in Postgres, and is sent over JSON as strings (`"123.45"`). Currency is `EGP` for v1 and is returned in the API as a field, never hard-coded in the frontend. **[v2]**
- **Times.** All timestamps are UTC, RFC 3339 (`2026-12-04T10:30:00Z`). The frontend formats them for Cairo time. **[v2]**
- **Lists.** Every list endpoint uses the same envelope `{"items": [...], "next_cursor": "..." | null}` with keyset pagination and `limit` (default 25, max 100). **[v2]**
- **Tests.** Integration tests run against a real Postgres (a `TEST_DATABASE_URL`, with each test in its own transaction or schema), not mocks. Mocks would hide exactly the bugs that matter: constraints, locks, and RLS.
- **Contract first.** **[v2]** Before implementing the endpoints of a phase, add them to `backend/api/openapi.yaml` and get the frontend teammate's review in the pull request. The frontend builds against that file: types are generated from it, and a mock server serves it until the real endpoint exists (see task 1.8). CI lints the file and, from Phase 3, checks that every route in the router is in the file.
- **Not-found, not forbidden.** If a user asks for an object in another organization, return 404, so we do not reveal that it exists.
- **Paths.** **[v2]** The API serves everything under `/v1/...` (plus `/healthz`, `/readyz`, and `/webhooks/...`). The browser calls it at `/api/v1/...`: the Vite dev server and nginx both proxy `/api/` to the backend and strip the prefix. Same origin means no CORS in production and no cookie problems.
- **Headers the frontend relies on.** **[v2]** Request: `Authorization: Bearer <access>`, `Idempotency-Key` (a UUID the web generates once per checkout attempt and keeps across retries and page refreshes), `X-Org-Id` (which organization the user is acting as). Response: `X-Request-ID` (shown in error screens so support can find the log line), `Retry-After` on 429.
- **Acting organization.** **[v2]** A user can belong to several organizations, so `/v1/supplier/...` is ambiguous without help. The web sends `X-Org-Id`, and the middleware checks it against `memberships` on every request (404 if the user is not a member). Endpoints that take an organization in the path ignore the header.

## 2. What the frontend needs from the backend [v2]

### 2.1 Page by page

| Web area | Needs from the backend | Phase | Gap in v1 plan |
|---|---|---|---|
| Sign-up | `POST /v1/auth/register`; account type and organization details; email verification; terms acceptance | 3 | Account type, org fields, phone, terms, and verification were missing |
| Sign-in | `POST /v1/auth/login`, refresh, logout, `GET /v1/me` | 3 | Token storage was undecided |
| Forgot / reset password | request and confirm endpoints | 3 | Missing entirely |
| Pending approval screen | `/v1/me` returns each membership with its organization `status`; the web shows "waiting for approval" | 3 | Not described |
| Org switcher | `GET /v1/me` lists memberships; `X-Org-Id` header | 3 | Missing |
| Team page (supplier or shop owner) | list members and invitations, remove a member, revoke an invitation | 3 | Only "invite" existed |
| Rep: my shops | `GET /v1/rep/shops`; create a shop; invite its owner | 3 | List endpoint missing |
| Catalog / search (navbar search) | `GET /v1/products?q=&supplier_id=&category_id=`, `GET /v1/products/{id}`, `GET /v1/suppliers` | 4 | Suppliers list, categories, images, and description missing |
| Cart | stays in the browser; one supplier per cart; `POST /v1/orders/preview` re-checks prices, stock, minimum order, and payment methods | 4 to 5 | Preview endpoint and one-supplier rule missing |
| Checkout | delivery contact and address, payment choice from the supplier's accepted methods, `POST /v1/orders` | 5 | Delivery address, order number, and the list of accepted methods were missing |
| Online payment | redirect to Paymob, return page, poll `GET /v1/orders/{id}` until paid | 6B | Return page and polling not described |
| Orders (shop) | `GET /v1/orders`, detail with history, cancel | 5 | Role-based filters not described |
| Orders (supplier / rep) | incoming order queue, transitions, record payments | 5 to 6 | Queue filters and counts missing |
| Dashboard | `GET /v1/supplier/dashboard` (orders by status, today's total, low stock, overdue invoices); similar small one for shops | 5 to 6 | Missing |
| Credit (supplier) | credit accounts and overdue invoices | 6A | Covered |
| RFQ | create, list, quote, accept, decline | 7 | Covered, needs notifications |
| Notifications | `GET /v1/notifications`, `POST .../read`, unread count | 7B | Missing (the web has a `notifications` folder) |
| Admin | pending organizations, approve, suspend | 3 | Covered; add a search box and organization detail |

### 2.2 Shared things the frontend needs on day one

1. **`openapi.yaml` with a mock server.** The frontend teammate can build every screen against `prism mock backend/api/openapi.yaml` before any handler exists. This is the single most useful thing the backend can give them.
2. **Generated types and client.** `openapi-typescript` (or `orval`) writes into `web/src/api/generated/`, which already exists. A `make api-types` or `npm run api:types` script keeps it current. CI fails if the generated files are out of date.
3. **A working dev stack.** `docker compose up` gives an API on `localhost:8080`, and the Vite dev server proxies `/api` to it. Add `proxy` to `vite.config.ts` and `VITE_API_BASE_URL=/api` to `web/.env.example`.
4. **Seed data.** A `make seed` (dev only) that creates a supplier, a shop, a rep, an admin, and 30 products with images. Frontend work is slow without it.
5. **A stable error format and code list** (section 1), so forms can show field errors and the app can switch on codes.
6. **Packages the web needs** (frontend teammate adds): a data-fetching library (TanStack Query, since `queryClient.ts` is already planned), a form and validation library, a decimal helper for money strings, MSW or Prism for mocks, Playwright for the `tests/e2e` folder.

### 2.3 What the backend needs from the frontend

- Replace the checkout card form with the Paymob redirect (Phase 6B). No card field may remain.
- Sign-up collects: first name, last name, email, phone, password (at least 10), account type (shop or supplier), organization name and details, terms accepted. Sign-in checks only that fields are not empty.
- Generate and persist the `Idempotency-Key` per checkout attempt.
- Treat money as strings. Never add or multiply prices with JavaScript numbers.
- Never decide permissions in the browser. Hide buttons for convenience, but expect 403 and 404 from the API.

### 2.4 Decisions needed (recommendation first) [v2]

| Question | Recommendation |
|---|---|
| Where does the refresh token live? | `httpOnly`, `Secure`, `SameSite=Strict` cookie scoped to `/api/v1/auth`. The access token stays in memory only (never `localStorage`). Works because the API is same-origin through the proxy. |
| One supplier per cart, or several? | One supplier per cart in v1. A cart with several suppliers needs several orders and several payment sessions, and a partial failure has no good answer. The cart page tells the user to finish or clear the current cart first. |
| Google and Facebook sign-in? | Remove the buttons for v1, or keep them disabled with "coming soon". Social login adds an OAuth flow, account linking, and a second way to take over accounts. Revisit after Phase 8 if there is time. |
| Name fields: `full_name` or first and last? | Store `first_name` and `last_name` (the web already has both). Display name is derived. |
| Delivery fee and shipping? | Out of scope in v1: the order total is the items total. Delivery arrangements are between supplier and shop. Say so in the docs. |
| Refunds for paid online orders that are cancelled? | v1: record a `refund_pending` flag and refund by hand in the Paymob dashboard. Automated refunds are a later task. |
| Product images? | v1: an `image_url` field plus a small upload endpoint that stores files on disk or object storage with a size and type limit. Do not skip it: a catalog without pictures looks broken. |
| Email provider? | SMTP behind an `Emailer` interface. Mailpit in the dev compose, a real provider (any SMTP service) in production. |
| Do orders need supplier confirmation before the shop can pay online? | Keep the v1 flow: `online` payment starts at `placed`, and the supplier confirms after payment succeeds. |

## Phase 1: Foundation (small) [v2: status and new tasks]

**Goal:** a skeleton that builds, runs in Docker, connects to Postgres, has CI, and gives the frontend a contract and a mock server.

| # | Task | Files | Proof | Status |
|---|---|---|---|---|
| 1.1 | Give `cmd/worker` and `cmd/migrate` a `main` that starts, logs, and exits cleanly on SIGTERM. Make the Docker base image match `go.mod`. | `cmd/worker/main.go`, `cmd/migrate/main.go`, `Dockerfile` | `make build` and `docker build` succeed | Done |
| 1.2 | Real `docker-compose.yml`: `postgres:16` with a healthcheck, `api` waiting for it. Add `.env.example` listing every key `config.go` reads. | `docker-compose.yml`, `.env.example` | `docker compose up` shows api healthy | Done |
| 1.3 | Split config loading so migrate and worker do not need `JWT_SECRET`. | `internal/config` | tests: migrate config loads without `JWT_SECRET` | Done (`LoadDB`) |
| 1.4 | Database pool: `db.New(ctx, cfg.DB) (*pgxpool.Pool, error)` using the pool settings already in config. Add `GET /readyz`, which pings the database with a 2 second timeout. | `internal/db`, `cmd/api/main.go` | test: `/readyz` returns 503 when the database is unreachable, 200 when up; `/healthz` stays 200 either way | Open |
| 1.5 | Middleware: request ID (also returned as `X-Request-ID`), access log (method, path, status, duration, request ID, user ID later), request body limit of 1 MB, a panic handler that logs the stack through `slog`. | `internal/httpx` | test: panic returns 500 JSON and logs; oversized body returns 413 | Open |
| 1.6 | JSON helpers: `WriteJSON`, `WriteError(w, status, code, msg)`, and `DecodeJSON` that rejects unknown fields and trailing data. Also the list envelope and the `fields` map for validation errors. | `internal/httpx` | table test of each case | Open |
| 1.7 | CI: `go vet`, `go test` with a Postgres service container, build both binaries, a separate job for `npm ci && npm run build` in `web/`, and the OpenAPI lint from 1.8. | `.github/workflows/ci.yml` | a pull request shows green checks | Open (file is empty) |
| **1.8** | **OpenAPI skeleton [v2]:** `info`, servers (`/api`), bearer security scheme, the shared error schema, the list envelope, shared parameters (`Idempotency-Key`, `X-Org-Id`, `cursor`, `limit`), and `/healthz` and `/readyz`. Add `backend/api/error-codes.md`. Lint with `redocly lint` (or `swagger-cli validate`). | `backend/api/openapi.yaml`, `backend/api/error-codes.md` | the linter passes locally and in CI | Open (file is empty) |
| **1.9** | **CORS and proxy [v2]:** CORS middleware reading allowed origins from config (`CORS_ALLOWED_ORIGINS`, default `http://localhost:5173`), allowing `Authorization`, `Content-Type`, `Idempotency-Key`, `X-Org-Id`, and exposing `X-Request-ID` and `Retry-After`. Vite dev proxy `/api` to `localhost:8080`. | `internal/httpx`, `.env.example`, `web/vite.config.ts` | test: preflight from the allowed origin succeeds, from another origin does not | Open |
| **1.10** | **Frontend unblockers [v2]:** a `make mock` target (Prism) that serves `openapi.yaml`; a `make api-types` target that regenerates `web/src/api/generated/`; CI fails if generated files are stale. Commit `data-model.md` to `docs/`. | `Makefile`, `web/package.json`, `docs/data-model.md` | the web app can call a mocked `/healthz` through the proxy | Open |

**Done when:** a fresh clone plus `cp backend/.env.example backend/.env && make up` gives a healthy API, CI is green, and the frontend teammate can run the web app against the mock server.

## Phase 2: Migrations (small) [v2: file names and status]

**Goal:** the schema lives in versioned files that any environment can apply and undo.

Tool: `golang-migrate`, with the SQL embedded in the binary. `cmd/migrate` supports `up`, `down N`, and `version`. **Already built**, along with `000001_extensions` (citext). Migrations run as a deploy step, never automatically when the API starts. **[v2]** In `docker-compose.yml` the `migrate` service runs them for local development only.

Files in `backend/migrations/`, each an `up` and `down` pair named `NNNNNN_name.up.sql` and `NNNNNN_name.down.sql` (the repo's existing style), created when the phase that needs them starts:

| Migration | Contents | Needed by |
|---|---|---|
| `000001_extensions` | `citext` | Done |
| `000002_identity` | enums for user, org, membership, **and `payment_method`** (supplier settings uses it), tables `users` (**with `first_name`, `last_name`, `phone`, `email_verified_at`, `terms_accepted_at`, `terms_version`** [v2]), `organizations` (**with contact phone and address fields** [v2]), `memberships`, `rep_assignments`, `supplier_settings` | Phase 3 |
| `000003_auth` | `refresh_tokens`, `invitations`, **`email_tokens` (email verification and password reset: hashed, single use, expiring)** [v2] | Phase 3 |
| `000004_catalog` | `products` (**with `description`, `unit`, `pack_size`, `image_url`, `category_id`** [v2]), **`categories`** [v2] | Phase 4 |
| `000005_orders` | `orders` (**with `order_number`, delivery contact and address columns, `placed_by`** [v2]), `order_items`, `order_transitions` with seed rows, `order_status_history`, `idempotency_keys`, `outbox`, view `order_totals` | Phase 5 |
| `000006_payments` | `payments`, `payment_webhook_events`, `shop_credit_accounts`, views `order_payment_summary` and `credit_exposure`, **`refund_pending` flag on payments** [v2] | Phase 6 |
| `000007_rfq` | `rfqs`, `rfq_items`, `quotes`, `quote_items`, view `quote_totals`, then `ALTER TABLE orders ADD quote_id` with its unique constraint and composite foreign key | Phase 7 |
| `000008_notifications` | **`notifications`** (user, type, payload, read_at) [v2] | Phase 7B |
| `000009_audit` | **`audit_log`** [v2] | Phase 8 |

Two changes from the single-file schema: `orders` is created before the RFQ tables, so `quote_id` is added to it later by `000007`. And the `payment_method` enum moves up into `000002`. **[v2]** The `outbox` table is created in `000005` but the claim loop (`internal/outbox`) is built in Phase 3, because invitation and password-reset emails need it first. If that is awkward, move `outbox` into `000003_auth`.

**Tests:** a script that runs up, down to zero, up again on an empty database. Port the 15 constraint checks I already ran by hand into Go integration tests, so every rule in the invariants table has a test that fails if someone drops the constraint.

**Done when:** `make migrate-test` passes, and CI runs it. **[v2]** Status: the tool and tests are done; the real tables are created as each phase starts. Add a dev-only `make seed` target once `000004` exists.
## Phase 3: Identity and access (large) [v2: extended]

**Goal:** people can sign up, log in, belong to organizations, and the database itself refuses cross-organization reads.

**Endpoints**

| Endpoint | Who | What |
|---|---|---|
| `POST /v1/auth/register` | anyone | creates a user (email, password, first name, last name, phone, `terms_accepted`) and sends a verification email **[v2]** |
| `POST /v1/auth/login` | anyone | returns an access token in the body and sets the refresh token as an `httpOnly` cookie **[v2]** |
| `POST /v1/auth/refresh`, `POST /v1/auth/logout` | logged in | rotate or revoke refresh token |
| `GET /v1/me` | logged in | the user and their memberships |
| `POST /v1/orgs` | logged in | creates a supplier or shop organization (status `pending`) with its contact details; the creator becomes `owner`. **[v2]** The web can send this in the same flow right after register. |
| `POST /v1/rep/shops` | rep | creates a shop (`pending`), assigns the rep to it, and invites the shop owner |
| `POST /v1/orgs/{id}/invitations`, `POST /v1/invitations/accept` | org owner, invitee | invite staff, reps, or a shop owner by email |
| `POST /v1/orgs/{id}/rep-assignments`, `DELETE ...` | supplier owner/staff | assign or unassign reps to shops |
| `GET /v1/admin/orgs?status=pending`, `POST /v1/admin/orgs/{id}/approve`, `.../suspend` | platform admin | approve or suspend organizations |

**Added endpoints [v2]**

| Endpoint | Who | What |
|---|---|---|
| `POST /v1/auth/verify-email`, `POST /v1/auth/resend-verification` | anyone with the token / logged in | confirm the email address |
| `POST /v1/auth/forgot-password`, `POST /v1/auth/reset-password` | anyone | always returns 202 for forgot (so it does not reveal which emails exist); reset takes the emailed token and a new password, then revokes all refresh tokens |
| `POST /v1/me/change-password` | logged in | needs the current password; revokes other sessions |
| `PATCH /v1/me` | logged in | name and phone |
| `GET /v1/orgs/{id}`, `PATCH /v1/orgs/{id}` | members; owner can edit | organization details |
| `GET /v1/orgs/{id}/members`, `DELETE /v1/orgs/{id}/members/{user_id}`, `GET /v1/orgs/{id}/invitations`, `DELETE /v1/orgs/{id}/invitations/{id}` | org owner | team management (the last owner cannot be removed) |
| `GET /v1/rep/shops` | rep | the shops the rep is assigned to |
| `GET /v1/admin/orgs/{id}` | platform admin | organization detail for the approval screen |

**Rules added [v2]**
- Registering creates an unverified user. Unverified users can log in and finish onboarding but cannot place orders or send invitations until the email is verified.
- `GET /v1/me` returns the user and each membership with its role and its organization's name, type, and `status`, so the web can show the org switcher and the "waiting for approval" screen without extra calls.
- Verification and reset tokens: 32 random bytes, stored as SHA-256 hashes, single use, expiring (verification 24 hours, reset 1 hour). They are sent as links to the web app (`/verify-email?token=...`), so the web needs those two routes.
- **Email delivery:** an `Emailer` interface in `internal/notify` with an SMTP implementation. Emails are written to the `outbox` (`email.send`) in the same transaction as the change that causes them, and the worker sends them with retries. Add Mailpit to `docker-compose.yml` so developers can read every email locally. Config adds `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `MAIL_FROM`, and `APP_BASE_URL` (used in links).
- **Outbox loop:** build `internal/outbox` here (claim rows with `FOR UPDATE SKIP LOCKED`, handler per type, retry with backoff, mark done or dead). Phases 5, 6, and 7B reuse it.
- Do not log tokens, passwords, or full emails at info level. Log the user ID.

**Extra tests [v2]:** an expired or reused reset token fails; reset revokes every refresh token; forgot-password returns the same response for known and unknown emails; an unverified user cannot place an order; the last owner cannot be removed; `X-Org-Id` for an organization the user does not belong to returns 404; the cookie is `httpOnly`, `Secure` (outside development), and scoped to `/api/v1/auth`.

**New tables** (`000003_auth`):
- `refresh_tokens(id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by, created_at)`.
- `invitations(id, org_id, email, role, token_hash, invited_by, expires_at, accepted_at, created_at)`, with a rule that a rep invitation only works for a supplier.

**Security decisions**
- Passwords hashed with **argon2id** (`golang.org/x/crypto/argon2`). Minimum 10 characters, enforced on the server whatever the form says (the web currently says 6 and must be updated). Compare in constant time. Wrong email and wrong password return the same error.
- Access token: JWT signed with `JWT_SECRET`, 15 minutes, containing only user ID, issued-at, expiry, and ID. Kept in memory by the web, never in `localStorage`. **No roles in the token.** Roles are read from `memberships` on each request, so removing someone takes effect immediately. Reject tokens with `alg: none`, wrong algorithm, or bad signature.
- Refresh token: 32 random bytes, stored only as a SHA-256 hash, delivered as an `httpOnly` cookie [v2]. **Rotation:** each refresh issues a new token and revokes the old one. **Reuse detection:** if a revoked token is presented again, revoke the whole family, because it means the token was stolen.
- A disabled user fails on the next request (the auth middleware checks status), not after 15 minutes.
- Rate limit login, register, and invitation accept per IP and per email.
- Invitation tokens: random, hashed in the database, single use, expire in 7 days.

**Request pipeline:** `Authenticate` (token to user ID in context) then `WithTx` (begin a transaction, run `SELECT set_config('app.user_id', $1, true)` so it applies only to that transaction, hand the transaction to handlers through the context) then `RequireOrgRole(...)` helpers.

**Row Level Security:** the API connects as a non-owner role `app_user` (the migrator uses the owner role), RLS is enabled and forced on `organizations`, `memberships`, `rep_assignments`, `supplier_settings`, with policies written from the access matrix in `data-model.md`. Policies for later tables are written in the phase that creates them.

**Tests that matter**
- A matrix test: for each actor (shop owner A, shop owner B, supplier staff, rep assigned, rep not assigned, admin, anonymous) and each resource, the expected result.
- Shop A cannot read shop B's organization, members, or anything else, even by guessing IDs.
- Refresh: reuse of an old refresh token revokes the family; an expired token fails; logout revokes.
- JWT: tampered, expired, wrong algorithm, and `none` are all rejected.
- Login rate limit actually blocks after N tries.
- A `pending` organization cannot do anything beyond viewing itself.

**Done when:** the matrix test is green, and the web sign-in and sign-up pages (updated with account type, organization details, phone, and the 10-character rule) can register, verify by Mailpit email, log in, and reach the pending-approval screen against it. **[v2]**

## Phase 4: Catalog (medium) [v2: extended]

**Endpoints**

| Endpoint | Who | What |
|---|---|---|
| `POST /v1/supplier/products`, `PATCH /v1/supplier/products/{id}`, `POST .../archive` | supplier owner/staff | manage own products |
| `POST /v1/supplier/products/{id}/stock-adjustments` | supplier owner/staff | change stock by a **delta** (+/-), never overwrite |
| `GET /v1/supplier/products` | supplier members | own products including drafts |
| `GET /v1/products?q=&supplier_id=&cursor=&limit=` | shop members, reps | active products of active suppliers |
| `GET /v1/products/{id}` | same | one product |
| `GET /v1/suppliers`, `GET /v1/suppliers/{id}` | shop members, reps | active suppliers, with minimum order value and **accepted payment methods and invoice terms** (the checkout needs these) **[v2]** |
| `GET /v1/categories` | shop members, reps, suppliers | category list for filters **[v2]** |
| `POST /v1/supplier/products/{id}/image` | supplier owner/staff | uploads one image (JPEG, PNG, or WebP, at most 2 MB, type checked by content, not file name); returns `image_url` **[v2]** |
| `GET /v1/supplier/settings` | supplier members | read settings (the web needs it to fill the form) **[v2]** |
| `PUT /v1/supplier/settings` | supplier owner | minimum order value, accepted payment methods, invoice terms |

**Rules**
- Stock changes are deltas (`stock_qty = stock_qty + $delta`, rejected if the result would be negative). An absolute "set stock to 40" would erase an order that was placed a second earlier.
- Pagination is keyset (`created_at, id`), limit 100 at most, so results stay stable while rows are added.
- Search starts as case-insensitive match on name and SKU. Add a `pg_trgm` index only when a measured query is slow.
- Duplicate SKU returns 409 with code `sku_taken`.
- Prices have at most two decimals; anything else is a 422.
- Archive, never delete.
- **[v2]** A product has `name`, `sku`, `description`, `unit` (e.g. box, kg), `pack_size`, `price`, `min_order_qty`, `stock_qty`, `image_url`, `category_id`, and `status`. The web cart's `meta` line ("Size M · 10 pieces") is built from these.
- **[v2]** `GET /v1/products` supports `category_id`, `in_stock=true`, and sort by `name`, `price`, or `created_at`. Add the index for the sort that the web actually offers.
- **[v2]** Uploaded images are served by nginx or object storage, not through the Go process, and file names are random, never the user's file name.

**Tests:** shop never sees draft or archived products or products of suspended suppliers; supplier A editing supplier B's product gets 404; cursor pagination returns each row exactly once while inserts happen; concurrent stock adjustments add up; settings reject invoice acceptance without terms.

**Extra tests [v2]:** upload rejects a non-image renamed to `.jpg` and a file over the size limit; `GET /v1/suppliers` hides pending and suspended suppliers; the supplier detail shows only the payment methods the supplier accepts.

**Frontend deliverable [v2]:** catalog and search pages, supplier page, add-to-cart limited to one supplier, and the supplier's product management screens.

**Done when:** a supplier can build a catalog (with images) and a shop can browse it, and the web app's cart shows real products. A `make seed` target creates demo data.

## Phase 5: Orders (large, the core) [v2: extended]

**Endpoints**

| Endpoint | What |
|---|---|
| `POST /v1/orders` | place an order. Requires `Idempotency-Key`. Body: `supplier_id`, `buyer_org_id` (a rep sets it; a shop user's own is implied), `payment_method`, `items[{product_id, quantity}]`, `note`, **`delivery` `{contact_name, phone, email, city, area, address}`** [v2] |
| `POST /v1/orders/preview` **[v2]** | same body without the idempotency key. Changes nothing. Returns current prices, availability, line totals, the total, the supplier's minimum order result, and the payment methods allowed, so the cart and checkout pages can show problems before the user submits |
| `GET /v1/orders`, `GET /v1/orders/{id}` | list with filters (status, date, `buyer_org_id`, `supplier_id`), detail with items, history, and payment summary. A shop sees its orders, a supplier sees orders placed with it, a rep sees orders of assigned shops. Each order includes its `order_number` and the list of transitions the caller may perform, so the web does not hard-code the role rules **[v2]** |
| `GET /v1/supplier/dashboard`, `GET /v1/shop/dashboard` **[v2]** | counts by status, today's order value, low-stock products, and (after Phase 6) overdue invoices. One query each, no per-row loops |
| `POST /v1/orders/{id}/transitions` | body `{to, expected_version}`; role rules decide who may do what |

**Placement algorithm (one transaction)**
1. Insert the idempotency key. On conflict: same request hash returns the stored order, different hash returns 409.
2. Authorize: the caller is a member of the buyer shop, or a rep assigned to it.
3. Check both organizations are `active`.
4. For each item, **in a fixed order sorted by product ID** (so two orders never wait on each other in a circle), run the atomic stock update and verify minimum quantity and that the product belongs to the supplier and is `active`.
5. Check the order total against the supplier's minimum order value, and that the payment method is accepted by the supplier.
6. Insert the order, the items with price and name snapshots, and the creation history row.
7. Insert an `order.placed` row into `outbox`.
8. Save the response on the idempotency row and commit.

**[v2]** Step 6 also stores the **delivery contact and address as a snapshot on the order** (a shop can change its address later without changing old orders) and assigns an `order_number` (`WSL-` plus a number from a database sequence; unique, readable, not guessable from the ID). The web shows it on the confirmation page.

In this phase only `cash_on_delivery` is accepted. `invoice` and `online` turn on in Phase 6.

**Transitions:** the legal moves come from `order_transitions`; the who-may-do-it table lives in one Go function. Cancel and reject restore stock in the same transaction as the status change. Updates use `WHERE version = $expected`; no rows updated means 409 `order_changed`.

**Tests**
- **Concurrency:** 20 simultaneous orders for the last 5 units. Exactly as many succeed as stock allows, and stock never goes negative.
- Same idempotency key twice returns the same order and creates one row; same key with a different body returns 409.
- A rep ordering for an unassigned shop is refused. A shop cannot order for another shop.
- Every illegal transition is refused, and every role-forbidden transition is refused.
- Cancel puts the stock back exactly once, even if cancel is called twice.
- A product price change after ordering does not change the old order.

**Extra tests [v2]:** preview and place agree on totals for the same input; an order with a delivery address missing a required field returns 422 with `fields`; order numbers are unique under concurrent placement; the list of allowed transitions for a role matches the transition function; a user with an unverified email cannot place an order.

**Frontend deliverable [v2]:** checkout with delivery address and payment choice (cash on delivery only until Phase 6), confirmation page with the real order number, order list and detail pages, supplier incoming-orders queue with action buttons driven by the allowed transitions, and the dashboards.

**Done when:** the concurrency test passes repeatedly (run it 50 times), and the checkout page places a real cash-on-delivery order from a one-supplier cart.

## Phase 6: Payments (large) [v2: extended]

### 6A: Cash on delivery, invoice, credit

| Endpoint | Who |
|---|---|
| `POST /v1/orders/{id}/payments` | supplier owner/staff (cash and invoice); a rep for cash on delivery on an assigned shop's order |
| `PUT /v1/supplier/credit-accounts/{shop_id}` | supplier owner/staff: set limit, suspend |
| `GET /v1/supplier/credit-accounts`, `GET /v1/supplier/invoices/overdue` | supplier owner/staff |

- Recording a payment locks the order row first, then checks that succeeded payments plus the new amount do not exceed the total.
- Invoice orders: require an `active` credit account, lock that row, check `credit_exposure + total <= credit_limit`, then set `payment_due_at` from the supplier's terms.
- Overdue means unpaid balance and `payment_due_at` in the past, computed by query, not stored.

### 6B: Paymob (online)

New settings in config: `PAYMOB_API_KEY`, `PAYMOB_HMAC_SECRET`, `PAYMOB_INTEGRATION_ID`, base URL. Start with the sandbox. **Check Paymob's current documentation for the exact API calls before writing this part;** the flow below is the design, not the vendor API.

1. Placing an `online` order adds an outbox row `payment.create_session`.
2. The **worker** claims outbox rows with `FOR UPDATE SKIP LOCKED`, calls Paymob (never inside a database transaction), retries 5xx and timeouts with backoff and the same idempotency data, stores a `pending` payment with Paymob's reference, and stores the payment URL.
3. `GET /v1/orders/{id}/payment-session` returns the URL once it exists; the web app redirects the shop to Paymob's page.
4. `POST /webhooks/paymob?hmac=...` (server-to-server): verify the HMAC-SHA512 over Paymob's ordered field list in constant time, **before** reading anything else. Then insert `<transaction id>:<outcome>` into `payment_webhook_events`; on conflict return 200 and do nothing. Otherwise update the payment from the callback's boolean fields in one transaction. If the amount does not match the order, do not mark it succeeded, and log it loudly.
5. The browser-redirect callback only shows a result page. It never changes a payment.
6. A scheduled worker job cancels online orders still unpaid after the timeout (30 minutes to start), restoring stock.
7. **Replace the web checkout's card form** with the redirect. No card number or CVV field remains in our code.
8. **[v2] Return page.** The shop comes back to a web route such as `/orders/{id}/payment-result`. It only shows "checking your payment" and polls `GET /v1/orders/{id}` every few seconds (stop after about 2 minutes, then show "we will update you") until the callback has been processed. Never trust the query string Paymob adds to the return URL.
9. **[v2] Config and local testing.** Paymob must reach `POST /webhooks/paymob` from the internet, so local sandbox testing needs a tunnel (for example ngrok) or a deployed dev server. Document it in the README. Currency is `EGP`; reject any callback in another currency.
10. **[v2] Cancel after payment.** If a paid online order is cancelled, set `refund_pending` on the payment, notify the supplier and the platform admin, and refund by hand in the Paymob dashboard for v1.

**Tests**
- HMAC: valid, invalid, missing, and altered-field callbacks. An invalid one never touches the database.
- The same callback delivered twice credits once.
- Callback for an unknown order is logged and acknowledged, not crashed on.
- Worker retry: use a fake Paymob server (`httptest`) that fails twice, then succeeds; exactly one payment results.
- Concurrent payment recording cannot exceed the order total.
- Two simultaneous invoice orders cannot both squeeze under a credit limit.
- Unpaid online order is cancelled by the timeout job, and stock returns.

**Frontend deliverable [v2]:** checkout offers only the methods the supplier accepts (from `GET /v1/suppliers/{id}`); online payment redirects to Paymob; the payment-result page; the supplier screens for recording payments, credit accounts, and overdue invoices.

**Extra tests [v2]:** callback in the wrong currency is rejected and logged; `refund_pending` is set when a paid order is cancelled; the payment-session endpoint returns 404 for another shop's order.

**Done when:** a Paymob sandbox payment moves an order from `placed` to payable and then confirmable, including a callback delivered twice.

## Phase 7: RFQ (medium) [v2: frontend notes]

**Endpoints**

| Endpoint | Who |
|---|---|
| `POST /v1/rfqs`, `GET /v1/rfqs`, `GET /v1/rfqs/{id}`, `POST /v1/rfqs/{id}/cancel` | shop members, assigned reps |
| `POST /v1/rfqs/{id}/quotes` | supplier owner/staff; a rep for assigned shops |
| `POST /v1/quotes/{id}/accept` (needs `Idempotency-Key`, body has `payment_method`), `POST /v1/quotes/{id}/decline` | shop members, assigned reps |

- Accepting is one transaction: lock the quote, check status and `valid_until`, check the credit limit for invoice, take stock atomically in product-ID order, create the order with the quote's prices, mark quote and RFQ accepted. If stock is short, nothing changes and the quote stays open.
- A revised quote supersedes the previous one in the same transaction as it is inserted.
- A worker job expires RFQs and quotes. Acceptance checks the deadline itself, so a late job never lets an expired quote through.

**Tests:** accepting after `valid_until` fails even if the expiry job has not run; accept with short stock fails and leaves the quote open; accepting twice creates one order; only one open quote at a time; a rep cannot quote for an unassigned shop; the created order has exactly the quoted prices.

**Frontend deliverable [v2]:** RFQ creation form (pick a supplier, add items and quantities, a deadline), RFQ list and detail for shops and reps, supplier quote form, quote comparison, accept (with payment method) and decline. The accept call needs an `Idempotency-Key`, and an RFQ with no quote yet shows an empty state, not an error.

**Open question:** if the spec requires negotiation (counter-offers or messages), a negotiation-round table and two more endpoints are added here. **Check the project spec this week**, because it changes the scope of this phase.

## Phase 7B: Notifications (small) [v2, new]

**Goal:** people find out when something needs them, in the app and by email.

| Endpoint | Who | What |
|---|---|---|
| `GET /v1/notifications?cursor=&unread=` | logged in | the user's notifications, newest first |
| `GET /v1/notifications/unread-count` | logged in | a number for the navbar badge |
| `POST /v1/notifications/{id}/read`, `POST /v1/notifications/read-all` | logged in | mark read |

- Notifications are created by the worker from `outbox` rows, never inside the request that caused the event. Events: order placed, order status changed, payment received, payment failed, invoice overdue, RFQ received, quote received, quote accepted, organization approved or suspended, invitation received.
- Each notification has a stable `type` and a small JSON `payload` (order ID, order number, and so on). The frontend builds the text and link from them (so Arabic and English both work). The server does not store display text.
- Email goes out for the important ones only (placed, status changed, payment, invitation, approval). A per-user setting to turn email off can come later.
- The web polls the unread count every 30 to 60 seconds. Server-sent events are a later improvement.

**Tests:** placing an order creates a notification for the supplier and none for another supplier; a user cannot read or mark another user's notification (404); a failed email send retries and does not block the notification.

**Done when:** the navbar badge shows the real unread count and clicking a notification opens the right order.

## Phase 8: Hardening (medium) [v2: adjusted]

- OpenAPI file complete and checked in CI against the real routes.
- Security headers; a global per-IP rate limit. (CORS was set up in task 1.9; here, check that the production value is the real web origin.)
- **[v2]** Review what is logged: no passwords, tokens, card data, or full phone numbers.
- **[v2]** Check pagination limits and the 1 MB body limit on every endpoint, and the image upload limit.
- **[v2]** Check that every error response includes `X-Request-ID` and that the frontend shows it.
- `audit_log` table for admin actions, credit grants, and organization approvals.
- Review the slowest 10 queries with `EXPLAIN`, adding indexes only where measured.
- `govulncheck` and dependency review in CI. A secrets scan of the repository history.
- Load test the place-order path (k6 or vegeta) with a realistic mix. Confirm stock stays consistent afterwards.
- A written threat list: cross-tenant reads, token theft, replayed callbacks, overselling, expired quote acceptance. Each one points to the test that covers it.

## Phase 9: Deployment (small) [v2: adjusted]

- Production Dockerfile, production compose, nginx with TLS.
- Migrations run as a separate release step. **Down migrations are never run in production**; fix forward instead.
- Nightly `pg_dump` to storage outside the server, and a **restore test** actually performed once.
- Real secrets in the server's environment, never in the repository. Paymob production keys and callback URL set at the end.
- Deploy workflow with a manual approval step and a recorded rollback procedure.

**Added [v2]:**
- nginx serves the built web app (`npm run build` output), proxies `/api/` to the Go API (stripping the prefix), serves uploaded product images, and exposes `/webhooks/paymob` without the `/api` prefix. TLS covers all of it.
- The repo has empty placeholders for exactly these files (`deploy/docker-compose.prod.yml`, `deploy/nginx/nginx.conf`, `deploy/scripts/backup-postgres.sh`, `deploy/README.md`, `.github/workflows/deploy.yml`). Fill them in this phase.
- Production SMTP credentials and `APP_BASE_URL`, `CORS_ALLOWED_ORIGINS`, and `PAYMOB_*` values live only in the server's environment.
- An uptime check on `/readyz` and an alert when the worker's outbox backlog grows.

## Phase 10: Documentation (small) [v2: adjusted]

`docs/architecture.md`, the ER diagram (generated from the real database), `data-model.md`, this plan, an API reference from OpenAPI, an `error-codes.md`, a local setup guide that a new teammate can follow in 15 minutes, and a decisions log (start it now with the answers to the "Decisions needed" table). For a graduation project, the written decisions and the tests that prove them are worth as much as the code.

## Where the bugs will hide

1. **Overselling:** two orders racing for the last units. Covered by the atomic update, a fixed lock order, and the Phase 5 concurrency test.
2. **Cross-organization data leaks:** a missing filter in one query. Covered by RLS plus the matrix test.
3. **Double-counted money:** a retried payment callback or double-clicked order. Covered by event deduplication and idempotency keys.
4. **Expired quote acceptance:** a worker that ran late. Covered by checking the deadline inside the accept transaction.
5. **Stolen refresh tokens:** covered by rotation and reuse detection.
6. **Card data in our own form [v2]:** covered by the Paymob redirect and a repository search for `cardNumber` and `cvv` in CI.
7. **Mixed-supplier cart [v2]:** covered by the one-supplier rule in the web and a check in `POST /v1/orders` that every product belongs to `supplier_id`.
8. **Email token leaks [v2]:** invitation, verification, and reset tokens are hashed in the database, single use, short lived, and never logged.
9. **Frontend and backend drifting apart [v2]:** covered by contract-first OpenAPI, generated types, and the CI route check.
10. **Stale delivery address [v2]:** covered by storing the address as a snapshot on the order.

## Suggested split between teammates [v2: updated]

| Person | First | Then |
|---|---|---|
| Backend teammate (built the API skeleton) | Phase 1 tasks 1.4 to 1.6 and 1.9 | Phase 3 auth, then the outbox loop and email |
| You | `openapi.yaml` skeleton (1.8), CI (1.7), the type generation and mock targets (1.10), Phase 2 migrations | Phase 4 catalog, then Phase 5 orders with the backend teammate |
| Frontend teammate | Add the data-fetching library and the API client (`src/api/client.ts`), run against the mock server; update sign-up (account type, organization fields, phone, 10-character rule), drop the length check on sign-in, decide the social buttons | Real products in the cart (one supplier per cart); checkout with delivery address and payment choices; order pages; the Paymob redirect and return page in Phase 6; notifications in 7B |

**Weekly rhythm [v2]:** at the start of each phase, the person who owns it writes its endpoints into `openapi.yaml`, the frontend teammate reviews them in the pull request, and only then does handler work start. At the end of each phase, run the web app against the real API for the screens listed under that phase's "Frontend deliverable".

Agree on `openapi.yaml` before building each phase, so frontend and backend never wait on each other.
