# SkillRadar

[![CI API](https://github.com/Xantares-nvrdie/skill-radar/actions/workflows/ci-api.yml/badge.svg)](https://github.com/Xantares-nvrdie/skill-radar/actions/workflows/ci-api.yml)
[![CI Web](https://github.com/Xantares-nvrdie/skill-radar/actions/workflows/ci-web.yml/badge.svg)](https://github.com/Xantares-nvrdie/skill-radar/actions/workflows/ci-web.yml)
[![CI Pipeline](https://github.com/Xantares-nvrdie/skill-radar/actions/workflows/ci-pipeline.yml/badge.svg)](https://github.com/Xantares-nvrdie/skill-radar/actions/workflows/ci-pipeline.yml)

**Tech & Internship Market Intelligence Platform for IT/STEM students and fresh graduates in Indonesia.**

SkillRadar aggregates Indonesian tech and internship postings across major job portals (via Google Jobs / SerpApi and CSV ingestion), extracts normalized skills using a curated YAML taxonomy, and turns raw market demand into actionable insights: ranked skill frequency, weighted match scores, side-by-side role comparisons, and live sample job references.

> Full engineering specification: [docs/SRS.md](docs/SRS.md)

---

## Key Features

- **Market Analytics Dashboard (`/`)**
  - Interactive Top-N skill demand chart with an accessible full-table toggle.
  - Multi-dimensional filtering by role (`SWE`, `Data Analyst`, `Data Scientist`, `Product Manager`, `UI/UX Designer`), experience level (`intern`, `entry`, `mid`, `senior`), work mode (`WFO`, `Hybrid`, `Remote`), city, and sample limit.
  - Macro breakdown cards for **Analyzed Job Volume**, **Job Portal Sources** (`LinkedIn`, `Glints`, `JobStreet`, `Kalibrr`, etc.), **Work Mode Distribution**, and **Top 5 Indonesian Cities**.
  - **Related Sample Jobs** section displaying recent matching postings, extracted skill tags, origin portal badges, and verified external links.
- **Skill Gap Analyzer (`/analyzer`)**
  - Computes a **Weighted Match Score (0-100%)** against the Top 15 most-demanded skills for any target role and experience level.
  - Ranks missing priority skills by real market demand so learners know what to study next.
  - Works immediately for guests (persisted in `localStorage`) and prompts to merge or replace skills after signing in.
- **Role Comparison Matrix (`/compare`)**
  - Compares Top 20 skill demand between any two roles side by side, highlighting **shared core skills** and **role-differentiating skills**.
- **Authenticated Workspace (`/profile`, `/bookmarks`, `/history`, `/settings`)**
  - Manage a persistent skill profile, bookmark target roles, save and chart Match Score snapshots over time, rotate passwords, or permanently delete account data.

---

## System Architecture

```mermaid
flowchart LR
    subgraph Sources["Data Ingestion"]
        SERP["SerpApi Google Jobs (gl=id)"]
        CSV["CSV Dataset"]
        ETL["Python 3.13 ETL\n(pipeline/skillradar_etl)"]
        SERP --> ETL
        CSV --> ETL
    end

    subgraph Data["Neon PostgreSQL 17 (Singapore)"]
        TABLES["Core Tables\n(jobs, job_skills, roles, skills, users)"]
        MVS["Materialized Views\n(mv_analytics_window, mv_job_stats, mv_skill_demand)"]
        TABLES --> MVS
    end

    subgraph Backend["Go 1.26 REST API (apps/api)"]
        API["Gin + pgxpool + LRU Cache\nJWT + Rotating Refresh Tokens"]
    end

    subgraph Frontend["Next.js 16 App Router (apps/web)"]
        PROXY["Same-Origin /api/* Proxy\n+ Per-Request Nonce CSP"]
        UI["React 19 + TanStack Query\n+ Recharts + Tailwind v4"]
    end

    ETL -->|Upsert + Refresh MVs| TABLES
    MVS --> API
    TABLES --> API
    UI --> PROXY
    PROXY -->|X-Proxy-Secret + X-Client-IP| API
```

---

## Tech Stack

| Layer | Technology |
| --- | --- |
| **Backend API** | Go 1.26, Gin, `pgxpool` v5, `oapi-codegen`, `goose` v3, Swagger UI (`/api/docs`) |
| **Frontend** | Next.js 16 (App Router), React 19, TypeScript, Tailwind CSS v4, Bun, TanStack Query v5, Zustand v5, Recharts, `openapi-fetch` |
| **ETL Pipeline** | Python 3.13, `psycopg`, `httpx`, Pydantic, PyYAML, Pytest, Ruff |
| **Database** | Neon PostgreSQL 17 (`ap-southeast-1` / Singapore), 3 Materialized Views, least-privilege roles (`skillradar_api`, `skillradar_etl`) |
| **API Contract** | Modular OpenAPI 3.0.3 (`contracts/root.yaml`, `paths/`, `schemas/`) bundled to `contracts/openapi.yaml` |
| **Infrastructure & CI** | GitHub Actions (`ci-api`, `ci-web`, `ci-pipeline`, `deploy-api`, `etl-cron`), Render (`render.yaml`), Vercel |

---

## Monorepo Structure

```text
SkillRadar/
├── apps/
│   ├── api/                  # Go REST API, goose SQL migrations, taxonomy seeder, Dockerfile
│   │   ├── cmd/api/          # API server entrypoint
│   │   ├── cmd/seed/         # Idempotent taxonomy & synthetic dev job seeder
│   │   ├── internal/         # api (generated), cache, config, database, handler, middleware, model, repository, service
│   │   └── migrations/       # PostgreSQL 17 schema, materialized views, role grants
│   └── web/                  # Next.js 16 frontend (Bun)
│       ├── scripts/          # Modular OpenAPI bundler (bundle-openapi.mjs)
│       └── src/              # App Router pages, features, components, proxy.ts, generated API types
├── contracts/
│   ├── root.yaml             # OpenAPI 3.0.3 root document
│   ├── paths/                # Modular endpoint definitions (health, reference, analytics, analyzer, auth, workspace)
│   ├── schemas/              # Modular schema definitions
│   └── openapi.yaml          # Bundled single-file spec used by codegen & Swagger UI
├── data/
│   └── taxonomy/             # Curated YAML definitions for roles, skills, aliases, implications, locations, levels
├── pipeline/                 # Python ETL package (Google Jobs via SerpApi + CSV adapters)
├── docs/                     # SRS and architecture documentation
├── .github/workflows/        # CI, production deploy, and scheduled ETL workflows
├── Makefile                  # Unified developer commands
└── render.yaml               # Render Blueprint for Go API deployment
```

---

## Getting Started (Local Development)

Both development and production run on **Neon PostgreSQL 17** (`ap-southeast-1` / Singapore), so no local Docker Postgres setup is required.

### Prerequisites

- **Go** `1.26+`
- **Bun** `1.3+`
- **Python** `3.13+` (only if running the ETL pipeline locally)
- A **Neon PostgreSQL 17** project with a `dev` branch

### 1. Configure Environment

```bash
cp .env.example .env
```

Paste your Neon `dev` branch **direct** (non-`-pooler`) connection string into `DATABASE_URL` in `.env`.

### 2. Migrate & Seed Database

```bash
make migrate
make seed ARGS=--with-dummy-jobs
```

This applies all migrations, loads the curated role/skill taxonomy from `data/taxonomy/`, inserts 200 synthetic Indonesian tech job postings for local testing, and refreshes all three materialized views.

### 3. Run API & Frontend

Open two terminals in the repository root:

```bash
# Terminal 1: Go REST API on http://localhost:8080 (Swagger UI at /api/docs)
make api

# Terminal 2: Next.js frontend on http://localhost:3000 (proxies /api/* -> :8080)
make web
```

---

## Common Commands

| Command | Description |
| --- | --- |
| `make migrate` | Apply PostgreSQL migrations to Neon via `goose` |
| `make migrate-down` | Roll back the latest migration (dev branch only) |
| `make seed` | Sync taxonomy YAML into PostgreSQL (`ARGS=--with-dummy-jobs` for dev data) |
| `make api` | Start the Go API server on `:8080` |
| `make web` | Start the Next.js dev server on `:3000` |
| `make gen` | Bundle modular `contracts/` and regenerate Go (`api.gen.go`) + TypeScript (`api.gen.ts`) types |
| `make test` | Run Go (`-race`), Web (`vitest`), and Python (`pytest`) test suites |
| `make lint` | Run `go vet`, ESLint + `tsc`, and Ruff check/format |
| `make etl CMD="validate-taxonomy"` | Validate `data/taxonomy/*.yaml` rules via the Python ETL CLI |
| `make etl CMD="run --dry-run"` | Fetch, normalize, and extract skills without touching the database (uses SerpApi quota) |
| `make etl CMD="run"` | Fetch from SerpApi, upsert, extract skills, and refresh views |
| `make etl CMD="import-csv path/to/jobs.csv"` | Same pipeline for a CSV file (path relative to `pipeline/`) |
| `make etl CMD="reextract"` | Re-classify the 90-day window after a taxonomy change (run `make seed` first) |

---

## Contract-First API Workflow

All 23 REST endpoints are defined under `contracts/paths/` and `contracts/schemas/`. Never edit `contracts/openapi.yaml`, `apps/api/internal/api/api.gen.go`, or `apps/web/src/types/api.gen.ts` by hand.

1. Edit the relevant section in `contracts/paths/*.yaml` or `contracts/schemas/*.yaml`.
2. Run `make gen` to bundle `contracts/openapi.yaml` and regenerate both Go server interfaces and TypeScript client types.
3. Implement the handler/service logic in `apps/api/` and consume typed endpoints via `apiClient` in `apps/web/`.

Interactive API documentation is available locally at `http://localhost:8080/api/docs` when `SWAGGER_ENABLED=true`.

---

## Security & Reliability Highlights

- **Same-Origin Cookie Architecture:** Next.js proxies `/api/*` to the Go API with `X-Proxy-Secret` and `X-Client-IP`, enabling `HttpOnly` + `SameSite=Lax` refresh cookies without third-party cookie issues.
- **Rotating Refresh Token Families:** Every refresh rotates the token; reuse of a previously rotated token immediately revokes the entire token family.
- **Strict Per-Request Nonce CSP:** `apps/web/src/proxy.ts` generates a fresh cryptographic nonce per document request.
- **Least-Privilege Database Roles:** Production separates `neondb_owner` (migrations/seeding), `skillradar_api` (read-only analytics + user workspace CRUD), and `skillradar_etl` (job ingestion + `MAINTAIN` on materialized views).
- **Safe External Links:** Sample job URLs are validated server-side to permit only `http://` and `https://` schemes and rendered with `rel="noopener noreferrer"`.

---

## Production Deployment Checklist

1. Provision a Neon `main` branch (**PostgreSQL 17**, Singapore, `sslmode=require`).
2. Create the Render web service from `render.yaml` (auto-deploy disabled) and copy its deploy hook URL.
3. Add GitHub Environment Secrets (`MIGRATION_DATABASE_URL`, `RENDER_DEPLOY_HOOK_URL`, `API_PUBLIC_URL`, `ETL_DATABASE_URL`, `SERPAPI_API_KEY`).
4. Run `.github/workflows/deploy-api.yml` to apply migrations and sync taxonomy.
5. Enable login once on the two least-privilege Neon roles:
   ```sql
   ALTER ROLE skillradar_api LOGIN PASSWORD '<strong-password>';
   ALTER ROLE skillradar_etl LOGIN PASSWORD '<strong-password>';
   ```
6. Configure `DATABASE_URL` (`skillradar_api`), `JWT_SECRET`, `PROXY_SHARED_SECRETS`, and `ALLOWED_ORIGINS` on Render; configure `BACKEND_URL` and `PROXY_SHARED_SECRETS` on Vercel.

---

## License

This project is open-source for portfolio and educational use. See repository settings for license details.
