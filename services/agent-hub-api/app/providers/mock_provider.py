"""Deterministic MockModelProvider for zero-cost automated CI tests and baseline benchmarks."""

from __future__ import annotations

import json
import time

from .base import ModelRequest, ModelResponse, TokenUsage


class MockModelProvider:
    provider_name = "mock"

    async def generate_structured(self, request: ModelRequest) -> ModelResponse:
        t0 = time.perf_counter()
        agent_id = request.agent_id
        task = str(request.metadata.get("task_description", request.user_prompt[:160]))
        skills = request.metadata.get("selected_skills", [])

        if agent_id == "architect-agent":
            payload = {
                "summary": f"Implementation plan for: {task[:120]}",
                "selected_skills": skills,
                "steps": [
                    "1. Update member-service sqlc query and HTTP handler with club_id + department_id JWT scope.",
                    "2. Add PATCH/GET support in Next.js BFF allowlist.ts and update src/features/members.",
                    "3. Run Go -race tests, Vitest CSRF checks, and Playwright workflow E2E.",
                ],
                "file_ownership": {
                    "backend-agent": [
                        "services/member-service/internal/httpapi/member_handlers.go",
                        "services/member-service/internal/httpapi/member_integration_test.go",
                    ],
                    "frontend-agent": [
                        "apps/web/src/features/members/components/members-view.tsx",
                        "apps/web/src/lib/api/allowlist.ts",
                    ],
                },
                "risks": ["Ensure DEPARTMENT_LEADER never accesses members outside bound department_id."],
            }
            usage = TokenUsage(input_tokens=620, output_tokens=290)
        elif agent_id == "backend-agent":
            payload = {
                "agent": "backend-agent",
                "owned_files": request.metadata.get("owned_files", []),
                "proposal_summary": "Scoped Go handler updates propagating r.Context(), ErrorEnvelope, and audit_logs.",
                "proposed_diff": (
                    "--- a/services/member-service/internal/httpapi/member_handlers.go\n"
                    "+++ b/services/member-service/internal/httpapi/member_handlers.go\n"
                    "+// Enforce verified JWT club_id and optional department_id scope\n"
                ),
                "recommended_checks": ["gofmt -l .", "go vet ./...", "go test -count=1 -race ./..."],
            }
            usage = TokenUsage(input_tokens=740, output_tokens=340)
        elif agent_id == "frontend-agent":
            payload = {
                "agent": "frontend-agent",
                "owned_files": request.metadata.get("owned_files", []),
                "proposal_summary": "Updated Next.js feature component consuming same-origin BFF /api/v1/ route with CSRF protection.",
                "proposed_diff": (
                    "--- a/apps/web/src/features/members/components/members-view.tsx\n"
                    "+++ b/apps/web/src/features/members/components/members-view.tsx\n"
                    "+// Filter & pagination state forwarded via same-origin BFF apiRequest\n"
                ),
                "recommended_checks": ["npm run typecheck", "npm test", "npx playwright test"],
            }
            usage = TokenUsage(input_tokens=680, output_tokens=310)
        elif agent_id == "qa-security-reviewer":
            payload = {
                "agent": "qa-security-reviewer",
                "verdict": "PASS_WITH_CHECKS",
                "findings": [
                    {
                        "severity": "PASS",
                        "control": "Tenant & Department Isolation",
                        "detail": "Verified club_id and department_id originate strictly from backend JWT claims.",
                    },
                    {
                        "severity": "PASS",
                        "control": "BFF Cookie & CSRF Boundary",
                        "detail": "Zero localStorage tokens; mutations go through allowlisted BFF route handlers.",
                    },
                    {
                        "severity": "PASS",
                        "control": "Non-Overlapping File Ownership",
                        "detail": "Go backend and Next.js frontend changes modify disjoint file paths.",
                    },
                ],
                "security_checks_passed": 3,
            }
            usage = TokenUsage(input_tokens=590, output_tokens=240)
        else:
            # Single-agent generalist comparison baseline
            payload = {
                "agent": "single-agent-generalist",
                "summary": f"Single-pass plan and proposal for: {task[:120]}",
                "file_ownership": {
                    "single-agent-generalist": [
                        "services/member-service/internal/httpapi/member_handlers.go",
                        "apps/web/src/features/members/components/members-view.tsx",
                    ]
                },
                "proposed_diff": "+// Combined single-pass backend + frontend draft diff",
                "verdict": "SELF_REVIEWED",
                "security_checks_passed": 1,
            }
            usage = TokenUsage(input_tokens=1150, output_tokens=510)

        raw = json.dumps(payload, indent=2)
        duration_ms = max(1, int((time.perf_counter() - t0) * 1000))
        cost = round((usage.input_tokens * 0.00000015) + (usage.output_tokens * 0.00000060), 6)
        return ModelResponse(
            provider_name=self.provider_name,
            model_id=request.model_id,
            structured_output=payload,
            raw_text=raw,
            usage=usage,
            estimated_cost_usd=cost,
            duration_ms=duration_ms,
        )
