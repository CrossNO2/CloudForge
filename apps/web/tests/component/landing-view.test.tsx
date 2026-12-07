import React from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "@/components/ui/theme-provider";
import { LandingView } from "@/features/landing/components/landing-view";
import { LocaleProvider } from "@/lib/i18n/locale";

function renderLanding(props?: { isAuthenticated?: boolean; accountName?: string | null }) {
  return render(
    <LocaleProvider>
      <ThemeProvider>
        <LandingView {...props} />
      </ThemeProvider>
    </LocaleProvider>,
  );
}

describe("<LandingView />", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  afterEach(() => {
    cleanup();
  });

  it("renders public landing page in gentle light mode with search filtering and /login CTA", async () => {
    const user = userEvent.setup();
    renderLanding({ isAuthenticated: false });

    expect(screen.getByText(/Quản trị CLB/i)).toBeInTheDocument();
    expect(document.documentElement.classList.contains("dark")).toBe(false);

    const loginLinks = screen.getAllByRole("link", { name: /Đăng nhập/i });
    expect(loginLinks.some((el) => el.getAttribute("href") === "/login")).toBe(true);

    // Filter module cards by search query
    const searchBox = screen.getByLabelText("Tìm phân hệ quản trị CLB");
    await user.type(searchBox, "Google Sheets");
    expect(screen.getByText("Đồng bộ Excel & Google Sheets")).toBeInTheDocument();
    expect(screen.queryByText("Quản lý sự kiện")).not.toBeInTheDocument();
  });

  it("links directly to /dashboard when authenticated session exists", () => {
    renderLanding({ isAuthenticated: true, accountName: "Chu Nhiem CLB" });

    const dashboardLinks = screen.getAllByRole("link", { name: /Dashboard/i });
    expect(dashboardLinks.some((el) => el.getAttribute("href") === "/dashboard")).toBe(true);
    expect(screen.getByText(/Xin chào Chu Nhiem CLB/i)).toBeInTheDocument();
  });
});
