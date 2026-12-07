"use client";

import React, { useMemo, useRef, useState } from "react";
import Link from "next/link";
import {
  ArrowRight,
  ArrowUp,
  Info,
  Languages,
  Moon,
  Search,
  Sun,
} from "lucide-react";
import { useTheme } from "@/components/ui/theme-provider";
import { useLocale } from "@/lib/i18n/locale";

interface LandingModule {
  id: string;
  titleVi: string;
  titleEn: string;
  subtitleVi: string;
  subtitleEn: string;
  category: string;
  href: string;
}

const MODULES: LandingModule[] = [
  {
    id: "dashboard",
    titleVi: "Tổng quan điều hành",
    titleEn: "Executive Dashboard",
    subtitleVi: "Số liệu thành viên, ban & sự kiện",
    subtitleEn: "Live member, unit & event stats",
    category: "Tổng quan",
    href: "/dashboard",
  },
  {
    id: "members",
    titleVi: "Quản lý thành viên",
    titleEn: "Member Directory",
    subtitleVi: "Hồ sơ, khóa CLB & trạng thái",
    subtitleEn: "Profiles, cohorts & lifecycle",
    category: "Thành viên",
    href: "/members",
  },
  {
    id: "sync",
    titleVi: "Đồng bộ Excel & Google Sheets",
    titleEn: "Excel & Google Sheets Sync",
    subtitleVi: "Kiểm tra trước, xử lý xung đột",
    subtitleEn: "Preview rows & resolve conflicts",
    category: "Excel / Google Sheets",
    href: "/sync",
  },
  {
    id: "organization",
    titleVi: "Cơ cấu tổ chức & Phân ban",
    titleEn: "Organization & Departments",
    subtitleVi: "Ban chuyên môn & bổ nhiệm chức vụ",
    subtitleEn: "Departments & role appointments",
    category: "Phân ban",
    href: "/organization",
  },
  {
    id: "events",
    titleVi: "Quản lý sự kiện",
    titleEn: "Event Management",
    subtitleVi: "Lịch hoạt động & kiểm soát sức chứa",
    subtitleEn: "Events, rosters & capacity checks",
    category: "Sự kiện",
    href: "/events",
  },
  {
    id: "attendance",
    titleVi: "Điểm danh theo buổi",
    titleEn: "Session Attendance",
    subtitleVi: "Điểm danh nhanh & lưu lịch sử sửa",
    subtitleEn: "Bulk attendance & audit history",
    category: "Điểm danh",
    href: "/attendance",
  },
  {
    id: "audit",
    titleVi: "Nhật ký kiểm toán",
    titleEn: "Audit Logs",
    subtitleVi: "Truy vết ai làm gì, lúc nào",
    subtitleEn: "Full administrative activity trail",
    category: "Phân quyền",
    href: "/audit-logs",
  },
  {
    id: "accounts",
    titleVi: "Tài khoản & Phân quyền CLB",
    titleEn: "Accounts & Club RBAC",
    subtitleVi: "Phân quyền riêng theo từng CLB & Ban",
    subtitleEn: "Club-scoped admin access control",
    category: "Phân quyền",
    href: "/accounts",
  },
];

const QUICK_TAGS = [
  "Tất cả",
  "Thành viên",
  "Excel / Google Sheets",
  "Phân ban",
  "Sự kiện",
  "Điểm danh",
  "Phân quyền",
];

const HIGHLIGHT_ITEMS = [
  {
    titleVi: "Quản lý vòng đời thành viên & khóa CLB",
    titleEn: "Member lifecycle & club cohort tracking",
    tagVi: "Thành viên",
    tagEn: "Members",
  },
  {
    titleVi: "Đồng bộ danh sách từ Excel (.xlsx) & Google Sheets",
    titleEn: "Two-step import from Excel (.xlsx) & Google Sheets",
    tagVi: "Đồng bộ",
    tagEn: "Sync",
  },
  {
    titleVi: "Điểm danh theo buổi & truy vết kiểm toán",
    titleEn: "Session attendance & immutable audit trail",
    tagVi: "Vận hành",
    tagEn: "Operations",
  },
];

