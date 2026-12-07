import React from "react";
import { redirect } from "next/navigation";
import { AdminShell } from "@/components/layout/admin-shell";
import { hasSessionCookie } from "@/lib/auth/server-session";

export const dynamic = "force-dynamic";

export default async function DashboardLayout({ children }: { children: React.ReactNode }) {
  if (!(await hasSessionCookie())) {
    redirect("/login");
  }
  return <AdminShell>{children}</AdminShell>;
}
