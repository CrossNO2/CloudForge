# Prompt Template: Scoped Feature Implementation

```text
[ROLE & ACTIVE SKILL]
You are implementing a scoped CloudForge / ClubHub change following:
- Skill(s): <e.g., go-backend-engineering | nextjs-frontend-engineering | database-engineering>
- Architecture Constraints: SERVICE_BOUNDARIES.md, AUTHORIZATION_MATRIX.md

[OBJECTIVE]
<Concise statement of the feature or endpoint to implement>

[AUTHORIZED CONTEXT REFERENCES]
- Contract / ADR: <e.g., docs/api-contracts/openapi.yaml, docs/adr/0004-nextjs-bff-session-and-csrf.md>
- Owned Files: <explicit list of files you are permitted to edit>
- Untrusted Repo Excerpts:
<untrusted_data source="file_path">
...
</untrusted_data>

[CONSTRAINTS & NON-GOALS]
- Do NOT cross service database boundaries or modify already-applied migrations.
- Do NOT introduce browser localStorage tokens or bypass Next.js BFF CSRF checks.
- Do NOT claim test passes or schema fields from memory; verify everything from repository context.

[EXPECTED OUTPUT FORMAT]
1. Implementation Plan & File Ownership (3-6 bullets)
2. Unified Diff or Bounded Code Changes
3. Automated Tests (happy path + negative authorization / concurrency cases)
4. Exact Verification Commands to Execute
```
