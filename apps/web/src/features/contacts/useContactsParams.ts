import { useCallback } from "react";
import { useParams, useSearchParams } from "react-router";
import type { SavedView } from "@/features/saved-views/api";
import { useWorkspacePath } from "@/features/session/workspace";
import { PARAM, parseQuery, queryFromView, withSearch } from "./contactsParams";

/** Contacts screen state from the URL: /contacts/:contactId?q=…&view=… */
export function useContactsParams() {
  const { contactId = "" } = useParams();
  const [params, setParams] = useSearchParams();
  const path = useWorkspacePath();
  const search = params.toString();

  const setQuery = useCallback(
    (query: string) => {
      setParams((current) => withSearch(current, query), { replace: true });
    },
    [setParams],
  );

  const applyView = useCallback(
    (view: SavedView | null) => {
      setParams((current) => withSearch(current, view ? queryFromView(view.filters) : "", view?.id));
    },
    [setParams],
  );

  const markViewSaved = useCallback(
    (viewId: string) => {
      setParams((current) => withSearch(current, parseQuery(current), viewId), { replace: true });
    },
    [setParams],
  );

  /** A link to a contact (or the directory, for "") that keeps the current search. */
  const contactHref = useCallback(
    (id: string) => {
      const pathname = id ? path("contacts", id) : path("contacts");
      return search ? `${pathname}?${search}` : pathname;
    },
    [path, search],
  );

  return {
    contactId,
    query: parseQuery(params),
    viewId: params.get(PARAM.view) ?? "",
    setQuery,
    applyView,
    markViewSaved,
    contactHref,
  };
}
