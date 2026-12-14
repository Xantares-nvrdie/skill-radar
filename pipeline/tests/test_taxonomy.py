from __future__ import annotations

from pathlib import Path

from skillradar_etl.taxonomy import load_search_queries, validate_taxonomy

REPO_TAXONOMY = Path(__file__).resolve().parents[2] / "data" / "taxonomy"


def test_repo_taxonomy_is_valid() -> None:
    errors = validate_taxonomy(REPO_TAXONOMY)
    assert errors == []


def test_repo_roles_define_search_queries() -> None:
    queries = load_search_queries(REPO_TAXONOMY)
    assert len(queries) >= 5


def test_rejects_ambiguous_short_and_cyclic_skills(tmp_path: Path) -> None:
    (tmp_path / "roles.yaml").write_text(
        "roles:\n  - slug: swe\n    name: SWE\n    priority: 1\n    keywords: [software]\n",
        encoding="utf-8",
    )
    (tmp_path / "skills.yaml").write_text(
        """
skills:
  - slug: go
    name: Go
    category: language
    aliases:
      - { alias: go }
    implies: [sql]
  - slug: sql
    name: SQL
    category: language
    aliases:
      - { alias: sq, case_sensitive: false }
    implies: [go]
""",
        encoding="utf-8",
    )
    for name in ("locations.yaml", "levels.yaml", "work_modes.yaml"):
        (tmp_path / name).write_text("placeholder: true\n", encoding="utf-8")

    errors = validate_taxonomy(tmp_path)
    joined = "\n".join(errors)
    assert "ambiguous bare alias" in joined
    assert "case_sensitive: true" in joined
    assert "cycle detected" in joined
