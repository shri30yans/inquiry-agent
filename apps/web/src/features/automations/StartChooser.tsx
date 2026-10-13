import { FilePlus2 } from "lucide-react";
import { Button } from "@/shared/ui/Button";
import { Panel } from "@/shared/ui/Page";
import { blankDefinition } from "./definition";
import { GeneratePanel } from "./GeneratePanel";
import type { StartingPoint } from "./NewAutomation";
import { recipes } from "./recipes";
import { useConnectedChannels } from "./useConnectedChannels";
import styles from "./StartChooser.module.css";

/** Step one of creating an automation: describe it, or pick a starting point to edit by hand. */
export function StartChooser({ onStart }: { onStart: (start: StartingPoint) => void }) {
  const { connected } = useConnectedChannels();
  const defaultChannels = connected.length ? connected : ["email" as const];

  return (
    <>
      <GeneratePanel connected={connected} onGenerated={onStart} />
      <Panel title="Or build it yourself" description="Start from a recipe or a blank rule. Everything stays an editable draft until you publish it.">
        <ul className={styles.options}>
          {recipes.map((recipe) => (
            <li key={recipe.id}>
              <button type="button" className={styles.option} onClick={() => { onStart({ draft: recipe.build(defaultChannels), limitations: [] }); }}>
                <span className={styles.optionTitle}>{recipe.label}</span>
                <span className={styles.optionSummary}>{recipe.summary}</span>
              </button>
            </li>
          ))}
        </ul>
        <div className={styles.blank}>
          <Button icon={<FilePlus2 size={16} aria-hidden />} onClick={() => { onStart({ draft: { name: "", description: "", definition: blankDefinition(defaultChannels) }, limitations: [] }); }}>
            Start with a blank rule
          </Button>
        </div>
      </Panel>
    </>
  );
}
