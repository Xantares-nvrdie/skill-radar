"""Run sequence (SRS §10.2)."""

from __future__ import annotations

import logging
from collections import Counter
from collections.abc import Callable, Mapping
from dataclasses import dataclass, field
from typing import Any

from skillradar_etl import load
from skillradar_etl.db import preflight, refresh_mvs
from skillradar_etl.normalize import NormalizedJob, Rules, normalize
from skillradar_etl.sources.base import SourceAdapter

logger = logging.getLogger(__name__)

# A factory, so a misconfigured adapter (e.g. missing API key) fails only its own source.
SourceFactory = Callable[[], SourceAdapter]


@dataclass
class RunResult:
    status: str = "failed"
    counts: dict[str, int] = field(default_factory=dict)
    source_stats: dict[str, Any] = field(default_factory=dict)
    mv_refreshed: bool = False
    error_message: str | None = None


@dataclass
class Fetched:
    jobs: list[NormalizedJob] = field(default_factory=list)
    count: int = 0
    skipped: Counter[str] = field(default_factory=Counter)
    searches_used: int | None = None
    error: str | None = None


def fetch_source(name: str, factory: SourceFactory, rules: Rules) -> Fetched:
    """Fetch and normalize one source. Postings read before a failure are kept."""
    result = Fetched()
    adapter = None
    try:
        adapter = factory()
        for posting in adapter.fetch():
            result.count += 1
            job = normalize(posting, rules)
            if isinstance(job, str):
                result.skipped[job] += 1
            else:
                result.jobs.append(job)
    except Exception as exc:  # one bad source must not stop the others
        result.error = f"{type(exc).__name__}: {exc}"
        logger.error("source %s failed: %s", name, result.error)
    result.searches_used = getattr(adapter, "searches_used", None)
    return result


def _process(
    conn: load.Connection,
    rules: Rules,
    sources: Mapping[str, SourceFactory],
    result: RunResult,
) -> None:
    """Steps 2-7. `result` is filled as it goes so a fatal error keeps partial counts."""
    role_ids, extractor = load.load_taxonomy_from_db(conn, rules)
    counts = result.counts
    succeeded = 0
    for name, factory in sources.items():
        fetched = fetch_source(name, factory, rules)
        inserted, updated = load.upsert_jobs(conn, fetched.jobs, role_ids)
        succeeded += fetched.error is None
        counts["fetched"] = counts.get("fetched", 0) + fetched.count
        counts["skipped"] = counts.get("skipped", 0) + fetched.skipped.total()
        counts["inserted"] = counts.get("inserted", 0) + inserted
        counts["updated"] = counts.get("updated", 0) + updated
        result.source_stats[name] = {
            "ok": fetched.error is None,
            "fetched": fetched.count,
            "inserted": inserted,
            "updated": updated,
            "skipped": dict(fetched.skipped),
            "searches_used": fetched.searches_used,
            "error": fetched.error,
        }

    processed, deleted = load.reprocess_active(conn, rules, role_ids, extractor)
    counts["reprocessed"] = processed
    cleared = load.apply_retention(conn)
    logger.info("reprocessed=%d deleted=%d descriptions_cleared=%d", processed, deleted, cleared)

    # Without new data the 90-day window must not slide. reextract has no sources.
    if succeeded or not sources:
        refresh_mvs(conn)
        result.mv_refreshed = True

    if succeeded == len(sources):
        result.status = "success"
    else:
        result.status = "partial" if succeeded else "failed"
        result.error_message = "; ".join(
            f"{name}: {s['error']}" for name, s in result.source_stats.items() if s["error"]
        )


def run_pipeline(
    conn: load.Connection, rules: Rules, sources: Mapping[str, SourceFactory]
) -> RunResult:
    """Full run. Pass no sources to re-extract only."""
    preflight(conn)
    log_id = load.start_sync_log(conn)
    result = RunResult()
    try:
        _process(conn, rules, sources, result)
    except Exception as exc:
        logger.exception("run failed")
        result.status = "failed"
        result.error_message = f"{type(exc).__name__}: {exc}"
    load.finish_sync_log(
        conn,
        log_id,
        status=result.status,
        counts=result.counts,
        source_stats=result.source_stats,
        mv_refreshed=result.mv_refreshed,
        error_message=result.error_message,
    )
    return result
