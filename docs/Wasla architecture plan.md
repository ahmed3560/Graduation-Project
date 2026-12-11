# Wasla architecture and build plan

One VPS running Nginx, the Go API, the worker and one PostgreSQL database, with Paymob and email outside. Every part is tagged with the phase that builds it, so the diagram doubles as the roadmap.

Done In progress Planned Not in v1

Status as of 11 Dec 2026: Phase 1 done, Phase 2 in progress. On a small screen, scroll the diagram sideways.

## What changed from the first diagram

| Before | Now | Why |
| --- | --- | --- |
| Six databases (auth, catalog, carts, orders, payments, inventory) | One PostgreSQL database with tables grouped by area | Placing an order must reduce stock, create the order and record payment in one transaction. Separate databases break that, plus foreign keys and Row Level Security. |
| Carts DB | Cart stays in the browser | The plan keeps the cart client-side; the server only checks it with a preview call before checkout. |
| Redis cache in front of the database | Removed for v1 | Cached prices or stock can be wrong at checkout. Add a cache later only if a measured query is slow. |
| Separate async queue | Outbox table in Postgres, read by the worker | Jobs are saved in the same transaction as the change that caused them, so nothing is lost or sent twice. One less service to run. |
| Next.js on Vercel | React (Vite) build served by Nginx on the VPS | Same site as the API: no CORS in production and the secure login cookie works. Vercel would need cross-site cookies and CORS. |
| Paymob / Stripe | Paymob only (EGP) | Card details are typed only on Paymob's page. Paymob's webhook goes through Nginx to the API, which checks its signature. |
| No migration step on deploy | Migrate runs before the API | The database is updated first, then the new API starts. |
| No backups | Nightly pg_dump copied off the server | Plus one real restore test, as the plan requires. |
| Users: buyers, suppliers, admins | Sales reps added | Reps place orders for their assigned shops; they are a core role. |
| SMS/OTP, PDF invoices, materialized views, full-text search | Moved to 'Not in v1' | None are in the plan. Each can be added later when there is a need or a measured problem. |
| Unlabelled, looping and dangling arrows | Every arrow connects two boxes and says what flows | A self-loop on the server box and several loose arrows were removed. |
| Monitoring with no timing | Scheduled for Phase 9 | Grafana + Loki read the JSON logs the API already writes. Prometheus is optional (needs a /metrics endpoint). |

Kept from the original: Hostinger VPS, Nginx with certbot, Go API, worker, PostgreSQL, Paymob, email, GitHub Actions CI/CD, Grafana and Loki.