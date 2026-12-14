# SkillRadar

Tech & Internship Market Intelligence Platform for IT/STEM students and fresh graduates in Indonesia.

Full specification: [docs/SRS.md](docs/SRS.md).

## Monorepo Layout

| Path | Description |
| --- | --- |
| `apps/api/` | Go + Gin REST API, `goose` SQL migrations, taxonomy seeder, Dockerfile |
| `apps/web/` | Next.js App Router frontend (Bun) + same-origin `/api/*` proxy (`src/proxy.ts`) |
| `pipeline/` | Python ETL (`skillradar_etl`) — Google Jobs (SerpApi) & CSV adapters, taxonomy validator |
| `contracts/openapi.yaml` | OpenAPI 3.0.3 source of truth for generated Go & TypeScript types |
| `data/taxonomy/` | Curated YAML taxonomy for roles, skills, locations, experience levels, work modes |
| `render.yaml` | Render Blueprint for the Go API (Singapore region, manual/CI deploy hook) |
| `.github/workflows/` | CI for API, Web, Pipeline; production migration + deploy workflow; ETL workflow |

## Local Development (Neon `dev` Branch)

Database development and production both run on **Neon PostgreSQL 17** (`aws-ap-southeast-1` / Singapore) — no local Docker Postgres required.

1. Create a Neon project (**PostgreSQL 17**, Singapore region) and create a `dev` branch from `main`.
2. Copy `.env.example` to `.env` in the repo root and paste your Neon `dev` branch **direct** (non-`-pooler`) connection string into `DATABASE_URL`:
   ```bash
   cp .env.example .env
   ```
3. Run migrations, seed taxonomy (+ 200 synthetic dev jobs), and start API + Web:
   ```bash
   make migrate
   make seed ARGS=--with-dummy-jobs
   make api   # Go API on :8080
   make web   # Next.js on :3000 (proxies /api/* -> :8080)
   ```

### Code Generation & Checks

```bash
make gen   # Regenerate Go server stubs + TypeScript API types from contracts/openapi.yaml
make test  # Run Go, Web, and Pipeline tests
make lint  # Run linters across all 3 stacks
```

## Production Provisioning Order (SRS §14)

1. Use the Neon `main` branch (**PostgreSQL 17**, Singapore, `sslmode=require`).
2. Create the Render service from `render.yaml` (auto-deploy disabled) and capture its deploy hook URL.
3. Configure GitHub Secrets (`MIGRATION_DATABASE_URL`, `RENDER_DEPLOY_HOOK_URL`, `API_PUBLIC_URL`, `ETL_DATABASE_URL`, `SERPAPI_API_KEY`).
4. Run `deploy-api.yml` to apply migrations (creates `skillradar_api` & `skillradar_etl` as `NOLOGIN`) and seed taxonomy.
5. Enable login for the two least-privilege roles once in Neon (`main` branch):
   ```sql
   ALTER ROLE skillradar_api LOGIN PASSWORD '<strong-password>';
   ALTER ROLE skillradar_etl LOGIN PASSWORD '<strong-password>';
   ```
6. Set `DATABASE_URL` (`skillradar_api`), `PROXY_SHARED_SECRETS`, and `ALLOWED_ORIGINS` on Render; set `BACKEND_URL` and `PROXY_SHARED_SECRETS` on Vercel.