export interface LandingViewProps {
  isAuthenticated?: boolean;
  accountName?: string | null;
  accountEmail?: string | null;
}

export function LandingView({
  isAuthenticated = false,
  accountName = null,
  accountEmail = null,
}: LandingViewProps) {
  const { theme, toggleTheme } = useTheme();
  const { locale, toggleLocale } = useLocale();
  const [query, setQuery] = useState("");
  const [activeTag, setActiveTag] = useState("Tất cả");
  const searchInputRef = useRef<HTMLInputElement>(null);

  const isVi = locale === "vi";

  const filteredModules = useMemo(() => {
    const q = query.trim().toLowerCase();
    return MODULES.filter((mod) => {
      const tagMatch = activeTag === "Tất cả" || mod.category === activeTag;
      if (!tagMatch) return false;
      if (!q) return true;
      return (
        mod.titleVi.toLowerCase().includes(q) ||
        mod.titleEn.toLowerCase().includes(q) ||
        mod.subtitleVi.toLowerCase().includes(q) ||
        mod.subtitleEn.toLowerCase().includes(q) ||
        mod.category.toLowerCase().includes(q)
      );
    });
  }, [activeTag, query]);

  const primaryHref = isAuthenticated ? "/dashboard" : "/login";
  const avatarInitial = (accountName || accountEmail || "C").trim().charAt(0).toUpperCase();

  return (
    <div className="min-h-screen bg-[var(--jb-canvas)] text-[var(--jb-text)]">
      {/* Top Navbar inspired by VNOI Wiki clean single-row bar */}
      <header className="sticky top-0 z-30 border-b border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)]/95 backdrop-blur-sm">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-4 sm:px-6">
          <div className="flex items-center gap-7">
            <Link href="/" className="flex items-center gap-2.5">
              <div className="grid h-8 w-8 grid-cols-2 grid-rows-2 gap-0.5 rounded-lg border border-[var(--jb-border)] bg-[var(--jb-surface)] p-1 shadow-2xs">
                <span className="rounded-[2px] bg-[#2563eb]" />
                <span className="rounded-[2px] bg-[#f43f5e]" />
                <span className="rounded-[2px] bg-[#f59e0b]" />
                <span className="rounded-[2px] bg-[#16a34a]" />
              </div>
              <span className="text-base font-bold tracking-tight text-[var(--jb-text)]">ClubHub</span>
            </Link>

            <nav className="hidden items-center gap-5 text-xs font-semibold uppercase tracking-wide text-[var(--jb-text-secondary)] md:flex">
              <a href="#modules" className="transition-colors hover:text-[var(--jb-accent)]">
                {isVi ? "Phân hệ" : "Modules"}
              </a>
              <a href="#roadmap" className="transition-colors hover:text-[var(--jb-accent)]">
                {isVi ? "Quy trình" : "Workflow"}
              </a>
              <a href="#about" className="transition-colors hover:text-[var(--jb-accent)]">
                {isVi ? "Giới thiệu" : "About"}
              </a>
              <a href="#security" className="transition-colors hover:text-[var(--jb-accent)]">
                {isVi ? "Bảo mật" : "Security"}
              </a>
            </nav>
          </div>

          <div className="flex items-center gap-2.5">
            <div className="hidden items-center gap-2 rounded-lg border border-[var(--jb-border)] bg-[var(--jb-surface)] px-3 py-1.5 text-xs text-[var(--jb-text-muted)] sm:flex">
              <Search className="h-3.5 w-3.5" />
              <input
                aria-label={isVi ? "Tìm nhanh trên thanh điều hướng" : "Quick navbar search"}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={isVi ? "Tìm phân hệ..." : "Search modules..."}
                className="w-36 bg-transparent text-xs text-[var(--jb-text)] placeholder:text-[var(--jb-text-muted)] focus:outline-none"
              />
              <kbd className="rounded bg-[var(--jb-text)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--jb-chrome)]">
                /
              </kbd>
            </div>

            <button
              type="button"
              onClick={toggleLocale}
              aria-label="Toggle language"
              className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[var(--jb-border)] bg-[var(--jb-surface)] px-2.5 text-xs font-semibold text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)]"
            >
              <Languages className="h-3.5 w-3.5 text-[var(--jb-accent)]" />
              <span>{locale.toUpperCase()}</span>
            </button>

            <button
              type="button"
              onClick={toggleTheme}
              aria-label="Toggle color theme"
              className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-lg border border-[var(--jb-border)] bg-[var(--jb-surface)] text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)]"
            >
              {theme === "dark" ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </button>

            {isAuthenticated ? (
              <Link
                href="/dashboard"
                className="inline-flex h-8 items-center gap-2 rounded-full bg-[var(--jb-accent)] px-3.5 text-xs font-semibold text-white transition-colors hover:bg-[var(--jb-accent-hover)]"
              >
                <span className="flex h-5 w-5 items-center justify-center rounded-full bg-white/20 font-mono text-[11px]">
                  {avatarInitial}
                </span>
                <span>{isVi ? "Vào Dashboard" : "Dashboard"}</span>
              </Link>
            ) : (
              <Link
                href="/login"
                className="inline-flex h-8 items-center rounded-lg bg-[var(--jb-accent)] px-4 text-xs font-semibold text-white shadow-2xs transition-colors hover:bg-[var(--jb-accent-hover)]"
              >
                {isVi ? "Đăng nhập" : "Sign In"}
              </Link>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 py-10 sm:px-6 lg:py-14">
        {/* Two-column VNOI-inspired Hero */}
        <section id="roadmap" className="grid items-start gap-10 lg:grid-cols-12">
          <div className="space-y-5 lg:col-span-7">
            <h1 className="text-3xl font-extrabold tracking-tight text-[var(--jb-text)] sm:text-4xl">
              {isVi ? (
                <>
                  Quản trị CLB <span className="text-[var(--jb-accent)]">nhẹ nhàng &amp; rõ ràng</span>{" "}
                  <span aria-hidden="true" className="text-[#e11d48]">
                    ♥
                  </span>
                </>
              ) : (
                <>
                  Club operations <span className="text-[var(--jb-accent)]">made calm &amp; clear</span>{" "}
                  <span aria-hidden="true" className="text-[#e11d48]">
                    ♥
                  </span>
                </>
              )}
            </h1>

            <div className="flex items-center gap-3 rounded-xl border border-[var(--jb-border)] bg-[var(--jb-surface)] px-4 py-3 shadow-[0_2px_10px_rgba(15,23,42,0.04)] focus-within:border-[var(--jb-accent)]">
              <Search className="h-4 w-4 shrink-0 text-[var(--jb-accent)]" />
              <input
                ref={searchInputRef}
                aria-label={isVi ? "Tìm phân hệ quản trị CLB" : "Search club modules"}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={
                  isVi
                    ? "Tìm tính năng: thành viên, Google Sheets, điểm danh, phân ban..."
                    : "Search: members, Google Sheets, attendance, departments..."
                }
                className="w-full bg-transparent text-sm text-[var(--jb-text)] placeholder:text-[var(--jb-text-muted)] focus:outline-none"
              />
              {query && (
                <button
                  type="button"
                  onClick={() => setQuery("")}
                  className="text-xs font-medium text-[var(--jb-text-muted)] hover:text-[var(--jb-text)]"
                >
                  {isVi ? "Xóa" : "Clear"}
                </button>
              )}
            </div>

            {/* Quick topic filter pills */}
            <div className="flex flex-wrap gap-2">
              {QUICK_TAGS.map((tag) => {
                const selected = activeTag === tag;
                return (
                  <button
                    key={tag}
                    type="button"
                    onClick={() => setActiveTag(tag)}
                    className={`cursor-pointer rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                      selected
                        ? "border-[var(--jb-accent)] bg-[var(--jb-selection)] text-[var(--jb-accent)]"
                        : "border-[var(--jb-border)] bg-[var(--jb-surface)] text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)]"
                    }`}
                  >
                    {tag}
                  </button>
                );
              })}
            </div>

            {/* Highlighted capabilities strip inspired by VNOI "ĐANG ĐỌC" */}
            <div className="space-y-2 pt-2">
              <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--jb-accent)]">
                {isVi ? "Tính năng trọng tâm" : "Core Highlights"}
              </p>
              <div className="space-y-1.5">
                {HIGHLIGHT_ITEMS.map((item) => (
                  <Link
                    key={item.titleEn}
                    href={primaryHref}
                    className="flex items-center justify-between rounded-lg border border-[var(--jb-border-subtle)] bg-[var(--jb-surface)] px-4 py-2.5 text-xs transition-colors hover:border-[var(--jb-accent)]/50 hover:bg-[var(--jb-hover)]"
                  >
                    <span className="flex items-center gap-2.5 font-medium text-[var(--jb-text)]">
                      <span className="inline-block h-2.5 w-2.5 rounded-full bg-[var(--jb-accent)]" />
                      {isVi ? item.titleVi : item.titleEn}
                    </span>
                    <span className="text-[11px] text-[var(--jb-text-muted)]">
                      {isVi ? item.tagVi : item.tagEn}
                    </span>
                  </Link>
                ))}
              </div>
            </div>
          </div>

          {/* Right Floating Club Entry Card */}
          <div className="lg:col-span-5">
            <div className="rounded-2xl border border-[var(--jb-border)] bg-[var(--jb-surface)] p-6 shadow-[0_8px_28px_rgba(15,23,42,0.06)]">
              <h2 className="text-base font-bold text-[var(--jb-text)]">
                {isVi ? "ClubHub — Không gian quản trị từng CLB" : "ClubHub — Isolated Club Workspace"}
              </h2>

              <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-[var(--jb-surface-subtle)]">
                <div className="h-full w-1/3 rounded-full bg-[var(--jb-accent)]" />
              </div>
              <p className="mt-2 text-xs text-[var(--jb-text-muted)]">
                {isVi
                  ? "8 phân hệ quản trị · Tách biệt dữ liệu theo từng CLB"
                  : "8 core modules · Strict per-club data isolation"}
              </p>

              <div className="mt-4 rounded-xl bg-[var(--jb-selection)] px-4 py-3.5">
                <p className="text-[11px] font-bold uppercase tracking-wider text-[var(--jb-accent)]">
                  {isAuthenticated
                    ? isVi
                      ? "ĐÃ ĐĂNG NHẬP"
                      : "SIGNED IN"
                    : isVi
                      ? "BẮT ĐẦU NGAY"
                      : "GET STARTED"}
                </p>
                <p className="mt-1 text-sm font-semibold text-[var(--jb-text)]">
                  {isAuthenticated
                    ? isVi
                      ? `Xin chào ${accountName || accountEmail || "Quản trị viên"}`
                      : `Welcome back, ${accountName || accountEmail || "Admin"}`
                    : isVi
                      ? "Đăng nhập tài khoản CLB để vào bảng điều khiển"
                      : "Sign in with your club account to open your dashboard"}
                </p>
              </div>

              <div className="mt-4 space-y-2.5 text-xs text-[var(--jb-text-secondary)]">
                <div className="flex items-center justify-between">
                  <span>1. {isVi ? "Thành viên & Đồng bộ Excel / Sheets" : "Members & Excel / Sheets Sync"}</span>
                  <span className="font-mono text-[11px] text-[var(--jb-text-muted)]">M3–M5</span>
                </div>
                <div className="flex items-center justify-between">
                  <span>2. {isVi ? "Phân ban & Bổ nhiệm chức vụ" : "Departments & Positions"}</span>
                  <span className="font-mono text-[11px] text-[var(--jb-text-muted)]">M6</span>
                </div>
                <div className="flex items-center justify-between">
                  <span>3. {isVi ? "Sự kiện, Điểm danh & Kiểm toán" : "Events, Attendance & Audit"}</span>
                  <span className="font-mono text-[11px] text-[var(--jb-text-muted)]">M7–M9</span>
                </div>
              </div>

              <div className="mt-5">
                <Link
                  href={primaryHref}
                  className="inline-flex items-center gap-2 rounded-lg bg-[var(--jb-accent)] px-5 py-2.5 text-xs font-semibold text-white shadow-xs transition-colors hover:bg-[var(--jb-accent-hover)]"
                >
                  <span>
                    {isAuthenticated
                      ? isVi
                        ? "Vào Dashboard quản trị"
                        : "Open Club Dashboard"
                      : isVi
                        ? "Đăng nhập theo tài khoản CLB"
                        : "Sign in to Club Dashboard"}
                  </span>
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            </div>
          </div>
        </section>

        {/* Introduction Section */}
        <section id="about" className="mt-14 space-y-3 border-t border-[var(--jb-border-subtle)] pt-10">
          <h2 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">
            {isVi ? "Giới thiệu ClubHub" : "About ClubHub"}
          </h2>
          <p className="max-w-4xl text-sm leading-relaxed text-[var(--jb-text-secondary)]">
            {isVi
              ? "ClubHub là nền tảng quản trị nội bộ dành cho Ban chủ nhiệm và Trưởng ban của các Câu lạc bộ sinh viên (khởi điểm đồng hành cùng CLB Vẽ — HAU), giúp thay thế các file Excel rời rạc bằng một hệ thống thống nhất: lưu hồ sơ thành viên theo khóa, đồng bộ hai bước từ Excel/Google Sheets, phân ban chuyên môn, tổ chức sự kiện và điểm danh theo buổi. Khi đăng nhập bằng tài khoản của CLB nào, hệ thống chỉ mở đúng dữ liệu và phân quyền thuộc CLB hoặc Ban đó."
              : "ClubHub is an internal management platform built for university club executive boards and department leaders (starting with CLB Vẽ — HAU). It replaces fragmented spreadsheets with unified member profiles, cohort tracking, two-step Excel & Google Sheets synchronization, department structures, event rosters, session attendance, and audit logs. Signing in scopes every view strictly to your own club and department."}
          </p>
        </section>

        {/* 4-column Airy Module Cards Grid */}
        <section id="modules" className="mt-12 space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-xl font-bold tracking-tight text-[var(--jb-text)]">
              {isVi ? "Các phân hệ quản trị" : "Management Modules"}
            </h2>
            <Link
              href={primaryHref}
              className="inline-flex items-center gap-1 text-xs font-semibold text-[var(--jb-accent)] hover:underline"
            >
              <span>{isAuthenticated ? (isVi ? "Mở Dashboard" : "Go to Dashboard") : isVi ? "Đăng nhập để sử dụng" : "Sign in to access"}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>

          {filteredModules.length === 0 ? (
            <div className="rounded-xl border border-[var(--jb-border)] bg-[var(--jb-surface)] p-6 text-sm text-[var(--jb-text-secondary)]">
              {isVi
                ? "Không tìm thấy phân hệ phù hợp với từ khóa hiện tại."
                : "No modules match your current search filter."}
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
              {filteredModules.map((mod) => (
                <Link
                  key={mod.id}
                  href={isAuthenticated ? mod.href : "/login"}
                  className="group rounded-xl border border-[var(--jb-border)] bg-[var(--jb-surface)] p-5 shadow-[0_1px_2px_rgba(15,23,42,0.03)] transition-all hover:border-[var(--jb-accent)]/50 hover:shadow-[0_4px_14px_rgba(37,99,235,0.08)]"
                >
                  <h3 className="text-sm font-bold text-[var(--jb-text)] transition-colors group-hover:text-[var(--jb-accent)]">
                    {isVi ? mod.titleVi : mod.titleEn}
                  </h3>
                  <p className="mt-1.5 text-xs text-[var(--jb-text-muted)]">
                    {isVi ? mod.subtitleVi : mod.subtitleEn}
                  </p>
                </Link>
              ))}
            </div>
          )}
        </section>

        {/* Blue Left-Accent Info Banner */}
        <section id="security" className="mt-10">
          <div className="flex flex-col gap-3 rounded-xl border border-[var(--jb-border)] border-l-4 border-l-[var(--jb-accent)] bg-[var(--jb-surface)] p-5 shadow-[0_1px_3px_rgba(15,23,42,0.04)] sm:flex-row sm:items-center sm:justify-between">
            <div className="flex items-start gap-3">
              <Info className="mt-0.5 h-5 w-5 shrink-0 text-[var(--jb-accent)]" />
              <p className="text-xs leading-relaxed text-[var(--jb-text-secondary)] sm:text-sm">
                {isVi ? (
                  <>
                    Mỗi tài khoản quản trị chỉ truy cập đúng dữ liệu của{" "}
                    <strong className="text-[var(--jb-text)]">Câu lạc bộ / Ban</strong> được cấp phép, bảo vệ qua
                    phiên <code className="font-mono text-xs text-[var(--jb-accent)]">HttpOnly</code> cookie và kiểm
                    tra CSRF. Bạn có thể{" "}
                    <Link href={primaryHref} className="font-semibold text-[var(--jb-accent)] hover:underline">
                      {isAuthenticated ? "vào bảng điều khiển ngay" : "đăng nhập tại đây"}
                    </Link>{" "}
                    bằng tài khoản CLB của mình.
                  </>
                ) : (
                  <>
                    Every admin account is strictly scoped to its assigned{" "}
                    <strong className="text-[var(--jb-text)]">Club / Department</strong>, protected via{" "}
                    <code className="font-mono text-xs text-[var(--jb-accent)]">HttpOnly</code> cookie sessions and CSRF
                    guards.{" "}
                    <Link href={primaryHref} className="font-semibold text-[var(--jb-accent)] hover:underline">
                      {isAuthenticated ? "Open your dashboard" : "Sign in here"}
                    </Link>{" "}
                    with your club credentials.
                  </>
                )}
              </p>
            </div>
          </div>
        </section>

        {/* Minimal Footer */}
        <footer className="mt-12 flex flex-wrap items-center justify-between gap-4 border-t border-[var(--jb-border-subtle)] pt-6 text-xs text-[var(--jb-text-muted)]">
          <div className="flex items-center gap-2 font-semibold text-[var(--jb-text)]">
            <span>ClubHub × CloudForge</span>
            <span className="font-normal text-[var(--jb-text-muted)]">· v3.0</span>
          </div>
          <div className="flex items-center gap-5">
            <Link href="/login" className="hover:text-[var(--jb-accent)]">
              {isVi ? "Đăng nhập" : "Login"}
            </Link>
            <Link href="/dashboard" className="hover:text-[var(--jb-accent)]">
              Dashboard
            </Link>
            <a
              href="#roadmap"
              aria-label="Back to top"
              className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-[var(--jb-border)] bg-[var(--jb-surface)] text-[var(--jb-text-secondary)] hover:text-[var(--jb-accent)]"
            >
              <ArrowUp className="h-3.5 w-3.5" />
            </a>
          </div>
        </footer>
      </main>
    </div>
  );
}
