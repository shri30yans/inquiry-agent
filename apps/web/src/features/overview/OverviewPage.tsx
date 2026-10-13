import { Page } from "@/shared/ui/Page";
import { useNow } from "@/shared/lib/useNow";
import { AssistantPanel } from "./AssistantPanel";
import { AttentionSection } from "./AttentionSection";
import { NeedsFixingPanel } from "./NeedsFixingPanel";
import { SetupChecklist } from "./SetupChecklist";
import styles from "./OverviewPage.module.css";

/**
 * Workspace home: what needs a person now, what is broken, what the
 * assistant drafted, and (until done) the steps left to set up.
 */
export function OverviewPage() {
  const now = useNow();
  return (
    <Page title="Home" description="What needs your team now, what needs fixing, and what the assistant drafted this week.">
      <SetupChecklist />
      <AttentionSection now={now} />
      <div className={styles.columns}>
        <NeedsFixingPanel />
        <AssistantPanel />
      </div>
    </Page>
  );
}
