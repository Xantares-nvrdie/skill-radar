"""Integration test against a real Postgres 17.

Set TEST_DATABASE_URL to a server where the user may create databases. The test creates
its own temporary database and drops it afterwards.
"""

from __future__ import annotations

import os
import uuid
from collections.abc import Iterator
from pathlib import Path

import psycopg
import pytest
from psycopg import sql
from psycopg.conninfo import make_conninfo

from skillradar_etl.db import connect
from skillradar_etl.run import run_pipeline
from skillradar_etl.sources.csv_import import CsvImportAdapter
from skillradar_etl.taxonomy import load_rules, load_yaml

ROOT = Path(__file__).resolve().parents[2]
TAXONOMY = ROOT / "data" / "taxonomy"
ADMIN_URL = os.getenv("TEST_DATABASE_URL", "")

pytestmark = pytest.mark.skipif(not ADMIN_URL, reason="TEST_DATABASE_URL is not set")


def _migrate(conn: psycopg.Connection) -> None:
    conn.execute("CREATE TABLE goose_db_version (version_id BIGINT, is_applied BOOLEAN)")
    for path in sorted((ROOT / "apps" / "api" / "migrations").glob("*.sql")):
        conn.execute(path.read_text(encoding="utf-8").split("-- +goose Down")[0])
        conn.execute("INSERT INTO goose_db_version VALUES (%s, TRUE)", (int(path.name[:5]),))


def _seed(conn: psycopg.Connection) -> None:
    for role in load_yaml(TAXONOMY / "roles.yaml")["roles"]:
        conn.execute("INSERT INTO roles (slug, name) VALUES (%s, %s)", (role["slug"], role["name"]))
    skills = load_yaml(TAXONOMY / "skills.yaml")["skills"]
    ids = {}
    for s in skills:
        ids[s["slug"]] = conn.execute(
            "INSERT INTO skills (slug, name, category) VALUES (%s, %s, %s) RETURNING id",
            (s["slug"], s["name"], s["category"]),
        ).fetchone()[0]
        for a in s["aliases"]:
            conn.execute(
                "INSERT INTO skill_aliases (skill_id, alias, case_sensitive) VALUES (%s, %s, %s)",
                (ids[s["slug"]], a["alias"], a.get("case_sensitive", False)),
            )
    for s in skills:
        for target in s.get("implies") or []:
            conn.execute(
                "INSERT INTO skill_implications VALUES (%s, %s)", (ids[s["slug"]], ids[target])
            )


@pytest.fixture
def database_url() -> Iterator[str]:
    name = f"skillradar_etl_test_{uuid.uuid4().hex[:8]}"
    with psycopg.connect(ADMIN_URL, autocommit=True) as admin:
        admin.execute(sql.SQL("CREATE DATABASE {}").format(sql.Identifier(name)))
        try:
            url = make_conninfo(ADMIN_URL, dbname=name)
            with psycopg.connect(url, autocommit=True) as conn:
                _migrate(conn)
                _seed(conn)
            yield url
        finally:
            admin.execute(sql.SQL("DROP DATABASE {} WITH (FORCE)").format(sql.Identifier(name)))


def _write_csv(path: Path) -> Path:
    path.write_text(
        "title,company,location,description\n"
        "Data Analyst Intern,PT Maju,Jakarta,Requires PostgreSQL and Python\n"
        "Backend Developer,PT Dua,Bandung,Golang and Docker\n"
        "Backend Developer,Dua,Bandung,Golang and Docker\n"
        "Accountant,PT Tiga,Jakarta,Ledger\n",
        encoding="utf-8",
    )
    return path


def test_run_is_idempotent_and_refreshes_views(database_url: str, tmp_path: Path) -> None:
    csv_path = _write_csv(tmp_path / "jobs.csv")
    rules = load_rules(TAXONOMY)
    sources = {"csv": lambda: CsvImportAdapter(csv_path)}
    with connect(database_url) as conn:
        # Run as the least-privilege role used in production.
        conn.execute("SET ROLE skillradar_etl")
        first = run_pipeline(conn, rules, sources)
        rows_after_first = conn.execute("SELECT COUNT(*) FROM job_skills").fetchone()[0]
        second = run_pipeline(conn, rules, sources)

        conn.execute("RESET ROLE")  # the etl role cannot read the views
        assert first.status == second.status == "success", second.error_message
        assert first.counts == {
            "fetched": 4,
            "skipped": 1,
            "inserted": 2,
            "updated": 1,
            "reprocessed": 2,
        }
        assert (second.counts["inserted"], second.counts["updated"]) == (0, 3)
        assert conn.execute("SELECT COUNT(*) FROM jobs").fetchone()[0] == 2
        # postgresql, sql, python + go, docker
        assert rows_after_first == 5
        assert conn.execute("SELECT COUNT(*) FROM job_skills").fetchone()[0] == 5
        assert conn.execute("SELECT SUM(analyzed_job_count) FROM mv_job_stats").fetchone()[0] == 2
        log = conn.execute(
            "SELECT status, mv_refreshed, jobs_skipped FROM sync_logs ORDER BY id DESC LIMIT 1"
        ).fetchone()
        assert log == ("success", True, 1)


def test_reextract_deletes_unmatched_and_applies_retention(database_url: str) -> None:
    rules = load_rules(TAXONOMY)
    with connect(database_url) as conn:
        for key, title, age in (("a", "Accountant", 1), ("b", "Backend Developer", 130)):
            conn.execute(
                """INSERT INTO jobs (external_hash, source_platform, title, company, role_id,
                                     description, first_seen_at, last_seen_at)
                   SELECT %s, 'csv', %s, 'Acme', id, 'Python',
                          NOW() - make_interval(days => %s), NOW() - make_interval(days => %s)
                     FROM roles WHERE slug = 'swe'""",
                (key * 64, title, age, age),
            )
        conn.execute("SET ROLE skillradar_etl")
        result = run_pipeline(conn, rules, {})

        assert result.status == "success", result.error_message
        assert result.mv_refreshed
        rows = conn.execute("SELECT title, description FROM jobs").fetchall()
        assert rows == [("Backend Developer", None)]


def test_failing_source_leaves_views_unrefreshed(database_url: str, tmp_path: Path) -> None:
    rules = load_rules(TAXONOMY)
    with connect(database_url) as conn:
        result = run_pipeline(
            conn, rules, {"csv": lambda: CsvImportAdapter(tmp_path / "missing.csv")}
        )
        assert (result.status, result.mv_refreshed) == ("failed", False)
        assert "FileNotFoundError" in (result.error_message or "")
