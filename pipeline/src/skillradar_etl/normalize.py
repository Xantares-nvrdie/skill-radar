"""Normalization, classification, and dedup hashing (SRS §10.3-10.4)."""

from __future__ import annotations

import hashlib
import html
import re
import unicodedata
from collections.abc import Iterable
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import Any

from skillradar_etl.models import RawPosting

_TAG_RE = re.compile(r"</?[a-zA-Z][^>]*>")
_SEPARATORS_RE = re.compile(r"[/\-_|]")
_BRACKETS_RE = re.compile(r"\([^)]*\)|\[[^\]]*\]|\{[^}]*\}")
_LEGAL_FORMS = frozenset({"pt", "cv", "tbk", "persero", "ltd", "inc", "pte", "corp"})
_YEARS_RE = re.compile(
    r"\b(\d{1,2})\s*(?:(?:-|–|—|to|sampai|hingga|s/d)\s*\d{1,2}\s*)?\+?\s*(?:years?|yrs?|tahun)\b",
    re.IGNORECASE,
)
_EXPERIENCE_RE = re.compile(r"experience|pengalaman", re.IGNORECASE)
_RELATIVE_RE = re.compile(
    r"(\d+)\+?\s*(minute|hour|day|week|month|menit|jam|hari|minggu|bulan)", re.IGNORECASE
)
_UNIT_HOURS = {
    "minute": 1 / 60,
    "menit": 1 / 60,
    "hour": 1,
    "jam": 1,
    "day": 24,
    "hari": 24,
    "week": 24 * 7,
    "minggu": 24 * 7,
    "month": 24 * 30,
    "bulan": 24 * 30,
}


def clean_text(value: str | None) -> str:
    """Strip HTML, apply NFKC, drop NULs, and collapse whitespace."""
    if not value:
        return ""
    text = html.unescape(_TAG_RE.sub(" ", value))
    text = unicodedata.normalize("NFKC", text).replace("\x00", "")
    return " ".join(text.split())


def norm_key(value: str) -> str:
    """Form used for keyword matching: NFKC, lowercase, / - _ | as spaces."""
    text = unicodedata.normalize("NFKC", value).lower()
    return " ".join(_SEPARATORS_RE.sub(" ", text).split())


def company_norm(value: str) -> str:
    text = unicodedata.normalize("NFKC", value).lower()
    # Dots are removed first so "P.T." becomes "pt".
    text = re.sub(r"[^\w\s]", " ", text.replace(".", ""))
    return " ".join(w for w in text.split() if w not in _LEGAL_FORMS)


def keyword_pattern(keywords: Iterable[str]) -> re.Pattern[str]:
    """One word-boundary pattern over normalized keywords; never matches when empty."""
    keys = sorted({norm_key(str(k)) for k in keywords} - {""}, key=len, reverse=True)
    if not keys:
        return re.compile(r"(?!)")
    return re.compile(r"(?<!\w)(?:" + "|".join(map(re.escape, keys)) + r")(?!\w)")


@dataclass(frozen=True)
class RoleRule:
    slug: str
    priority: int
    include: re.Pattern[str]
    exclude: re.Pattern[str]


@dataclass(frozen=True)
class Rules:
    roles: tuple[RoleRule, ...]
    levels: tuple[tuple[str, re.Pattern[str]], ...]
    entry_max_years: int
    mid_max_years: int
    work_modes: tuple[tuple[str, re.Pattern[str]], ...]
    cities: tuple[tuple[str, re.Pattern[str]], ...]
    remote: re.Pattern[str]
    country: re.Pattern[str]
    foreign: re.Pattern[str]


def build_rules(
    roles: dict[str, Any],
    levels: dict[str, Any],
    work_modes: dict[str, Any],
    locations: dict[str, Any],
) -> Rules:
    years = levels.get("years_of_experience") or {}
    return Rules(
        roles=tuple(
            sorted(
                (
                    RoleRule(
                        slug=r["slug"],
                        priority=r["priority"],
                        include=keyword_pattern(r.get("keywords") or []),
                        exclude=keyword_pattern(r.get("excludes") or []),
                    )
                    for r in roles["roles"]
                ),
                key=lambda r: r.priority,
            )
        ),
        levels=tuple(
            (item["level"], keyword_pattern(item["keywords"])) for item in levels["levels"]
        ),
        entry_max_years=int(years.get("entry_max", 1)),
        mid_max_years=int(years.get("mid_max", 4)),
        # YAML order matters: Hybrid comes first so it wins over Remote.
        work_modes=tuple(
            (mode, keyword_pattern(words)) for mode, words in work_modes["work_modes"].items()
        ),
        cities=tuple(
            (city, keyword_pattern(variants)) for city, variants in locations["cities"].items()
        ),
        remote=keyword_pattern(locations.get("remote_indicators") or []),
        country=keyword_pattern(locations.get("country_indicators") or []),
        foreign=keyword_pattern(locations.get("foreign_indicators") or []),
    )


def classify_role(title: str, rules: Rules) -> str | None:
    key = norm_key(title)
    for role in rules.roles:
        if role.include.search(key) and not role.exclude.search(key):
            return role.slug
    return None


