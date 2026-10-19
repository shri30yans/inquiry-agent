import { useEffect, useState } from "react";

const REVEAL_INTERVAL_MS = 650;

interface Options {
  itemCount: number;
  /** How many beats one item has: each stage, then the outcome. */
  revealSteps: number;
  reduced: boolean;
}

/**
 * Drives the hero demo: which sample is selected, how far its trace has played, and autoplay.
 * Reduced motion shows every item fully resolved and never autoplays. Choosing a sample stops autoplay.
 */
export function useDemoPlayback({ itemCount, revealSteps, reduced }: Options) {
  const [active, setActive] = useState(0);
  const [revealed, setRevealed] = useState(0);
  const [paused, setPaused] = useState(false);

  const playing = !reduced && !paused;
  const shown = reduced ? revealSteps : revealed;

  useEffect(() => {
    if (reduced || revealed >= revealSteps) return;
    const timer = window.setTimeout(() => { setRevealed(revealed + 1); }, REVEAL_INTERVAL_MS);
    return () => { window.clearTimeout(timer); };
  }, [reduced, revealed, revealSteps, active]);

  const select = (index: number) => {
    setActive(index);
    setRevealed(0);
    setPaused(true);
  };
  const advance = () => {
    setActive((current) => (current + 1) % itemCount);
    setRevealed(0);
  };
  const togglePlaying = () => { setPaused((current) => !current); };

  return { active, shown, playing, reduced, select, advance, togglePlaying };
}
