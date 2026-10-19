import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Form } from "@/shared/ui/form";
import { AgentFields } from "./AgentFields";
import { useSaveAgent, type Agent, type AgentInput } from "./api";
import { agentFormSchema } from "./agentForm";

export function CreateAgentDialog({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: (agent: Agent) => void }) {
  const save = useSaveAgent();
  const form = useForm<AgentInput>({ resolver: zodResolver(agentFormSchema), defaultValues: { name: "", instructions: "", safety_rules: "" } });
  async function submit(input: AgentInput) {
    try { const agent = await save.mutateAsync({ input }); form.reset(); onCreated(agent); }
    catch (error) { form.setError("root.server", { message: error instanceof Error ? error.message : "Could not create this agent." }); }
  }
  return <Dialog open={open} onOpenChange={(next) => { if (!next) onClose(); }}><DialogContent><DialogHeader><DialogTitle>Create an AI agent</DialogTitle><DialogDescription>Save the agent here, then continue editing your response policy.</DialogDescription></DialogHeader><Form {...form}><form className="grid gap-4" onSubmit={(event) => { void form.handleSubmit(submit)(event); }}><AgentFields />{form.formState.errors.root?.server ? <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.server.message}</p> : null}<Button type="submit" disabled={save.isPending}>{save.isPending ? "Creating…" : "Create AI agent"}</Button></form></Form></DialogContent></Dialog>;
}
