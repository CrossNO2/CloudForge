import { DashboardView } from "@/features/dashboard/components/dashboard-view";
import type { DashboardOverviewResponse } from "@/lib/api/types";
import { getServerSession, serverBackendFetch } from "@/lib/auth/server-session";

export const dynamic = "force-dynamic";

export default async function DashboardPage() {
  const session = await getServerSession();
  const initialOverview =
    session && session.activeClubId
      ? await serverBackendFetch<DashboardOverviewResponse>(
          "dashboard",
          `/api/v1/clubs/${session.activeClubId}/dashboard/overview`,
          session.accessToken,
        )
      : null;

  return <DashboardView initialOverview={initialOverview} />;
}
