import { Outlet } from "react-router";
import { PageHeader } from "@/shared/ui/page-header";
import { SectionNavigation } from "@/shared/ui/section-navigation";
import { settingsSections } from "../navigation";

/** Account configuration, one section per tab. */
export function SettingsLayout() {
  return (
    <div className="grid gap-6 p-6">
      <PageHeader title="Settings" description="Manage teammates and account access." />
      <div className="grid grid-cols-[220px_minmax(0,1fr)] items-start gap-6 max-[960px]:grid-cols-1">
        <SectionNavigation items={settingsSections} ariaLabel="Settings sections" />
        <div className="min-w-0">
          <Outlet />
        </div>
      </div>
    </div>
  );
}
