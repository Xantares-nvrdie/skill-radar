from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

MIN_SCHEMA_VERSION = 3


@dataclass(frozen=True)
class Settings:
    database_url: str
    serpapi_api_key: str
    max_searches_per_run: int
    taxonomy_dir: Path


def load_settings() -> Settings:
    default_taxonomy = Path(__file__).resolve().parents[3] / "data" / "taxonomy"
    raw_dir = os.getenv("TAXONOMY_DIR", "").strip()
    taxonomy_dir = Path(raw_dir) if raw_dir else default_taxonomy

    max_searches_raw = os.getenv("ETL_MAX_SEARCHES_PER_RUN", "25").strip() or "25"
    max_searches = int(max_searches_raw)
    if max_searches < 1:
        raise ValueError("ETL_MAX_SEARCHES_PER_RUN must be >= 1")

    return Settings(
        database_url=os.getenv("ETL_DATABASE_URL", "").strip(),
        serpapi_api_key=os.getenv("SERPAPI_API_KEY", "").strip(),
        max_searches_per_run=max_searches,
        taxonomy_dir=taxonomy_dir,
    )
