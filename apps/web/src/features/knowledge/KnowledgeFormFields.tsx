import { useFormContext } from "react-hook-form";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Textarea } from "@/shared/ui/textarea";
import { KNOWLEDGE_KINDS } from "./api";
import { kindLabels } from "./describe";
import { KNOWLEDGE_LIMITS, type KnowledgeFormValues } from "./knowledgeForm";

export function KnowledgeFormFields() {
  const { control } = useFormContext<KnowledgeFormValues>();
  return <div className="grid gap-4">
    <FormField control={control} name="title" render={({ field }) => <FormItem><FormLabel>Title</FormLabel><FormControl><Input {...field} maxLength={KNOWLEDGE_LIMITS.title} placeholder="Standard delivery time" /></FormControl><FormMessage /></FormItem>} />
    <FormField control={control} name="body" render={({ field }) => <FormItem><FormLabel>Approved answer or fact</FormLabel><FormControl><Textarea {...field} rows={7} maxLength={KNOWLEDGE_LIMITS.body} placeholder="Write the exact fact your team has verified." /></FormControl><FormMessage /></FormItem>} />
    <details className="rounded-lg border border-border p-4"><summary className="cursor-pointer text-sm font-medium">Source, tags, and review date</summary><div className="mt-4 grid gap-4 sm:grid-cols-2">
      <FormField control={control} name="kind" render={({ field }) => <FormItem><FormLabel>Type</FormLabel><FormControl><select {...field} className="h-10 rounded-md border border-input bg-background px-3 text-sm focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring">{KNOWLEDGE_KINDS.map((kind) => <option key={kind} value={kind}>{kindLabels[kind]}</option>)}</select></FormControl><FormMessage /></FormItem>} />
      <FormField control={control} name="tags" render={({ field }) => <FormItem><FormLabel>Tags</FormLabel><FormControl><Input {...field} placeholder="shipping, delivery" /></FormControl><FormDescription>Separate tags with commas.</FormDescription><FormMessage /></FormItem>} />
      <FormField control={control} name="source_label" render={({ field }) => <FormItem><FormLabel>Source name</FormLabel><FormControl><Input {...field} maxLength={KNOWLEDGE_LIMITS.sourceLabel} placeholder="Delivery policy" /></FormControl><FormMessage /></FormItem>} />
      <FormField control={control} name="source_url" render={({ field }) => <FormItem><FormLabel>Source link</FormLabel><FormControl><Input {...field} type="url" maxLength={KNOWLEDGE_LIMITS.sourceUrl} placeholder="https://example.com/policy" /></FormControl><FormMessage /></FormItem>} />
      <FormField control={control} name="review_by" render={({ field }) => <FormItem><FormLabel>Review by (optional)</FormLabel><FormControl><Input {...field} type="date" /></FormControl><FormDescription>Past this date, published facts need review and are not used by AI.</FormDescription><FormMessage /></FormItem>} />
      <FormField control={control} name="expires_at" render={({ field }) => <FormItem><FormLabel>Expires (optional)</FormLabel><FormControl><Input {...field} type="datetime-local" /></FormControl><FormDescription>The assistant stops citing this fact after expiry.</FormDescription><FormMessage /></FormItem>} />
    </div></details>
  </div>;
}
