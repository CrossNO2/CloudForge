import React from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { LoginView } from "@/features/auth/components/login-view";
import { ApiError } from "@/lib/api/client";
import { LocaleProvider } from "@/lib/i18n/locale";
import { ThemeProvider } from "@/components/ui/theme-provider";

const mockReplace = vi.fn();
const mockLogin = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: mockReplace }),
}));

vi.mock("@/lib/auth/session", () => ({
  useAuth: () => ({ login: mockLogin }),
}));

function renderLogin() {
  return render(
    <LocaleProvider>
      <ThemeProvider>
        <LoginView />
      </ThemeProvider>
    </LocaleProvider>,
  );
}

describe("<LoginView />", () => {
  beforeEach(() => {
    mockReplace.mockReset();
    mockLogin.mockReset();
    window.localStorage.clear();
  });

  it("defaults to Vietnamese and switches cleanly to English", async () => {
    const user = userEvent.setup();
    renderLogin();

    expect(screen.getByRole("button", { name: "Đăng nhập vào Admin Console" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Toggle language" }));
    expect(screen.getByRole("button", { name: "Sign in to Admin Console" })).toBeInTheDocument();
  });

  it("validates fields via Zod and renders 429 lockout banner", async () => {
    const user = userEvent.setup();
    renderLogin();

    await user.click(screen.getByRole("button", { name: "Đăng nhập vào Admin Console" }));
    expect(await screen.findByText("Enter a valid admin email address")).toBeInTheDocument();
    expect(mockLogin).not.toHaveBeenCalled();

    mockLogin.mockRejectedValueOnce(new ApiError(429, "ACCOUNT_LOCKED", "Locked"));

    await user.type(screen.getByLabelText("Email quản trị"), "admin@clubhub.edu");
    await user.type(screen.getByLabelText("Mật khẩu"), "WrongPass123!");
    await user.click(screen.getByRole("button", { name: "Đăng nhập vào Admin Console" }));

    await waitFor(() => {
      expect(
        screen.getByText(/Tài khoản tạm thời bị khóa do đăng nhập sai nhiều lần/i),
      ).toBeInTheDocument();
    });
  });
});
