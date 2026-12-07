# CloudForge Repo-Local Agent Skills Library (`AI-02`)

Version-controlled engineering skills used by CloudForge's Hybrid Agent Hub ([ADR-0007](../docs/adr/0007-hybrid-ai-agent-hub-architecture.md)) and LLM-assisted development workflows ([AI-01](../docs/ai/LLM_ENGINEERING_GUIDELINES.md)).

> **Strict Separation**: These repository skills are versioned alongside CloudForge code and contracts, completely independent from any developer's personal IDE global skills.

---

## Directory Layout

```text
skills/
  _schema/
    skill.schema.json          # Frontmatter & required section contract
  _scripts/
    validate_skills.py         # Pure Python 3.12 validator & skill router
    test_validate_skills.py    # Unit tests (live + negative boundary cases)
  go-backend-engineering/      # Go, Chi, pgx, sqlc, ClubHub RBAC & concurrency
  nextjs-frontend-engineering/ # App Router, BFF HttpOnly sessions, CSRF, OpenAPI types
  database-engineering/        # Postgres isolation, golang-migrate, indexes, EXPLAIN
  security-review/             # Multi-club RBAC, BFF CSRF, MCP & secret redaction audit
```

---

## Authoring Rules

1. **No Empty Placeholder Skills**: Add new skills only when backed by concrete reference guides, realistic evaluation tasks, and active workflows.
2. **Mandatory Metadata & Sections**: Every `SKILL.md` must declare `name`, `version`, `description`, `activation_conditions`, and `allowed_tags` in YAML frontmatter plus the 7 required sections defined in `_schema/skill.schema.json`:
   - `Required Context`
   - `Instructions`
   - `Expected Outputs`
   - `Constraints`
   - `Verification Checklist`
   - `References`
   - `Examples`
3. **Evaluation Tasks Required**: Each skill must maintain at least 3 representative evaluation tasks in `evals/tasks.json` tested for discovery accuracy.

---

## Validation Commands

Run from repository root:

```bash
python skills/_scripts/validate_skills.py
python -m unittest discover -s skills/_scripts -v
```
