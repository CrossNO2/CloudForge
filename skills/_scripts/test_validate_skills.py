"""Unit tests for CloudForge repo-local Agent Skills schema validator and discovery engine."""

from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import validate_skills as vs  # noqa: E402


class SkillValidatorTests(unittest.TestCase):
    def setUp(self) -> None:
        self.skills_root = Path(__file__).resolve().parent.parent

    def test_live_skills_repository_passes_with_four_skills_and_full_eval_routing(self) -> None:
        report = vs.validate_all_skills(self.skills_root)
        self.assertEqual(report.errors, [], f"Unexpected validation errors: {report.errors}")
        self.assertEqual(len(report.skills), 4)
        self.assertEqual(report.eval_total, 12)
        self.assertEqual(report.eval_matched, 12)

    def test_discovery_routes_representative_prompts_to_expected_skill(self) -> None:
        report = vs.validate_all_skills(self.skills_root)
        self.assertEqual(report.errors, [])

        cases = [
            (
                "Implement a Chi HTTP handler in member-service with sqlc and pgxpool",
                "go-backend-engineering",
            ),
            (
                "Add a Next.js App Router Server Component and BFF CSRF double-submit test",
                "nextjs-frontend-engineering",
            ),
            (
                "Write a 000003 golang-migrate PostgreSQL schema migration with partial unique index",
                "database-engineering",
            ),
            (
                "Perform a ClubHub RBAC cross-club IDOR and MCP path traversal security audit",
                "security-review",
            ),
        ]
        for prompt, expected in cases:
            top = vs.match_skills(prompt, report.skills, top_k=1)
            self.assertTrue(top)
            self.assertEqual(top[0][0].name, expected)
            self.assertGreater(top[0][1], 0)

    def test_rejects_invalid_skill_directories(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp) / "bad-skill"
            (base / "references").mkdir(parents=True)
            (base / "evals").mkdir(parents=True)
            (base / "references" / "ref.md").write_text("# Ref\n", encoding="utf-8")
            (base / "evals" / "tasks.json").write_text(
                json.dumps(
                    [
                        {
                            "id": f"t-{i}",
                            "prompt": "test prompt",
                            "expected_skill": "bad-skill",
                            "must_include": ["a"],
                            "must_not_include": ["b"],
                            "verification_checks": ["check"],
                        }
                        for i in range(3)
                    ]
                ),
                encoding="utf-8",
            )

            # 1. Name mismatch + bad semver + missing Verification Checklist + broken link
            (base / "SKILL.md").write_text(
                """---
name: wrong-name
version: 1.0
description: Too short
activation_conditions:
  - only one trigger
allowed_tags: [go]
---

## Required Context
Context here.

## Instructions
Do stuff.

## Expected Outputs
Outputs.

## Constraints
Constraints.

## References
- [Missing File](references/missing.md)

## Examples
Example.
""",
                encoding="utf-8",
            )

            meta, _, errors = vs.validate_skill_dir(base)
            self.assertIsNone(meta)
            joined = "\n".join(errors)
            self.assertIn("must match directory name", joined)
            self.assertIn("MAJOR.MINOR.PATCH", joined)
            self.assertIn("at least 20 characters", joined)
            self.assertIn("at least 2 items", joined)
            self.assertIn("missing required section '## Verification Checklist'", joined)
            self.assertIn("broken relative link 'references/missing.md'", joined)


if __name__ == "__main__":
    unittest.main()
