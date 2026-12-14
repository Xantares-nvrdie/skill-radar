from __future__ import annotations

from pathlib import Path

from skillradar_etl.sources.csv_import import CsvImportAdapter


def test_csv_import_reads_valid_rows_and_skips_incomplete(tmp_path: Path) -> None:
    csv_file = tmp_path / "jobs.csv"
    csv_file.write_text(
        "title,company,location,work_mode,experience_level,origin_platform,description\n"
        "Data Analyst Intern,PT Maju,Jakarta,Hybrid,intern,LinkedIn,Requires SQL and Python\n"
        "Missing Description,PT Kosong,Bandung,WFO,entry,Glints,\n",
        encoding="utf-8",
    )

    postings = list(CsvImportAdapter(csv_file).fetch())
    assert len(postings) == 1
    assert postings[0].source_platform == "csv"
    assert postings[0].origin_platform == "LinkedIn"
    assert postings[0].location_raw == "Jakarta"
    assert postings[0].work_mode_hint == "Hybrid"
    assert postings[0].level_hint == "intern"
