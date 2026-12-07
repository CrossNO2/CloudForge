import React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { WorkflowsDashboard } from "@/components/workflows-dashboard";
import type { WorkflowSummary } from "@/lib/types";

const INITIAL_WF: WorkflowSummary = {
  id: "wf-existing",
  title: "Member Department Filter",
  task_description: "Scope Go member handler & Next.js filter",
  mode: "multi_agent",
  state: "AWAITING_PLAN_APPROVAL",
  selected_skills: ["go-backend-engineering", "nextjs-frontend-engineering"],
  file_ownership: {},
  budget_usd: 0.5,
  spent_usd: 0.000267,
  step_count: 3,
  revision_count: 0,
  last_error: null,
  created_at: "2026-12-07T04:00:00Z",
  updated_at: "2026-12-07T04:01:00Z",
};

describe("WorkflowsDashboard", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    fetchMock.mockReset();
  });

  it("renders existing workflows and creates + starts a new multi-agent workflow", async () => {
    const createdWf: WorkflowSummary = {
      ...INITIAL_WF,
      id: "wf-new",
      title: "Audit Log Export",
      state: "RECEIVED",
      step_count: 0,
      spent_usd: 0,
    };
    const startedWf: WorkflowSummary = {
      ...createdWf,
      state: "AWAITING_PLAN_APPROVAL",
      step_count: 3,
    };

    fetchMock
      .mockResolvedValueOnce(new Response(JSON.stringify([INITIAL_WF]), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify(createdWf), { status: 201 }))
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ workflow: startedWf, checkpoints: [], executions: [], artifacts: [], approvals: [] }),
          { status: 200 },
        ),
      )
      .mockResolvedValueOnce(new Response(JSON.stringify([startedWf, INITIAL_WF]), { status: 200 }));

    render(<WorkflowsDashboard />);

    await waitFor(() => {
      expect(screen.getByText("Member Department Filter")).toBeInTheDocument();
    });
    expect(screen.getByText("AWAITING_PLAN_APPROVAL")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(/Workflow Title/i), "Audit Log Export");
    await user.type(
      screen.getByLabelText(/Task Specification/i),
      "Implement club-scoped audit log CSV export endpoint",
    );
    await user.click(screen.getByRole("button", { name: /Create Workflow/i }));

    await waitFor(() => {
      expect(screen.getByText("Audit Log Export")).toBeInTheDocument();
    });

    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      "/api/hub/api/v1/workflows",
      expect.objectContaining({ method: "POST" }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      3,
      "/api/hub/api/v1/workflows/wf-new/start",
      expect.objectContaining({ method: "POST" }),
    );
  });
});
