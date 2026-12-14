# SkillRadar — Software Requirements Specification (SRS) & PRD

| | |
| --- | --- |
| **Version** | 1.5 |
| **Status** | Ready for implementation, except the items in §1.7 Open Decisions |
| **Last updated** | 2026-12-15 |
| **Product** | SkillRadar — Tech & Internship Market Intelligence Platform (Indonesia) |
| **Stack** | Python (ETL) · PostgreSQL 17 on Neon · Go + Gin (REST API) · Next.js App Router (Web) |

---

## 0. Conventions & Changelog

### 0.1 Conventions

- **MUST / SHOULD / MAY** follow RFC 2119.
- All timestamps are stored as `TIMESTAMPTZ` in UTC and serialized as RFC 3339 with `Z` (`2026-12-14T00:12:03Z`). The UI renders them in `Asia/Jakarta` (WIB).
- JSON fields use `snake_case`. Slugs match `^[a-z0-9]+(-[a-z0-9]+)*$`, max 50 chars.
- Percentages are numbers in `[0, 100]`, rounded to 2 decimals (half away from zero).
- This file lives at `docs/SRS.md` and owns **behavior**. `contracts/openapi.yaml` owns the **wire format** (§6). If they disagree, fix the wrong one in the same PR.

### 0.2 Changes in v1.5

- OD-1 resolved: job data comes from **Google Jobs via SerpApi**, which also carries postings syndicated from LinkedIn, JobStreet, Glints, Kalibrr, etc. Direct scraping of LinkedIn or Google Search pages is excluded (§10.1). Added `jobs.origin_platform`.
- DB roles `skillradar_api` / `skillradar_etl` are created `NOLOGIN` by a migration; passwords are set once out-of-band (§7.1).
- Render's health check uses `/api/health/live`, so a short Neon wake-up never triggers a restart. DB readiness is enforced at startup and checked by the deploy workflow (§13.1).

### 0.3 Changes from v1.3

| Area | Change | Problem it prevents |
| --- | --- | --- |
| API path | `/api/v1/*` → `/api/*`, plus a written versioning policy (§6.1) | — |
| Browser → API | All calls go through the Next.js origin (`/api/*` proxied to Go) | Refresh cookie blocked cross-site (Safari ITP / third-party cookie blocking); CORS complexity |
| Client IP | Proxy injects `X-Client-IP` + shared secret | Rate limiter seeing every user as the same Vercel IP |
| Data model | `experience_level` on jobs + `level` filter | Senior postings polluting internship recommendations |
| Analytics window | Window anchored to the last MV refresh, shared by MV and live queries | Fast path and filtered path returning inconsistent numbers; data shrinking between weekly syncs |
| Dedup | `ON CONFLICT DO UPDATE last_seen_at` | Still-open postings dropping out after 90 days |
| MVs | Added `mv_job_stats` and `mv_analytics_window` | Overview macro metrics not covered by the MV |
| ETL → MV | ETL refreshes MVs directly; internal endpoint + `X-API-Key` removed | Refresh call timing out on a cold API; one fewer secret |
| Skill extraction | Custom boundaries, ambiguous-alias rules, `implies`, golden test set | `C++`/`C#`/`.NET` misses; `Go`/`R`/`C` false positives |
| Match score | Numerator restricted to Top N; deterministic tie-break; unknown slugs ignored + reported | Scores above 100%; flaky rankings; stale guest slugs breaking requests |
| Contract | Spec-first OpenAPI 3.0 + generated Go and TS types; full response schemas; error catalog; validation limits | FE/BE field mismatch (e.g., `missing_skills` vs `missing_priority_skills`) |
| Auth | Refresh token families, reuse detection with grace period, cross-tab single-flight, session indicator cookie, Origin check | Multi-tab logouts; guests hitting `/auth` rate limits on every page load; CSRF |
| Account | Edit profile, change password, delete account | Missing UU PDP (Law 27/2022) data-subject rights |
| Health | `/health/live` (no DB) vs `/health/ready` (DB) | Keep-warm pings burning Neon compute hours |
| Migrations | Run in CI before deploy; API refuses to start on schema mismatch | Code deployed before its schema |
| Taxonomy | YAML single source; seeder upserts and soft-deletes | `ON CONFLICT DO NOTHING` silently ignoring taxonomy edits |
| CI | Added web + pipeline CI, integration tests on real Postgres, contract drift check | Only Go was tested |
| Infra | Region co-location (Singapore), free-tier caveats, bcrypt cost on 0.1 CPU | Latency budget blown by cross-region DB calls |

---

## 1. Product Overview

### 1.1 Problem & Objective
IT/STEM students and fresh graduates in Indonesia struggle to decide which technical skills to learn for internships. Job requirements are scattered across platforms, and curricula lag behind industry demand. **SkillRadar** aggregates real job and internship postings into:

1. a Skill Demand Dashboard,
2. a weighted Skill Gap Analyzer,
3. a Role Comparison Matrix,
4. a personal progress tracker.

### 1.2 Target Users
- **Primary:** S1/D3/D4 IT/STEM students looking for internships (`intern`).
- **Secondary:** fresh graduates with 0–1 years of experience (`entry`).
- **Language:** UI copy in Bahasa Indonesia; role and skill names in English (industry terms). See OD-2.

### 1.3 Access Model (Guest-First)
- **Guests:** full read access to the Dashboard, Comparison Matrix, and stateless Skill Gap Analyzer. Owned skills persist in `localStorage`.
- **Authenticated users:** everything guests get, plus a saved skill profile, role bookmarks, analysis history with a progress chart, and account settings.

### 1.4 MVP Scope

| In scope (MVP) | Out of scope (post-MVP) |
| --- | --- |
| Ingestion of 500–1,000 initial postings (weekly batch + CSV import) | Real-time scraping |
| Skill extraction with a curated taxonomy (hard skills only) | Soft-skill extraction; LLM-based extraction |
| Dashboard per role (`swe`, `data-analyst`, `data-scientist`, `pm`, `ui-ux`) with level / work mode / location filters | Browsing individual job postings or job listings |
| Skill Gap Analyzer (weighted Match Score, missing priority skills) | CV (PDF) parsing |
| Role Comparison Matrix (2 roles) | Time-series ML forecasting |
| Auth (email + password, JWT + rotating refresh cookie) | OAuth / social login |
| Workspace: saved skills, bookmarks, analysis history | Forgot-password and email verification (needs an email provider, see OD-6) |
| Account: edit name, change password, delete account | Job alerts (email/Telegram); public profiles; social features |

> [!IMPORTANT]
> Without forgot-password, a user who loses their password cannot recover the account. The register page MUST say this plainly until OD-6 ships.

### 1.5 Success Metrics
- **Data coverage at launch:** ≥ 500 analyzed postings in the active window, with ≥ 50 per role.
- **Extraction quality:** skill precision ≥ 0.90 and recall ≥ 0.80; role accuracy ≥ 0.90 on the golden set (§12.3).
- **Engagement:** ≥ 30% of dashboard visitors run the analyzer; ≥ 20% of registered users save ≥ 2 history snapshots within 30 days.
- **Freshness:** data no older than 8 days in ≥ 90% of weeks.

### 1.6 Assumptions & Constraints
- Free-tier hosting (Neon, Render, Vercel Hobby, GitHub Actions). Free-tier limits change; verify them at setup.
- **Exactly one API instance.** The rate limiter, login throttle, and response cache live in memory (§5, NFR-09).
- Indonesian market only. ≤ 10,000 active postings in the window.
- Weekly batch ingestion. Sub-week freshness is not a goal.

### 1.7 Open Decisions

| ID | Decision | Default if not decided | Needed before |
| --- | --- | --- | --- |
| OD-1 | ~~Which job sources to ingest~~ **Resolved:** Google Jobs via SerpApi (includes LinkedIn-syndicated postings) + CSV import (§10.1) | – | – |
| OD-2 | UI language | Bahasa Indonesia | Frontend copy |
| OD-3 | Add roles (`data-engineer`, `devops`, `qa`)? | Keep 5; roles are data-driven so adding one needs no code change | Taxonomy freeze |
| OD-4 | Custom domain | Use `*.vercel.app`. Same-origin proxying makes a domain optional | Public launch |
| OD-5 | Default level filter in the UI | All levels, with a prominent "Magang & Entry level" toggle | Dashboard UI |
| OD-6 | Email provider for forgot-password / verification | Post-MVP | — |

---

## 2. Glossary (Normative Definitions)

| Term | Definition |
| --- | --- |
| **Analytics window** | `[window_start, window_end]`. `window_end` = the time of the last successful MV refresh; `window_start = window_end − 90 days`. Stored in `mv_analytics_window`. **Every** analytics query (MV or live) uses these bounds, never `NOW()`. |
| **Active job** | A job with `window_start ≤ last_seen_at ≤ window_end`. |
| **Analyzed job** | An active job with ≥ 1 extracted active skill. |
| **Scope** | `role` + optional `levels` + optional `work_mode` + optional `location`, AND-combined. |
| **Demand count** | Number of analyzed jobs in scope that require the skill. |
| **Demand percentage** | `demand_count / analyzed jobs in scope × 100`, 2 decimals. |
| **Top N** | Active skills in scope ordered by `demand_count DESC, skill_slug ASC`; the first N. Dashboard N = `limit` (default 15, 5–50). Analyzer N = 15. Compare N = 20. |
| **Experience level** | `intern`, `entry`, `mid`, `senior`, `unknown` (§10.4). Omitting the level filter means all levels, including `unknown`. |
| **Data as of** | Equal to `window_end`. |
| **Data stale** | `NOW() − data_as_of > 10 days`. |
| **Low sample** | `total_jobs_analyzed < 10` in scope. |

---

## 3. System Architecture

### 3.1 Components
1. **Data pipeline (`pipeline/`)**: Python. Runs weekly on GitHub Actions. Fetches postings, normalizes them, upserts into PostgreSQL, re-extracts skills for the active window, refreshes MVs, and records `sync_logs`.
2. **Backend API (`apps/api/`)**: Go + Gin + `pgxpool`. Serves read-heavy analytics, auth, and workspace CRUD. Runs in ≤ 512 MB RAM.
3. **Frontend (`apps/web/`)**: Next.js App Router + Tailwind + Recharts. It also acts as the **same-origin proxy** for `/api/*`.
4. **Contract (`contracts/openapi.yaml`)**: OpenAPI 3.0.3. Go server stubs and TypeScript types are generated from it.
5. **Taxonomy (`data/taxonomy/*.yaml`)**: roles, skills and aliases, locations, level keywords, work-mode keywords.

### 3.2 Request Flow

```mermaid
flowchart LR
  B[Browser] -->|"same-origin /api/*"| V["Vercel: Next.js + proxy"]
  V -->|"rewrite + X-Proxy-Secret + X-Client-IP"| A["Go API (Render, Singapore)"]
  A -->|"pgxpool (api role)"| D[("Neon Postgres 17 (Singapore)")]
  G["GitHub Actions ETL (weekly)"] -->|"psycopg (etl role)"| D
  C["GitHub Actions deploy"] -->|"goose + seed (owner role)"| D
  U["Uptime monitor"] -->|"/api/health/live"| A
```

