import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import { useFormContext } from "react-hook-form";
import type { AgentInput } from "./api";

export function AgentFields() {
  const { control } = useFormContext<AgentInput>();
  return (
    <>
      <h2 className="text-base font-semibold">Identity</h2>
      <FormField control={control} name="name" render={({ field }) => <FormItem><FormLabel>Agent name</FormLabel><FormControl><Input {...field} maxLength={120} placeholder="e.g. Customer support" /></FormControl><FormMessage /></FormItem>} />
      <h2 className="text-base font-semibold">Guidance</h2>
      <FormField control={control} name="instructions" render={({ field }) => <FormItem><FormLabel>Guidance</FormLabel><FormControl><Textarea {...field} maxLength={4000} rows={6} placeholder="Describe the agent’s role, tone, and how it should help customers." /></FormControl><FormDescription>The agent also receives published knowledge when preparing a reply.</FormDescription><FormMessage /></FormItem>} />
      <h2 className="text-base font-semibold">Safety</h2>
      <FormField control={control} name="safety_rules" render={({ field }) => <FormItem><FormLabel>Safety rules</FormLabel><FormControl><Textarea {...field} maxLength={4000} rows={4} placeholder="e.g. Never request passwords. Ask a teammate to review refund requests." /></FormControl><FormMessage /></FormItem>} />
    </>
  );
}
