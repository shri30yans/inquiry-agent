import { z } from "zod";

export const agentFormSchema = z.object({
  name: z.string().trim().min(1, "Enter an agent name.").max(120),
  instructions: z.string().max(4000),
  safety_rules: z.string().max(4000),
});
