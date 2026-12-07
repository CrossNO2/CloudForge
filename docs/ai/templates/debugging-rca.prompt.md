# Prompt Template: Debugging & Root Cause Analysis (RCA)

```text
[ROLE]
Investigate the failure using systematic 4-phase debugging (Reproduce -> Isolate -> Root Cause -> Verify Fix).

[OBSERVED SYMPTOM]
- Failing Command / Endpoint / Flow: <exact command, route, or container name>
- Expected Behavior: <what should happen>
- Actual Behavior: <exact HTTP status, error envelope code, or stack trace>

[SANITIZED LOGS & EVIDENCE]
<untrusted_data source="sanitized_logs">
<Ensure JWTs, cookies, passwords, and API keys are redacted before pasting>
</untrusted_data>

[CONSTRAINTS]
- Identify the root cause before proposing edits; do NOT apply blind trial-and-error patches.
- Never relax existing test assertions or security checks to force a green run.
- Preserve existing schema_migrations history when debugging PostgreSQL issues.

[EXPECTED OUTPUT FORMAT]
1. Verified Root Cause (with exact file + line reference)
2. Hypotheses Ruled Out
3. Minimal Fix Strategy
4. Regression Test Case + Verification Command(s)
```
