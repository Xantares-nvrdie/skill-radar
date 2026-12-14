from __future__ import annotations

from collections.abc import Iterable
from typing import Protocol

from skillradar_etl.models import RawPosting


class SourceAdapter(Protocol):
    name: str

    def fetch(self) -> Iterable[RawPosting]: ...
