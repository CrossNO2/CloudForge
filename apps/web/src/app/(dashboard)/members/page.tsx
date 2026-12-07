import { MembersView } from "@/features/members/components/members-view";
import type { MemberListPage } from "@/lib/api/types";
import { getServerSession, serverBackendFetch } from "@/lib/auth/server-session";

export const dynamic = "force-dynamic";

export default async function MembersPage() {
  const session = await getServerSession();
  const initialPage =
    session && session.activeClubId
      ? await serverBackendFetch<MemberListPage>(
          "member",
          `/api/v1/clubs/${session.activeClubId}/members?page=1&page_size=50`,
          session.accessToken,
        )
      : null;

  return <MembersView initialPage={initialPage} initialClubId={session?.activeClubId ?? null} />;
}
