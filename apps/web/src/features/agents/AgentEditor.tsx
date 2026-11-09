import { useEffect } from "react";
import { useBlocker, useNavigate } from "react-router";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Form } from "@/shared/ui/form";
import { useAccountPath } from "@/features/session/workspace";
import { AgentFields } from "./AgentFields";
import { AgentTestLink } from "./AgentTestLink";
import { AgentVersionsPanel } from "./AgentVersionsPanel";
import { usePublishAgent, useSaveAgent, type Agent, type AgentInput } from "./api";
import { agentFormSchema } from "./agentForm";

export function AgentEditor({ agent, manage, usage }: { agent?: Agent; manage: boolean; usage: number }) {
  const save = useSaveAgent();
  const publish = usePublishAgent();
  const navigate = useNavigate();
  const path = useAccountPath();
  const form = useForm<AgentInput>({ resolver: zodResolver(agentFormSchema), defaultValues: { name: agent?.name ?? "", instructions: agent?.instructions ?? "", safety_rules: agent?.safety_rules ?? "" } });
  const blocker = useBlocker(form.formState.isDirty);

  useEffect(() => {
    if (blocker.state !== "blocked") return;
    if (window.confirm("You have unsaved changes. Leave this page?")) blocker.proceed();
    else blocker.reset();
  }, [blocker]);
  useEffect(() => {
    if (!form.formState.isDirty) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); };
    window.addEventListener("beforeunload", warn);
    return () => { window.removeEventListener("beforeunload", warn); };
  }, [form.formState.isDirty]);

  async function submit(input: AgentInput) {
    try {
      const result = await save.mutateAsync({ ...(agent ? { agentId: agent.id, expectedRevision: agent.revision } : {}), input });
      form.reset(input);
      toast.success("Agent draft saved");
      if (!agent) void navigate(path("assistant", "agents", result.id));
    } catch (error) {
      form.setError("root.server", { message: error instanceof Error ? error.message : "Could not save this agent." });
    }
  }

  async function publishDraft() {
    if (!agent) return;
    try {
      const result = await publish.mutateAsync({ agentId: agent.id, input: { expected_revision: agent.revision } });
      toast.success(`Published v${result.version}`);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Could not publish this version.");
    }
  }

  return <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(19rem,0.75fr)]">
    <div className="grid gap-5">
      <Card><CardHeader><CardTitle>Agent studio</CardTitle><CardDescription>Set identity, guidance, and safety. Test the draft before publishing a version for policies.</CardDescription></CardHeader><CardContent>
        {agent ? <div className="mb-5 grid gap-1 rounded-md border border-border bg-muted/30 p-3 text-sm">
          <p><strong>Live version:</strong> {agent.active_version > 0 ? `v${agent.active_version}` : "Not published"}</p>
          <p className="text-muted-foreground">Saved changes stay in draft until you publish a version.</p>
          {usage > 0 ? <p className="text-muted-foreground">Selected by {usage} {usage === 1 ? "response policy" : "response policies"}; publishing or rolling back changes the version they use.</p> : null}
        </div> : <p className="mb-5 rounded-md border border-border bg-muted/30 p-3 text-sm text-muted-foreground">New agents are drafts until you save and publish a version, then select the Agent in a response policy.</p>}
        <Form {...form}><form className="grid gap-5" onSubmit={(event) => { void form.handleSubmit(submit)(event); }}>
          <AgentFields />
          {form.formState.errors.root?.server ? <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.server.message}</p> : null}
          {!manage ? <p className="text-sm text-muted-foreground">Only account owners and admins can edit agents.</p> : null}
          <div className="flex flex-wrap gap-2 border-t border-border pt-4">
            {manage ? <Button type="submit" disabled={save.isPending}>{save.isPending ? "Saving…" : "Save draft"}</Button> : null}
            <Button type="button" variant="secondary" disabled={!manage || !agent || form.formState.isDirty || !agent.instructions.trim() || publish.isPending} onClick={() => { void publishDraft(); }}>{publish.isPending ? "Publishing…" : "Publish version"}</Button>
          </div>
        </form></Form>
      </CardContent></Card>
      <AgentVersionsPanel agent={agent} manage={manage} />
    </div>
    <AgentTestLink agentId={agent?.id} disabled={form.formState.isDirty} />
  </div>;
}
