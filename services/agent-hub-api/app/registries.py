"""Registries for Core Agents, Repo-Local Skills, and Controlled Read-Only MCP Servers."""

from __future__ import annotations

import importlib.util
import sys
from pathlib import Path

from .models import AgentSpec, McpServerSummary, SkillSummary


class AgentRegistry:
    """Versioned registry of MVP specialized agents with explicit tool allowlists."""

    def __init__(self, model_id: str = "gemini-2.5-flash") -> None:
        self._agents: dict[str, AgentSpec] = {
            "architect-agent": AgentSpec(
                agent_id="architect-agent",
                name="Architect Agent",
                version="1.0.0",
                role="Architecture & Implementation Planner",
                description="Analyzes CloudForge requirements, inspects repo/schema read-only, and outputs plans + non-overlapping file ownership maps.",
                model_id=model_id,
                skills=["go-backend-engineering", "nextjs-frontend-engineering", "database-engineering"],
                allowed_tools=["list_files", "read_file_range", "search_code", "list_tables", "describe_table"],
            ),
            "backend-agent": AgentSpec(
                agent_id="backend-agent",
                name="Go Backend Agent",
                version="1.0.0",
                role="Go Microservice Specialist",
                description="Produces ClubHub Go/Chi/sqlc implementation diffs and race-safe tests strictly within owned backend files.",
                model_id=model_id,
                skills=["go-backend-engineering", "database-engineering"],
                allowed_tools=["list_files", "read_file_range", "search_code", "describe_table", "get_migration_versions"],
            ),
            "frontend-agent": AgentSpec(
                agent_id="frontend-agent",
                name="Next.js Frontend Agent",
                version="1.0.0",
                role="Next.js BFF & React Specialist",
                description="Produces ClubHub Next.js App Router, BFF allowlist, and Vitest/Playwright diffs strictly within owned frontend files.",
                model_id=model_id,
                skills=["nextjs-frontend-engineering"],
                allowed_tools=["list_files", "read_file_range", "search_code"],
            ),
            "qa-security-reviewer": AgentSpec(
                agent_id="qa-security-reviewer",
                name="QA & Security Reviewer",
                version="1.0.0",
                role="Security, RBAC & Verification Reviewer",
                description="Audits generated diffs against AUTHORIZATION_MATRIX, BFF CSRF rules, migration safety, and produces verification checklists.",
                model_id=model_id,
                skills=["security-review", "database-engineering"],
                allowed_tools=["read_file_range", "search_code", "get_migration_versions"],
            ),
            "single-agent-generalist": AgentSpec(
                agent_id="single-agent-generalist",
                name="Single-Agent Baseline",
                version="1.0.0",
                role="Single-Agent Comparison Baseline",
                description="Baseline generalist role used exclusively to benchmark multi-agent quality, latency, and token cost.",
                model_id=model_id,
                skills=["go-backend-engineering", "nextjs-frontend-engineering", "security-review"],
                allowed_tools=["list_files", "read_file_range", "search_code"],
            ),
        }

    def list_agents(self, include_baseline: bool = False) -> list[AgentSpec]:
        return [
            spec
            for aid, spec in self._agents.items()
            if include_baseline or aid != "single-agent-generalist"
        ]

    def get_agent(self, agent_id: str) -> AgentSpec:
        if agent_id not in self._agents:
            raise KeyError(f"Unknown agent_id: {agent_id}")
        return self._agents[agent_id]


class SkillRegistry:
    """Discovers and routes repo-local skills/ using AI-02's validate_skills module."""

    def __init__(self, repo_root: Path) -> None:
        self.skills_root = repo_root / "skills"
        self._vs = self._load_validator_module()

    def _load_validator_module(self):
        script_path = self.skills_root / "_scripts" / "validate_skills.py"
        if not script_path.is_file():
            return None
        spec = importlib.util.spec_from_file_location("cloudforge_validate_skills", script_path)
        if spec is None or spec.loader is None:
            return None
        mod = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = mod
        spec.loader.exec_module(mod)
        return mod

    def list_skills(self) -> list[SkillSummary]:
        if self._vs is None or not self.skills_root.is_dir():
            return []
        report = self._vs.validate_all_skills(self.skills_root)
        return [
            SkillSummary(
                name=s.name,
                version=s.version,
                description=s.description,
                activation_conditions=list(s.activation_conditions),
                allowed_tags=list(s.allowed_tags),
                valid=(len(report.errors) == 0),
            )
            for s in report.skills
        ]

    def select_skills(self, task_prompt: str, top_k: int = 2) -> list[str]:
        if self._vs is None or not self.skills_root.is_dir():
            return []
        report = self._vs.validate_all_skills(self.skills_root)
        ranked = self._vs.match_skills(task_prompt, report.skills, top_k=top_k)
        return [meta.name for meta, score in ranked if score > 0]


class McpRegistry:
    """Read-only catalog of configured CloudForge MCP servers (never exposes credentials)."""

    def list_servers(self) -> list[McpServerSummary]:
        return [
            McpServerSummary(
                server_id="mcp-repo-reader",
                description="Controlled read-only repository file reader locked to REPO_ROOT.",
                transport="stdio",
                permission_mode="READ_ONLY",
                tools=["list_files", "read_file_range", "search_code", "git_status_diff"],
            ),
            McpServerSummary(
                server_id="mcp-postgres-inspector",
                description="Controlled read-only PostgreSQL schema, migration version, and EXPLAIN inspector.",
                transport="stdio",
                permission_mode="READ_ONLY",
                tools=["list_tables", "describe_table", "get_migration_versions", "explain_select_query"],
            ),
        ]
