"""Validator and deterministic discovery engine for CloudForge repo-local Agent Skills."""

from __future__ import annotations

import json
import re
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

REQUIRED_SECTIONS = (
    "Required Context",
    "Instructions",
    "Expected Outputs",
    "Constraints",
    "Verification Checklist",
    "References",
    "Examples",
)

KEBAB_CASE_RE = re.compile(r"^[a-z0-9]+(?:-[a-z0-9]+)*$")
SEMVER_RE = re.compile(r"^\d+\.\d+\.\d+$")
LINK_RE = re.compile(r"\[[^\]]+\]\(([^)\s]+)\)")
TOKEN_RE = re.compile(r"[a-z0-9]+")


@dataclass(frozen=True)
class SkillMetadata:
    name: str
    version: str
    description: str
    activation_conditions: tuple[str, ...]
    allowed_tags: tuple[str, ...]
    path: Path


@dataclass
class ValidationReport:
    skills: list[SkillMetadata] = field(default_factory=list)
    errors: list[str] = field(default_factory=list)
    eval_total: int = 0
    eval_matched: int = 0


def _strip_quotes(raw: str) -> str:
    val = raw.strip()
    if len(val) >= 2 and ((val[0] == '"' and val[-1] == '"') or (val[0] == "'" and val[-1] == "'")):
        return val[1:-1]
    return val


def parse_frontmatter(markdown: str) -> tuple[dict[str, Any], str]:
    """Parse YAML frontmatter delimited by --- lines using Python stdlib only."""
    lines = markdown.splitlines()
    if not lines or lines[0].strip() != "---":
        raise ValueError("SKILL.md must start with YAML frontmatter delimiter '---'")

    end_idx = -1
    for i in range(1, len(lines)):
        if lines[i].strip() == "---":
            end_idx = i
            break
    if end_idx == -1:
        raise ValueError("Closing YAML frontmatter delimiter '---' not found")

    raw_fm = lines[1:end_idx]
    body = "\n".join(lines[end_idx + 1 :])

    data: dict[str, Any] = {}
    current_list_key: str | None = None

    for line in raw_fm:
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue

        if stripped.startswith("- "):
            if current_list_key is None or not isinstance(data.get(current_list_key), list):
                raise ValueError(f"Unexpected list item outside list key: {stripped}")
            data[current_list_key].append(_strip_quotes(stripped[2:]))
            continue

        current_list_key = None
        if ":" not in line:
            raise ValueError(f"Invalid frontmatter line: {line}")

        key, rest = line.split(":", 1)
        key = key.strip()
        val = rest.strip()

        if not val:
            data[key] = []
            current_list_key = key
        elif val.startswith("[") and val.endswith("]"):
            inner = val[1:-1].strip()
            items = [_strip_quotes(x) for x in inner.split(",") if x.strip()] if inner else []
            data[key] = items
        else:
            data[key] = _strip_quotes(val)

    return data, body


def extract_h2_sections(body: str) -> dict[str, str]:
    """Extract H2 ('## Heading') sections and their trimmed content."""
    sections: dict[str, str] = {}
    current_heading: str | None = None
    buffer: list[str] = []

    for line in body.splitlines():
        if line.startswith("## "):
            if current_heading is not None:
                sections[current_heading] = "\n".join(buffer).strip()
            current_heading = line[3:].strip()
            buffer = []
        elif current_heading is not None:
            buffer.append(line)

    if current_heading is not None:
        sections[current_heading] = "\n".join(buffer).strip()

    return sections


def _check_relative_links(skill_md: Path, markdown: str) -> list[str]:
    errors: list[str] = []
    for match in LINK_RE.finditer(markdown):
        target = match.group(1)
        if target.startswith(("http://", "https://", "mailto:", "#")):
            continue
        clean_target = target.split("#", 1)[0]
        resolved = (skill_md.parent / clean_target).resolve()
        if not resolved.exists():
            errors.append(f"{skill_md}: broken relative link '{target}' -> {resolved}")
    return errors