**Why proxy:** the browser only talks to the frontend origin, so the refresh cookie is first-party (`SameSite=Lax` works in every browser, including Safari) and production needs no CORS.

### 3.3 Monorepo Layout

```text
skillradar/
├── .github/workflows/
│   ├── ci-api.yml            # Go lint/test/vuln/drift on apps/api/**, contracts/**
│   ├── ci-web.yml            # lint/typecheck/test/build/drift on apps/web/**, contracts/**
│   ├── ci-pipeline.yml       # ruff + pytest on pipeline/**, data/taxonomy/**
│   ├── deploy-api.yml        # main: migrate → seed taxonomy → deploy hook → verify
│   └── etl-cron.yml          # weekly + manual ETL
├── apps/
│   ├── api/                  # Go backend (§8)
│   └── web/                  # Next.js frontend (§9)
├── contracts/
│   └── openapi.yaml          # API contract (source of truth for wire format)
├── data/taxonomy/
│   ├── roles.yaml            # slug, name, display_order, title keywords, excludes, priority
│   ├── skills.yaml           # slug, name, category, aliases, implies
│   ├── locations.yaml        # canonical city -> variants
│   ├── levels.yaml           # level keywords + years-of-experience rules
│   └── work_modes.yaml       # work-mode keywords
├── pipeline/                 # Python ETL (§10)
├── docs/
│   └── SRS.md
├── render.yaml               # Render Blueprint (Go API, Singapore)
├── Makefile                  # make migrate | seed | api | web | gen | test
├── .env.example              # Neon dev branch URL & local defaults
├── .editorconfig
├── .gitignore                # includes .env*, except .env.example
└── README.md
```

### 3.4 Environments
- **Local:** Neon `dev` branch (PostgreSQL 17, Singapore), Go API on `:8080`, Next.js (Bun) on `:3000`. Next.js proxies `/api/*` to `:8080`, the same code path as production.
- **Production:** Neon + Render + Vercel, all in or near Singapore.

---

## 4. Functional Requirements

### 4.1 Skill Demand Dashboard

- **FR-01 Top skills.** For the selected role, show the Top N skills in scope (default 15, range 5–50), each with `rank`, `demand_count`, and `demand_percentage`.
- **FR-02 Filters.** `role` (required), `level` (optional, multi-select from `intern|entry|mid|senior`), `work_mode` (optional, `WFO|Hybrid|Remote`), `location` (optional canonical city). Filters apply to top skills and totals.
- **FR-03 Macro metrics.**
  - `total_jobs` and `total_jobs_analyzed` for the scope.
  - `work_mode_distribution`: all 4 buckets including `Unknown`, computed with every filter **except** `work_mode`.
  - `top_cities`: top 5 by job count, excluding `Unknown` and `Other`, computed with every filter **except** `location`.
  - Freshness metadata (FR-18).
- **FR-04 Low sample guard.** `meta.low_sample_warning = true` when `total_jobs_analyzed < LOW_SAMPLE_THRESHOLD` (default 10). The UI still renders the data with a banner. With 0 analyzed jobs, lists are empty and the UI shows an empty state.
- **FR-05 Shareable URLs.** Filter state lives in URL query params. The frontend drops invalid params, rewrites the URL to valid defaults, and never sends invalid enum values to the API. The API returns `400 VALIDATION_ERROR` for invalid enums.
- **FR-06 Role discovery.** The role selector, level options, and location options come from the API (FR-15, FR-17), never hardcoded lists.

### 4.2 Skill Gap Analyzer

- **FR-07 Input.** `role_slug` (required), `skill_slugs` (0–100), `levels` (optional).
  - Guests: skills come from `localStorage`.
  - Authenticated users: skills are prefilled from `user_skills`. Editing them in the analyzer does **not** change the saved profile unless the user clicks "Simpan ke profil".
- **FR-08 Normalization.** Trim, lowercase, deduplicate. Slugs that are unknown or inactive are excluded from the calculation and returned in `ignored_skill_slugs`. This is not an error. Malformed slugs (pattern violation) return `400`.
- **FR-09 Weighted Match Score.** Let `T` = Top 15 skills of the scope (role + levels) and `U` = the user's valid skills:

  ```text
  match_score = round2( Σ demand_count(s) for s ∈ (U ∩ T)  /  Σ demand_count(s) for s ∈ T  × 100 )
  ```

  - The numerator only includes skills that are in `T`, so the score is always in `[0, 100]`.
  - If `T` is empty (0 analyzed jobs), `match_score = 0.00`, `missing_priority_skills = []`, and `low_sample_warning = true`.
  - If the role has fewer than 15 skills, `T` holds all of them.
- **FR-10 Output.**
  - `matched_skills` = `U ∩ T`.
  - `missing_priority_skills` = `T \ U`.
  - `other_owned_skills` = `U \ T` (demand may be 0; shown for context, not scored).
  - Every list is sorted by `demand_count DESC, skill_slug ASC`.
- **FR-11 Server-authoritative.** The score is always computed on the server. Clients never submit scores.

### 4.3 Role Comparison Matrix

- **FR-12 Input.** `role_a` and `role_b` (required, distinct; `role_a == role_b` → `400 SAME_ROLE`), plus optional `level`, applied to both.
- **FR-13 Categorization.** Compute the Top 20 for each role.
  - `shared_skills` = Top20(A) ∩ Top20(B).
  - `unique_to_role_a` = Top20(A) \ Top20(B), and the reverse for B.
  - Every item carries `demand_percentage_a` **and** `demand_percentage_b`. "Unique" means "not in the other role's Top 20", not "absent". The UI tooltip MUST say so.
- **FR-14 Ordering & flags.** Shared skills are sorted by `(pct_a + pct_b) DESC`; unique skills by their own role's percentage `DESC`; ties by `skill_slug ASC`. Each role object includes its own `total_jobs_analyzed` and `low_sample_warning`.

### 4.4 Reference Data & Freshness

- **FR-15 Roles.** Active roles ordered by `display_order`, with `total_jobs` and `total_jobs_analyzed` in the window.
- **FR-16 Skills.** Without `q`: all active skills (≤ 1,000). With `q` (1–50 chars): case-insensitive substring match on slug, name, or alias; max 20 results; exact and prefix matches first.
- **FR-17 Locations.** Canonical cities with `job_count` in the window, optionally scoped by `role` / `level`. Excludes `Unknown`; sorted by count `DESC`.
- **FR-18 Freshness metadata.** Every analytics response includes `meta.data_as_of`, `window_start`, `window_end`, and `data_stale`. When `data_stale` is true, the UI shows: "Data terakhir diperbarui {tanggal}".

### 4.5 Authentication

- **FR-19 Register.** Takes `email`, `password`, `full_name`. Creates the account and returns a session (auto-login). Duplicate email → `409 EMAIL_TAKEN`.
- **FR-20 Login.** A wrong email or wrong password both return `401 INVALID_CREDENTIALS`. For an unknown email, the server still runs a bcrypt compare against a dummy hash so response timing doesn't reveal whether the account exists.
- **FR-21 Session.**
  - Access token: JWT valid for 15 minutes, kept in memory only.
  - Refresh token: 32 random bytes (base64url) in cookie `sr_refresh` with `HttpOnly; Secure; SameSite=Lax; Path=/api/auth; Max-Age=604800`.
  - Session indicator: cookie `sr_session=1` with `Secure; SameSite=Lax; Path=/` and the same Max-Age. It is **not** HttpOnly and carries no secret. It only tells the frontend whether a refresh attempt is worth making.
- **FR-22 Rotation & reuse detection.** Every refresh rotates the token. Reusing a rotated token outside the grace period revokes the whole token family (§8.4).
- **FR-23 Logout.** Revokes the current token family and clears both cookies. Always returns `204`, even when the cookie is missing or invalid (idempotent).
- **FR-24 Brute-force protection.** Per-IP rate limits (NFR-05), plus a per-email throttle: 5 failed logins in 15 minutes → `429 TOO_MANY_ATTEMPTS` for that email.

### 4.6 Account & Workspace

- **FR-25 Profile.** `GET /api/me` returns the profile and saved skills. `PATCH /api/me` updates `full_name`.
- **FR-26 Change password.** Requires `current_password`. Revokes **all** of the user's refresh tokens, issues a new session to the current client, and updates `password_changed_at`.
- **FR-27 Delete account.** Requires `password`. Hard-deletes the user and cascades to all user data. Clears cookies. The UI requires a typed confirmation.
- **FR-28 Saved skills.** Replaces the full list (0–100). Unknown or inactive slugs are ignored and returned in `ignored_skill_slugs`. Inactive skills are never returned.
- **FR-29 Bookmarks.** Idempotent add/remove by role slug. The list includes role names and current job counts.
- **FR-30 History.**
  - `POST` runs the analyzer on the server and stores a snapshot: role, levels, top_n, input skills, score, lists, `data_as_of`.
  - Max 100 entries per user; when a new entry exceeds the cap, the oldest is deleted in the same transaction.
  - `GET` is paginated newest-first, with an optional `role` filter.
  - `DELETE` of another user's entry returns `404`.
- **FR-31 Progress view.** The history page charts `match_score` over time per role. It explains that the score can change because the market changed (`data_as_of` differs), not only because the user learned new skills.

### 4.7 Guest → Account Transition

- **FR-32** After login or register, check the guest skills stored in `localStorage`:
  - **Saved profile is empty:** import the guest skills automatically with `PUT /api/me/skills`.
  - **Both lists are non-empty and differ:** ask the user to choose **Gabungkan** (union), **Pakai profil tersimpan**, or **Ganti dengan yang baru**.

  After either case, delete the guest key. On logout, the server profile is **not** copied back into `localStorage`, to protect shared devices.

---

## 5. Non-Functional Requirements

- **NFR-01 Performance.**
  - Public GET endpoints and the analyzer: server-side p95 ≤ 150 ms, measured at the handler on a warm instance with a warm DB at 10 RPS. Cold starts are excluded.
  - Login and register: p95 ≤ 1.5 s, because bcrypt is CPU-bound on a 0.1-CPU instance.
  - The API and DB MUST be in the same region (Singapore).
