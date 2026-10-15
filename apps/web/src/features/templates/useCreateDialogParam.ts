import { useCallback } from "react";
import { useSearchParams } from "react-router";

const DEFAULT_PARAM = "new";

/** Keeps a create dialog's open state in its own URL parameter. */
export function useCreateDialogParam(param = DEFAULT_PARAM): [boolean, (open: boolean) => void] {
  const [params, setParams] = useSearchParams();
  const setOpen = useCallback(
    (open: boolean) => {
      setParams((current) => {
        const next = new URLSearchParams(current);
        if (open) next.set(param, "");
        else next.delete(param);
        return next;
      });
    },
    [param, setParams],
  );
  return [params.has(param), setOpen];
}
