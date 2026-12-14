from __future__ import annotations

import httpx
import pytest

from skillradar_etl.sources.google_jobs import GoogleJobsAdapter


def test_google_jobs_maps_linkedin_via_and_respects_budget() -> None:
    calls: list[dict[str, str]] = []

    def handler(request: httpx.Request) -> httpx.Response:
        params = dict(request.url.params)
        calls.append(params)
        if "next_page_token" not in params:
            return httpx.Response(
                200,
                json={
                    "jobs_results": [
                        {
                            "job_id": "abc123",
                            "title": "Software Engineer Intern",
                            "company_name": "PT Contoh Tech",
                            "location": "Jakarta Selatan",
                            "via": "via LinkedIn",
                            "description": "Build Go and PostgreSQL services.",
                            "detected_extensions": {
                                "work_from_home": True,
                                "schedule_type": "Internship",
                                "posted_at": "2 days ago",
                            },
                            "apply_options": [
                                {"title": "Apply on Glints", "link": "https://glints.example/1"},
                                {
                                    "title": "Apply on LinkedIn",
                                    "link": "https://linkedin.example/1",
                                },
                            ],
                        }
                    ],
                    "serpapi_pagination": {"next_page_token": "tok-2"},
                },
            )
        return httpx.Response(
            200,
            json={
                "jobs_results": [
                    {
                        "job_id": "def456",
                        "title": "Backend Engineer",
                        "company_name": "PT Kedua",
                        "location": "Bandung",
                        "via": "via JobStreet",
                        "description": "Write Python APIs.",
                    }
                ],
                "serpapi_pagination": {"next_page_token": "tok-3"},
            },
        )

    adapter = GoogleJobsAdapter(
        api_key="secret-key",
        queries=["Software Engineer Intern Indonesia"],
        max_searches=2,
        transport=httpx.MockTransport(handler),
        sleep_fn=lambda _: None,
    )
    postings = list(adapter.fetch())

    assert adapter.searches_used == 2
    assert len(calls) == 2
    assert len(postings) == 2

    first = postings[0]
    assert first.source_platform == "google_jobs"
    assert first.origin_platform == "LinkedIn"
    assert first.source_url == "https://linkedin.example/1"
    assert first.work_mode_hint == "Remote"
    assert first.level_hint == "Internship"
    assert first.location_raw == "Jakarta Selatan"


def test_google_jobs_error_never_leaks_api_key() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(401, json={"error": "Invalid API key"})

    adapter = GoogleJobsAdapter(
        api_key="super-secret-value-123",
        queries=["Data Analyst Indonesia"],
        transport=httpx.MockTransport(handler),
        sleep_fn=lambda _: None,
    )
    with pytest.raises(RuntimeError) as exc:
        list(adapter.fetch())
    assert "super-secret-value-123" not in str(exc.value)