- **NFR-02 Resources.** Stable under 512 MB RAM. Set `GOMEMLIMIT=400MiB`. Steady-state RSS target is < 300 MB.
- **NFR-03 Availability.** Best effort on the free tier. Cold starts of 30–60 s are acknowledged: the frontend shows a "Server sedang dinyalakan…" state after 5 s pending, and an external keep-warm ping hits `/api/health/live`.
- **NFR-04 Data freshness.** Normal staleness is ≤ 8 days. Above 10 days, data is flagged as stale (FR-18).
- **NFR-05 Security.**
  - Parameterized queries only (`pgx`). No string-built SQL.
  - bcrypt cost from `BCRYPT_COST` (default 12, never below 10). Passwords must be 8–72 bytes (bcrypt's input limit).
  - Refresh tokens are stored as SHA-256 hex hashes, rotated, and grouped into families (§8.4).
  - Rate limits per client IP (§8.5): general 120 req/min; `POST /api/auth/login|register` 10 req/min; `POST /api/auth/refresh` 30 req/min. A `429` carries `Retry-After`.
  - `POST /api/auth/*` requires an `Origin` header listed in `ALLOWED_ORIGINS`; otherwise → `403 FORBIDDEN_ORIGIN`.
  - No CORS middleware in production (same-origin).
  - Security headers on API and Web (§8.7, §9.6), including a CSP on the web.
  - Least-privilege DB roles (§7.1).
  - Secrets come only from env vars. `.env*` files are gitignored, except `.env.example`.
  - CI runs `govulncheck`, `pip-audit`, and `bun audit`, plus Dependabot.
- **NFR-06 Privacy (UU PDP 27/2022).**
  - Collect only email, name, password hash, skills, bookmarks, and history.
  - Publish a `/privacy` page.
  - Support self-service deletion (FR-27).
  - Never log passwords, tokens, cookies, or `Authorization` headers; log `user_id`, not email.
  - No third-party tracking cookies.
- **NFR-07 Observability.**
  - Structured JSON logs (`log/slog`) with `request_id`, method, route, status, latency_ms, and client_ip (and user_id when known).
  - `X-Request-ID` is accepted if valid (≤ 64 chars, `[A-Za-z0-9-]`); otherwise one is generated. It is echoed in the response header and in error bodies.
  - ETL metrics are recorded in `sync_logs`.
- **NFR-08 Reliability.**
  - Graceful shutdown via `signal.NotifyContext` with a 10 s timeout. The HTTP server stops first, then `pgxpool` closes.
  - HTTP timeouts as in §8.6.
  - Per-request DB deadline of 3 s (`statement_timeout`).
  - ETL source failures are isolated, so one failing source doesn't fail the run.
- **NFR-09 Scalability assumption.** One API instance. The rate limiter, login throttle, and cache are in memory. Running more than one instance REQUIRES moving them to a shared store (Postgres or Redis) first.
- **NFR-10 Compatibility.** Last 2 versions of Chrome, Edge, and Firefox; Safari 16+. Responsive down to 360 px width.
- **NFR-11 Accessibility.** WCAG 2.1 AA. Full keyboard navigation and visible focus states. Every chart has a table or text alternative. Color is never the only way information is shown.
- **NFR-12 Maintainability.**
  - Formatters and linters: `gofmt` + `golangci-lint`, `ruff`, ESLint + Prettier.
  - Generated code is committed and checked for drift in CI.
  - Service packages keep ≥ 80% line coverage.

---

## 6. REST API Contract

### 6.1 Base Path & Versioning Policy

- The base path is **`/api`** (no version segment). Today the only client is our own frontend, deployed from the same monorepo.
- **Changes must be additive:** new endpoints, new optional request fields, and new response fields are allowed. Clients MUST ignore unknown response fields.
- **Breaking changes** (removing or renaming fields, changing types or meaning) are forbidden on existing paths. Browser tabs left open still run old frontend code against the new backend, so any breaking change will hit real users.
- If a breaking change is unavoidable, add the new shape under `/api/v2/<resource>` (unversioned = v1). Keep the old path for at least 30 days with `Deprecation` and `Sunset` headers, then remove it.
- Deploy order for any API change: **backend first** (backward-compatible), then the frontend that uses it (§13.4).

### 6.2 Conventions

- **Content type:** `application/json; charset=utf-8`. Request bodies are capped at 64 KB (`413 PAYLOAD_TOO_LARGE`). Unknown request fields are ignored.
- **Naming:** query params use short names (`role`, `level`); JSON bodies use explicit names (`role_slug`, `skill_slugs`).
- **Array query params:** comma-separated (`level=intern,entry`), i.e. OpenAPI `style: form, explode: false`.
- **Status codes:** `200` OK; `201` created (register, history); `204` no body (logout, deletes, bookmark put/delete).
- **Caching:**

| Endpoint group | `Cache-Control` |
| --- | --- |
| `GET /api/roles`, `/skills`, `/locations`, `/analytics/*` | `public, max-age=60, stale-while-revalidate=300` |
| `POST /api/analyzer/skill-gap` | `no-store` (cached in-process only, §8.8) |
| `/api/auth/*`, `/api/me/*` | `no-store` |

**Success envelope:**

```json
{
  "success": true,
  "data": {},
  "meta": {}
}
```

`meta` is optional. Analytics endpoints use `AnalyticsMeta`:

```json
{
  "data_as_of": "2026-12-13T00:20:11Z",
  "window_start": "2026-09-14T00:20:11Z",
  "window_end": "2026-12-13T00:20:11Z",
  "data_stale": false,
  "total_jobs": 412,
  "total_jobs_analyzed": 398,
  "low_sample_warning": false
}
```

Paginated endpoints use `{"total": 57, "limit": 20, "offset": 0}`.

**Error envelope:**

```json
{
  "success": false,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Request validation failed",
    "details": [{ "field": "skill_slugs", "message": "must contain at most 100 items" }],
    "request_id": "6f1c2a9e-3b0d-4f7e-9a51-0c2d8e4b7a10"
  }
}
```

### 6.3 Error Catalog

| HTTP | `code` | When |
| --- | --- | --- |
| 400 | `INVALID_JSON` | Body is not valid JSON |
| 400 | `VALIDATION_ERROR` | Spec or validation-rule violation (§6.4); `details[]` lists fields |
| 400 | `SAME_ROLE` | `role_a == role_b` |
| 401 | `UNAUTHORIZED` | Missing, invalid, or wrong-signature access token; or the user no longer exists |
| 401 | `TOKEN_EXPIRED` | Access token expired → client SHOULD refresh |
| 401 | `INVALID_CREDENTIALS` | Wrong email or password; wrong `current_password` / `password` |
| 401 | `INVALID_REFRESH_TOKEN` | Refresh cookie missing, unknown, or expired |
| 401 | `TOKEN_ROTATED` | Refresh token was rotated < 30 s ago (benign race) → client retries refresh once |
| 401 | `REFRESH_TOKEN_REUSED` | Rotated token reused after the grace period → family revoked |
| 401 | `SESSION_EXPIRED` | Family absolute lifetime (30 days) exceeded |
| 403 | `FORBIDDEN_ORIGIN` | `Origin` missing or not allowed on `/api/auth/*` |
| 404 | `ROLE_NOT_FOUND` | Unknown or inactive role slug |
| 404 | `NOT_FOUND` | Unknown route, or a resource not owned by the caller |
| 409 | `EMAIL_TAKEN` | Register with an existing email |
| 413 | `PAYLOAD_TOO_LARGE` | Body > 64 KB |
| 429 | `RATE_LIMITED` | IP rate limit exceeded (`Retry-After` set) |
| 429 | `TOO_MANY_ATTEMPTS` | Per-email login throttle |
| 500 | `INTERNAL_ERROR` | Unhandled error; details only in logs |
| 503 | `SERVICE_UNAVAILABLE` | DB unreachable or timed out |

Account enumeration through `EMAIL_TAKEN` is an accepted MVP risk.

### 6.4 Validation Rules

| Field | Rule |
| --- | --- |
| `email` | Trimmed and lowercased before validation; ≤ 254 chars; basic RFC 5322 format |
| `password`, `new_password` | 8–72 **bytes** (UTF-8); not all whitespace; `new_password` ≠ `current_password` |
| `full_name` | 1–120 chars after trim |
| `role`, `role_a`, `role_b`, `role_slug` | Slug pattern; must be an active role, otherwise `404 ROLE_NOT_FOUND` |
| `skill_slugs` | 0–100 items; each matches the slug pattern (otherwise 400); unknown → ignored |
| `level` / `levels` | Subset of `intern, entry, mid, senior`; duplicates removed; empty or omitted = all levels |
| `work_mode` | One of `WFO, Hybrid, Remote` |
| `location` | 1–100 chars; matched exactly against canonical names (a non-matching value yields empty results) |
| `limit` (overview) | 5–50, default 15 |
| `limit` / `offset` (history) | `limit` 1–100 (default 20); `offset` 0–10,000 (default 0) |
| `q` (skills) | 1–50 chars |

Validation is declared in `contracts/openapi.yaml` and enforced by the OpenAPI request-validator middleware. Cross-field rules (`SAME_ROLE`, password inequality) are enforced in the service layer.

### 6.5 Endpoints

**Public (guest & authenticated)**

| Method | Path | Description | Params / body |
| --- | --- | --- | --- |
| `GET` | `/api/health/live` | Process liveness; **no DB call**; returns `{status, version}` | – |
| `GET` | `/api/health/ready` | Readiness: DB ping (1 s timeout) + schema version check | – |
| `GET` | `/api/docs` | Swagger UI for the embedded spec (`SWAGGER_ENABLED`) | – |
| `GET` | `/api/roles` | Roles + job counts in window (FR-15) | – |
| `GET` | `/api/skills` | Active skills; optional search (FR-16) | `?q=react&category=framework` |
| `GET` | `/api/locations` | Canonical cities + counts (FR-17) | `?role=swe&level=intern,entry` |
| `GET` | `/api/analytics/overview` | Dashboard data (FR-01..04) | `?role=swe&level=intern&work_mode=Remote&location=Jakarta&limit=15` |
| `GET` | `/api/analytics/compare` | Role comparison (FR-12..14) | `?role_a=data-analyst&role_b=data-scientist&level=intern` |
| `POST` | `/api/analyzer/skill-gap` | Stateless analysis (FR-07..11) | `{"role_slug":"swe","skill_slugs":["go","sql"],"levels":["intern"]}` |

**Auth** (`Origin` check; cookies scoped to `/api/auth`)

| Method | Path | Description | Body |
| --- | --- | --- | --- |
| `POST` | `/api/auth/register` | Create account + session (`201`) | `{"email","password","full_name"}` |
| `POST` | `/api/auth/login` | Create session | `{"email","password"}` |
| `POST` | `/api/auth/refresh` | Rotate the refresh token, return a new access token | – (cookie) |
| `POST` | `/api/auth/logout` | Revoke family, clear cookies (`204`) | – (cookie) |

**Protected** (`Authorization: Bearer <access_token>`)

| Method | Path | Description | Body / params |
| --- | --- | --- | --- |
| `GET` | `/api/me` | Profile + saved skills | – |
| `PATCH` | `/api/me` | Update profile | `{"full_name":"Budi Santoso"}` |
| `PUT` | `/api/me/password` | Change password; returns a new session | `{"current_password","new_password"}` |
| `POST` | `/api/me/delete` | Delete account (`204`). `POST` because proxies may strip `DELETE` bodies | `{"password"}` |
| `PUT` | `/api/me/skills` | Replace saved skills | `{"skill_slugs":["go","postgresql"]}` |
| `GET` | `/api/me/bookmarks` | List bookmarked roles | – |
| `PUT` | `/api/me/bookmarks/{role_slug}` | Bookmark (idempotent, `204`) | – |
| `DELETE` | `/api/me/bookmarks/{role_slug}` | Remove bookmark (idempotent, `204`) | – |
| `GET` | `/api/me/history` | List snapshots, newest first | `?role=swe&limit=20&offset=0` |
| `POST` | `/api/me/history` | Analyze + save snapshot (`201`) | `{"role_slug","skill_slugs","levels"}` |
| `DELETE` | `/api/me/history/{id}` | Delete own snapshot (`204`) | – |

### 6.6 Response Schemas (Examples)

`GET /api/analytics/overview?role=swe&level=intern,entry&work_mode=Remote`

```json
{
  "success": true,
  "data": {
    "role": { "slug": "swe", "name": "Software Engineer" },
    "filters": { "levels": ["intern", "entry"], "work_mode": "Remote", "location": null },
    "top_skills": [
      { "rank": 1, "skill_slug": "javascript", "skill_name": "JavaScript", "category": "language", "demand_count": 61, "demand_percentage": 55.45 }
    ],
    "work_mode_distribution": [
      { "work_mode": "WFO", "job_count": 140, "percentage": 52.24 },
      { "work_mode": "Hybrid", "job_count": 70, "percentage": 26.12 },
      { "work_mode": "Remote", "job_count": 50, "percentage": 18.66 },
      { "work_mode": "Unknown", "job_count": 8, "percentage": 2.99 }
    ],
    "top_cities": [ { "location": "Jakarta", "job_count": 21 } ]
  },
  "meta": { "...": "AnalyticsMeta (totals refer to the full scope incl. work_mode)" }
}
```

`POST /api/analyzer/skill-gap`

```json
{
  "success": true,
  "data": {
    "role": { "slug": "swe", "name": "Software Engineer" },
    "levels": ["intern"],
    "top_n": 15,
    "match_score": 42.17,
    "matched_skills": [ { "skill_slug": "sql", "skill_name": "SQL", "category": "database", "demand_count": 88, "demand_percentage": 40.37 } ],
    "missing_priority_skills": [ { "skill_slug": "javascript", "skill_name": "JavaScript", "category": "language", "demand_count": 120, "demand_percentage": 55.05 } ],
    "other_owned_skills": [ { "skill_slug": "rust", "skill_name": "Rust", "category": "language", "demand_count": 2, "demand_percentage": 0.92 } ],
    "ignored_skill_slugs": ["foo"]
  },
  "meta": { "...": "AnalyticsMeta" }
}
```

`GET /api/analytics/compare`

```json
{
  "success": true,
  "data": {
    "top_n": 20,
    "role_a": { "slug": "data-analyst", "name": "Data Analyst", "total_jobs_analyzed": 150, "low_sample_warning": false },
    "role_b": { "slug": "data-scientist", "name": "Data Scientist", "total_jobs_analyzed": 9, "low_sample_warning": true },
    "shared_skills": [ { "skill_slug": "python", "skill_name": "Python", "category": "language", "demand_percentage_a": 61.33, "demand_percentage_b": 88.89 } ],
    "unique_to_role_a": [ { "skill_slug": "tableau", "skill_name": "Tableau", "category": "tool", "demand_percentage_a": 34.0, "demand_percentage_b": 11.11 } ],
    "unique_to_role_b": []
  },
  "meta": { "data_as_of": "…", "window_start": "…", "window_end": "…", "data_stale": false }
}
```

Session (register, login, refresh, change password):

```json
{
  "success": true,
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs…",
    "token_type": "Bearer",
    "expires_in": 900,
    "user": { "id": "0b6e…", "email": "budi@example.com", "full_name": "Budi Santoso", "created_at": "2026-12-01T10:00:00Z" }
  }
}
```

`GET /api/me` → `data: { "user": {…}, "skills": [ { "slug": "go", "name": "Go", "category": "language" } ] }`

`PUT /api/me/skills` → `data: { "skills": [ … ], "ignored_skill_slugs": [ … ] }`

History item:

```json
{
  "id": 1042,
  "role": { "slug": "swe", "name": "Software Engineer" },
  "levels": ["intern"],
  "top_n": 15,
  "match_score": 42.17,
  "input_skill_slugs": ["go", "sql"],
  "matched_skills": [ { "skill_slug": "sql", "skill_name": "SQL", "demand_count": 88, "demand_percentage": 40.37 } ],
  "missing_priority_skills": [ { "skill_slug": "javascript", "skill_name": "JavaScript", "demand_count": 120, "demand_percentage": 55.05 } ],
  "data_as_of": "2026-12-13T00:20:11Z",
  "created_at": "2026-12-14T08:00:00Z"
}
```

---

## 7. Database (PostgreSQL 17 on Neon)

### 7.1 Roles & Privileges

| DB role | Used by | Privileges |
| --- | --- | --- |
| `skillradar_owner` (Neon: `neondb_owner`) | CI migrations + taxonomy seeder | Owns all objects; DDL |
| `skillradar_api` | Go API | `SELECT` on taxonomy, jobs, MVs, `goose_db_version`; CRUD on user tables |
| `skillradar_etl` | Python ETL | `SELECT` on taxonomy; CRUD on `jobs`, `job_skills`, `sync_logs`; `MAINTAIN` (refresh) on MVs |

- Migration `00003` creates `skillradar_api` and `skillradar_etl` as `NOLOGIN` roles if they don't exist. In production, enable login once with `ALTER ROLE … LOGIN PASSWORD '…'` (runbook §14).
- On a local Neon `dev` branch, using `neondb_owner` via `.env` works out of the box; enable login on `skillradar_api` / `skillradar_etl` if you want to test least-privilege roles locally too.
- The API connects through Neon's **direct** endpoint (non-`-pooler`) with a small pool (§8.6). If you switch to the pooler, verify pgx prepared-statement behavior first, or set `default_query_exec_mode=exec`.

### 7.2 Schema

```sql
-- 00001_init.sql  (goose; functions wrapped in -- +goose StatementBegin/End)

CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN NEW.updated_at = NOW(); RETURN NEW; END $$;

-- ===== taxonomy =====
CREATE TABLE roles (
    id            SERIAL PRIMARY KEY,
    slug          VARCHAR(50)  NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name          VARCHAR(100) NOT NULL,
    display_order SMALLINT     NOT NULL DEFAULT 0,
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE skills (
    id          SERIAL PRIMARY KEY,
    slug        VARCHAR(50)  NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name        VARCHAR(100) NOT NULL,
    category    VARCHAR(30)  NOT NULL CHECK (category IN
                ('language','framework','library','database','cloud','devops',
                 'data','ml','design','product','testing','tool','methodology')),
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE skill_aliases (
    id              SERIAL PRIMARY KEY,
    skill_id        INT          NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    alias           VARCHAR(100) NOT NULL,
    case_sensitive  BOOLEAN      NOT NULL DEFAULT FALSE
);
CREATE UNIQUE INDEX uq_skill_aliases_alias ON skill_aliases (LOWER(alias));

CREATE TABLE skill_implications (            -- e.g. postgresql implies sql (one level, no cycles)
    skill_id         INT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    implied_skill_id INT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    PRIMARY KEY (skill_id, implied_skill_id),
    CHECK (skill_id <> implied_skill_id)
);

-- ===== jobs & pipeline =====
CREATE TABLE jobs (
    id                BIGSERIAL PRIMARY KEY,
    external_hash     CHAR(64)     NOT NULL UNIQUE,          -- §10.3
    source_platform   VARCHAR(50)  NOT NULL,                 -- adapter that first saw it: 'google_jobs' | 'csv'
    origin_platform   VARCHAR(100),                          -- original job board, e.g. 'LinkedIn' (Google Jobs "via")
    source_job_id     VARCHAR(255),
    source_url        TEXT,
    title             VARCHAR(255) NOT NULL,
    company           VARCHAR(150) NOT NULL,
    role_id           INT          NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    experience_level  VARCHAR(10)  NOT NULL DEFAULT 'unknown'
                      CHECK (experience_level IN ('intern','entry','mid','senior','unknown')),
    location          VARCHAR(100) NOT NULL DEFAULT 'Unknown',  -- canonical city | 'Other' | 'Unknown'
    location_raw      VARCHAR(255),
    work_mode         VARCHAR(10)  NOT NULL DEFAULT 'Unknown'
                      CHECK (work_mode IN ('WFO','Hybrid','Remote','Unknown')),
    description       TEXT,                                   -- internal only, never exposed by API; nulled by retention
    description_hash  CHAR(64),
    posted_at         TIMESTAMPTZ,
    first_seen_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    last_seen_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CHECK (last_seen_at >= first_seen_at)
);

CREATE TABLE job_skills (
    job_id    BIGINT NOT NULL REFERENCES jobs(id)   ON DELETE CASCADE,
    skill_id  INT    NOT NULL REFERENCES skills(id) ON DELETE RESTRICT,
    PRIMARY KEY (job_id, skill_id)
);

CREATE TABLE sync_logs (
    id               BIGSERIAL PRIMARY KEY,
    started_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at      TIMESTAMPTZ,                       -- set when the run ends (was DEFAULT NOW() in v1.3: bug)
    status           VARCHAR(10) NOT NULL DEFAULT 'running'
                     CHECK (status IN ('running','success','partial','failed')),
    jobs_fetched     INT NOT NULL DEFAULT 0,
    jobs_inserted    INT NOT NULL DEFAULT 0,
    jobs_updated     INT NOT NULL DEFAULT 0,
    jobs_skipped     INT NOT NULL DEFAULT 0,             -- unclassified / non-Indonesia / invalid
    jobs_reprocessed INT NOT NULL DEFAULT 0,
    mv_refreshed     BOOLEAN NOT NULL DEFAULT FALSE,
    source_stats     JSONB NOT NULL DEFAULT '{}'::jsonb, -- per source: fetched, failed, error
    error_message    TEXT
);

-- ===== users & workspace =====
CREATE TABLE users (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email                VARCHAR(254) NOT NULL UNIQUE CHECK (email = LOWER(email)),
    password_hash        VARCHAR(100) NOT NULL,
    full_name            VARCHAR(120) NOT NULL,
    password_changed_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TABLE refresh_tokens (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id          UUID        NOT NULL,
    token_hash         CHAR(64)    NOT NULL UNIQUE,     -- SHA-256 hex of the raw token
    expires_at         TIMESTAMPTZ NOT NULL,            -- min(now + 7d, family_expires_at)
    family_expires_at  TIMESTAMPTZ NOT NULL,            -- family creation + 30d (absolute)
    revoked_at         TIMESTAMPTZ,
    revoked_reason     VARCHAR(20) CHECK (revoked_reason IN
                       ('rotated','logout','reuse_detected','password_changed')),
    replaced_by        UUID REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_skills (
    user_id   UUID        NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
    skill_id  INT         NOT NULL REFERENCES skills(id) ON DELETE RESTRICT,
    added_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, skill_id)
);

CREATE TABLE user_bookmarks (
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id    INT         NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE user_analysis_history (
    id                       BIGSERIAL PRIMARY KEY,
    user_id                  UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id                  INT          NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    levels                   TEXT[]       NOT NULL DEFAULT '{}',   -- empty = all levels
    top_n                    SMALLINT     NOT NULL,
    match_score              NUMERIC(5,2) NOT NULL CHECK (match_score BETWEEN 0 AND 100),
    input_skill_slugs        TEXT[]       NOT NULL,
    matched_skills           JSONB        NOT NULL,  -- [{skill_slug, skill_name, demand_count, demand_percentage}]
    missing_priority_skills  JSONB        NOT NULL,  -- same item shape
    data_as_of               TIMESTAMPTZ  NOT NULL,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_roles_updated_at  BEFORE UPDATE ON roles  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_skills_updated_at BEFORE UPDATE ON skills FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_users_updated_at  BEFORE UPDATE ON users  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ===== indexes =====
CREATE INDEX idx_jobs_role_last_seen    ON jobs (role_id, last_seen_at DESC);
CREATE INDEX idx_jobs_last_seen         ON jobs (last_seen_at);
CREATE INDEX idx_job_skills_skill       ON job_skills (skill_id);
CREATE INDEX idx_refresh_tokens_user    ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_family  ON refresh_tokens (family_id);
CREATE INDEX idx_history_user_created   ON user_analysis_history (user_id, created_at DESC);
```

### 7.3 Materialized Views & Refresh

```sql
-- 00002_analytics_mvs.sql
CREATE MATERIALIZED VIEW mv_analytics_window AS
SELECT 1 AS id, NOW() AS window_end, NOW() - INTERVAL '90 days' AS window_start;
CREATE UNIQUE INDEX uq_mv_analytics_window ON mv_analytics_window (id);

CREATE MATERIALIZED VIEW mv_job_stats AS
WITH active AS (
    SELECT j.id, j.role_id, j.experience_level, j.work_mode, j.location,
           EXISTS (SELECT 1 FROM job_skills js
                   JOIN skills s ON s.id = js.skill_id AND s.is_active
                   WHERE js.job_id = j.id) AS has_skills
    FROM jobs j CROSS JOIN mv_analytics_window w
    WHERE j.last_seen_at BETWEEN w.window_start AND w.window_end
)
SELECT role_id, experience_level, work_mode, location,
       COUNT(*)::INT                         AS job_count,
       COUNT(*) FILTER (WHERE has_skills)::INT AS analyzed_job_count
FROM active
GROUP BY role_id, experience_level, work_mode, location;
CREATE UNIQUE INDEX uq_mv_job_stats ON mv_job_stats (role_id, experience_level, work_mode, location);

CREATE MATERIALIZED VIEW mv_skill_demand AS
SELECT j.role_id, j.experience_level, js.skill_id, COUNT(*)::INT AS demand_count
FROM jobs j
JOIN job_skills js ON js.job_id = j.id
JOIN skills s      ON s.id = js.skill_id AND s.is_active
CROSS JOIN mv_analytics_window w
WHERE j.last_seen_at BETWEEN w.window_start AND w.window_end
GROUP BY j.role_id, j.experience_level, js.skill_id;
CREATE UNIQUE INDEX uq_mv_skill_demand ON mv_skill_demand (role_id, experience_level, skill_id);
```

**Refresh rules**

- The ETL refreshes all three MVs **in one transaction**, in dependency order. Readers keep seeing the previous snapshot until commit, and all three MVs share the same `NOW()`.

  ```sql
  BEGIN;
  REFRESH MATERIALIZED VIEW CONCURRENTLY mv_analytics_window;
  REFRESH MATERIALIZED VIEW CONCURRENTLY mv_job_stats;
  REFRESH MATERIALIZED VIEW CONCURRENTLY mv_skill_demand;
  COMMIT;
  ```

- Refresh only when ≥ 1 source succeeded in the run. Otherwise the window would slide forward with no new data, and the numbers would shrink.
- Demand percentages are computed **at query time** from summed counts, so any combination of levels is exact.
- Changing an MV definition requires `DROP … CASCADE`, recreating **all** dependent MVs and indexes, and re-granting, all in one migration.

### 7.4 Query Routing (`analytics_repo.go`)

Every query first reads `window_start` / `window_end` from `mv_analytics_window` (cached for 60 s).

| Need | Source |
| --- | --- |
| Totals, work-mode distribution, top cities, locations, role counts | `mv_job_stats` (always; every filter combination is just a `SUM … WHERE`) |
| Top skills, no `work_mode` / `location` filter (dashboard, analyzer, compare) | `mv_skill_demand` summed over the selected levels |
| Top skills **with** `work_mode` or `location` filter | Live aggregation (below) |

```sql
-- live filtered top skills; same window and same filter semantics as the MVs
SELECT s.slug, s.name, s.category, COUNT(*)::INT AS demand_count
FROM jobs j
JOIN job_skills js ON js.job_id = j.id
JOIN skills s      ON s.id = js.skill_id AND s.is_active
WHERE j.role_id = $1
  AND j.last_seen_at BETWEEN $2 AND $3                          -- window_start, window_end
  AND ($4::text   IS NULL OR j.work_mode = $4)
  AND ($5::text   IS NULL OR j.location  = $5)
  AND ($6::text[] IS NULL OR j.experience_level = ANY($6))
GROUP BY s.slug, s.name, s.category
ORDER BY demand_count DESC, s.slug ASC
LIMIT $7;
```

Integration tests MUST show that the live query (with no work_mode/location) returns exactly the MV result (§12.2).

### 7.5 Migrations

- **Tool:** `goose`, SQL files in `apps/api/migrations/NNNNN_name.sql` with `-- +goose Up` / `Down`.
- **Who runs them:** the `deploy-api.yml` CI job, using the owner role, **before** the new API is deployed. The API never runs DDL.
- **Version check:** the API embeds the migration directory and refuses to start (exit 1) if `goose_db_version` is lower than its highest migration. The ETL has its own `MIN_SCHEMA_VERSION` constant.
- **Rules:**
  - Never edit an applied migration.
  - Use expand → deploy → contract. A migration MUST be compatible with the currently running API and ETL.
  - `Down` migrations exist for local dev only.
  - Grants live in a migration (`00003_grants.sql`).

```sql
-- 00003_grants.sql
GRANT USAGE ON SCHEMA public TO skillradar_api, skillradar_etl;
GRANT SELECT ON roles, skills, skill_aliases, skill_implications, jobs, job_skills, sync_logs,
                mv_analytics_window, mv_job_stats, mv_skill_demand, goose_db_version TO skillradar_api;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, refresh_tokens, user_skills,
                user_bookmarks, user_analysis_history TO skillradar_api;
GRANT USAGE ON SEQUENCE user_analysis_history_id_seq TO skillradar_api;

GRANT SELECT ON roles, skills, skill_aliases, skill_implications, goose_db_version TO skillradar_etl;
GRANT SELECT, INSERT, UPDATE, DELETE ON jobs, job_skills, sync_logs TO skillradar_etl;
GRANT USAGE ON SEQUENCE jobs_id_seq, sync_logs_id_seq TO skillradar_etl;
GRANT MAINTAIN ON mv_analytics_window, mv_job_stats, mv_skill_demand TO skillradar_etl;  -- PG17+
```

### 7.6 Data Retention

| Data | Retention |
| --- | --- |
| `jobs` rows | Kept indefinitely (small; needed for future trend analysis) |
| `jobs.description` | Set to `NULL` once `last_seen_at < NOW() − 120 days` (ETL step) |
| `refresh_tokens` | On login/refresh, delete that user's rows that are expired or revoked > 1 day ago |
| `user_analysis_history` | Max 100 per user (FR-30) |
| `sync_logs` | Kept indefinitely |
| User data | Deleted immediately on account deletion (cascade) |

---

## 8. Backend (`apps/api/`)

### 8.1 Directory Structure

```text
apps/api/
├── cmd/
│   ├── api/main.go              # config → pool → schema check → router → serve → graceful shutdown
│   └── seed/main.go             # taxonomy upsert from YAML; --with-dummy-jobs (refused when APP_ENV=production)
├── internal/
│   ├── api/
│   │   ├── oapi-codegen.yaml    # generator config (gin-server, models, embedded-spec)
│   │   └── api.gen.go           # GENERATED (committed) — do not edit
│   ├── config/config.go         # env parsing + fail-fast validation
│   ├── database/
│   │   ├── postgres.go          # pgxpool setup, RuntimeParams
│   │   └── schema.go            # embedded migrations → required version check
│   ├── model/                   # domain types, sentinel errors
│   ├── repository/
│   │   ├── analytics_repo.go    # window, MV vs live routing (§7.4)
│   │   ├── reference_repo.go    # roles, skills, locations
│   │   ├── user_repo.go         # users, skills, bookmarks, history
│   │   └── token_repo.go        # refresh token families
│   ├── service/
│   │   ├── analytics_service.go
│   │   ├── analyzer_service.go  (+ _test.go)
│   │   ├── compare_service.go   (+ _test.go)
│   │   ├── auth_service.go      (+ _test.go)
│   │   └── user_service.go
│   ├── handler/
│   │   ├── server.go            # implements generated ServerInterface
│   │   └── errors.go            # single place: domain error → HTTP status + code
│   ├── middleware/
│   │   ├── request_id.go  logger.go  recover.go  body_limit.go
│   │   ├── client_ip.go   ratelimit.go  origin_check.go
│   │   ├── auth.go        security_headers.go  openapi_validator.go
│   └── cache/lru.go             # bounded in-process response cache
├── migrations/                  # goose SQL files (embedded for the version check)
├── Dockerfile
├── Makefile                     # run, test, lint, gen, migrate, seed
├── .golangci.yml
├── go.mod / go.sum
└── .env.example
```

### 8.2 Engineering Standards

- **Go:** latest stable (≥ 1.24), pinned with `go`/`toolchain` in `go.mod`. Gin in release mode in production.
- **Contract-first:** handlers implement the `oapi-codegen` `ServerInterface`. Request validation uses the kin-openapi validator middleware, whose errors are mapped to `VALIDATION_ERROR` with `details[]`. Swagger UI at `/api/docs` serves the embedded spec.
- **DB:** `pgx/v5` + `pgxpool`; `sqlc` optional. Pass `c.Request.Context()` down every layer.
- **Errors:** repositories and services return sentinel or typed errors. Only `handler/errors.go` maps them to HTTP. `500` bodies never include internal messages.
- **JWT:** `golang-jwt/jwt/v5`, HS256, with an explicit `alg` check in the keyfunc. Claims: `sub` (user UUID), `iat`, `exp`, `iss`, `aud`. Leeway 30 s. `JWT_SECRET` must be ≥ 32 random bytes.
  - The auth middleware does not hit the DB. Handlers that load the user return `401 UNAUTHORIZED` if the user no longer exists.
  - Accepted risk: an access token stays valid for up to 15 minutes after logout or a password change.
- **Lint:** `golangci-lint` with errcheck, govet, staticcheck, gosec, revive, bodyclose.
- **Libraries:** gin, pgx/v5, golang-jwt/v5, x/crypto/bcrypt, oapi-codegen runtime, kin-openapi, x/time/rate, hashicorp/golang-lru/v2, testify, testcontainers-go (or a CI service container).

### 8.3 Config (fail fast at startup)

The API exits non-zero if a required variable is missing, if `JWT_SECRET` is shorter than 32 bytes, or if `PROXY_SHARED_SECRETS` is empty while `APP_ENV=production`. Full list in §13.3.

### 8.4 Refresh Token Rotation

1. **Issue (login, register, password change):** generate a random token and a new `family_id`. Set `family_expires_at = now + 30d` and `expires_at = min(now + 7d, family_expires_at)`. Store the SHA-256 hash and set both cookies.
2. **Refresh:** hash the cookie value, then in one transaction:

   ```sql
   UPDATE refresh_tokens
      SET revoked_at = NOW(), revoked_reason = 'rotated', replaced_by = $new_id
    WHERE token_hash = $hash AND revoked_at IS NULL AND expires_at > NOW()
   RETURNING user_id, family_id, family_expires_at;
   ```

   - **1 row updated:** insert the new token in the same family and return the session.
   - **0 rows:** look the token up.
     - Not found, or expired → `INVALID_REFRESH_TOKEN`, or `SESSION_EXPIRED` if `family_expires_at` has passed.
     - Revoked as `rotated` within the last 30 s → `TOKEN_ROTATED`. Do not revoke the family; this is a benign concurrent refresh.
     - Revoked otherwise, or rotated more than 30 s ago → revoke the whole family (`reuse_detected`), log a security warning, return `REFRESH_TOKEN_REUSED`.
   - Every failure clears both cookies, **except** `TOKEN_ROTATED`, where the browser already holds the newer cookie.
3. **Logout:** revoke all non-revoked tokens in the family (`logout`) and clear the cookies.
4. **Password change / account deletion:** revoke every token of the user (`password_changed`), or let the cascade delete them.

### 8.5 Client IP & Rate Limiting

- **Proxied requests:** if `X-Proxy-Secret` matches one of `PROXY_SHARED_SECRETS` (constant-time compare), the client IP is `X-Client-IP`.
- **Direct requests** (no or invalid secret, e.g. the uptime monitor): client IP = the `X-Forwarded-For` entry at position `len − TRUSTED_PROXY_HOPS`. Render = 1, local = 0 (remote address).
- **Limiter:** in-memory token bucket per `(ip, rule)` using `x/time/rate`. A janitor evicts entries idle for more than 10 minutes, and the map is capped at 50,000 keys.
- **Login throttle:** in-memory per lowercased email, 5 failures per 15-minute sliding window.

> [!WARNING]
> A wrong IP strategy makes all users share one bucket, causing global `429`s. Verify distinct IPs in the logs before launch (§15).

### 8.6 HTTP Server & DB Pool

| Setting | Value |
| --- | --- |
| `ReadHeaderTimeout` / `ReadTimeout` / `WriteTimeout` / `IdleTimeout` | 5 s / 10 s / 15 s / 60 s |
| Shutdown timeout | 10 s (Render sends SIGTERM with a 30 s grace period) |
| `pgxpool` `MaxConns` / `MinConns` | 5 / 0 (`MinConns 0` lets Neon scale to zero) |
| `MaxConnIdleTime` / `MaxConnLifetime` | 2 min / 30 min |
| Connect timeout | 10 s (covers Neon wake-up) |
| `RuntimeParams` | `statement_timeout=3000`, `application_name=skillradar-api` |

### 8.7 Security Headers (API)

`X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Cache-Control` per §6.2. HSTS is set by the platforms.

### 8.8 In-Process Cache

- Bounded LRU: 1,000 entries, 15-minute TTL.
- Keys are the endpoint plus normalized params (sorted levels, lowercased) plus `window_end`, so a new ETL refresh invalidates everything automatically.
- Caches: overview, compare, roles, skills, locations, and the analyzer's Top-N lookup per scope. User data is never cached.

### 8.9 Docker

- Multi-stage build: `golang:<ver>-alpine` builds with `CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w -X main.version=$GIT_SHA"`.
- Runtime image: `gcr.io/distroless/static-debian12:nonroot` (includes CA certs for Neon TLS). Import `time/tzdata` so timezone data is embedded.
- Image < 20 MB, `EXPOSE 8080`. No `HEALTHCHECK`; the platform probes `/api/health/live`.

---

## 9. Frontend (`apps/web/`)

### 9.1 Stack

| Concern | Choice |
| --- | --- |
| Framework | Next.js (latest stable, App Router), React 19, TypeScript `strict` |
| Package manager / runtime | Bun (pinned via `packageManager` + `.bun-version`) |
| Styling / UI | Tailwind CSS, `shadcn/ui`, `lucide-react` |
| Charts | Recharts, with an accessible table alternative per chart |
| API types / client | `openapi-typescript` → `src/types/api.gen.ts` (committed); `openapi-fetch` client |
| Server state | `@tanstack/react-query` v5 (`staleTime` 5 min for analytics) |
| Client / auth state | `zustand` (in-memory access token + user) |
| Forms | `react-hook-form` + `zod` (rules mirror §6.4) |
| URL state | `nuqs` |
| Tests | Vitest + Testing Library; Playwright for smoke E2E |

### 9.2 Directory Structure

```text
apps/web/
├── src/
│   ├── proxy.ts                        # /api/* → BACKEND_URL rewrite + headers (middleware.ts on Next < 16)
│   ├── app/
│   │   ├── layout.tsx                  # providers, Toaster, session bootstrap
│   │   ├── not-found.tsx  error.tsx  globals.css  robots.ts  sitemap.ts
│   │   ├── (public)/
│   │   │   ├── layout.tsx
│   │   │   ├── page.tsx                # Dashboard
│   │   │   ├── analyzer/page.tsx
│   │   │   ├── compare/page.tsx
│   │   │   └── privacy/page.tsx
│   │   ├── (auth)/login/page.tsx  (auth)/register/page.tsx
│   │   └── (workspace)/                # noindex; client-side guard
│   │       ├── layout.tsx
│   │       ├── profile/page.tsx        # saved skills
│   │       ├── bookmarks/page.tsx
│   │       ├── history/page.tsx        # progress chart + list
│   │       └── settings/page.tsx       # name, password, delete account
│   ├── components/ui/  components/layout/  components/shared/
│   │   # shared: EmptyState, LowSampleBanner, StaleDataBanner, ColdStartNotice, ErrorFallback, ChartTable
│   ├── features/analytics/  analyzer/  compare/  auth/  workspace/   # api.ts, hooks.ts, components/
│   ├── lib/
│   │   ├── api-client.ts               # openapi-fetch + auth middleware (§9.4)
│   │   ├── guest-storage.ts            # versioned localStorage (§9.5)
│   │   └── query-client.ts  utils.ts
│   └── types/api.gen.ts                # GENERATED — do not edit
├── next.config.ts  tsconfig.json  vitest.config.ts  playwright.config.ts
└── .env.example
```

> [!IMPORTANT]
> `src/app/api/**` route handlers are **forbidden**. The `/api` namespace belongs to the Go backend via the proxy.

### 9.3 Proxy (`proxy.ts`)

- Matcher: `/api/:path*`.
- Rewrite to `${BACKEND_URL}${pathname}${search}`.
- Set request headers:
  - `X-Proxy-Secret` = the first value of `PROXY_SHARED_SECRETS`.
  - `X-Client-IP` from `ipAddress(request)` (`@vercel/functions`), falling back to `x-real-ip` / `127.0.0.1` locally.
  - Any client-supplied values of these headers are overwritten.
- Pass `Set-Cookie` through unchanged. Cookies carry no `Domain` attribute, so they bind to the frontend origin.

### 9.4 Auth & API Client

- **Access token:** kept only in zustand memory, never in `localStorage` or `sessionStorage`.
- **Bootstrap:** on app load, call `POST /api/auth/refresh` **only if** the `sr_session` cookie exists. Guests never touch `/api/auth`, so they never hit its rate limit.
- **401 handling:**
  - `TOKEN_EXPIRED` → refresh, then retry the original request once.
  - Any other 401 on a protected call → clear the session.
  - Never refresh in response to a failed `/api/auth/*` call (no loops).
- **Single-flight refresh:**
  - Within a tab: one shared promise for concurrent callers.
  - Across tabs: wrap the refresh in `navigator.locks.request('sr-refresh', …)`.
  - On `TOKEN_ROTATED`, retry the refresh once; the cookie jar already holds the newer token.
- **Refresh failure:** clear the session and keep guest data intact. Redirect to `/login?next=…` only on workspace routes.
- **Workspace guard:** show a skeleton while bootstrapping. Real authorization is the API's `401`.
- **Logout:** call the API, clear zustand state, clear the React Query cache for `me/*`.

### 9.5 Guest Persistence

- Key `skillradar:guest`, value `{ "schema": 1, "skill_slugs": [...], "updated_at": "…" }`.
- Unknown schema or corrupted JSON → discard silently.
- Slugs reported in `ignored_skill_slugs` are removed from storage.
- On login: FR-32.

### 9.6 UI, Security & Quality Standards

- **States:** every data view has skeleton loading (`animate-pulse`), empty, error (with retry), low-sample, stale-data, and cold-start (> 5 s pending) states. A `429` shows a toast with the retry time.
- **Inputs:** skill search is debounced by 300 ms, filtering client-side over the cached `/api/skills` list. Multi-select chips with keyboard support.
- **URL sync:** dashboard and compare filters live in the URL (FR-05).
- **CSP:** nonce-based, following the official Next.js pattern, via `proxy.ts`. Minimum policy: `default-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'`. Also send `X-Content-Type-Options: nosniff` and `Referrer-Policy: strict-origin-when-cross-origin`.
- **SEO:** public pages have metadata and OG tags; `sitemap.ts` lists public routes only; workspace and auth pages are `noindex`.
- **Performance:** Lighthouse mobile ≥ 85 on public pages; LCP < 2.5 s on 4G.
- **Copy:** the register page states that password reset isn't available yet (§1.4). The footer links to `/privacy` and attributes data to public job postings.

---

## 10. Data Pipeline (`pipeline/`)

### 10.1 Sources & Compliance

Every source is an adapter implementing `fetch() -> Iterable[RawPosting]`. A source is accepted only if:

1. Access uses an official API, a licensed data provider, a feed, or pages allowed by `robots.txt` **and** the site's ToS. No login-walled content and no CAPTCHA or anti-bot bypassing.
2. Requests are rate-limited, with retries and exponential backoff on `5xx`/`429`.
3. Postings are located in Indonesia, or are remote roles open to Indonesia.
4. Each posting provides at least title, company, and description (location is optional).

Each source is registered in `pipeline/SOURCES.md` with its access method, ToS review date, and owner.

**Active sources**

| Adapter | `source_platform` | Access | Notes |
| --- | --- | --- | --- |
| `google_jobs` | `google_jobs` | SerpApi `engine=google_jobs` (`gl=id`, `hl=en`, `location=Indonesia`), paginated with `next_page_token` | Google Jobs aggregates LinkedIn, JobStreet, Glints, Kalibrr, company career pages, etc. The `via` field is stored as `origin_platform`, so LinkedIn-originated postings stay identifiable. Queries come from `search_queries` in `roles.yaml`. Budget: `ETL_MAX_SEARCHES_PER_RUN` (default 25, ≈ 10 postings per search) to stay within the SerpApi plan quota. |
| `csv` | `csv` | Manually curated CSV | Bootstraps the initial 500–1,000 postings and serves as a manual fallback. |

**Excluded:** scraping LinkedIn directly (its User Agreement prohibits automated collection; LinkedIn won its breach-of-contract claim against hiQ in 2022) and scraping Google Search result pages (Google's ToS forbid automated queries, and they're protected by CAPTCHAs). LinkedIn content is covered through Google Jobs instead. A direct LinkedIn adapter is only allowed through an official LinkedIn partner API.

**Field mapping (`google_jobs`):** `job_id` → `source_job_id`; `title`; `company_name` → `company`; `location` → `location_raw`; `description`; `via` → `origin_platform`; `detected_extensions.work_from_home` → work-mode hint `Remote`; `detected_extensions.schedule_type` (e.g. `Internship`) → level hint; `detected_extensions.posted_at` → relative posted date; `apply_options[].link` (the origin platform's link first) → `source_url`.

> [!NOTE]
> SerpApi request URLs contain the API key, so the HTTP client's request logging MUST stay at `WARNING` or above.

### 10.2 Run Sequence (`python -m skillradar_etl run`)

1. **Preflight:** check `goose_db_version ≥ MIN_SCHEMA_VERSION`. Mark `running` rows older than 2 hours as `failed`. Insert a new `sync_logs` row with status `running`.
2. **Load taxonomy:** roles, skills, aliases, and implications from the DB; location, level, and work-mode rules from `data/taxonomy/*.yaml`.
3. **Fetch & normalize** per source (isolated try/except). Drop non-Indonesia, unclassifiable, and invalid postings, counting them in `jobs_skipped`.
4. **Upsert** in batches of 200, one transaction per batch (§10.3).
5. **Reprocess the active window:** for every job with `last_seen_at ≥ NOW() − 90 days` that has a description:
   - recompute role, level, and work mode, then skills;
   - replace `job_skills` in batched transactions;
   - delete jobs that no longer match any role.

   This applies taxonomy edits retroactively without version tracking.
6. **Retention:** set `description = NULL` where `last_seen_at < NOW() − 120 days`.
7. **Refresh MVs** in one transaction (§7.3), only if ≥ 1 source succeeded.
8. **Finalize** `sync_logs` with status, counts, `source_stats`, `finished_at`, and `mv_refreshed`.
   - Status is `success` when all sources succeeded, `partial` when some did, `failed` when none did or an error was fatal.
   - Exit code is `1` for `partial` or `failed`, so GitHub emails the maintainer.

Other CLI commands:

- `run --source <name> --dry-run`: fetch and normalize only; no DB writes.
- `reextract`: steps 5–8 only. Run it after taxonomy changes.
- `import-csv <path>`
- `validate-taxonomy`

### 10.3 Normalization & Dedup

- **Text normalization** (titles, keywords): Unicode NFKC → lowercase → replace `/ - _ |` with spaces → collapse whitespace. Keywords in the YAML files are normalized the same way and matched on word boundaries.
- **Company normalization:** remove punctuation; strip legal forms (`pt`, `cv`, `tbk`, `persero`, `ltd`, `inc`, `pte`, `corp`); collapse spaces.
- **Hash:**

  ```text
  external_hash = sha256_hex( company_norm + "|" + title_norm + "|" + canonical_city )
  ```

  Bracketed suffixes in titles (e.g. `(Remote)`, `[Urgent]`) are removed before hashing.
- Remapping an existing location variant changes its hashes. The resulting duplicates age out within 90 days, but avoid remapping without a reason.
- **Upsert:**

  ```sql
  INSERT INTO jobs (...) VALUES (...)
  ON CONFLICT (external_hash) DO UPDATE SET
      last_seen_at     = GREATEST(jobs.last_seen_at, EXCLUDED.last_seen_at),
      source_url       = COALESCE(EXCLUDED.source_url, jobs.source_url),
      description      = COALESCE(EXCLUDED.description, jobs.description),
      description_hash = COALESCE(EXCLUDED.description_hash, jobs.description_hash),
      posted_at        = COALESCE(jobs.posted_at, EXCLUDED.posted_at),
      work_mode        = CASE WHEN jobs.work_mode = 'Unknown' THEN EXCLUDED.work_mode ELSE jobs.work_mode END,
      location_raw     = COALESCE(jobs.location_raw, EXCLUDED.location_raw)
  RETURNING (xmax = 0) AS inserted;
  ```

### 10.4 Classification Rules (`data/taxonomy/*.yaml`)

**Role:** title only. Rules are evaluated in priority order and the first match wins. Per-role `exclude` keywords veto a match. No match → skip.

| Priority | Role | Include keywords (examples, extend in YAML) | Exclude |
| --- | --- | --- | --- |
| 1 | `ui-ux` | ui ux, ui designer, ux designer, product designer, ux researcher, desainer ui | graphic designer |
| 2 | `data-scientist` | data scientist, machine learning, ml engineer, ai engineer, deep learning | – |
| 3 | `data-analyst` | data analyst, analis data, business intelligence, bi analyst, product analyst, analytics engineer, analytics | sales analytics |
| 4 | `pm` | product manager, product management, associate product manager, apm, product owner | – |
| 5 | `swe` | software engineer, software developer, backend, frontend, fullstack / full stack, web developer, mobile developer, android developer, ios developer, flutter developer, react developer, golang, programmer, pengembang perangkat lunak | business developer, business development, sales engineer |

**Experience level:** title keywords first, then the description; the first match wins.

1. `intern`: intern, internship, magang, kerja praktik, pkl, mbkm.
2. `senior`: senior, sr, lead, principal, staff engineer, head of.
3. `entry`: junior, jr, entry level, fresh graduate, fresh grad, lulusan baru, graduate program, management trainee.
4. `mid`: mid level, middle, intermediate.
5. If none of the above match, use a years-of-experience regex on the description (e.g. `2-4 tahun`, `3+ years`) on the minimum years: 0–1 → `entry`, 2–4 → `mid`, ≥ 5 → `senior`.
6. Otherwise → `unknown`.

`manager` is **not** a level keyword (it would clash with `product manager`).

**Work mode:** the source's structured field is used first, then the title, then the description.

| Value | Keywords |
| --- | --- |
| `Remote` | remote, wfh, wfa, work from home, work from anywhere, fully remote |
| `Hybrid` | hybrid |
| `WFO` | on site / onsite, wfo, work from office |
| `Unknown` | no match |

If both `remote` and `hybrid` appear, the result is `Hybrid`.

**Location:**

- Map to canonical cities: Jakarta, Bandung, Surabaya, Yogyakarta, Semarang, Malang, Tangerang, Bekasi, Depok, Bogor, Denpasar, Medan, Makassar, Batam, Palembang. Extend in YAML. Examples:
  - `Jakarta Selatan`, `South Jakarta`, `DKI Jakarta` → Jakarta
  - `Tangerang Selatan`, `BSD` → Tangerang
  - `Kota Bandung` → Bandung
- A non-empty value that doesn't match → `Other`. Empty → `Unknown`.
- A location like `Remote` or `Indonesia` → location `Unknown`, and work mode set to `Remote` if it is still unknown.

### 10.5 Skill Extraction

- **Input text:** title + description + any source skill tags. Strip HTML, apply NFKC, collapse whitespace.
- **Matching:** two compiled regexes (case-insensitive aliases and case-sensitive aliases). Aliases are sorted **longest first** and scanned without overlaps, so `react native` wins over `react`.
- **Boundaries:** `(?<![\w+#.])` before and `(?![\w+#])` after. This correctly handles `C++`, `C#`, `.NET`, `Node.js`, `Java` vs `JavaScript`, and `SQL` vs `MySQL`.
- **Ambiguous names:** skills whose bare names are common words or letters (`go`, `r`, `c`, …) MUST NOT have bare aliases. Use explicit forms only:
  - Go: `golang`, `go lang`, `go programming`
  - R: `r programming`, `bahasa r`, `rstudio`
  - C: `c programming`, `bahasa c`, `ansi c`

  Aliases shorter than 3 chars MUST be `case_sensitive`. `validate-taxonomy` enforces both rules.
- **Implications:** add implied skills (one level, e.g. `postgresql` → `sql`, `nextjs` → `react`). Cycles are rejected by validation.
- **Scope:** hard skills only (categories in §7.2).

---

## 11. Taxonomy & Seeding

- **Source of truth:** `data/taxonomy/*.yaml`, reviewed in PRs.
- **Seeder** (`go run ./cmd/seed --taxonomy ../../data/taxonomy`):
  - Runs in `deploy-api.yml` after migrations, as the owner role.
  - Roles and skills: `INSERT … ON CONFLICT (slug) DO UPDATE SET name, category, display_order, is_active = TRUE`. Slugs absent from the YAML are set to `is_active = FALSE`, never deleted (FKs from user data).
  - Aliases and implications: full sync per skill (upsert listed rows, delete unlisted ones). An alias that collides across skills makes the seeder exit 1.
  - Idempotent: running it twice produces no changes.
- **Renaming a skill slug:** add the old slug as an alias of the new skill. Guest `localStorage` still holding the old slug goes through FR-08 (ignored + reported).
- **Dev data:** `--with-dummy-jobs` inserts 200 synthetic jobs spread across roles, levels, work modes, and cities, then refreshes the MVs. It is refused when `APP_ENV=production`.
- **Initial size:** 5 roles; ~80–150 skills with aliases.

---

## 12. Testing Strategy

### 12.1 Go Unit Tests (`testing` + `testify`)

- **Analyzer:**
  - 100% when the user owns all Top 15.
  - 0% for an empty list or non-overlapping skills.
  - Duplicate slugs are deduplicated.
  - Owned skills outside the Top N don't raise the score (it stays ≤ 100).
  - Zero-job role → `0.00`, no panic, `low_sample_warning`.
  - Roles with fewer than 15 skills.
  - Deterministic tie-break at rank 15.
  - Unknown slugs → `ignored_skill_slugs`.
  - Level filter changes Top N.
  - Rounding to 2 decimals.
- **Compare:** `SAME_ROLE`; Top 20 set math; both percentages present; sort order.
- **Auth:**
  - Password of 73 bytes rejected.
  - Email case-insensitive.
  - Dummy-hash path on unknown email.
  - Rotation happy path.
  - Reuse within 30 s → `TOKEN_ROTATED` with the family intact.
  - Reuse after 30 s → family revoked.
  - Family past 30 days → `SESSION_EXPIRED`.
  - Password change revokes all tokens.
- **Middleware:** client IP with a valid, invalid, or missing proxy secret; hop counting; Origin check; rate limit buckets and eviction; body limit; error envelope mapping.

### 12.2 Go Integration Tests (real Postgres 17)

Run with a CI service container or testcontainers:

- Migrations up from zero; schema version check passes and fails correctly.
- Seeder idempotency (two runs → same counts) and edits applied on the second run.
- MV refresh inside a single transaction.
- **Consistency:**
  - The live top-skills query with no work_mode/location filter equals the MV result.
  - The sum of `work_mode_distribution` equals `total_jobs`.
  - Jobs outside the window are excluded by both paths.
- Repository CRUD; history cap of 100; cascade on account deletion.

### 12.3 Pipeline Tests (`pytest`)

- Table-driven tests for every normalizer: company, title, location, work mode, level, role priority and excludes.
- Extraction boundary cases: `C++`, `C#`, `.NET`, `ASP.NET`, `Node.js`, `Java`/`JavaScript`, `SQL`/`MySQL`, `Gojek` ≠ Go, `HR` ≠ R, `react native` vs `react`.
- **Golden set:** `tests/fixtures/golden_postings.jsonl`, ≥ 100 hand-labeled postings across all 5 roles. CI fails below these thresholds:
  - skill precision ≥ 0.90 and recall ≥ 0.80 (micro-averaged);
  - role accuracy ≥ 0.90;
  - level accuracy ≥ 0.85.
- `validate-taxonomy`: unique slugs, case-insensitive unique aliases, ambiguous-alias rules, `implies` references exist, no cycles.
- Idempotent upsert against Postgres: the same input twice → second run has 0 inserts, N updates, and unchanged row counts.

### 12.4 Web Tests

- ESLint, `tsc --noEmit`, `next build`.
- Vitest:
  - api-client single-flight;
  - `TOKEN_ROTATED` retry;
  - no refresh loop on `/api/auth/*` failure;
  - bootstrap skipped without `sr_session`;
  - guest-sync merge logic (FR-32);
  - URL param parsing and fallback.
- Playwright smoke tests (required before public launch):
  - dashboard loads with filters;
  - guest analyzer flow;
  - register → save history → reload (session restored) → logout.

### 12.5 Contract Drift

CI regenerates `api.gen.go` and `api.gen.ts` from `contracts/openapi.yaml` and fails on `git diff --exit-code`.

---

## 13. Deployment & CI/CD

### 13.1 Platforms

| Component | Platform | Configuration |
| --- | --- | --- |
| Database | Neon | PostgreSQL 17, region `aws-ap-southeast-1` (Singapore), `sslmode=require`; 3 roles (§7.1); direct endpoint. The free tier scales to zero, and `/health/live` pings don't wake it |
| Backend | Render (Docker, `render.yaml` Blueprint) | Region **Singapore**; root dir `apps/api`; health check `/api/health/live` (the API refuses to start if the DB is unreachable or the schema is behind, so a broken deploy never goes live); **auto-deploy off** (deployed by CI hook after migrations); env per §13.3. Free instance = 512 MB / 0.1 CPU, sleeps after inactivity. Use Koyeb only if it offers a Singapore region |
| Frontend | Vercel | Root dir `apps/web`; env per §13.3. **Hobby plan is for non-commercial use only**; switch plans if monetized |
| ETL | GitHub Actions | `etl-cron.yml`: `schedule: '0 0 * * 0'` (Sunday 07:00 WIB) + `workflow_dispatch`; `concurrency: etl`; `timeout-minutes: 30`; secrets `ETL_DATABASE_URL`, `SERPAPI_API_KEY` |
| Keep-warm | External uptime monitor (e.g. UptimeRobot) | `GET https://<render-host>/api/health/live` every 10–14 min |

> [!WARNING]
> GitHub disables scheduled workflows in **public** repos after 60 days without repository activity. The `data_stale` banner (FR-18) is the user-facing signal; check monthly (runbook §14).

### 13.2 Workflows

| Workflow | Trigger | Steps |
| --- | --- | --- |
| `ci-api.yml` | PR / push on `apps/api/**`, `contracts/**` | `gofmt` check, `golangci-lint`, `go vet`, `go test -race ./...` (Postgres 17 service), `govulncheck`, codegen drift, `docker build` |
| `ci-web.yml` | PR / push on `apps/web/**`, `contracts/**` | `bun install --frozen-lockfile`, lint, typecheck, Vitest, `next build`, codegen drift, `bun audit` |
| `ci-pipeline.yml` | PR / push on `pipeline/**`, `data/taxonomy/**` | `uv sync --frozen`, `ruff check`, `ruff format --check`, `pytest` (Postgres service, golden thresholds), `validate-taxonomy`, `pip-audit` |
| `deploy-api.yml` | push to `main` on `apps/api/**`, `data/taxonomy/**` (after CI green) | `goose up` (owner URL) → seeder → Render deploy hook → poll `/api/health/live` until `version == GITHUB_SHA` (10 min timeout) |
| `etl-cron.yml` | weekly + manual (input: `command=run|reextract`) | `uv sync --frozen` → `python -m skillradar_etl <command>` |

### 13.3 Environment Variables

**API (Render)**

| Var | Example / default | Notes |
| --- | --- | --- |
| `APP_ENV` | `production` | `development` locally |
| `PORT` | `8080` | |
| `DATABASE_URL` | `postgres://skillradar_api:…@…neon.tech/skillradar?sslmode=require` | Direct endpoint |
| `JWT_SECRET` | 64 random bytes, base64 | ≥ 32 bytes, enforced |
| `JWT_ISSUER` / `JWT_AUDIENCE` | `skillradar-api` / `skillradar-web` | |
| `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL` / `SESSION_MAX_AGE` | `15m` / `168h` / `720h` | |
| `BCRYPT_COST` | `12` | 10–14; lower to 11 if login p95 > 1.5 s |
| `ALLOWED_ORIGINS` | `https://skillradar.vercel.app,http://localhost:3000` | Origin check on `/api/auth/*` |
| `PROXY_SHARED_SECRETS` | `s3cr3t-new,s3cr3t-old` | Comma list, allows rotation without a gap |
| `TRUSTED_PROXY_HOPS` | `1` | `0` locally |
| `COOKIE_SECURE` | `true` | `false` only for local http |
| `DB_MAX_CONNS` / `DB_MAX_CONN_IDLE_TIME` | `5` / `2m` | |
| `LOW_SAMPLE_THRESHOLD` / `STALE_AFTER` | `10` / `240h` | |
| `GOMEMLIMIT` | `400MiB` | |
| `LOG_LEVEL` / `SWAGGER_ENABLED` | `info` / `true` | |

**Web (Vercel):** `BACKEND_URL` (server-only, e.g. `https://skillradar-api.onrender.com`), `PROXY_SHARED_SECRETS` (server-only; the first value is sent), `NEXT_PUBLIC_SITE_URL`.

**ETL (GitHub secrets):** `ETL_DATABASE_URL` (etl role), `SERPAPI_API_KEY`, `ETL_MAX_SEARCHES_PER_RUN` (default 25).

**Deploy (GitHub secrets):** `MIGRATION_DATABASE_URL` (owner role), `RENDER_DEPLOY_HOOK_URL`, `API_PUBLIC_URL`.

Every app ships a `.env.example`. Real values never enter git.

### 13.4 Release Order for Cross-Cutting Changes

1. **Migration (expand):** merged and applied by `deploy-api.yml`.
2. **API** that supports both old and new behavior: deployed by the same workflow.
3. **Web** that uses the new API: merged **after** step 2 is live. Vercel deploys independently and can finish before Render.
4. **Contract cleanup** (remove old fields) in a later release, only after the 30-day policy in §6.1.

### 13.5 Local Development

```bash
cp .env.example .env              # paste Neon dev-branch DATABASE_URL
make migrate                      # goose up (owner)
make seed ARGS=--with-dummy-jobs  # taxonomy + 200 dummy jobs + MV refresh
make api                          # Go API on :8080
bun --cwd apps/web run dev        # Next.js on :3000, proxies /api → :8080
make gen                          # regenerate Go + TS from contracts/openapi.yaml
```

---

## 14. Operations Runbook

| Situation | Action |
| --- | --- |
| ETL failed or partial (GitHub email) | Read the Actions log and `sync_logs.source_stats`. Fix or disable the failing adapter, then rerun with `workflow_dispatch`. Users keep seeing the last good window. |
| Stale-data banner visible | Check that `etl-cron.yml` is still enabled (60-day rule) and the last run status; rerun manually. |
| Taxonomy change | Edit the YAML → PR (taxonomy validation + golden tests) → merge (seeder runs) → dispatch ETL with `command=reextract`. |
| Global `429`s / every user shares one IP | Check `client_ip` in the logs; verify `PROXY_SHARED_SECRETS` matches on both sides and `TRUSTED_PROXY_HOPS` is right. |
| Rotate `JWT_SECRET` | Change the env and redeploy. Access tokens become invalid; clients refresh silently (refresh tokens are DB-backed). |
| Rotate `PROXY_SHARED_SECRETS` | API: `new,old` → Web: `new` → API: `new`. |
| Leaked DB credential | Reset that role's password in Neon → update the GitHub/Render secret → redeploy. |
| Data corruption / bad migration | Restore with Neon point-in-time restore or a branch within the plan's history window. Then fix forward with a new migration. |
| First-time production DB setup | Create the Neon project (Singapore, PG17) → run `deploy-api.yml` (migrations create `NOLOGIN` roles + grants + seed) → `ALTER ROLE skillradar_api LOGIN PASSWORD '…'` and the same for `skillradar_etl` → store the connection strings as secrets → import the initial CSV with the ETL → verify the dashboard. |

---

## 15. Go-Live Checklist

- [ ] OD-1 resolved; ≥ 500 analyzed postings in the window, ≥ 50 per role.
- [ ] Golden-set thresholds pass in CI.
- [ ] API and DB both in Singapore; `/api/health/ready` returns 200; `version` matches the deployed SHA.
- [ ] Backend logs show **distinct** `client_ip` values for different users through the Vercel proxy.
- [ ] Login → reload → session restored in Chrome, Firefox, **and Safari** (iOS + macOS); logout clears both cookies.
- [ ] Two tabs refreshing at the same time stay logged in.
- [ ] `POST /api/auth/login` from a foreign `Origin` → `403`.
- [ ] Rate limits trigger at the documented thresholds and return `Retry-After`.
- [ ] Uptime monitor targets `/api/health/live`; Neon compute suspends when idle.
- [ ] `etl-cron.yml` ran successfully at least once on schedule; `data_as_of` is shown in the UI.
- [ ] `/privacy` published; account deletion verified end to end (rows gone).
- [ ] No secrets in the repo (`git log -p | grep -i secret` is clean; secret scanning on).
- [ ] Lighthouse mobile ≥ 85 on public pages; keyboard-only walkthrough of all public flows.
