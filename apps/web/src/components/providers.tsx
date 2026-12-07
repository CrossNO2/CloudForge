"use client";

import React, { useState } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "@/components/ui/theme-provider";
import { AuthProvider, type BffSessionSnapshot } from "@/lib/auth/session";
import { LocaleProvider } from "@/lib/i18n/locale";

export function Providers({
  children,
  initialSession,
}: {
  children: React.ReactNode;
  initialSession?: BffSessionSnapshot | null;
}) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 15_000,
            retry: 1,
          },
        },
      }),
  );

  return (
    <QueryClientProvider client={queryClient}>
      <LocaleProvider>
        <ThemeProvider>
          <AuthProvider initialSession={initialSession}>{children}</AuthProvider>
        </ThemeProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
}
