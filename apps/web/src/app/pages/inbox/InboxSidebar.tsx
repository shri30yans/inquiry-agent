import { NavLink } from "react-router";
import { accountPath } from "@/features/session/workspace";

export function InboxSidebar({ attention = false }: { attention?: boolean }) {
  return (
    <nav aria-label="Inbox navigation" className="flex shrink-0 flex-row gap-1 overflow-x-auto border-b border-border px-3 py-2 text-sm min-[901px]:w-44 min-[901px]:flex-col min-[901px]:overflow-y-auto min-[901px]:border-b-0 min-[901px]:border-r min-[901px]:px-3 min-[901px]:py-4">
      <NavLink className={({ isActive }) => `whitespace-nowrap rounded-md px-3 py-2 ${isActive && !attention ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-accent"}`} to={accountPath("inbox")}>
        Conversations
      </NavLink>
      <NavLink className={({ isActive }) => `whitespace-nowrap rounded-md px-3 py-2 ${isActive || attention ? "bg-accent font-medium text-accent-foreground" : "text-muted-foreground hover:bg-accent"}`} to={accountPath("inbox", "attention")}>
        Needs attention
      </NavLink>
    </nav>
  );
}
