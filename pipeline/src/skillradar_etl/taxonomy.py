from __future__ import annotations

import re
from pathlib import Path
from typing import Any

import yaml

from skillradar_etl.extract import SkillExtractor
from skillradar_etl.normalize import Rules, build_rules

SLUG_RE = re.compile(r"^[a-z0-9]+(-[a-z0-9]+)*$")
VALID_CATEGORIES = frozenset(
    {
        "language",
        "framework",
        "library",
        "database",
        "cloud",
        "devops",
        "data",
        "ml",
        "design",
        "product",
        "testing",
        "tool",
        "methodology",
    }
)
FORBIDDEN_BARE_ALIASES = frozenset({"go", "r", "c"})


class TaxonomyError(ValueError):
    """Raised when taxonomy YAML files violate SRS §10.5 / §11 constraints."""


def load_yaml(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as f:
        data = yaml.safe_load(f)
    if not isinstance(data, dict):
        raise TaxonomyError(f"{path.name}: expected a YAML mapping at root")
    return data


def load_rules(taxonomy_dir: Path) -> Rules:
    return build_rules(
        load_yaml(taxonomy_dir / "roles.yaml"),
        load_yaml(taxonomy_dir / "levels.yaml"),
        load_yaml(taxonomy_dir / "work_modes.yaml"),
        load_yaml(taxonomy_dir / "locations.yaml"),
    )


def load_extractor(taxonomy_dir: Path) -> SkillExtractor[str]:
    """Slug-keyed extractor built from YAML, for dry runs and tests (no database)."""
    skills = load_yaml(taxonomy_dir / "skills.yaml")["skills"]
    return SkillExtractor(
        (
            (s["slug"], a["alias"], bool(a.get("case_sensitive", False)))
            for s in skills
            for a in s["aliases"]
        ),
        {s["slug"]: s.get("implies") or [] for s in skills},
    )


def load_search_queries(taxonomy_dir: Path) -> list[str]:
    roles_data = load_yaml(taxonomy_dir / "roles.yaml")
    queries: list[str] = []
    seen: set[str] = set()
    for role in roles_data.get("roles", []):
        for q in role.get("search_queries", []) or []:
            cleaned = str(q).strip()
            if cleaned and cleaned.lower() not in seen:
                seen.add(cleaned.lower())
                queries.append(cleaned)
    return queries


def validate_taxonomy(taxonomy_dir: Path) -> list[str]:
    errors: list[str] = []

    # 1. Roles
    roles_data = load_yaml(taxonomy_dir / "roles.yaml")
    roles = roles_data.get("roles")
    if not isinstance(roles, list) or not roles:
        errors.append("roles.yaml: must define at least one role")
    else:
        seen_role_slugs: set[str] = set()
        seen_priorities: set[int] = set()
        for role in roles:
            slug = str(role.get("slug", "")).strip()
            if not SLUG_RE.match(slug) or len(slug) > 50:
                errors.append(f"roles.yaml: invalid slug {slug!r}")
            elif slug in seen_role_slugs:
                errors.append(f"roles.yaml: duplicate slug {slug!r}")
            seen_role_slugs.add(slug)

            prio = role.get("priority")
            if not isinstance(prio, int) or prio < 1:
                errors.append(f"roles.yaml: role {slug!r} must have integer priority >= 1")
            elif prio in seen_priorities:
                errors.append(f"roles.yaml: duplicate priority {prio}")
            else:
                seen_priorities.add(prio)

            if not role.get("keywords"):
                errors.append(f"roles.yaml: role {slug!r} must have at least one keyword")

    # 2. Skills, aliases, implications
    skills_data = load_yaml(taxonomy_dir / "skills.yaml")
    skills = skills_data.get("skills")
    if not isinstance(skills, list) or not skills:
        errors.append("skills.yaml: must define at least one skill")
        return errors

    seen_skill_slugs: set[str] = set()
    seen_aliases: dict[str, str] = {}
    implications: dict[str, list[str]] = {}

    for skill in skills:
        slug = str(skill.get("slug", "")).strip()
        if not SLUG_RE.match(slug) or len(slug) > 50:
            errors.append(f"skills.yaml: invalid slug {slug!r}")
        elif slug in seen_skill_slugs:
            errors.append(f"skills.yaml: duplicate slug {slug!r}")
        seen_skill_slugs.add(slug)

        category = str(skill.get("category", "")).strip()
        if category not in VALID_CATEGORIES:
            errors.append(f"skills.yaml: skill {slug!r} has invalid category {category!r}")

        aliases = skill.get("aliases") or []
        if not aliases:
            errors.append(f"skills.yaml: skill {slug!r} must have at least one alias")

        for item in aliases:
            alias = str(item.get("alias", "")).strip()
            case_sensitive = bool(item.get("case_sensitive", False))
            if not alias:
                errors.append(f"skills.yaml: empty alias in skill {slug!r}")
                continue
            low = alias.lower()
            if low in FORBIDDEN_BARE_ALIASES:
                errors.append(
                    f"skills.yaml: ambiguous bare alias {alias!r} forbidden in skill {slug!r}"
                )
            if len(alias) < 3 and not case_sensitive:
                errors.append(
                    f"skills.yaml: alias {alias!r} (< 3 chars) in skill {slug!r} "
                    "must set case_sensitive: true"
                )
            if low in seen_aliases:
                errors.append(
                    f"skills.yaml: alias {alias!r} collides between {seen_aliases[low]!r} "
                    f"and {slug!r}"
                )
            seen_aliases[low] = slug

        implications[slug] = [str(x).strip() for x in (skill.get("implies") or [])]

    # Check implication targets exist & graph is acyclic
    for slug, targets in implications.items():
        for target in targets:
            if target == slug:
                errors.append(f"skills.yaml: skill {slug!r} cannot imply itself")
            elif target not in seen_skill_slugs:
                errors.append(f"skills.yaml: skill {slug!r} implies unknown skill {target!r}")

    visiting: set[str] = set()
    visited: set[str] = set()

    def dfs(node: str) -> bool:
        if node in visiting:
            return True
        if node in visited:
            return False
        visiting.add(node)
        for nxt in implications.get(node, []):
            if nxt in seen_skill_slugs and dfs(nxt):
                return True
        visiting.remove(node)
        visited.add(node)
        return False

    for slug in seen_skill_slugs:
        if dfs(slug):
            errors.append(f"skills.yaml: cycle detected in implies starting at {slug!r}")
            break

    # 3. Validate other taxonomy files parse cleanly
    for name in ("locations.yaml", "levels.yaml", "work_modes.yaml"):
        load_yaml(taxonomy_dir / name)

    return errors
