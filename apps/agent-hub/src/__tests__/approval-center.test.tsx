import React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApprovalCenterView } from "@/components/approval-center-view";
import type { ApprovalRequestView } from "@/lib/types";

const SAMPLE_APPROVAL: ApprovalRequestView = {
  id: "app-001",
  workflow_id: "wf-001",
  gate: "PLAN_APPROVAL",
  status: "PENDING",
  requested_by_agent: "architect-agent",
  artifact_id: "art-001",
  summary: "Scoped Go & Next.js implementation plan awaiting human sign-off",
  created_at: "2026-12-07T04:00:00Z",
};

describe("ApprovalCenterView", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    fetchMock.mockReset();
  });

  it("renders pending approval, enforces audit comment, and submits APPROVED decision", async () => {
    fetchMock
      .mockResolvedValueOnce(new Response(JSON.stringify([SAMPLE_APPROVAL]), { status: 200 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ workflow: { id: "wf-001", state: "AWAITING_ACCEPTANCE" } }), {
          status: 200,
        }),
      )
      .mockResolvedValueOnce(new Response(JSON.stringify([]), { status: 200 }));

    render(<ApprovalCenterView />);

    await waitFor(() => {
      expect(screen.getByText(/Scoped Go & Next.js implementation plan/i)).toBeInTheDocument();
    });

    const user = userEvent.setup();
    const approveBtn = screen.getByRole("button", { name: /^Approve$/i });

    // Empty comment blocks submission with inline error
    await user.click(approveBtn);
    expect(screen.getByRole("alert")).toHaveTextContent(/at least 2 characters/i);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    const commentBox = screen.getByPlaceholderText(/Document rationale/i);
    await user.type(commentBox, "Disjoint file ownership verified");
    await user.click(approveBtn);

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(3);
    });

    const decideCall = fetchMock.mock.calls[1];
    expect(decideCall[0]).toBe("/api/hub/api/v1/approvals/app-001/decide");
    const body = JSON.parse((decideCall[1] as RequestInit).body as string);
    expect(body).toEqual({
      decision: "APPROVED",
      actor: "Cross",
      comment: "Disjoint file ownership verified",
    });
  });
});
