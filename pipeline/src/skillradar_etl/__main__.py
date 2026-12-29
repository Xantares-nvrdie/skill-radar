from __future__ import annotations

import argparse
import json
import logging
import sys
from pathlib import Path

from skillradar_etl.config import Settings, load_settings
from skillradar_etl.db import connect, preflight, refresh_mvs
from skillradar_etl.run import SourceFactory, fetch_source, run_pipeline
from skillradar_etl.sources.csv_import import CsvImportAdapter
from skillradar_etl.sources.google_jobs import GoogleJobsAdapter
from skillradar_etl.taxonomy import (
    load_extractor,
    load_rules,
    load_search_queries,
    validate_taxonomy,
)

SOURCES = ["google_jobs", "csv"]


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="skillradar_etl")
    sub = parser.add_subparsers(dest="command", required=True)

    sub.add_parser("validate-taxonomy", help="Validate YAML taxonomy files")
    sub.add_parser("preflight", help="Check DB schema version and clean stale sync logs")
    sub.add_parser("refresh-mvs", help="Refresh analytics materialized views concurrently")
    sub.add_parser("reextract", help="Re-classify the active window after taxonomy changes")

    run = sub.add_parser("run", help="Fetch, load, extract skills, and refresh views")
    run.add_argument("--source", choices=SOURCES, default="google_jobs")
    run.add_argument("--csv-path", type=Path, help="Path to CSV file when --source=csv")

    imp = sub.add_parser("import-csv", help="Run the pipeline on a CSV file")
    imp.add_argument("csv_path", type=Path)

    for cmd in (run, imp):
        cmd.add_argument("--dry-run", action="store_true", help="No DB access; write JSONL")
        cmd.add_argument("--out", type=Path, default=Path("out/normalized_jobs.jsonl"))

    fetch = sub.add_parser("fetch", help="Write raw postings from a source to JSONL")
    fetch.add_argument("--source", choices=SOURCES, required=True)
    fetch.add_argument("--csv-path", type=Path, help="Path to CSV file when --source=csv")
    fetch.add_argument("--dry-run", action="store_true", help="Accepted for compatibility")
    fetch.add_argument("--out", type=Path, default=Path("out/raw_postings.jsonl"))
    return parser


def source_factory(source: str, csv_path: Path | None, settings: Settings) -> SourceFactory:
    if source == "google_jobs":
        return lambda: GoogleJobsAdapter(
            api_key=settings.serpapi_api_key,
            queries=load_search_queries(settings.taxonomy_dir),
            max_searches=settings.max_searches_per_run,
        )
    assert csv_path is not None
    return lambda: CsvImportAdapter(csv_path)


def dry_run(source: str, factory: SourceFactory, settings: Settings, out: Path) -> int:
    fetched = fetch_source(source, factory, load_rules(settings.taxonomy_dir))
    extractor = load_extractor(settings.taxonomy_dir)
    out.parent.mkdir(parents=True, exist_ok=True)
    with out.open("w", encoding="utf-8") as f:
        for job in fetched.jobs:
            row = {
                **job.__dict__,
                "posted_at": job.posted_at.isoformat() if job.posted_at else None,
                "skills": sorted(extractor.extract(job.title, job.description)),
            }
            f.write(json.dumps(row, ensure_ascii=False) + "\n")
    print(
        f"fetched={fetched.count} kept={len(fetched.jobs)} skipped={dict(fetched.skipped)} -> {out}"
    )
    if fetched.error:
        print(f"ERROR: {fetched.error}", file=sys.stderr)
        return 1
    return 0


def main(argv: list[str] | None = None) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    args = build_parser().parse_args(argv)
    settings = load_settings()

    if args.command == "validate-taxonomy":
        errors = validate_taxonomy(settings.taxonomy_dir)
        if errors:
            for err in errors:
                print(f"ERROR: {err}", file=sys.stderr)
            return 1
        print(f"Taxonomy OK: {settings.taxonomy_dir}")
        return 0

    if args.command == "preflight":
        with connect(settings.database_url) as conn:
            ver = preflight(conn)
        print(f"Preflight OK (schema_version={ver})")
        return 0

    if args.command == "refresh-mvs":
        with connect(settings.database_url) as conn:
            preflight(conn)
            refresh_mvs(conn)
        print("Materialized views refreshed")
        return 0

    source = "csv" if args.command == "import-csv" else getattr(args, "source", None)
    csv_path = getattr(args, "csv_path", None)
    if source == "csv" and (csv_path is None or not csv_path.is_file()):
        print("ERROR: an existing CSV file is required for the csv source", file=sys.stderr)
        return 2

    if args.command == "fetch":
        args.out.parent.mkdir(parents=True, exist_ok=True)
        count = 0
        with args.out.open("w", encoding="utf-8") as f:
            for posting in source_factory(source, csv_path, settings)().fetch():
                f.write(json.dumps(posting.to_dict(), ensure_ascii=False) + "\n")
                count += 1
        print(f"Fetched {count} postings from {source} -> {args.out}")
        return 0

    sources: dict[str, SourceFactory] = {}
    if args.command != "reextract":
        factory = source_factory(source, csv_path, settings)
        if args.dry_run:
            return dry_run(source, factory, settings, args.out)
        sources[source] = factory

    rules = load_rules(settings.taxonomy_dir)
    with connect(settings.database_url) as conn:
        result = run_pipeline(conn, rules, sources)
    print(
        f"status={result.status} mv_refreshed={result.mv_refreshed} "
        + " ".join(f"{k}={v}" for k, v in result.counts.items())
    )
    if result.error_message:
        print(f"ERROR: {result.error_message}", file=sys.stderr)
    return 0 if result.status == "success" else 1


if __name__ == "__main__":
    raise SystemExit(main())
