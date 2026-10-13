import { useCallback } from "react";
import { useSearchParams } from "react-router";

const PARAM = "new";

/** Keeps a "create" dialog's open state in the URL (?new) so it survives refresh. */
export function useCreateDialogParam(): [boolean, (open: boolean) => void] {
  const [params, setParams] = useSearchParams();
  const setOpen = useCallback(
    (open: boolean) => {
      setParams((current) => {
        const next = new URLSearchParams(current);
        if (open) next.set(PARAM, "");
        else next.delete(PARAM);
        return next;
      });
    },
    [setParams],
  );
  return [params.has(PARAM), setOpen];
}
