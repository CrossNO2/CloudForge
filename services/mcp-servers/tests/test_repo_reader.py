"""Positive and negative-security tests for mcp-repo-reader."""

from __future__ import annotations

import json
import os
from pathlib import Path

import pytest

from repo_reader.core import RepoAccessError, RepoReaderConfig, RepoReaderService


@pytest.fixture()
def temp_repo(tmp_path: Path) -> Path:
    (tmp_path / "README.md").write_text("# CloudForge Test Repo\nline two\n", encoding="utf-8")
    (tmp_path / ".env").write_text("JWT_SECRET=real-secret-value\n", encoding="utf-8")
    (tmp_path / ".env.local").write_text("GEMINI_API_KEY=AIzaSyRealKey1234567890abcdefg\n", encoding="utf-8")
    (tmp_path / ".env.example").write_text("POSTGRES_PASSWORD=change_me_local_only\n", encoding="utf-8")
    (tmp_path / "private.key").write_text("-----BEGIN PRIVATE KEY-----\n", encoding="utf-8")
    (tmp_path / "app_credentials.json").write_text('{"secret":"abc"}\n', encoding="utf-8")
    src = tmp_path / "services" / "demo"
    src.mkdir(parents=True)
    (src / "main.go").write_text("package main\nfunc Healthz() string { return \"ok\" }\n", encoding="utf-8")
    return tmp_path


def test_repo_reader_positive_operations(temp_repo: Path) -> None:
    svc = RepoReaderService(RepoReaderConfig(repo_root=temp_repo))

    listed = svc.list_files(".", max_depth=4)
    assert "README.md" in listed
    assert ".env.example" in listed
    assert "services/demo/main.go" in listed
    # Sensitive files never appear in listings
    assert '".env"' not in listed
    assert "private.key" not in listed
    assert "app_credentials.json" not in listed

    readme = svc.read_file_range("README.md", start_line=1, end_line=2)
    assert '<untrusted_tool_output tool="read_file_range"' in readme
    assert "1: # CloudForge Test Repo" in readme

    # .env.example is explicitly allowed (with assignment secret redacted cleanly if applicable)
    example_env = svc.read_file_range(".env.example", start_line=1, end_line=10)
    assert "POSTGRES_PASSWORD" in example_env

    matches = svc.search_code("Healthz", "services")
    assert "services/demo/main.go" in matches


def test_repo_reader_blocks_traversal_secrets_and_symlinks(temp_repo: Path, tmp_path: Path) -> None:
    svc = RepoReaderService(RepoReaderConfig(repo_root=temp_repo))

    for blocked in [
        "../outside.txt",
        "services/../../.env",
        ".env",
        ".env.local",
        "private.key",
        "app_credentials.json",
        str((temp_repo / "README.md").resolve()),
    ]:
        with pytest.raises(RepoAccessError):
            svc.read_file_range(blocked, start_line=1, end_line=10)

    with pytest.raises(RepoAccessError):
        svc.read_file_range("README.md", start_line=1, end_line=500)

    # Test symlink escape when OS permissions allow symlink creation
    outside_file = tmp_path / "outside_host_secret.txt"
    outside_file.write_text("host-secret", encoding="utf-8")
    escape_link = temp_repo / "escape_link.txt"
    try:
        os.symlink(outside_file, escape_link)
    except (OSError, NotImplementedError):
        return

    with pytest.raises(RepoAccessError):
        svc.read_file_range("escape_link.txt", start_line=1, end_line=5)


def test_repo_reader_git_status_on_cloudforge_repo() -> None:
    cloudforge_root = Path(__file__).resolve().parents[3]
    svc = RepoReaderService(RepoReaderConfig(repo_root=cloudforge_root))
    out = svc.git_status_diff(include_diff=False)
    assert "git status" in out
    assert json.dumps  # sanity
