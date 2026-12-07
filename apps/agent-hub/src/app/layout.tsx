import type { Metadata } from "next";
import "./globals.css";
import { ConsoleShell } from "@/components/console-shell";

export const metadata: Metadata = {
  title: "CloudForge Agent Hub Console",
  description: "Independent control plane UI for CloudForge AI workflows, registries, and HITL approvals.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="dark">
      <body className="antialiased">
        <ConsoleShell>{children}</ConsoleShell>
      </body>
    </html>
  );
}