def _match_first(text: str, patterns: tuple[tuple[str, re.Pattern[str]], ...]) -> str | None:
    for name, pattern in patterns:
        if pattern.search(text):
            return name
    return None


def _level_from_years(description: str, rules: Rules) -> str | None:
    for match in _YEARS_RE.finditer(description):
        context = description[max(0, match.start() - 60) : match.end() + 60]
        years = int(match.group(1))
        # "Founded 10 years ago" is not an experience requirement.
        if years > 20 or not _EXPERIENCE_RE.search(context):
            continue
        if years <= rules.entry_max_years:
            return "entry"
        return "mid" if years <= rules.mid_max_years else "senior"
    return None


def classify_level(title: str, description: str, rules: Rules, known: str | None = None) -> str:
    """Title first, then the source's structured value (`known`), then the description."""
    from_title = _match_first(norm_key(title), rules.levels)
    if from_title:
        return from_title
    if known:
        key = norm_key(known)
        if any(name == key for name, _ in rules.levels):
            return key
        from_hint = _match_first(key, rules.levels)
        if from_hint:
            return from_hint
    return (
        _match_first(norm_key(description), rules.levels)
        or _level_from_years(description, rules)
        or "unknown"
    )


def classify_work_mode(title: str, description: str, rules: Rules, hint: str | None = None) -> str:
    for text in (hint, title, description):
        if not text:
            continue
        key = norm_key(text)
        found = _match_first(key, rules.work_modes)
        # "Remote / Hybrid" resolves to Hybrid because Hybrid is checked first.
        if found:
            return found
    return "Unknown"


@dataclass(frozen=True)
class Location:
    city: str
    remote: bool = False
    in_indonesia: bool = True


def map_location(raw: str | None, rules: Rules) -> Location:
    key = norm_key(raw or "")
    if not key:
        return Location("Unknown")
    remote = bool(rules.remote.search(key))
    hits = [
        (m.start(), -len(m.group()), city)
        for city, pattern in rules.cities
        if (m := pattern.search(key))
    ]
    if hits:
        return Location(min(hits)[2], remote)
    has_country = bool(rules.country.search(key))
    if not has_country and rules.foreign.search(key):
        return Location("Other", remote, in_indonesia=False)
    rest = rules.remote.sub(" ", rules.country.sub(" ", key))
    return Location("Other" if re.search(r"\w", rest) else "Unknown", remote)


def external_hash(company: str, title: str, city: str) -> str:
    title_key = norm_key(_BRACKETS_RE.sub(" ", title))
    payload = f"{company_norm(company)}|{title_key}|{city}"
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def parse_posted_at(raw: str | None, now: datetime | None = None) -> datetime | None:
    """Accept ISO dates and relative strings such as "3 days ago"."""
    if not raw:
        return None
    text = raw.strip()
    try:
        parsed = datetime.fromisoformat(text.replace("Z", "+00:00"))
        return parsed if parsed.tzinfo else parsed.replace(tzinfo=UTC)
    except ValueError:
        pass
    match = _RELATIVE_RE.search(text)
    if not match:
        return None
    hours = int(match.group(1)) * _UNIT_HOURS[match.group(2).lower()]
    try:
        return (now or datetime.now(UTC)) - timedelta(hours=hours)
    except OverflowError:
        return None


def safe_url(url: str | None) -> str | None:
    text = (url or "").strip().replace("\x00", "")
    return text if text.lower().startswith(("http://", "https://")) else None


@dataclass(frozen=True)
class NormalizedJob:
    external_hash: str
    source_platform: str
    origin_platform: str | None
    source_job_id: str | None
    source_url: str | None
    title: str
    company: str
    role_slug: str
    experience_level: str
    location: str
    location_raw: str | None
    work_mode: str
    description: str
    description_hash: str
    posted_at: datetime | None


def normalize(posting: RawPosting, rules: Rules) -> NormalizedJob | str:
    """Return a job ready to load, or the reason it was skipped."""
    # Truncate to the column sizes before classifying so reprocessing sees the same input.
    title = clean_text(posting.title)[:255].strip()
    company = clean_text(posting.company)[:150].strip()
    description = clean_text(posting.description)
    if not title or not company or not description:
        return "invalid"
    location_raw = clean_text(posting.location_raw)[:255] or None
    location = map_location(location_raw, rules)
    if not location.in_indonesia:
        return "non_indonesia"
    role = classify_role(title, rules)
    if role is None:
        return "no_role"

    work_mode = classify_work_mode(title, description, rules, posting.work_mode_hint)
    if work_mode == "Unknown" and location.remote:
        work_mode = "Remote"
    job_id = clean_text(posting.source_job_id)
    return NormalizedJob(
        external_hash=external_hash(company, title, location.city),
        source_platform=posting.source_platform,
        origin_platform=clean_text(posting.origin_platform)[:100] or None,
        source_job_id=job_id if job_id and len(job_id) <= 255 else None,
        source_url=safe_url(posting.source_url),
        title=title,
        company=company,
        role_slug=role,
        experience_level=classify_level(title, description, rules, posting.level_hint),
        location=location.city,
        location_raw=location_raw,
        work_mode=work_mode,
        description=description,
        description_hash=hashlib.sha256(description.encode("utf-8")).hexdigest(),
        posted_at=parse_posted_at(posting.posted_at_raw),
    )
