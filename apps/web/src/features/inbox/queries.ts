import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspace } from "@/features/session/workspace";
import { visibleStatusPolling } from "@/shared/api/polling";
import { useDebouncedValue } from "@/shared/lib/useDebouncedValue";
import {
  conversationKeys,
  escalateConversation,
  getConversation,
  getWebsiteEmailReceipt,
  listConversations,
  reconcileDelivery,
  rejectDraft,
  sendReply,
  updateConversation,
  uploadAttachment,
  type ConversationSummary,
  type ConversationUpdate,
  type EscalationRequest,
  type ReconcileRequest,
  type ReplyRequest,
} from "./api";
import { filtersToApiQuery, type InboxFilters } from "./filters";

/** The conversation list for the current filters. Keeps the previous rows visible while a new filter loads. */
export function useConversations(filters: InboxFilters) {
  const { id } = useWorkspace();
  const search = useDebouncedValue(filters.query, 250);
  const query = filtersToApiQuery({ ...filters, query: search });
  return useQuery({
    queryKey: conversationKeys.list(id, query),
    queryFn: ({ signal }) => listConversations(id, query, signal),
    placeholderData: keepPreviousData,
    ...visibleStatusPolling,
  });
}

/**
 * One conversation with its messages and pending assistant drafts. The server
 * marks a conversation read when it is fetched, so cached list rows are
 * updated to match instead of refetching every list.
 */
export function useConversation(conversationId: string) {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useQuery({
    queryKey: conversationKeys.detail(id, conversationId),
    queryFn: async ({ signal }) => {
      const detail = await getConversation(id, conversationId, signal);
      client.setQueriesData<ConversationSummary[]>({ queryKey: conversationKeys.lists(id) }, (rows) =>
        rows?.map((row) => (row.id === conversationId ? { ...row, unread_count: 0, unread: false } : row)),
      );
      return detail;
    },
    ...visibleStatusPolling,
  });
}

export function useWebsiteEmailReceipt(conversationId: string) {
  const { id } = useWorkspace();
  return useQuery({
    queryKey: [...conversationKeys.detail(id, conversationId), "website-email"],
    queryFn: ({ signal }) => getWebsiteEmailReceipt(id, conversationId, signal),
    refetchInterval: 5000,
  });
}

/** Invalidates the conversation and every list, since any change can move it between filters. */
function useInvalidateConversations() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return () => client.invalidateQueries({ queryKey: conversationKeys.all(id) });
}

export function useUpdateConversation(conversationId: string) {
  const { id } = useWorkspace();
  const invalidate = useInvalidateConversations();
  return useMutation({
    mutationFn: (update: ConversationUpdate) => updateConversation(id, conversationId, update),
    onSettled: invalidate,
  });
}

export function useSendReply(conversationId: string) {
  const { id } = useWorkspace();
  const invalidate = useInvalidateConversations();
  return useMutation({
    mutationFn: (reply: ReplyRequest) => sendReply(id, conversationId, reply),
    // A failed send may still have stored a failed outbound message, so refresh either way.
    onSettled: invalidate,
  });
}

export function useUploadAttachment(conversationId: string) {
  const { id } = useWorkspace();
  return useMutation({ mutationFn: (file: File) => uploadAttachment(id, conversationId, file) });
}

export function useEscalateConversation(conversationId: string) {
  const { id } = useWorkspace();
  const invalidate = useInvalidateConversations();
  return useMutation({
    mutationFn: (escalation: EscalationRequest) => escalateConversation(id, conversationId, escalation),
    onSuccess: invalidate,
  });
}

export function useReconcileDelivery() {
  const { id } = useWorkspace();
  const invalidate = useInvalidateConversations();
  return useMutation({
    mutationFn: ({ messageId, outcome }: { messageId: string; outcome: ReconcileRequest }) => reconcileDelivery(id, messageId, outcome),
    onSuccess: invalidate,
  });
}

export function useRejectDraft() {
  const { id } = useWorkspace();
  const invalidate = useInvalidateConversations();
  return useMutation({
    mutationFn: ({ draftId, reason }: { draftId: string; reason: string }) => rejectDraft(id, draftId, reason),
    onSuccess: invalidate,
  });
}
