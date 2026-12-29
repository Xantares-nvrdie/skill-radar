from __future__ import annotations

import logging
import time
from collections import deque
from collections.abc import Iterable
from typing import Any

import httpx

from skillradar_etl.models import RawPosting

SERPAPI_SEARCH_URL = "https://serpapi.com/search.json"

# SerpApi passes api_key as a query param; keep httpx logging >= WARNING so URLs are never logged.
logging.getLogger("httpx").setLevel(logging.WARNING)
logging.getLogger("httpcore").setLevel(logging.WARNING)

logger = logging.getLogger(__name__)


class GoogleJobsAdapter:
    """Fetches Indonesia job postings via SerpApi Google Jobs (SRS §10.1).

    Google Jobs aggregates postings syndicated from LinkedIn, JobStreet, Glints,
    Kalibrr, and company career pages. The original board is preserved in
    `origin_platform` (from Google Jobs' `via` field).
    """

    name = "google_jobs"

    def __init__(
        self,
        api_key: str,
        queries: list[str],
        *,
        max_searches: int = 25,
        location: str = "Indonesia",
        gl: str = "id",
        hl: str = "en",
        transport: httpx.BaseTransport | None = None,
        sleep_fn: Any = time.sleep,
    ) -> None:
        if not api_key:
            raise ValueError("SERPAPI_API_KEY is required for google_jobs adapter")
        self._api_key = api_key
        self._queries = queries
        self._max_searches = max_searches
        self._location = location
        self._gl = gl
        self._hl = hl
        self._transport = transport
        self._sleep = sleep_fn
        self.searches_used = 0

    def fetch(self) -> Iterable[RawPosting]:
        self.searches_used = 0
        with httpx.Client(timeout=20.0, transport=self._transport) as client:
            # Round-robin: every query gets page 1 before any query gets page 2,
            # so a small budget still covers all roles.
            pending: deque[tuple[str, str | None]] = deque((q, None) for q in self._queries)
            while pending and self.searches_used < self._max_searches:
                query, token = pending.popleft()
                payload = self._search_page(client, query, token)
                self.searches_used += 1
                results = payload.get("jobs_results") or []
                for item in results:
                    posting = self._map_posting(item)
                    if posting is not None:
                        yield posting
                next_token = (payload.get("serpapi_pagination") or {}).get("next_page_token")
                if next_token and results:
                    pending.append((query, next_token))

    def _search_page(
        self,
        client: httpx.Client,
        query: str,
        next_page_token: str | None,
    ) -> dict[str, Any]:
        params: dict[str, str] = {
            "engine": "google_jobs",
            "q": query,
            "location": self._location,
            "gl": self._gl,
            "hl": self._hl,
            "api_key": self._api_key,
        }
        if next_page_token:
            params["next_page_token"] = next_page_token

        for attempt in range(3):
            try:
                resp = client.get(SERPAPI_SEARCH_URL, params=params)
            except httpx.TransportError as exc:
                if attempt < 2:
                    self._sleep(2**attempt)
                    continue
                # Drop the cause: it can carry the request URL (which contains api_key).
                raise RuntimeError(f"SerpApi request failed: {type(exc).__name__}") from None
            if resp.status_code in (429, 500, 502, 503, 504) and attempt < 2:
                self._sleep(2**attempt)
                continue
            if resp.status_code >= 400:
                # Raise without echoing the request URL (which contains api_key).
                raise RuntimeError(f"SerpApi request failed with HTTP {resp.status_code}")
            data: dict[str, Any] = resp.json()
            if "error" in data:
                if "hasn't returned any results" in str(data["error"]):
                    return {}
                raise RuntimeError(f"SerpApi error: {data['error']}")
            return data

        raise RuntimeError("SerpApi request failed after retries")

    @staticmethod
    def _map_posting(item: dict[str, Any]) -> RawPosting | None:
        title = str(item.get("title") or "").strip()
        company = str(item.get("company_name") or "").strip()
        description = str(item.get("description") or "").strip()
        if not title or not company or not description:
            return None

        origin = _clean_via(item.get("via"))
        detected = item.get("detected_extensions") or {}
        work_mode_hint = "Remote" if detected.get("work_from_home") else None
        level_hint = str(detected.get("schedule_type") or "").strip() or None
        posted_at_raw = str(detected.get("posted_at") or "").strip() or None
        location_raw = str(item.get("location") or "").strip() or None
        source_job_id = str(item.get("job_id") or "").strip() or None
        source_url = _pick_apply_url(item.get("apply_options") or [], origin)

        return RawPosting(
            source_platform="google_jobs",
            origin_platform=origin,
            source_job_id=source_job_id,
            source_url=source_url,
            title=title,
            company=company,
            location_raw=location_raw,
            description=description,
            work_mode_hint=work_mode_hint,
            level_hint=level_hint,
            posted_at_raw=posted_at_raw,
        )


def _clean_via(raw: Any) -> str | None:
    if not raw:
        return None
    text = str(raw).strip()
    if text.lower().startswith("via "):
        text = text[4:].strip()
    return text or None


def _pick_apply_url(options: list[dict[str, Any]], origin: str | None) -> str | None:
    first_link: str | None = None
    origin_low = origin.lower() if origin else ""
    for opt in options:
        link = str(opt.get("link") or "").strip()
        if not link:
            continue
        if first_link is None:
            first_link = link
        title = str(opt.get("title") or "").lower()
        if origin_low and origin_low in title:
            return link
    return first_link
