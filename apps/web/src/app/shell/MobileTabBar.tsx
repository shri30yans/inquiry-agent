import { NavLink } from "react-router";
import { Ellipsis } from "lucide-react";
import { accountPath } from "@/features/session/workspace";
import { navigation } from "../navigation";

export function MobileTabBar({ moreOpen, onMore }: { moreOpen: boolean; onMore: () => void }) {
  const tabs = [navigation[0], navigation[1], navigation.find((item) => item.to === "people")].filter((item) => item !== undefined);
  return (
    <nav aria-label="Mobile primary navigation" className="fixed inset-x-0 bottom-0 z-20 hidden border-t border-border bg-background/95 px-2 pt-1 backdrop-blur max-[900px]:grid max-[900px]:grid-cols-4" style={{ paddingBottom: "env(safe-area-inset-bottom)" }}>
      {tabs.map((item) => {
        const Icon = item.icon;
        return <NavLink key={item.to} to={accountPath(item.to)} end={item.to === ""} className={({ isActive }) => ["grid min-h-14 content-center justify-items-center gap-1 rounded-md text-[11px] font-medium no-underline", isActive ? "text-primary" : "text-muted-foreground"].join(" ")}>
          <Icon size={19} aria-hidden />{item.label}
        </NavLink>;
      })}
      <button type="button" aria-expanded={moreOpen} aria-controls="account-navigation" onClick={onMore} className={["grid min-h-14 content-center justify-items-center gap-1 rounded-md border-0 bg-transparent text-[11px] font-medium", moreOpen ? "text-primary" : "text-muted-foreground"].join(" ")}>
        <Ellipsis size={20} aria-hidden />More
      </button>
    </nav>
  );
}
