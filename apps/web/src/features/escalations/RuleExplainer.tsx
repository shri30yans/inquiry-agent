
/** States exactly what a rule does, and what it does not, as implemented in internal/inbox/escalation.go. */
export function RuleExplainer() {
  return (
    <div className="grid gap-4 rounded-lg bg-muted/50 p-4 md:grid-cols-2">
      <div>
        <h3 className="font-semibold">When a selected escalation rule matches</h3>
        <ul className="mt-2 grid gap-2 pl-5 text-sm text-muted-foreground">
          <li>The rule must be selected in the channel’s response policy. The conversation moves to Needs attention and automatic replies stop.</li>
          <li>If the rule names a teammate, the conversation is assigned to them.</li>
          <li>If the rule has an SLA and the conversation is still unresolved when it runs out, the assignee gets an in-app notification, or owners and admins do when nobody is assigned.</li>
          <li>Only one rule applies per message: the highest priority match, and the older rule on a tie.</li>
        </ul>
      </div>
      <div>
        <h3 className="font-semibold">What rules do not do</h3>
        <ul className="mt-2 grid gap-2 pl-5 text-sm text-muted-foreground">
          <li>They send no email, SMS or WhatsApp alerts, and never reply to the customer.</li>
          <li>They only check new inbound messages, not messages already received.</li>
          <li>A rule whose assignee has left the workspace is skipped.</li>
        </ul>
      </div>
    </div>
  );
}
