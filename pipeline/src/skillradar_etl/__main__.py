from __future__ import annotations

import argparse
import json
import logging
import sys
from pathlib import Path

from skillradar_etl.config import load_settings
from skillradar_etl.db import connect, preflight, refresh_mvs
from skillradar_etl.sources.csv_import import CsvImportAdapter
from skillradar_etl.sources.google_jobs import GoogleJobsAdapter
from skillradar_etl.taxonomy import load_search_queries, validate_taxonomy


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="skillradar_etl")
    sub = parser.add_subparsers(dest="command", required=True)

    sub.add_parser("validate-taxonomy", help="Validate YAML taxonomy files")
    sub.add_parser("preflight", help="Check DB schema version and clean stale sync logs")
    sub.add_parser("refresh-mvs", help="Refresh analytics materialized views concurrently")

    fetch = sub.add_parser("fetch", help="Fetch raw postings from a configured source")
    fetch.add_argument("--source", choices=["google_jobs", "csv"], required=True)
    fetch.add_argument("--csv-path", type=Path, help="Path to CSV file when --source=csv")
    fetch.add_argument("--dry-run", action="store_true", help="Write raw postings to JSONL only")
    fetch.add_argument(
        "--out",
        type=Path,
        default=Path("out/raw_postings.jsonl"),
        help="Output JSONL path for fetched postings",
    )
    return parser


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

    if args.command == "fetch":
        if args.source == "google_jobs":
            queries = load_search_queries(settings.taxonomy_dir)
            adapter = GoogleJobsAdapter(
                api_key=settings.serpapi_api_key,
                queries=queries,
                max_searches=settings.max_searches_per_run,
            )
        else:
            if not args.csv_path:
                print("ERROR: --csv-path is required when --source=csv", file=sys.stderr)
                return 2
            adapter = CsvImportAdapter(args.csv_path)

        args.out.parent.mkdir(parents=True, exist_ok=True)
        count = 0
        with args.out.open("w", encoding="utf-8") as f:
            for posting in adapter.fetch():
                f.write(json.dumps(posting.to_dict(), ensure_ascii=False) + "\n")
                count += 1
        print(f"Fetched {count} postings from {args.source} -> {args.out}")
        return 0

    return 2


if __name__ == "__main__":
    raise SystemExit(main())
