import { FilePlus2 } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { blankDefinition } from "./definition";
import { GeneratePanel } from "./GeneratePanel";
import type { StartingPoint } from "./NewAutomation";
import { recipes } from "./recipes";
import { useConnectedChannels } from "./useConnectedChannels";

/** Step one of creating a message rule: describe it, or pick a starting point to edit by hand. */
export function StartChooser({ onStart }: { onStart: (start: StartingPoint) => void }) {
  const { connected } = useConnectedChannels();
  const defaultChannels = connected.length ? connected : ["email" as const];

  return (
    <>
      <GeneratePanel connected={connected} onGenerated={onStart} />
      <Card><CardHeader><CardTitle>Or build it yourself</CardTitle><CardDescription>Start from a recipe or a blank rule. Everything stays an editable draft until you publish it.</CardDescription></CardHeader><CardContent>
        <ul className="grid gap-3 sm:grid-cols-2">
          {recipes.map((recipe) => (
            <li key={recipe.id}>
              <button type="button" className="grid h-full w-full content-start gap-2 rounded-lg border border-border p-4 text-left hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring" onClick={() => { onStart({ draft: recipe.build(defaultChannels), limitations: [] }); }}>
                <span className="font-medium">{recipe.label}</span>
                <span className="text-sm text-muted-foreground">{recipe.summary}</span>
              </button>
            </li>
          ))}
        </ul>
        <div className="mt-4">
          <Button variant="outline" onClick={() => { onStart({ draft: { name: "", description: "", definition: blankDefinition(defaultChannels) }, limitations: [] }); }}>
            <FilePlus2 size={16} aria-hidden />
            Start with a blank rule
          </Button>
        </div>
      </CardContent></Card>
    </>
  );
}
