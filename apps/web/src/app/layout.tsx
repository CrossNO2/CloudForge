import type { Metadata } from "next";
import { Inter, JetBrains_Mono } from "next/font/google";
import "./globals.css";
import { Providers } from "@/components/providers";
import { getServerSession } from "@/lib/auth/server-session";

export const dynamic = "force-dynamic";

const inter = Inter({
  subsets: ["latin", "vietnamese"],
  variable: "--font-inter",
  display: "swap",
});

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin", "vietnamese"],
  variable: "--font-jetbrains-mono",
  display: "swap",
});

export const metadata: Metadata = {
  title: "ClubHub — Nền tảng quản trị CLB sinh viên",
  description: "Nền tảng quản trị thành viên, phân ban, sự kiện và điểm danh dành cho Câu lạc bộ sinh viên",
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const serverSession = await getServerSession();
  return (
    <html lang="vi" className={`${inter.variable} ${jetbrainsMono.variable}`} suppressHydrationWarning>
      <body className="min-h-screen antialiased">
        <Providers initialSession={serverSession?.snapshot ?? null}>{children}</Providers>
      </body>
    </html>
  );
}
