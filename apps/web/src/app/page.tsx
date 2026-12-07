import { LandingView } from "@/features/landing/components/landing-view";
import { getServerSession } from "@/lib/auth/server-session";

export const dynamic = "force-dynamic";

export default async function HomePage() {
  const session = await getServerSession();
  const snapshot = session?.snapshot;

  return (
    <LandingView
      isAuthenticated={Boolean(snapshot?.authenticated)}
      accountName={snapshot?.account?.full_name ?? null}
      accountEmail={snapshot?.account?.email ?? null}
    />
  );
}
