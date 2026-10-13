import { useCallback, useId, type Ref } from "react";
import { RefreshCw } from "lucide-react";
import { useIsFetching, useQueryClient } from "@tanstack/react-query";
import { SavedViewsBar } from "@/features/saved-views/SavedViewsBar";
import { useWorkspace } from "@/features/session/workspace";
import { IconButton } from "@/shared/ui/Button";
import motion from "@/shared/styles/motion.module.css";
import { conversationKeys } from "../api";
import { emptyFilters, filtersFromSavedView, filtersToSavedView, sameFilters, type InboxFilters } from "../filters";
import { ConversationList } from "./ConversationList";
import { FilterPanel } from "./FilterPanel";
import { SearchBox } from "./SearchBox";
import { StatusTabs } from "./StatusTabs";
import styles from "./ListPane.module.css";

interface ListPaneProps {
  filters: InboxFilters;
  selectedId: string;
  hrefFor: (id: string) => string;
  onFiltersChange: (next: InboxFilters, options?: { replace?: boolean }) => void;
  searchRef: Ref<HTMLInputElement>;
}

/** The left column: search, saved views, filters, status tabs and the conversation list. */
export function ListPane({ filters, selectedId, hrefFor, onFiltersChange, searchRef }: ListPaneProps) {
  const { id: workspaceId } = useWorkspace();
  const client = useQueryClient();
  const headingId = useId();
  const refreshing = useIsFetching({ queryKey: conversationKeys.lists(workspaceId) }) > 0;

  const search = useCallback(
    (query: string) => {
      onFiltersChange({ ...filters, query }, { replace: true });
    },
    [filters, onFiltersChange],
  );

  return (
    <section className={styles.pane} aria-labelledby={headingId}>
      <header className={styles.header}>
        <h2 id={headingId} className={styles.title}>
          Conversations
        </h2>
        <IconButton
          label="Refresh conversations"
          disabled={refreshing}
          onClick={() => void client.invalidateQueries({ queryKey: conversationKeys.lists(workspaceId) })}
        >
          <RefreshCw size={16} aria-hidden className={refreshing ? motion.spin : undefined} />
        </IconButton>
      </header>
      <div className={styles.tools}>
        <SearchBox ref={searchRef} value={filters.query} onSearch={search} />
        <SavedViewsBar
          scope="inbox"
          compact
          filters={filtersToSavedView(filters)}
          isActive={(view) => sameFilters(filtersFromSavedView(view.filters), filters)}
          summary="the current status, channel, assignee, tag, unread and search filters"
          onApply={(view) => {
            onFiltersChange(view ? filtersFromSavedView(view.filters) : emptyFilters);
          }}
        />
        <FilterPanel filters={filters} onChange={onFiltersChange} />
      </div>
      <StatusTabs
        value={filters.status}
        onChange={(status) => {
          onFiltersChange({ ...filters, status });
        }}
      />
      <div className={styles.scroll}>
        <ConversationList filters={filters} selectedId={selectedId} hrefFor={hrefFor} onClearFilters={onFiltersChange} />
      </div>
    </section>
  );
}