def _validate_eval_tasks(skill_dir: Path, skill_name: str) -> tuple[list[dict[str, Any]], list[str]]:
    errors: list[str] = []
    eval_file = skill_dir / "evals" / "tasks.json"
    if not eval_file.is_file():
        return [], [f"{skill_dir.name}: missing required evals/tasks.json"]

    try:
        payload = json.loads(eval_file.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        return [], [f"{eval_file}: invalid JSON ({exc})"]

    if not isinstance(payload, list) or len(payload) < 3:
        return [], [f"{eval_file}: must contain at least 3 representative evaluation tasks"]

    required_task_keys = (
        "id",
        "prompt",
        "expected_skill",
        "must_include",
        "must_not_include",
        "verification_checks",
    )
    for idx, task in enumerate(payload):
        if not isinstance(task, dict):
            errors.append(f"{eval_file}[{idx}]: task must be a JSON object")
            continue
        for key in required_task_keys:
            if key not in task:
                errors.append(f"{eval_file}[{idx}]: missing field '{key}'")
        if task.get("expected_skill") != skill_name:
            errors.append(
                f"{eval_file}[{idx}]: expected_skill '{task.get('expected_skill')}' != '{skill_name}'"
            )
        for list_key in ("must_include", "must_not_include", "verification_checks"):
            val = task.get(list_key)
            if not isinstance(val, list) or len(val) == 0:
                errors.append(f"{eval_file}[{idx}]: '{list_key}' must be a non-empty list")

    return payload, errors


def validate_skill_dir(skill_dir: Path) -> tuple[SkillMetadata | None, list[dict[str, Any]], list[str]]:
    """Validate one skill directory against the schema, section contract, links, and eval tasks."""
    errors: list[str] = []
    skill_md = skill_dir / "SKILL.md"
    if not skill_md.is_file():
        return None, [], [f"{skill_dir.name}: missing SKILL.md"]

    raw_text = skill_md.read_text(encoding="utf-8")
    try:
        fm, body = parse_frontmatter(raw_text)
    except ValueError as exc:
        return None, [], [f"{skill_md}: {exc}"]

    for req_key in ("name", "version", "description", "activation_conditions", "allowed_tags"):
        if req_key not in fm:
            errors.append(f"{skill_md}: missing frontmatter field '{req_key}'")

    name = str(fm.get("name", ""))
    version = str(fm.get("version", ""))
    description = str(fm.get("description", ""))
    activation_conditions = fm.get("activation_conditions", [])
    allowed_tags = fm.get("allowed_tags", [])

    if not KEBAB_CASE_RE.match(name):
        errors.append(f"{skill_md}: 'name' must be lowercase kebab-case (got '{name}')")
    if name and name != skill_dir.name:
        errors.append(f"{skill_md}: 'name' ('{name}') must match directory name ('{skill_dir.name}')")
    if not SEMVER_RE.match(version):
        errors.append(f"{skill_md}: 'version' must follow MAJOR.MINOR.PATCH semver (got '{version}')")
    if len(description.strip()) < 20:
        errors.append(f"{skill_md}: 'description' must be at least 20 characters")
    if not isinstance(activation_conditions, list) or len(activation_conditions) < 2:
        errors.append(f"{skill_md}: 'activation_conditions' must have at least 2 items")
    if not isinstance(allowed_tags, list) or len(allowed_tags) < 1:
        errors.append(f"{skill_md}: 'allowed_tags' must have at least 1 tag")

    sections = extract_h2_sections(body)
    for sec in REQUIRED_SECTIONS:
        if sec not in sections:
            errors.append(f"{skill_md}: missing required section '## {sec}'")
        elif not sections[sec].strip():
            errors.append(f"{skill_md}: section '## {sec}' must not be empty")

    errors.extend(_check_relative_links(skill_md, raw_text))

    refs_dir = skill_dir / "references"
    if not refs_dir.is_dir() or not any(p.suffix == ".md" for p in refs_dir.iterdir() if p.is_file()):
        errors.append(f"{skill_dir.name}: references/ directory must contain at least one .md file")

    tasks, task_errors = _validate_eval_tasks(skill_dir, skill_dir.name)
    errors.extend(task_errors)

    if errors:
        return None, tasks, errors

    meta = SkillMetadata(
        name=name,
        version=version,
        description=description,
        activation_conditions=tuple(str(x) for x in activation_conditions),
        allowed_tags=tuple(str(x) for x in allowed_tags),
        path=skill_md,
    )
    return meta, tasks, []


def discover_skills(skills_root: Path) -> list[Path]:
    """Return non-hidden skill directories under skills_root (ignoring _schema, _scripts, etc.)."""
    return sorted(
        d for d in skills_root.iterdir() if d.is_dir() and not d.name.startswith(("_", "."))
    )


def match_skills(prompt: str, skills: list[SkillMetadata], top_k: int = 2) -> list[tuple[SkillMetadata, int]]:
    """Score skills deterministically against a task prompt using activation phrases, tags, and name."""
    lowered = prompt.lower()
    prompt_tokens = set(TOKEN_RE.findall(lowered))
    scored: list[tuple[SkillMetadata, int]] = []

    for skill in skills:
        score = 0
        for phrase in skill.activation_conditions:
            phrase_l = phrase.lower()
            if phrase_l in lowered:
                score += 12
            else:
                phrase_tokens = set(TOKEN_RE.findall(phrase_l))
                overlap = phrase_tokens & prompt_tokens
                score += 3 * len(overlap)

        for tag in skill.allowed_tags:
            tag_l = tag.lower()
            if tag_l in lowered:
                score += 6
            else:
                tag_tokens = set(TOKEN_RE.findall(tag_l))
                score += 2 * len(tag_tokens & prompt_tokens)

        name_tokens = set(TOKEN_RE.findall(skill.name.lower()))
        score += 4 * len(name_tokens & prompt_tokens)

        scored.append((skill, score))

    scored.sort(key=lambda pair: (-pair[1], pair[0].name))
    return scored[:top_k]


def validate_all_skills(skills_root: Path) -> ValidationReport:
    """Validate all repo-local skills and verify 100% deterministic skill discovery on eval tasks."""
    report = ValidationReport()
    dirs = discover_skills(skills_root)
    if not dirs:
        report.errors.append(f"No skill directories found in {skills_root}")
        return report

    all_tasks: list[dict[str, Any]] = []
    for d in dirs:
        meta, tasks, errs = validate_skill_dir(d)
        report.errors.extend(errs)
        if meta is not None:
            report.skills.append(meta)
        all_tasks.extend(tasks)

    if report.skills and all_tasks:
        for task in all_tasks:
            prompt = str(task.get("prompt", ""))
            expected = str(task.get("expected_skill", ""))
            report.eval_total += 1
            ranked = match_skills(prompt, report.skills, top_k=1)
            if ranked and ranked[0][0].name == expected and ranked[0][1] > 0:
                report.eval_matched += 1
            else:
                got = ranked[0][0].name if ranked else "NONE"
                report.errors.append(
                    f"Eval discovery mismatch for task '{task.get('id')}': expected '{expected}', got '{got}'"
                )

    return report


def main() -> int:
    skills_root = Path(__file__).resolve().parent.parent
    report = validate_all_skills(skills_root)

    print(f"Skills validated: {len(report.skills)}")
    for s in report.skills:
        print(f"  - {s.name} v{s.version} (tags={','.join(s.allowed_tags)})")
    print(f"Eval discovery routing: {report.eval_matched}/{report.eval_total} matched")

    if report.errors:
        print(f"Validation FAILED with {len(report.errors)} error(s):", file=sys.stderr)
        for err in report.errors:
            print(f"  * {err}", file=sys.stderr)
        return 1

    print("Validation PASSED: 0 errors, 0 broken links.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
