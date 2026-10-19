import { z } from "zod";

export const policyFormSchema = z.object({
  name: z.string().trim().min(1, "Enter a policy name.").max(120),
  response_mode: z.enum(["human", "draft_only", "safe_auto"]),
  handoff_message: z.string().max(500),
  agent_id: z.string().nullable(),
  known_answers: z.array(z.object({ name: z.string().min(1), phrases: z.array(z.string().min(1)), reply: z.string().min(1).max(800) })),
  escalation_rule_ids: z.array(z.string()),
});
