import { Outlet } from "react-router";
import { peopleSections } from "../navigation";
import { SectionNavigation } from "@/shared/ui/section-navigation";

export function PeopleLayout() {
  return (
    <div className="grid min-h-0 min-w-0 flex-1 grid-cols-[190px_minmax(0,1fr)] max-[900px]:grid-cols-1">
      <div className="min-h-0 overflow-auto border-r border-border p-3 max-[900px]:border-r-0 max-[900px]:px-4 max-[900px]:pb-0">
        <SectionNavigation items={peopleSections} ariaLabel="People sections" />
      </div>
      <div className="min-h-0 min-w-0 overflow-hidden"><Outlet /></div>
    </div>
  );
}
