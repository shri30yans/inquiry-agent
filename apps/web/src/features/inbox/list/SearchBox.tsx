import type { Ref } from "react";
import { Search } from "lucide-react";
import { useDraftText } from "@/shared/lib/useDraftText";
import { SEARCH_MAX_LENGTH } from "../filters";
import styles from "./SearchBox.module.css";

interface SearchBoxProps {
  value: string;
  onSearch: (query: string) => void;
  ref?: Ref<HTMLInputElement>;
}

/**
 * Searches names, addresses, subjects and message text. Typing is debounced
 * before it reaches the URL; a query changed elsewhere (a saved view, the
 * back button) replaces the text.
 */
export function SearchBox({ value, onSearch, ref }: SearchBoxProps) {
  const [text, setText] = useDraftText(value, onSearch);

  return (
    <div className={styles.search}>
      <Search className={styles.icon} size={16} aria-hidden />
      <input
        ref={ref}
        type="search"
        className={styles.input}
        aria-label="Search conversations"
        placeholder="Search conversations"
        autoComplete="off"
        maxLength={SEARCH_MAX_LENGTH}
        value={text}
        onChange={(event) => {
          setText(event.target.value);
        }}
      />
      <kbd className={styles.shortcut} aria-hidden>
        {isApplePlatform() ? "⌘K" : "Ctrl K"}
      </kbd>
    </div>
  );
}

function isApplePlatform(): boolean {
  return /mac|iphone|ipad/i.test(navigator.userAgent);
}
