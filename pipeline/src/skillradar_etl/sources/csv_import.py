from __future__ import annotations

import csv
from collections.abc import Iterable
from pathlib import Path

from skillradar_etl.models import RawPosting


class CsvImportAdapter:
    """Loads manually curated job postings from a CSV file (SRS §10.1)."""

    name = "csv"

    def __init__(self, csv_path: Path) -> None:
        self._path = csv_path

    def fetch(self) -> Iterable[RawPosting]:
        with self._path.open("r", encoding="utf-8-sig", newline="") as f:
            reader = csv.DictReader(f)
            for row in reader:
                title = (row.get("title") or "").strip()
                company = (row.get("company") or "").strip()
                description = (row.get("description") or "").strip()
                if not title or not company or not description:
                    continue
                yield RawPosting(
                    source_platform="csv",
                    origin_platform=(row.get("origin_platform") or "").strip() or None,
                    source_job_id=(row.get("source_job_id") or "").strip() or None,
                    source_url=(row.get("source_url") or "").strip() or None,
                    title=title,
                    company=company,
                    location_raw=(row.get("location") or row.get("location_raw") or "").strip()
                    or None,
                    description=description,
                    work_mode_hint=(row.get("work_mode") or "").strip() or None,
                    level_hint=(row.get("experience_level") or "").strip() or None,
                    posted_at_raw=(row.get("posted_at") or "").strip() or None,
                )
