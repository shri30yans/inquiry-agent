import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { inWorkspace, request } from "@/shared/api/client";
import { useWorkspace } from "@/features/session/workspace";

/** Mirrors internal/httpapi/leads.go leadStages and the leads.stage check constraint. */
export type LeadStage = "new" | "qualified" | "proposal" | "negotiation" | "won" | "lost";

/** A business opportunity (businessLead in leads.go). Values are in minor units of `currency`. */
export interface Lead {
  id: string;
  title: string;
  contact_name: string;
  contact_email: string;
  company: string;
  value_minor: number | null;
  currency: string;
  stage: LeadStage;
  owner_user_id: string | null;
  owner_name: string;
  conversation_id: string | null;
  conversation_subject: string;
  next_step: string;
  follow_up_at: string | null;
  loss_reason: string;
  created_at: string;
  updated_at: string;
}

/** POST /leads body (createLeadInput). Empty strings mean "not set". */
export interface NewLead {
  title: string;
  contact_name: string;
  contact_email: string;
  company: string;
  value_minor: number | null;
  currency: string;
  owner_user_id: string;
  conversation_id: string;
  stage: LeadStage;
  next_step: string;
  follow_up_at: string | null;
  loss_reason: string;
}

/**
 * PATCH /leads/:id body (updateLeadInput). Omitted fields are unchanged; an
 * empty owner_user_id unassigns. The conversation link cannot be changed.
 */
export interface LeadUpdate {
  title?: string;
  contact_name?: string;
  contact_email?: string;
  company?: string;
  value_minor?: number;
  currency?: string;
  stage?: LeadStage;
  owner_user_id?: string;
  next_step?: string;
  follow_up_at?: string;
  loss_reason?: string;
  clear_value?: boolean;
  clear_follow_up?: boolean;
  /** Rejects the update with 409 when the lead changed since it was loaded. */
  expected_updated_at?: string;
}

/** Server-side filters accepted by GET /leads. Empty strings mean "any". */
export interface LeadFilters {
  stage: LeadStage | "";
  /** A member id, "unassigned", or "" for anyone. */
  owner: string;
  currency: string;
  query: string;
}

export interface LeadList {
  items: Lead[];
  has_more: boolean;
}

/** The fields of conversationSummary (contracts.go) used to link a new lead. */
export interface ConversationOption {
  id: string;
  channel: string;
  subject: string;
  status: string;
  last_message_at: string | null;
  preview: string;
  contact_name: string;
  contact_address: string;
}

export const leadKeys = {
  all: (workspaceId: string) => ["leads", workspaceId] as const,
  list: (workspaceId: string, filters: LeadFilters) => ["leads", workspaceId, "list", filters] as const,
  conversations: (workspaceId: string, search: string) => ["leads", workspaceId, "conversation-options", search] as const,
};

const LEAD_PAGE_SIZE = 100;

export function listLeads(workspaceId: string, filters: LeadFilters, offset = 0): Promise<LeadList> {
  const { stage, owner, currency, query } = filters;
  return request<LeadList>("/leads", { query: inWorkspace(workspaceId, { stage, owner, currency, q: query, limit: LEAD_PAGE_SIZE, offset }) });
}

export function createLead(workspaceId: string, lead: NewLead): Promise<Lead> {
  return request<Lead>("/leads", { method: "POST", query: inWorkspace(workspaceId), body: lead });
}

export function updateLead(workspaceId: string, id: string, update: LeadUpdate): Promise<Lead> {
  return request<Lead>(`/leads/${encodeURIComponent(id)}`, { method: "PATCH", query: inWorkspace(workspaceId), body: update });
}

export function listConversationOptions(workspaceId: string, search: string): Promise<ConversationOption[]> {
  return request<ConversationOption[]>("/conversations", { query: inWorkspace(workspaceId, { status: "all", q: search }) });
}

export function useLeads(filters: LeadFilters) {
  const { id } = useWorkspace();
  const result = useInfiniteQuery({
    queryKey: leadKeys.list(id, filters),
    initialPageParam: 0,
    queryFn: ({ pageParam }) => listLeads(id, filters, pageParam),
    getNextPageParam: (lastPage, pages) => lastPage.has_more ? pages.length * LEAD_PAGE_SIZE : undefined,
    placeholderData: keepPreviousData,
  });
  return {
    ...result,
    data: result.data?.pages.flatMap((page) => page.items),
  };
}

/** Recent conversations a new lead can be linked to, searched on the server. */
export function useConversationOptions(search: string) {
  const { id } = useWorkspace();
  return useQuery({
    queryKey: leadKeys.conversations(id, search),
    queryFn: () => listConversationOptions(id, search),
    placeholderData: keepPreviousData,
  });
}

export function useCreateLead() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (lead: NewLead) => createLead(id, lead),
    onSettled: () => client.invalidateQueries({ queryKey: leadKeys.all(id) }),
  });
}

interface UpdateLeadVariables {
  lead: Lead;
  update: LeadUpdate;
}

/**
 * Saves a lead change. Stage and owner changes are applied to cached lists
 * immediately so a card moves as soon as it is dropped, and are rolled back
 * if the server rejects them.
 */
export function useUpdateLead() {
  const { id } = useWorkspace();
  const client = useQueryClient();
  const listsKey = leadKeys.all(id);
  return useMutation({
    mutationFn: ({ lead, update }: UpdateLeadVariables) => updateLead(id, lead.id, update),
    onMutate: async ({ lead, update }) => {
      await client.cancelQueries({ queryKey: listsKey });
      const previous = client.getQueriesData<InfiniteData<LeadList>>({ queryKey: listsKey });
      client.setQueriesData<InfiniteData<LeadList>>({ queryKey: listsKey }, (data) => data ? {
        ...data,
        pages: data.pages.map((page) => ({ ...page, items: page.items.map((row) => row.id === lead.id ? applyQuickChange(row, update) : row) })),
      } : data);
      return { previous };
    },
    onError: (_error, _variables, context) => {
      for (const [key, rows] of context?.previous ?? []) client.setQueryData(key, rows);
    },
    onSettled: () => client.invalidateQueries({ queryKey: listsKey }),
  });
}

function applyQuickChange(lead: Lead, update: LeadUpdate): Lead {
  const next = { ...lead };
  if (update.stage) next.stage = update.stage;
  if (update.owner_user_id !== undefined) next.owner_user_id = update.owner_user_id || null;
  return next;
}
