import { createContext, use, useEffect, useState, type ReactNode } from "react";

export type Theme = "system" | "light" | "dark";
const ThemeContext = createContext<{ theme: Theme; setTheme: (theme: Theme) => void } | null>(null);
const THEME_KEY = "inquiry-theme";

function isTheme(value: string | null): value is Theme {
  return value === "system" || value === "light" || value === "dark";
}

function savedTheme(): Theme {
  const value = localStorage.getItem(THEME_KEY);
  return isTheme(value) ? value : "light";
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>(savedTheme);
  useEffect(() => {
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const update = () => { document.documentElement.dataset.theme = theme === "system" ? (media.matches ? "dark" : "light") : theme; };
    update();
    if (theme !== "system") return;
    media.addEventListener("change", update);
    return () => { media.removeEventListener("change", update); };
  }, [theme]);
  function changeTheme(value: Theme) {
    localStorage.setItem(THEME_KEY, value);
    setTheme(value);
  }
  return <ThemeContext value={{ theme, setTheme: changeTheme }}>{children}</ThemeContext>;
}

export function useTheme() {
  const value = use(ThemeContext);
  if (!value) throw new Error("useTheme must be used within ThemeProvider");
  return value;
}
