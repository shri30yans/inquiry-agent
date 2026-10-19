import { ChannelNavigation } from "@/features/channels/ChannelNavigation";
import { useState } from "react";
import { Link, useParams } from "react-router";
import { canManage } from "@/features/session/api";
import { useWorkspace, useAccountPath } from "@/features/session/workspace";
import { useAssignChannelPolicy, useHandlingPolicies } from "@/features/handling/api";
import { responseModeLabels } from "@/features/handling/labels";
import { Button } from "@/shared/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Alert, AlertDescription } from "@/shared/ui/alert";
import { PageHeader } from "@/shared/ui/page-header";
import { EmptyState } from "@/shared/ui/empty-state";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { errorMessage } from "@/features/channels/errorMessage";
import { toast } from "sonner";
import { useChannels } from "@/features/channels/api";

/** Channels select shared behavior. Policy and agent editing has one home in Message handling. */
export function ChannelHandlingSettingsPage() {
  const { channelId = "" } = useParams();
  const path = useAccountPath();
  const { role } = useWorkspace();
  const channels = useChannels();
  const policies = useHandlingPolicies();
  const assign = useAssignChannelPolicy();
  const [failure, setFailure] = useState<string>();
  const [selection, setSelection] = useState<string>();
  const channel = channels.data?.find((item) => item.id === channelId);
  const selectedId = selection ?? channel?.handling_policy_id ?? "";
  const policy = policies.data?.policies.find((item) => item.id === selectedId);
  const manage = canManage(role) && !!policies.data?.can_manage;
  const back = <Button asChild variant="outline"><Link to={path("channels")}>← All channels</Link></Button>;
  for (const query of [channels, policies]) {
    if (query.isPending) return <main className="grid gap-6 p-6"><PageHeader title="Channel handling" /><LoadingState label="Loading response policies" /></main>;
    if (query.isError) return <main className="grid gap-6 p-6"><PageHeader title="Channel handling" /><ErrorState error={query.error} onRetry={() => void query.refetch()} /></main>;
  }
  if (!channel) return <main className="grid gap-6 p-6"><PageHeader title="Channel handling" actions={back} /><EmptyState title="Channel not found" description="Choose a channel from this account." /></main>;
  async function save() {
    setFailure(undefined);
    try {
      await assign.mutateAsync({ channelId, policyId: selectedId });
      toast.success("Channel response policy updated");
    } catch (error) { setFailure(errorMessage(error)); }
  }
  return <main className="mx-auto grid w-full max-w-6xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
    <PageHeader title={`${channel.name} handling`} description="Choose one response policy for this channel. Manage shared behavior in Message handling." actions={back} />
    <ChannelNavigation channel={channel} />
    <Card><CardHeader><CardTitle>Response policy</CardTitle><CardDescription>Changing this selection affects this channel. Editing a policy affects every channel using it.</CardDescription></CardHeader>
      <CardContent>
      <div className="grid max-w-3xl gap-5 p-5">
        <label className="grid gap-2 text-sm font-medium">Response policy<Select value={selectedId} onValueChange={setSelection} disabled={!manage || assign.isPending}><SelectTrigger><SelectValue placeholder="Choose a response policy" /></SelectTrigger><SelectContent>{policies.data?.policies.map((item) => <SelectItem key={item.id} value={item.id}>{item.name}</SelectItem>)}</SelectContent></Select></label>
        {policy ? <div className="grid gap-2 rounded-lg bg-muted p-4"><strong className="text-sm">{responseModeLabels[policy.response_mode]}</strong><p className="text-sm text-muted-foreground">{policy.agent_name ? `AI agent: ${policy.agent_name}` : "AI is off. The policy may use fixed known answers."}</p><Link className="mt-2 text-sm" to={path("assistant", "policies", policy.id)}>View response policy →</Link></div> : null}
        {failure ? <Alert variant="destructive"><AlertDescription>{failure}</AlertDescription></Alert> : null}
        <div className="flex flex-wrap items-center gap-3">{manage ? <Button onClick={() => void save()} aria-busy={assign.isPending} disabled={assign.isPending || !selectedId || selectedId === channel.handling_policy_id}>Save selection</Button> : <p className="text-sm text-muted-foreground">Only account owners and admins can change this selection.</p>}<Button asChild variant="outline"><Link to={path("assistant", "policies")}>Manage response policies</Link></Button></div>
      </div>
      </CardContent>
    </Card>
  </main>;
}
