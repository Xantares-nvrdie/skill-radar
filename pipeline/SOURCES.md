# Registered ETL Data Sources (SRS §10.1)

| Adapter | `source_platform` | Access Method | ToS Review Date | Status |
| --- | --- | --- | --- | --- |
| `google_jobs` | `google_jobs` | SerpApi `engine=google_jobs` (`gl=id`, `hl=en`, `location=Indonesia`) | 2026-12-15 | Active |
| `csv` | `csv` | Manually curated CSV files (`import-csv` / `fetch --source csv`) | 2026-12-15 | Active (bootstrap & fallback) |

## Notes

- **LinkedIn coverage:** Google Jobs aggregates postings syndicated from LinkedIn, JobStreet, Glints, Kalibrr, and company career pages. The `via` field is persisted in `jobs.origin_platform` so LinkedIn-originated postings remain identifiable without scraping LinkedIn directly.
- **Excluded methods:** Direct scraping of LinkedIn (prohibited by LinkedIn User Agreement) and direct scraping of Google Search HTML pages (prohibited by Google ToS and CAPTCHA-protected).
