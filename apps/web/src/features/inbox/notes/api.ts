import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useWorkspace } from "@/features/session/workspace";
import { inWorkspace, request } from "@/shared/api/client";
import { visibleStatusPolling } from "@/shared/api/polling";

export interface TeamNote {
  id: string;
  author_user_id: string;
  author_name: string;
  body: string;
  created_at: string;
  mentioned_user_ids: string[];
}

interface NotePage { items: TeamNote[]; next_cursor: string }
export interface NoteInput { client_request_id: string; body: string; mentioned_user_ids: string[] }
export const noteKeys = {
  thread: (workspaceId: string, conversationId: string) => ["conversation-notes", workspaceId, conversationId] as const,
};

export function useTeamNotes(conversationId: string, enabled: boolean) {
  const { id } = useWorkspace();
  return useInfiniteQuery({
    queryKey: noteKeys.thread(id, conversationId),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => request<NotePage>(`/conversations/${encodeURIComponent(conversationId)}/notes`, {
      query: inWorkspace(id, { before: pageParam, limit: 30 }), signal,
    }),
    getNextPageParam: (page) => page.next_cursor || undefined,
    enabled,
    ...visibleStatusPolling,
  });
}

export function useAddTeamNote(conversationId: string) {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: NoteInput) => request<TeamNote>(`/conversations/${encodeURIComponent(conversationId)}/notes`, {
      method: "POST", query: inWorkspace(id), body: input,
    }),
    onSuccess: () => { void client.invalidateQueries({ queryKey: noteKeys.thread(id, conversationId) }); },
  });
}
