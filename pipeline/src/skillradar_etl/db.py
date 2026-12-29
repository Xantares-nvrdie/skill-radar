from __future__ import annotations

import psycopg

from skillradar_etl.config import MIN_SCHEMA_VERSION


def connect(database_url: str) -> psycopg.Connection[tuple[object, ...]]:
    if not database_url:
        raise ValueError("ETL_DATABASE_URL is required")
    # Autocommit: every write below opens an explicit transaction.
    return psycopg.connect(database_url, autocommit=True, connect_timeout=15)


def preflight(conn: psycopg.Connection[tuple[object, ...]]) -> int:
    """Verify schema version and mark stale running sync_logs (> 2h) as failed (SRS §10.2)."""
    with conn.cursor() as cur:
        cur.execute(
            "SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = TRUE"
        )
        row = cur.fetchone()
        version = int(row[0]) if row else 0
        if version < MIN_SCHEMA_VERSION:
            raise RuntimeError(
                f"database schema version {version} is behind required {MIN_SCHEMA_VERSION}"
            )

        cur.execute(
            """
            UPDATE sync_logs
               SET status = 'failed',
                   finished_at = NOW(),
                   error_message = COALESCE(error_message, 'timed out while running')
             WHERE status = 'running'
               AND started_at < NOW() - INTERVAL '2 hours'
            """
        )
    return version


def refresh_mvs(conn: psycopg.Connection[tuple[object, ...]]) -> None:
    """Refresh all 3 analytics MVs concurrently in one transaction (SRS §7.3)."""
    with conn.transaction(), conn.cursor() as cur:
        cur.execute("REFRESH MATERIALIZED VIEW CONCURRENTLY mv_analytics_window")
        cur.execute("REFRESH MATERIALIZED VIEW CONCURRENTLY mv_job_stats")
        cur.execute("REFRESH MATERIALIZED VIEW CONCURRENTLY mv_skill_demand")
