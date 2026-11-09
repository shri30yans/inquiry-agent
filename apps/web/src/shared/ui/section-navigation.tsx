import { matchPath, NavLink, useLocation } from "react-router";

export interface SectionItem {
  label: string;
  to: string;
  description?: string;
  end?: boolean;
  matches?: (pathname: string) => boolean;
}

export function SectionNavigation({ items, ariaLabel }: { items: SectionItem[]; ariaLabel: string }) {
  const { pathname } = useLocation();
  return (
    <nav aria-label={ariaLabel} className="min-w-0">
      <ul className="grid gap-1 max-[900px]:flex max-[900px]:overflow-x-auto max-[900px]:border-b max-[900px]:border-border">
        {items.map((item) => {
          const href = `/app/${item.to}`;
          const active = item.matches?.(pathname) ?? Boolean(matchPath({ path: href, end: item.end ?? false }, pathname));
          return (
          <li key={item.to} className="shrink-0">
            <NavLink
              to={href}
              end={item.end}
              aria-current={active ? "page" : undefined}
              className={[
                "flex min-h-10 items-center rounded-md px-3 text-sm font-medium no-underline transition-colors max-[900px]:rounded-b-none",
                active ? "bg-accent text-accent-foreground max-[900px]:border-b-2 max-[900px]:border-primary" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
              ].join(" ")}
            >
              {item.label}
            </NavLink>
          </li>
          );
        })}
      </ul>
    </nav>
  );
}
