import { useState, type SyntheticEvent } from "react";
import { Bookmark, Check, ChevronDown, Trash2 } from "lucide-react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/shared/ui/form";
import { Input } from "@/shared/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/shared/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Separator } from "@/shared/ui/separator";
import { useSavedViews, type SavedView, type SavedViewFilters, type SavedViewScope } from "./api";

const schema = z.object({ name: z.string().trim().min(1, "Name this view.").max(100), visibility: z.enum(["personal", "shared"]) });
type Values = z.infer<typeof schema>;

/** One control for saved views: apply a view, delete it, or save the current filters as a new one. */
export function SavedViewsMenu({ scope, filters, isActive, summary, onApply, onSaved, onDeleted }: {
  scope: SavedViewScope; filters: SavedViewFilters; isActive: (view: SavedView) => boolean; summary: string;
  onApply: (view: SavedView | null) => void; onSaved?: (viewId: string) => void; onDeleted?: () => void;
}) {
  const { list, create, remove } = useSavedViews(scope);
  const [menuOpen, setMenuOpen] = useState(false);
  const [dialogOpen, setDialogOpen] = useState(false);
  const views = list.data?.items ?? [];
  const active = views.find(isActive);
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { name: "", visibility: "personal" } });

  function apply(view: SavedView | null) {
    onApply(view);
    setMenuOpen(false);
  }

  async function save(values: Values) {
    const result = await create.mutateAsync({ name: values.name.trim(), visibility: values.visibility, filters });
    setDialogOpen(false);
    form.reset({ name: "", visibility: "personal" });
    onSaved?.(result.id);
  }

  function handleSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    void form.handleSubmit((values) => save(values).catch((error: unknown) => { form.setError("root", { message: error instanceof Error ? error.message : "Could not save view." }); }))(event);
  }

  return <>
    <Popover open={menuOpen} onOpenChange={setMenuOpen}>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="sm" className="h-8 max-w-44 gap-1.5 px-2 font-medium" aria-label="Saved views">
          <Bookmark size={15} aria-hidden className={active ? "fill-primary/20 text-primary" : "text-muted-foreground"} />
          <span className="truncate">{active?.name ?? "Views"}</span>
          <ChevronDown size={13} aria-hidden className="shrink-0 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 gap-0.5 p-1.5">
        {list.isError ? <p role="alert" className="px-2 py-1.5 text-sm text-destructive">Saved views could not be loaded.</p>
          : list.isPending ? <p className="px-2 py-1.5 text-sm text-muted-foreground">Loading views…</p>
            : views.length === 0 ? <p className="px-2 py-1.5 text-sm text-muted-foreground">No saved views yet.</p>
              : views.map((view) => {
                const isCurrent = view.id === active?.id;
                return <div key={view.id} className="flex items-center gap-1">
                  <Button variant={isCurrent ? "secondary" : "ghost"} size="sm" className="h-8 min-w-0 flex-1 justify-start gap-1.5 px-2 font-normal" onClick={() => { apply(view); }}>
                    <Check size={14} aria-hidden className={isCurrent ? "shrink-0" : "invisible shrink-0"} />
                    <span className="truncate">{view.visibility === "shared" ? `Shared · ${view.name}` : view.name}</span>
                  </Button>
                  {view.can_delete && <Button variant="ghost" size="icon" className="size-7 shrink-0 text-muted-foreground hover:text-destructive" aria-label={`Delete view ${view.name}`} disabled={remove.isPending} onClick={() => { remove.mutate(view.id, { onSuccess: () => { if (isCurrent) onDeleted?.(); } }); }}><Trash2 size={14} aria-hidden /></Button>}
                </div>;
              })}
        {active && <Button variant="ghost" size="sm" className="h-8 w-full justify-start gap-1.5 px-2 font-normal text-muted-foreground" onClick={() => { apply(null); }}><Check size={14} aria-hidden className="invisible" />Clear view</Button>}
        <Separator className="my-1.5" />
        <Button variant="outline" size="sm" className="w-full justify-start" disabled={Boolean(active) || list.isPending} onClick={() => { setMenuOpen(false); setDialogOpen(true); }}><Bookmark />Save current view</Button>
        {remove.isError && <p role="alert" className="px-2 pt-1 text-sm text-destructive">Could not delete this view.</p>}
      </PopoverContent>
    </Popover>
    <Dialog open={dialogOpen} onOpenChange={setDialogOpen}><DialogContent><DialogHeader><DialogTitle>Save view</DialogTitle><DialogDescription>Saves {summary} so you can return in one step.</DialogDescription></DialogHeader>
      <Form {...form}><form className="grid gap-4" onSubmit={handleSubmit}>
        <FormField control={form.control} name="name" render={({ field }) => <FormItem><FormLabel>View name</FormLabel><FormControl><Input autoFocus maxLength={100} {...field} /></FormControl><FormMessage /></FormItem>} />
        {list.data?.can_share && <FormField control={form.control} name="visibility" render={({ field }) => <FormItem><FormLabel>Who can use this view?</FormLabel><Select value={field.value} onValueChange={(value) => { field.onChange(value); }}><FormControl><SelectTrigger><SelectValue /></SelectTrigger></FormControl><SelectContent><SelectItem value="personal">Only me</SelectItem><SelectItem value="shared">Everyone in this workspace</SelectItem></SelectContent></Select><FormMessage /></FormItem>} />}
        {(create.isError || form.formState.errors.root) && <p role="alert" className="text-sm text-destructive">{form.formState.errors.root?.message ?? create.error?.message ?? "Could not save view."}</p>}
        <DialogFooter><Button type="button" variant="outline" onClick={() => { setDialogOpen(false); }}>Cancel</Button><Button type="submit" disabled={create.isPending}>{create.isPending ? "Saving…" : "Save view"}</Button></DialogFooter>
      </form></Form>
    </DialogContent></Dialog>
  </>;
}
