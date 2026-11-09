# Verification gates

Run commands from the repository root. Integration tests apply pending migrations to `TEST_DATABASE_URL`; use a fresh disposable local PostgreSQL database whose database name ends in `_test`. The database safety guard also requires a local host. Do not point the integration suite at a shared or production database.

## Go

```sh
go vet ./...
go test ./...
TEST_DATABASE_URL='postgres://user:password@localhost:5432/inquiry_test?sslmode=disable' INTEGRATION=1 go test -count=1 -tags=integration ./...
go test ./internal/archtest
```

`make vet`, `make test`, and `make test-integration` wrap the first three checks. `make test-integration` sets `INTEGRATION=1` and requires `TEST_DATABASE_URL`. Integration fixtures apply migrations once per test process. The disposable-database guard accepts `_dev`, `_local`, `_test`, `_integration`, or `_ci` suffixes on this machine; this guide uses `_test` as the naming rule. `internal/scenarios` contains seven acceptance scenarios.

## Web

```sh
npm --prefix apps/web run typecheck
npm --prefix apps/web run lint
npm --prefix apps/web run test
npm --prefix apps/web run build
```

`make web-check` runs typecheck, lint and Vitest; `make web-build` runs the production build. The build runs TypeScript checking and prerenders public pages.

After installing the lockfile dependencies and building, run the fixture-backed Chrome review:

```sh
cd apps/web && npm run e2e   # builds with a pinned fixture Supabase URL, then runs browser-review.cjs; independent of your .env.local
```

The script serves the built app with Vite preview at `127.0.0.1:4178`, stubs API/auth calls with `apps/web/e2e/fixture-api.cjs`, and checks configured routes at 390, 768 and 1280 pixels in light and dark themes. It writes `apps/web/e2e/browser-review-report.json` and screenshots. It requires the browser-review Playwright module available in the local environment. This review is against fixture data, not a live backend.

## OBSERVED results, 2026-10-17

These results were supplied by the project lead; they are recorded here and were not rerun for this documentation change.

| Gate | Observed result |
| --- | --- |
| Go integration suite | All 34 packages passed against a fresh disposable PostgreSQL database, including `internal/scenarios` (7 acceptance scenarios) and `internal/archtest` |
| Web typecheck | 0 errors |
| Web lint | Clean |
| Vitest | 54 files, 288 tests passed |
| Production build | Passed; 8 prerendered HTML pages |
| Browser review | 162 cases (27 routes × 3 widths × 2 themes), 0 failures, 0 network errors against the fixture API (rerun 2026-10-17 after the final changes; screenshots read by the lead for home, inbox and agent studio) |

## Not verified

- Live WhatsApp, email or LLM provider behavior.
- Real customer validation, interviews, pilots or load testing.
- Screen-reader testing.
- Cross-browser behavior beyond Chrome.
