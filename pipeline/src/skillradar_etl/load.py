"""Database writes: taxonomy lookup, upsert, reprocessing, retention, sync log."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import asdict
from itertools import batched
from typing import Any

import psycopg
from psycopg.types.json import Jsonb

from skillradar_etl.extract import SkillExtractor
from skillradar_etl.normalize import NormalizedJob, Rules, classify_level, classify_role
from skillradar_etl.normalize import classify_work_mode as work_mode_of

BATCH_SIZE = 200
Connection = psycopg.Connection[tuple[Any, ...]]

UPSERT_SQL = """
INSERT INTO jobs (
    external_hash, source_platform, origin_platform, source_job_id, source_url, title, company,
    role_id, experience_level, location, location_raw, work_mode, description, description_hash,
    posted_at
) VALUES (
    %(external_hash)s, %(source_platform)s, %(origin_platform)s, %(source_job_id)s,
    %(source_url)s, %(title)s, %(company)s, %(role_id)s, %(experience_level)s, %(location)s,
    %(location_raw)s, %(work_mode)s, %(description)s, %(description_hash)s, %(posted_at)s
)
ON CONFLICT (external_hash) DO UPDATE SET
    last_seen_at     = GREATEST(jobs.last_seen_at, EXCLUDED.last_seen_at),
    source_url       = COALESCE(EXCLUDED.source_url, jobs.source_url),
    description      = COALESCE(EXCLUDED.description, jobs.description),
    description_hash = COALESCE(EXCLUDED.description_hash, jobs.description_hash),
    posted_at        = COALESCE(jobs.posted_at, EXCLUDED.posted_at),
    work_mode        = CASE WHEN jobs.work_mode = 'Unknown'
                            THEN EXCLUDED.work_mode ELSE jobs.work_mode END,
    location_raw     = COALESCE(jobs.location_raw, EXCLUDED.location_raw)
RETURNING (xmax = 0) AS inserted
"""


def load_taxonomy_from_db(conn: Connection, rules: Rules) -> tuple[dict[str, int], SkillExtractor]:
    """Return role ids by slug and an extractor keyed by skill id.

    Fails when the database is not seeded, because reprocessing would otherwise
    delete jobs or wipe their skills.
    """
    role_ids = dict(conn.execute("SELECT slug, id FROM roles WHERE is_active").fetchall())
    missing = sorted({r.slug for r in rules.roles} - role_ids.keys())
    if missing:
        names = ", ".join(missing)
        raise RuntimeError(f"roles not seeded in the database: {names} (run the seeder)")
    aliases = conn.execute(
        """SELECT a.skill_id, a.alias, a.case_sensitive
             FROM skill_aliases a JOIN skills s ON s.id = a.skill_id AND s.is_active"""
    ).fetchall()
    if not aliases:
        raise RuntimeError("no skill aliases in the database (run the seeder)")
    implications: dict[int, list[int]] = {}
    for skill_id, implied_id in conn.execute(
        """SELECT i.skill_id, i.implied_skill_id
             FROM skill_implications i JOIN skills s ON s.id = i.implied_skill_id AND s.is_active"""
    ).fetchall():
        implications.setdefault(skill_id, []).append(implied_id)
    return role_ids, SkillExtractor(aliases, implications)


def upsert_jobs(
    conn: Connection, jobs: Sequence[NormalizedJob], role_ids: dict[str, int]
) -> tuple[int, int]:
    """Upsert in batches, one transaction each. Returns (inserted, updated)."""
    inserted = updated = 0
    for batch in batched(jobs, BATCH_SIZE):
        params = [{**asdict(job), "role_id": role_ids[job.role_slug]} for job in batch]
        with conn.transaction(), conn.cursor() as cur:
            cur.executemany(UPSERT_SQL, params, returning=True)
            while True:
                row = cur.fetchone()
                if row and row[0]:
                    inserted += 1
                else:
                    updated += 1
                if not cur.nextset():
                    break
    return inserted, updated


def reprocess_active(
    conn: Connection, rules: Rules, role_ids: dict[str, int], extractor: SkillExtractor
) -> tuple[int, int]:
    """Re-classify the 90-day window and replace job_skills. Returns (processed, deleted)."""
    ids = [
        row[0]
        for row in conn.execute(
            """SELECT id FROM jobs
                WHERE last_seen_at >= NOW() - INTERVAL '90 days' AND description IS NOT NULL
                ORDER BY id"""
        ).fetchall()
    ]
    processed = deleted = 0
    for batch in batched(ids, BATCH_SIZE):
        with conn.transaction(), conn.cursor() as cur:
            cur.execute(
                """SELECT id, title, description, experience_level, work_mode
                     FROM jobs WHERE id = ANY(%s) AND description IS NOT NULL FOR UPDATE""",
                (list(batch),),
            )
            rows = cur.fetchall()
            stale: list[int] = []
            updates: list[tuple[int, str, str, int]] = []
            job_ids: list[int] = []
            skill_ids: list[int] = []
            for job_id, title, description, level, work_mode in rows:
                role = classify_role(title, rules)
                if role is None:
                    stale.append(job_id)
                    continue
                # Source hints are not stored, so a known stored value stands in for them.
                known_level = None if level == "unknown" else level
                new_level = classify_level(title, description, rules, known_level)
                if work_mode == "Unknown":
                    work_mode = work_mode_of(title, description, rules)
                updates.append((role_ids[role], new_level, work_mode, job_id))
                for skill_id in extractor.extract(title, description):
                    job_ids.append(job_id)
                    skill_ids.append(skill_id)
            if stale:
                cur.execute("DELETE FROM jobs WHERE id = ANY(%s)", (stale,))
            cur.executemany(
                "UPDATE jobs SET role_id = %s, experience_level = %s, work_mode = %s WHERE id = %s",
                updates,
            )
            cur.execute("DELETE FROM job_skills WHERE job_id = ANY(%s)", ([u[3] for u in updates],))
            cur.execute(
                """INSERT INTO job_skills (job_id, skill_id)
                   SELECT * FROM unnest(%s::bigint[], %s::int[])""",
                (job_ids, skill_ids),
            )
            processed += len(updates)
            deleted += len(stale)
    return processed, deleted


def apply_retention(conn: Connection) -> int:
    with conn.transaction():
        return conn.execute(
            """UPDATE jobs SET description = NULL
                WHERE description IS NOT NULL AND last_seen_at < NOW() - INTERVAL '120 days'"""
        ).rowcount


def start_sync_log(conn: Connection) -> int:
    row = conn.execute("INSERT INTO sync_logs (status) VALUES ('running') RETURNING id").fetchone()
    assert row is not None
    return row[0]


def finish_sync_log(
    conn: Connection,
    log_id: int,
    *,
    status: str,
    counts: dict[str, int],
    source_stats: dict[str, Any],
    mv_refreshed: bool,
    error_message: str | None,
) -> None:
    conn.execute(
        """UPDATE sync_logs
              SET finished_at = NOW(), status = %s, jobs_fetched = %s, jobs_inserted = %s,
                  jobs_updated = %s, jobs_skipped = %s, jobs_reprocessed = %s,
                  mv_refreshed = %s, source_stats = %s, error_message = %s
            WHERE id = %s""",
        (
            status,
            counts.get("fetched", 0),
            counts.get("inserted", 0),
            counts.get("updated", 0),
            counts.get("skipped", 0),
            counts.get("reprocessed", 0),
            mv_refreshed,
            Jsonb(source_stats),
            error_message,
            log_id,
        ),
    )
