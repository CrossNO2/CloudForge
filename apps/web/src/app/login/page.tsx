"use client";

import React, { useState } from "react";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Eye, EyeOff, Layers, LockKeyhole, Moon, Shield, Sun, Terminal } from "lucide-react";
import { ApiError } from "@/lib/api/client";
import { useAuth } from "@/lib/auth/session";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useTheme } from "@/components/ui/theme-provider";

const loginSchema = z.object({
  email: z.string().email("Enter a valid admin email address"),
  password: z.string().min(1, "Password is required"),
});

type LoginFormValues = z.infer<typeof loginSchema>;

export default function LoginPage() {
  const { login } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const router = useRouter();
  const [serverError, setServerError] = useState<string | null>(null);
  const [showPassword, setShowPassword] = useState(false);

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
  });

  const onSubmit = async (values: LoginFormValues) => {
    setServerError(null);
    try {
      await login(values.email, values.password);
      router.replace("/dashboard");
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 429) {
          setServerError("Account is temporarily locked due to repeated failed attempts. Try again later.");
          return;
        }
        setServerError(err.message);
        return;
      }
      setServerError("Unable to reach identity-service. Please verify backend services are running.");
    }
  };

  return (
    <div className="relative flex min-h-screen flex-col items-center justify-center bg-[var(--jb-canvas)] px-4 py-8">
      <div className="absolute top-4 right-4">
        <button
          type="button"
          onClick={toggleTheme}
          aria-label="Toggle color theme"
          className="inline-flex h-8 items-center gap-1.5 cursor-pointer rounded-[6px] border border-[var(--jb-border)] bg-[var(--jb-chrome)] px-2.5 text-xs font-medium text-[var(--jb-text-secondary)] hover:bg-[var(--jb-hover)] hover:text-[var(--jb-text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--jb-accent)]"
        >
          {theme === "dark" ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />}
          <span>{theme === "dark" ? "Light" : "Dark"}</span>
        </button>
      </div>

      <Card className="grid w-full max-w-3xl overflow-hidden border-[var(--jb-border)] bg-[var(--jb-surface)] shadow-lg md:grid-cols-5">
        {/* JetBrains Welcome Left Panel */}
        <div className="flex flex-col justify-between border-b border-[var(--jb-border-subtle)] bg-[var(--jb-chrome)] p-6 md:col-span-2 md:border-r md:border-b-0">
          <div className="space-y-4">
            <div className="flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-[8px] bg-gradient-to-br from-[#3574F0] via-[#6B5CE7] to-[#D946EF] font-mono text-sm font-bold text-white shadow-sm">
                CF
              </div>
              <div>
                <div className="text-sm font-bold tracking-tight text-[var(--jb-text)]">ClubHub Admin</div>
                <div className="font-mono text-[11px] text-[var(--jb-text-secondary)]">CloudForge IDE v3.0</div>
              </div>
            </div>

            <p className="text-xs leading-relaxed text-[var(--jb-text-secondary)]">
              Unified operational console for <span className="font-medium text-[var(--jb-text)]">CLB Vẽ HAU</span> &amp; multi-club CloudForge administration.
            </p>
          </div>

          <div className="mt-6 space-y-2.5 border-t border-[var(--jb-border-subtle)] pt-4 text-[11px] text-[var(--jb-text-secondary)]">
            <div className="flex items-center gap-2">
              <Layers className="h-3.5 w-3.5 text-[var(--jb-accent)] shrink-0" />
              <span>6 isolated Go microservices behind Next.js BFF</span>
            </div>
            <div className="flex items-center gap-2">
              <LockKeyhole className="h-3.5 w-3.5 text-[var(--jb-purple-text)] shrink-0" />
              <span>Scoped RBAC: SUPER_ADMIN, CLUB_ADMIN, BOARD_MEMBER, DEPARTMENT_LEADER</span>
            </div>
            <div className="flex items-center gap-2">
              <Terminal className="h-3.5 w-3.5 text-[var(--jb-success-text)] shrink-0" />
              <span>Audited state transitions &amp; idempotent sync</span>
            </div>
          </div>
        </div>

        {/* Sign-in Right Form */}
        <div className="p-2 md:col-span-3">
          <CardHeader className="space-y-1.5">
            <div className="flex items-center gap-2 text-xs font-mono text-[var(--jb-accent)]">
              <Shield className="h-4 w-4" />
              <span>WELCOME BACK</span>
            </div>
            <CardTitle className="text-lg font-semibold text-[var(--jb-text)]">
              ClubHub Admin Sign In
            </CardTitle>
            <CardDescription>
              Sign in with your authorized administrator credentials to open the club workspace.
            </CardDescription>
          </CardHeader>

          <CardContent>
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <div className="space-y-1.5">
                <Label htmlFor="email">Admin Email</Label>
                <Input
                  id="email"
                  type="email"
                  placeholder="superadmin@cloudforge.local"
                  autoComplete="email"
                  {...register("email")}
                />
                {errors.email && (
                  <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                    {errors.email.message}
                  </p>
                )}
              </div>

              <div className="space-y-1.5">
                <Label htmlFor="password">Password</Label>
                <div className="relative">
                  <Input
                    id="password"
                    type={showPassword ? "text" : "password"}
                    placeholder="Enter your password"
                    autoComplete="current-password"
                    className="pr-9"
                    {...register("password")}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((prev) => !prev)}
                    aria-label={showPassword ? "Conceal secret" : "Reveal secret"}
                    title={showPassword ? "Hide password" : "Show password"}
                    className="absolute inset-y-0 right-0 flex w-9 cursor-pointer items-center justify-center text-[var(--jb-text-muted)] hover:text-[var(--jb-text)]"
                  >
                    {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  </button>
                </div>
                {errors.password && (
                  <p role="alert" className="text-xs text-[var(--jb-danger-text)]">
                    {errors.password.message}
                  </p>
                )}
              </div>

              {serverError && (
                <div
                  role="alert"
                  className="rounded-[6px] border border-[var(--jb-danger-border)] bg-[var(--jb-danger-bg)] px-3 py-2 text-xs text-[var(--jb-danger-text)]"
                >
                  {serverError}
                </div>
              )}

              <Button type="submit" className="w-full" disabled={isSubmitting}>
                {isSubmitting ? "Signing in..." : "Sign in to Admin Console"}
              </Button>
            </form>
          </CardContent>
        </div>
      </Card>
    </div>
  );
}
