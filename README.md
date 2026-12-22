# small-roastery

Online shop for a one-person coffee roastery: guest checkout, manual bank transfer with a unique amount per order, green-to-roasted stock in grams, and shipping through Biteship. One VPS and one Postgres.

**Status: work in progress.** Done: admin login, product catalog with variants and photos, storefront search/filter/sort/paging, bilingual UI (English and Indonesian), back-office product list. Not built yet: inventory, checkout, payment, shipping, notifications. See [`docs/implementation-plan.md`](docs/implementation-plan.md).

## Stack

- Backend: Go (`net/http`, oapi-codegen, pgx + sqlc, goose), Postgres 16. Business logic lives here.
- Frontend: Next.js 16 (Cache Components) + Tailwind 4, Node 26.
- Third parties (Biteship, email, Telegram, Turnstile) are faked by default (`PROVIDER_MODE=fake`); no real credentials are needed or stored.

## Run it locally

Needs Go (see `backend/go.mod`), Node 26.8.1, and Docker.

```sh
# 1. Database (127.0.0.1:5433, user roastery, password dev: local development only)
docker compose -f docker-compose.dev.yml up -d --wait

# 2. API
export DATABASE_URL='postgres://roastery:dev@127.0.0.1:5433/roastery?sslmode=disable'
export API_ADDR=127.0.0.1:8080 COOKIE_SECURE=false UPLOAD_DIR=/tmp/roastery-uploads
cd backend
go run ./cmd/server migrate
go run ./cmd/server admin-create --email you@example.com   # prints a password once; keep it
go run ./cmd/server api

# 3. Web (another terminal)
cd frontend && npm ci
API_ORIGIN=http://127.0.0.1:8080 npm run dev
```

Optional: `export PUBLIC_BASE_URL=http://localhost:3000` (storefront origin, no trailing slash) so order emails carry the tracking link; when empty they are sent without it. `ORDER_RATE_LIMIT_PER_HOUR` (default 10, integer 1 to 100000, invalid value stops the API at startup) sets how many orders one IP can create per hour. See [`.env.example`](.env.example). Background jobs (order expiry, claim alerts, auto-complete) run in a separate process: `go run ./cmd/server worker`; it needs `DATABASE_URL` and `PUBLIC_BASE_URL` too.

Open http://localhost:3000 (redirects to `/en`) and http://localhost:3000/admin/login.

Optional demo data (24 products with generated illustrations; `SEED_BULK=100` adds filler to try paging):

```sh
cd frontend
DEMO_ADMIN_EMAIL=you@example.com DEMO_ADMIN_PASSWORD=... API_BASE=http://127.0.0.1:8080 node scripts/seed-demo.mjs
```

`DEMO_STOCK=true` on the API simulates availability until the inventory module exists. Never use it in production.

## Tests

```sh
cd backend && make ci          # gofmt, vet, staticcheck, go test -race (needs Docker for Postgres)
cd frontend
npm run gen:api:check          # TypeScript types match backend/api/openapi.yaml
npm run typecheck && npm run lint && npm test
npm run build && npm run e2e   # Playwright against a running API + `npm start -p 3100`
```

E2E needs `E2E_BASE_URL`, `E2E_ADMIN_EMAIL`, and `E2E_ADMIN_PASSWORD`. The flow specs (`flow-*.spec.ts`) also need `E2E_SERVER_BIN` (the built server binary, run as `worker` to expire orders) and `E2E_PSQL` (a psql command for the e2e database, used to move payment deadlines into the past); `scripts/dev/e2e.sh` and CI set both, and raise `ORDER_RATE_LIMIT_PER_HOUR` on the API because the suite places more than the default 10 orders per hour. CI runs everything: [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

## Conventions

- The specification is [`docs/brd.md`](docs/brd.md) and [`docs/prd.md`](docs/prd.md); code follows the PRD. Technical design: [`docs/trd.md`](docs/trd.md). The API contract is `backend/api/openapi.yaml`; regenerate Go and TypeScript after changing it (`make gen`, `npm run gen:api`).
- Every requirement has an ID (for example `PAY-02`) and every test carries its tag. `make traceability` lists requirements without a tagged test.
- Money is integer rupiah. Business time is Asia/Jakarta.
- Contributor and agent rules: [`CLAUDE.md`](CLAUDE.md).

## Layout

```
backend/    Go API, migrations, sqlc queries, OpenAPI contract
frontend/   Next.js shop (/en, /id) and admin console (/admin)
docs/       BRD, PRD, TRD, UX notes, implementation plan
```

## License

[MIT](LICENSE)
