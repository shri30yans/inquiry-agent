import { useEffect, useState } from "react";
import { useDebouncedValue } from "./useDebouncedValue";

interface DraftTextOptions {
  /** Turns typed text into the committed value. Defaults to trimming. */
  normalize?: (text: string) => string;
  /** Typed text is only committed once it is acceptable, e.g. a full currency code. */
  accept?: (value: string) => boolean;
  delay?: number;
}

const trim = (text: string) => text.trim();
const always = () => true;

/**
 * Local text for an input whose committed value lives elsewhere (the URL).
 * Typing commits after a pause; outside changes to the committed value, such
 * as applying a saved view, replace the text.
 */
export function useDraftText(committed: string, commit: (value: string) => void, options: DraftTextOptions = {}) {
  const { normalize = trim, accept = always, delay = 250 } = options;
  const [text, setText] = useState(committed);
  const [seen, setSeen] = useState(committed);

  if (committed !== seen) {
    setSeen(committed);
    if (normalize(text) !== committed) setText(committed);
  }

  const settled = useDebouncedValue(text, delay);
  useEffect(() => {
    if (settled !== text) return;
    const value = normalize(settled);
    if (value !== committed && accept(value)) commit(value);
  }, [settled, text, committed, commit, normalize, accept]);

  return [text, setText] as const;
}
