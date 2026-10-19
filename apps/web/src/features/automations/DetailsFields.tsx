import type { Control } from "react-hook-form";
import { FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import type { AutomationDetails } from "./validation";
import type { DraftChange } from "./draftReducer";

export function DetailsFields({ control, dispatch }: { control: Control<AutomationDetails>; dispatch: (change: DraftChange) => void }) {
  return <div className="grid gap-4 sm:grid-cols-2">
    <FormField control={control} name="name" render={({ field }) => <FormItem><FormLabel>Rule name</FormLabel><FormControl><Input {...field} maxLength={140} placeholder="Escalate urgent support messages" onChange={(event) => { field.onChange(event); dispatch({ type: "setName", value: event.target.value }); }} /></FormControl><FormMessage /></FormItem>} />
    <FormField control={control} name="description" render={({ field }) => <FormItem><FormLabel>Description</FormLabel><FormControl><Input {...field} maxLength={2000} placeholder="Optional: why this rule exists" onChange={(event) => { field.onChange(event); dispatch({ type: "setDescription", value: event.target.value }); }} /></FormControl><FormMessage /></FormItem>} />
  </div>;
}
