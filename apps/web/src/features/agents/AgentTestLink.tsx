import { Link } from "react-router";
import { FlaskConical } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { useAccountPath } from "@/features/session/workspace";

/** Points to the test lab, which runs the real pipeline on the saved draft or the live version. */
export function AgentTestLink({ agentId, disabled }: { agentId?: string; disabled: boolean }) {
  const path = useAccountPath();
  const unavailable = disabled || !agentId;
  return (
    <Card>
      <CardHeader><CardTitle>Test this agent</CardTitle><CardDescription>Try it on a customer email and see the reply, the knowledge it quotes and every safety check, using the same logic as live replies.</CardDescription></CardHeader>
      <CardContent className="grid gap-3">
        {unavailable ? (
          <Button disabled><FlaskConical size={14} aria-hidden />Open the test lab</Button>
        ) : (
          <Button asChild><Link to={`${path("assistant", "test")}?agent=${encodeURIComponent(agentId)}`}><FlaskConical size={14} aria-hidden />Open the test lab</Link></Button>
        )}
        {disabled ? <p className="text-sm text-muted-foreground">Save the draft first so the test uses your current guidance and safety rules.</p> : null}
      </CardContent>
    </Card>
  );
}
