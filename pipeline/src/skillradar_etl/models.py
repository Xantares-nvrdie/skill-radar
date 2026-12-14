from __future__ import annotations

from dataclasses import asdict, dataclass
from typing import Any


@dataclass(frozen=True)
class RawPosting:
    source_platform: str
    title: str
    company: str
    description: str
    origin_platform: str | None = None
    source_job_id: str | None = None
    source_url: str | None = None
    location_raw: str | None = None
    work_mode_hint: str | None = None
    level_hint: str | None = None
    posted_at_raw: str | None = None

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)
