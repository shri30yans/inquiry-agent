import styles from "./RuleExplainer.module.css";

/** States exactly what a rule does, and what it does not, as implemented in internal/inbox/escalation.go. */
export function RuleExplainer() {
  return (
    <div className={styles.explainer}>
      <div>
        <h3 className={styles.heading}>When an inbound message contains a rule's phrase</h3>
        <ul className={styles.list}>
          <li>The conversation moves to Needs attention and the reply assistant stops drafting for it.</li>
          <li>If the rule names a teammate, the conversation is assigned to them.</li>
          <li>If the rule has an SLA and the conversation is still unresolved when it runs out, the assignee gets an in-app notification, or owners and admins do when nobody is assigned.</li>
          <li>Only one rule applies per message: the highest priority match, and the older rule on a tie.</li>
        </ul>
      </div>
      <div>
        <h3 className={styles.heading}>What rules do not do</h3>
        <ul className={styles.list}>
          <li>They send no email, SMS or WhatsApp alerts, and never reply to the customer.</li>
          <li>They only check new inbound messages, not messages already received.</li>
          <li>A rule whose assignee has left the workspace is skipped.</li>
        </ul>
      </div>
    </div>
  );
}
