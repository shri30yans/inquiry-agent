import { useState } from "react";
import { Bookmark, Trash2 } from "lucide-react";
import { Button, IconButton } from "@/shared/ui/Button";
import { SelectField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import { useSavedViews, type SavedView, type SavedViewFilters, type SavedViewScope } from "./api";
import { SaveViewDialog } from "./SaveViewDialog";
import styles from "./SavedViewsBar.module.css";

interface SavedViewsBarProps {
  scope: SavedViewScope;
  /** The filters currently applied, in saved-view form; these are what "Save view" stores. */
  filters: SavedViewFilters;
  /**
   * Whether `view` is the one currently applied. A screen that keeps the view
   * id in the URL compares ids; one that does not compares filters.
   */
  isActive: (view: SavedView) => boolean;
  /** What a saved view remembers, completing "Saves …", e.g. "the current contact search". */
  summary: string;
  /** Applies a view's filters, or clears them for null. */
  onApply: (view: SavedView | null) => void;
  /** Called with the new view's id; its filters are the ones currently applied. */
  onSaved?: (viewId: string) => void;
  /** Called after the active view is deleted. */
  onDeleted?: () => void;
  /** For narrow columns: hides the picker's label and shows delete as an icon. */
  compact?: boolean;
}

/** Pick, save and delete named filter sets for one screen. */
export function SavedViewsBar({ scope, filters, isActive, summary, onApply, onSaved, onDeleted, compact = false }: SavedViewsBarProps) {
  const { list, remove } = useSavedViews(scope);
  const toast = useToast();
  const [saving, setSaving] = useState(false);
  const views = list.data?.items ?? [];
  const active = views.find(isActive);
  const saveBlockedReason = Object.keys(filters).length === 0 ? "Apply a filter or search first" : active ? "These filters are already saved" : undefined;

  const select = (id: string) => {
    onApply(views.find((view) => view.id === id) ?? null);
  };

  const deleteActive = () => {
    if (!active) return;
    remove.mutate(active.id, {
      onSuccess: () => {
        toast.success(`Deleted view “${active.name}”`);
        onDeleted?.();
      },
      onError: (cause) => {
        toast.error(errorText(cause));
      },
    });
  };

  if (list.isError) {
    return (
      <div className={styles.bar} role="alert">
        <span className={styles.error}>Saved views could not be loaded.</span>
        <Button size="sm" variant="ghost" onClick={() => void list.refetch()}>
          Try again
        </Button>
      </div>
    );
  }

  return (
    <div className={compact ? styles.compact : styles.bar}>
      <div className={styles.picker}>
        <SelectField
          label="Saved view"
          hideLabel={compact}
          value={active ? active.id : ""}
          disabled={list.isPending || views.length === 0}
          onChange={(event) => {
            select(event.target.value);
          }}
        >
          <option value="">{list.isPending ? "Loading views…" : views.length ? "No saved view" : "No saved views yet"}</option>
          <ViewGroup label="Shared with the workspace" views={views.filter((view) => view.visibility === "shared")} />
          <ViewGroup label="Only me" views={views.filter((view) => view.visibility === "personal")} />
        </SelectField>
      </div>
      {active?.can_delete ? (
        compact ? (
          <IconButton label={`Delete view ${active.name}`} disabled={remove.isPending} onClick={deleteActive}>
            <Trash2 size={15} aria-hidden />
          </IconButton>
        ) : (
          <Button size="sm" variant="ghost" icon={<Trash2 size={14} aria-hidden />} pending={remove.isPending} onClick={deleteActive}>
            Delete view
          </Button>
        )
      ) : null}
      <Button
        size="sm"
        variant={compact ? "ghost" : "secondary"}
        icon={<Bookmark size={14} aria-hidden />}
        disabled={saveBlockedReason !== undefined}
        title={saveBlockedReason}
        onClick={() => {
          setSaving(true);
        }}
      >
        Save view
      </Button>
      <SaveViewDialog
        open={saving}
        scope={scope}
        filters={filters}
        canShare={list.data?.can_share ?? false}
        summary={summary}
        onClose={() => {
          setSaving(false);
        }}
        onSaved={onSaved}
      />
    </div>
  );
}

function ViewGroup({ label, views }: { label: string; views: SavedView[] }) {
  if (views.length === 0) return null;
  return (
    <optgroup label={label}>
      {views.map((view) => (
        <option key={view.id} value={view.id}>
          {view.name}
        </option>
      ))}
    </optgroup>
  );
}
