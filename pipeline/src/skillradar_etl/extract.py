"""Rule-based skill extraction (SRS §10.5)."""

from __future__ import annotations

import re
from collections.abc import Hashable, Iterable, Mapping

from skillradar_etl.normalize import clean_text

_BEFORE = r"(?<![\w+#.])"
_AFTER = r"(?![\w+#])"


def _compile(aliases: Iterable[str], flags: int = 0) -> re.Pattern[str] | None:
    # Longest first so "react native" wins over "react".
    ordered = sorted(aliases, key=len, reverse=True)
    if not ordered:
        return None
    body = "|".join(map(re.escape, ordered))
    return re.compile(f"{_BEFORE}(?:{body}){_AFTER}", flags)


class SkillExtractor[K: Hashable]:
    """Matches aliases in text. Keys are skill ids (database) or slugs (YAML)."""

    def __init__(
        self,
        aliases: Iterable[tuple[K, str, bool]],
        implications: Mapping[K, Iterable[K]],
    ) -> None:
        self._sensitive: dict[str, K] = {}
        self._insensitive: dict[str, K] = {}
        for key, alias, case_sensitive in aliases:
            text = clean_text(alias)
            if not text:
                continue
            if case_sensitive:
                self._sensitive[text] = key
            else:
                self._insensitive[text.lower()] = key
        self._sensitive_re = _compile(self._sensitive)
        self._insensitive_re = _compile(self._insensitive, re.IGNORECASE)
        self._implications = {key: tuple(targets) for key, targets in implications.items()}

    def extract(self, title: str, description: str) -> set[K]:
        text = clean_text(f"{title}\n{description}")
        found: set[K] = set()
        if self._sensitive_re:
            found.update(self._sensitive[m] for m in self._sensitive_re.findall(text))
        if self._insensitive_re:
            for match in self._insensitive_re.findall(text):
                key = self._insensitive.get(match.lower())
                if key is not None:
                    found.add(key)
        # One level of implications only.
        implied = {target for key in found for target in self._implications.get(key, ())}
        return found | implied
