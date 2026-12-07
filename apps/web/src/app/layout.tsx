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
  title: "ClubHub Admin — CloudForge IDE Console",
  description: "JetBrains-inspired club operations console powered by Go microservices and Next.js App Router",
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const serverSession = await getServerSession();
  return (
    <html lang="vi" className={`${inter.variable} ${jetbrainsMono.variable} dark`} suppressHydrationWarning>
      <body className="min-h-screen antialiased">
        <Providers initialSession={serverSession?.snapshot ?? null}>{children}</Providers>
      </body>
    </html>
  );
}
