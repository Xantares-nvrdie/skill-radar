from __future__ import annotations

from datetime import UTC, datetime, timedelta
from pathlib import Path

import pytest

from skillradar_etl.models import RawPosting
from skillradar_etl.normalize import (
    classify_level,
    classify_role,
    classify_work_mode,
    company_norm,
    external_hash,
    map_location,
    norm_key,
    normalize,
    parse_posted_at,
)
from skillradar_etl.taxonomy import load_extractor, load_rules

TAXONOMY = Path(__file__).resolve().parents[2] / "data" / "taxonomy"
RULES = load_rules(TAXONOMY)
EXTRACTOR = load_extractor(TAXONOMY)


@pytest.mark.parametrize(
    ("raw", "expected"),
    [
        ("Front-End / Back_End | Dev", "front end back end dev"),
        ("  ＵＩ／ＵＸ Designer ", "ui ux designer"),
    ],
)
def test_norm_key(raw: str, expected: str) -> None:
    assert norm_key(raw) == expected


@pytest.mark.parametrize(
    "raw", ["PT Maju Jaya Tbk", "P.T. Maju Jaya", "Maju Jaya, Inc.", "CV. Maju  Jaya"]
)
def test_company_norm(raw: str) -> None:
    assert company_norm(raw) == "maju jaya"


@pytest.mark.parametrize(
    ("title", "role"),
    [
        ("UI/UX Designer", "ui-ux"),
        ("Product Designer", "ui-ux"),
        ("Graphic Designer & UI/UX", None),
        ("Machine Learning Engineer", "data-scientist"),
        ("Product Analyst", "data-analyst"),
        ("Sales Analytics Staff", None),
        ("Associate Product Manager", "pm"),
        ("Back-End Developer Intern", "swe"),
        ("Front End Engineer", "swe"),
        ("Business Developer (Frontend)", None),
        ("Marketing Staff", None),
    ],
)
def test_classify_role(title: str, role: str | None) -> None:
    assert classify_role(title, RULES) == role


@pytest.mark.parametrize(
    ("title", "description", "hint", "level"),
    [
        ("Data Analyst Intern", "Senior mentors", None, "intern"),
        ("Sr. Backend Engineer", "", None, "senior"),
        ("Junior Developer", "", None, "entry"),
        ("Developer", "", "Internship", "intern"),
        ("Developer", "", "mid", "mid"),
        ("Developer", "Fresh graduate welcome", "Full-time", "entry"),
        ("Developer", "Minimal 2-4 tahun pengalaman", None, "mid"),
        ("Developer", "5+ years of experience", None, "senior"),
        ("Developer", "1 year experience", None, "entry"),
        ("Developer", "Our company was founded 10 years ago.", None, "unknown"),
        ("Product Manager", "Own the roadmap", None, "unknown"),
    ],
)
def test_classify_level(title: str, description: str, hint: str | None, level: str) -> None:
    assert classify_level(title, description, RULES, hint) == level


@pytest.mark.parametrize(
    ("title", "description", "hint", "mode"),
    [
        ("Developer", "Work from office", "Remote", "Remote"),
        ("Developer (Hybrid)", "remote friendly", None, "Hybrid"),
        ("Developer", "Remote and hybrid options", None, "Hybrid"),
        ("Developer", "On-site in Jakarta", None, "WFO"),
        ("Developer", "Build APIs", None, "Unknown"),
    ],
)
def test_classify_work_mode(title: str, description: str, hint: str | None, mode: str) -> None:
    assert classify_work_mode(title, description, RULES, hint) == mode


@pytest.mark.parametrize(
    ("raw", "city", "remote", "indonesia"),
    [
        ("Jakarta Selatan, DKI Jakarta, Indonesia", "Jakarta", False, True),
        ("South Tangerang, Banten", "Tangerang", False, True),
        ("BSD City", "Tangerang", False, True),
        ("Kota Bandung", "Bandung", False, True),
        ("Pontianak, Indonesia", "Other", False, True),
        ("Indonesia", "Unknown", False, True),
        ("Remote", "Unknown", True, True),
        ("Anywhere", "Unknown", True, True),
        (None, "Unknown", False, True),
        ("Singapore", "Other", False, False),
    ],
)
def test_map_location(raw: str | None, city: str, remote: bool, indonesia: bool) -> None:
    result = map_location(raw, RULES)
    assert (result.city, result.remote, result.in_indonesia) == (city, remote, indonesia)


def test_hash_ignores_legal_form_and_bracketed_suffix() -> None:
    assert external_hash("PT Maju", "Data Analyst (Remote) [Urgent]", "Jakarta") == external_hash(
        "Maju", "data analyst", "Jakarta"
    )
    assert external_hash("Maju", "Data Analyst", "Jakarta") != external_hash(
        "Maju", "Data Analyst", "Bandung"
    )


def test_parse_posted_at() -> None:
    now = datetime(2026, 1, 10, tzinfo=UTC)
    assert parse_posted_at("3 days ago", now) == now - timedelta(days=3)
    assert parse_posted_at("2 minggu yang lalu", now) == now - timedelta(weeks=2)
    assert parse_posted_at("2026-01-02", now) == datetime(2026, 1, 2, tzinfo=UTC)
    assert parse_posted_at("just posted", now) is None
    assert parse_posted_at("99999999999 months ago", now) is None


def test_normalize_keeps_valid_posting_and_drops_unsafe_url() -> None:
    job = normalize(
        RawPosting(
            source_platform="csv",
            title="Backend Developer",
            company="PT Contoh",
            description="<p>Python &amp; SQL</p>",
            location_raw="Remote",
            source_url="javascript:alert(1)",
        ),
        RULES,
    )
    assert not isinstance(job, str)
    assert (job.role_slug, job.location, job.work_mode) == ("swe", "Unknown", "Remote")
    assert job.description == "Python & SQL"
    assert job.source_url is None


@pytest.mark.parametrize(
    ("title", "location", "description", "reason"),
    [
        ("Backend Developer", "Jakarta", "   ", "invalid"),
        ("Accountant", "Jakarta", "Ledger", "no_role"),
        ("Backend Developer", "Singapore", "Go", "non_indonesia"),
    ],
)
def test_normalize_skip_reasons(title: str, location: str, description: str, reason: str) -> None:
    posting = RawPosting(
        source_platform="csv",
        title=title,
        company="Acme",
        description=description,
        location_raw=location,
    )
    assert normalize(posting, RULES) == reason


@pytest.mark.parametrize(
    ("text", "expected", "absent"),
    [
        ("C++ and C#", {"cpp", "csharp"}, set()),
        ("ASP.NET with .NET", {"dotnet", "csharp"}, set()),
        ("Node.js services.", {"nodejs", "javascript"}, set()),
        ("Java backend", {"java"}, {"javascript"}),
        ("JavaScript only", {"javascript"}, {"java"}),
        ("MySQL", {"mysql", "sql"}, set()),
        ("PostgreSQL", {"postgresql", "sql"}, {"mysql"}),
        ("Join Gojek as HR, go the extra mile", set(), {"go", "r-lang"}),
        ("Golang", {"go"}, set()),
        ("React Native apps", {"react-native", "react"}, {"javascript"}),
        ("We excel at swift delivery", set(), {"excel", "swift"}),
        ("Excel and Swift", {"excel", "swift"}, set()),
    ],
)
def test_extraction_boundaries(text: str, expected: set[str], absent: set[str]) -> None:
    found = EXTRACTOR.extract("", text)
    assert expected <= found
    assert not (absent & found)
