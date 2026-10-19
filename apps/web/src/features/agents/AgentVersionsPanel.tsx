import { useAgentVersions, useRollbackAgent, type Agent } from "./api";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { ErrorState } from "@/shared/ui/error-state";
import { LoadingState } from "@/shared/ui/loading-state";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { toast } from "sonner";

export function AgentVersionsPanel({ agent, manage }: { agent?: Agent; manage: boolean }) {
  const versions = useAgentVersions(agent?.id ?? "");
  const rollback = useRollbackAgent();
  async function activate(version: number) {
    if (!agent || !window.confirm(`Roll back to v${version}? This version becomes live. Your draft stays untouched.`)) return;
    try { await rollback.mutateAsync({ agentId: agent.id, input: { version } }); toast.success(`Rolled back to v${version}`); }
    catch (error) { toast.error(error instanceof Error ? error.message : "Could not roll back this version."); }
  }
  return <Card><CardHeader><CardTitle>Versions</CardTitle><CardDescription>Published snapshots remain available for rollback.</CardDescription></CardHeader><CardContent>
    {!agent ? <p className="text-sm text-muted-foreground">Save this agent before publishing its first version.</p> : null}
    {agent && versions.isPending ? <LoadingState label="Loading agent versions" /> : null}
    {agent && versions.isError ? <ErrorState error={versions.error} onRetry={() => { void versions.refetch(); }} /> : null}
    {agent && versions.data?.versions.length === 0 ? <p className="text-sm text-muted-foreground">No published version yet. Publish a version to make this agent available to policies.</p> : null}
    {agent && versions.data?.versions.length ? <div className="overflow-x-auto"><Table><TableHeader><TableRow><TableHead>Version</TableHead><TableHead>Author</TableHead><TableHead>Published</TableHead><TableHead>Status</TableHead><TableHead><span className="sr-only">Actions</span></TableHead></TableRow></TableHeader><TableBody>{versions.data.versions.map((version) => <TableRow key={version.version}><TableCell>v{version.version}</TableCell><TableCell>{version.author || "Former teammate"}</TableCell><TableCell>{new Date(version.published_at).toLocaleString()}</TableCell><TableCell>{version.active ? "Live" : "Published"}</TableCell><TableCell>{manage && !version.active ? <Button size="sm" variant="outline" disabled={rollback.isPending} onClick={() => { void activate(version.version); }}>Roll back</Button> : null}</TableCell></TableRow>)}</TableBody></Table></div> : null}
  </CardContent></Card>;
}
