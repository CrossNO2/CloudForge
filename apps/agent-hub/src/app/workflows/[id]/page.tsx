import { WorkflowDetailView } from "@/components/workflow-detail-view";

export default async function WorkflowDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  return <WorkflowDetailView workflowId={id} />;
}
