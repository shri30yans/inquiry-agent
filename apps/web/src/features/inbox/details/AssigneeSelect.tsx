import { memberName, useMembers } from "@/features/members/api";
import { SelectField } from "@/shared/ui/Field";
import { errorText } from "@/shared/ui/States";
import { useToast } from "@/shared/ui/Toast";
import type { ConversationDetail } from "../api";
import { useUpdateConversation } from "../queries";

type AssigneeSelectProps = { conversation: Pick<ConversationDetail, "id" | "assignee_user_id" | "assignee_name"> };

/** Assigns the conversation. The server pauses AI drafts when someone is assigned. */
export function AssigneeSelect({ conversation }: AssigneeSelectProps) {
  const members = useMembers();
  const update = useUpdateConversation(conversation.id);
  const toast = useToast();
  const current = conversation.assignee_user_id ?? "";
  const pendingValue = update.isPending ? update.variables.assignee_user_id : undefined;
  const listed = !current || members.data?.some((member) => member.id === current);

  function assign(userId: string) {
    const member = members.data?.find((candidate) => candidate.id === userId);
    update.mutate(
      { assignee_user_id: userId },
      {
        onSuccess: () => {
          toast.success(member ? `Assigned to ${memberName(member)}` : "Unassigned");
        },
        onError: (error) => {
          toast.error(errorText(error));
        },
      },
    );
  }

  return (
    <SelectField
      label="Assigned to"
      value={pendingValue ?? current}
      disabled={update.isPending || members.isPending}
      hint={members.isError ? "Teammates could not be loaded." : "Assigning a teammate pauses AI drafts."}
      onChange={(event) => {
        assign(event.target.value);
      }}
    >
      <option value="">Unassigned</option>
      {members.data?.map((member) => (
        <option key={member.id} value={member.id}>
          {memberName(member)}
        </option>
      ))}
      {listed ? null : <option value={current}>{conversation.assignee_name || "Former teammate"}</option>}
    </SelectField>
  );
}
