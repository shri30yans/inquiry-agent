import { PageHeader } from "@/shared/ui/page-header";
import { useNow } from "@/shared/lib/useNow";
import { AssistantPanel } from "./components/AssistantPanel";
import { AttentionSection } from "./components/AttentionSection";
import { NeedsFixingPanel } from "./components/NeedsFixingPanel";
import { SetupChecklist } from "./components/SetupChecklist";

/**
 * Workspace home: what needs a person now, what is broken, what the
 * assistant drafted, and (until done) the steps left to set up.
 */
export function OverviewPage() {
  const now = useNow();
  return (
    <div className="mx-auto grid w-full max-w-6xl content-start gap-6 overflow-auto p-6 max-sm:p-4">
      <PageHeader title="Today" description="What needs your team now, what needs fixing, and what the assistant drafted this week." />
      <SetupChecklist />
      <AttentionSection now={now} />
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-2">
        <NeedsFixingPanel />
        <AssistantPanel />
      </div>
    </div>
  );
}
