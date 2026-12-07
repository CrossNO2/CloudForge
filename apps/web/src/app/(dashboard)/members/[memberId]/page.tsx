import { MemberDetailView } from "@/features/members/components/member-detail-view";
import type {
  MemberOrganizationHistoryView,
  MemberView,
  StatusHistoryView,
} from "@/lib/api/types";
import { getServerSession, serverBackendFetch } from "@/lib/auth/server-session";

export const dynamic = "force-dynamic";

export default async function MemberDetailPage({
  params,
}: {
  params: Promise<{ memberId: string }>;
}) {
  const { memberId } = await params;
  const session = await getServerSession();

  if (!session || !session.activeClubId) {
    return <MemberDetailView memberId={memberId} />;
  }

  const clubId = session.activeClubId;
  const [initialMember, historyRes, initialOrgHistory] = await Promise.all([
    serverBackendFetch<MemberView>(
      "member",
      `/api/v1/clubs/${clubId}/members/${memberId}`,
      session.accessToken,
    ),
    serverBackendFetch<{ data: StatusHistoryView[] }>(
      "member",
      `/api/v1/clubs/${clubId}/members/${memberId}/status-history`,
      session.accessToken,
    ),
    serverBackendFetch<MemberOrganizationHistoryView>(
      "organization",
      `/api/v1/clubs/${clubId}/members/${memberId}/organization-history`,
      session.accessToken,
    ),
  ]);

  return (
    <MemberDetailView
      memberId={memberId}
      initialClubId={clubId}
      initialMember={initialMember}
      initialHistory={historyRes?.data ?? null}
      initialOrgHistory={initialOrgHistory}
    />
  );
}
