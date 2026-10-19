package httpapi

import (
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

type apiHandler func(http.ResponseWriter, *http.Request, string)

// apiRoutes uses method and path patterns so each API operation is visible in
// one routing table. Authentication is applied once in Handler; this wrapper
// resolves tenant scope and enforces the route's permission before dispatch.
func (s *Server) apiRoutes() http.Handler {
	m := http.NewServeMux()
	add := func(pattern string, action identity.Action, h apiHandler) {
		m.Handle(pattern, s.tenantAPI(action, h))
	}
	m.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		s.writePrincipalSession(w, r, http.StatusOK, p, sessionUser{ID: p.UserID, Name: p.DisplayName})
	})

	add("GET /api/saved-views", identity.ActionSavedViewsManage, func(w http.ResponseWriter, r *http.Request, org string) { s.savedViews(w, r, org) })
	add("POST /api/saved-views", identity.ActionSavedViewsManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createSavedView(w, r, org) })
	add("DELETE /api/saved-views/{id}", identity.ActionSavedViewsManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.deleteSavedView(w, r, org, r.PathValue("id"))
	})
	add("GET /api/analytics", identity.ActionAnalyticsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.analytics(w, r, org) })
	add("GET /api/presence", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.teamPresence(w, r, org) })
	add("POST /api/presence/heartbeat", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.heartbeat(w, r, org) })
	add("PUT /api/presence/status", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.setPresenceStatus(w, r, org) })
	add("GET /api/contacts", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.contacts(w, r, org) })
	add("POST /api/contacts", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createContact(w, r, org) })
	add("GET /api/contacts/{id}", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.contact(w, r, org, r.PathValue("id")) })
	add("PATCH /api/contacts/{id}", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateContact(w, r, org, r.PathValue("id"))
	})
	add("GET /api/contact-field-definitions", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.contactFields(w, r, org) })
	add("POST /api/contact-field-definitions", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createContactField(w, r, org) })
	add("POST /api/contacts/import", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) { s.importContacts(w, r, org) })
	add("GET /api/contacts/export", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.exportContacts(w, r, org) })
	add("PUT /api/outbound/webhook", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) { s.configureOutboundWebhook(w, r, org) })
	add("GET /api/outbound/deliveries", identity.ActionAnalyticsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.outboundDeliveries(w, r, org) })
	add("POST /api/outbound/deliveries/{id}/replay", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.replayOutboundDelivery(w, r, org, r.PathValue("id"))
	})
	add("GET /api/contacts/{id}/timeline", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) {
		s.contactTimeline(w, r, org, r.PathValue("id"))
	})
	add("POST /api/contacts/{id}/lifecycle", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.setContactLifecycle(w, r, org, r.PathValue("id"))
	})
	add("POST /api/contacts/{id}/merge", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.mergeContacts(w, r, org, r.PathValue("id"))
	})

	add("GET /api/workflows", identity.ActionAutomationRead, func(w http.ResponseWriter, r *http.Request, org string) { s.workflows(w, r, org) })
	add("GET /api/workflows/{id}", identity.ActionAutomationRead, func(w http.ResponseWriter, r *http.Request, org string) { s.workflow(w, r, org, r.PathValue("id")) })
	add("POST /api/workflows", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createWorkflow(w, r, org) })
	add("POST /api/workflows/generate", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) { s.generateWorkflow(w, r, org) })
	add("POST /api/workflows/{id}/simulate", identity.ActionAutomationRead, func(w http.ResponseWriter, r *http.Request, org string) {
		s.simulateWorkflow(w, r, org, r.PathValue("id"))
	})
	add("POST /api/workflows/{id}/runs/{runID}/retry", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.retryWorkflowRun(w, r, org, r.PathValue("id"), r.PathValue("runID"))
	})
	add("POST /api/workflows/{id}/publish", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.publishWorkflow(w, r, org, r.PathValue("id"))
	})
	add("GET /api/workflows/{id}/runs", identity.ActionAutomationRead, func(w http.ResponseWriter, r *http.Request, org string) { s.workflowRuns(w, r, org, r.PathValue("id")) })
	add("POST /api/workflows/{id}/pause", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.setWorkflowStatus(w, r, org, r.PathValue("id"), "paused")
	})
	add("POST /api/workflows/{id}/resume", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.setWorkflowStatus(w, r, org, r.PathValue("id"), "active")
	})
	add("PUT /api/workflows/{id}", identity.ActionAutomationManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateWorkflow(w, r, org, r.PathValue("id"))
	})

	add("GET /api/notifications", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.notifications(w, r, org) })
	add("POST /api/notifications/{id}/read", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) {
		s.markNotificationRead(w, r, org, r.PathValue("id"))
	})
	add("GET /api/channels", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.channels(w, r, org) })
	add("POST /api/channels", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) { s.addChannel(w, r, org) })
	add("PATCH /api/channels/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateChannel(w, r, org, r.PathValue("id"))
	})
	add("POST /api/channels/{id}/verify", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.verifyChannel(w, r, org, r.PathValue("id"))
	})
	add("GET /api/channels/{id}/website-diagnostics", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.websiteDiagnostics(w, r, org, r.PathValue("id"))
	})
	add("POST /api/channels/{id}/website-identity-secret", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.rotateWebsiteIdentitySecret(w, r, org, r.PathValue("id"))
	})
	add("DELETE /api/conversations/{id}/website-visitor", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) { s.revokeWebsiteVisitor(w, r, org) })
	add("POST /api/channels/{id}/sync", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.syncEmail(w, r, org, r.PathValue("id")) })
	add("GET /api/agents", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.agents(w, r, org) })
	add("POST /api/agents", identity.ActionAgentManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createAgent(w, r, org) })
	add("GET /api/agents/{id}", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.agent(w, r, org, r.PathValue("id")) })
	add("PUT /api/agents/{id}", identity.ActionAgentManage, func(w http.ResponseWriter, r *http.Request, org string) { s.updateAgent(w, r, org, r.PathValue("id")) })
	add("GET /api/agents/{id}/versions", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) {
		s.agentVersions(w, r, org, r.PathValue("id"))
	})
	add("POST /api/agents/{id}/publish", identity.ActionAgentManage, func(w http.ResponseWriter, r *http.Request, org string) { s.publishAgent(w, r, org, r.PathValue("id")) })
	add("POST /api/agents/{id}/test", identity.ActionAgentManage, func(w http.ResponseWriter, r *http.Request, org string) { s.testAgent(w, r, org, r.PathValue("id")) })
	add("POST /api/agents/{id}/rollback", identity.ActionAgentManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.rollbackAgent(w, r, org, r.PathValue("id"))
	})
	add("GET /api/handling-policies", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.handlingPolicies(w, r, org) })
	add("POST /api/handling-policies", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createHandlingPolicy(w, r, org) })
	add("PUT /api/handling-policies/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateHandlingPolicy(w, r, org, r.PathValue("id"))
	})
	add("PUT /api/channels/{id}/handling-policy", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.assignChannelHandlingPolicy(w, r, org, r.PathValue("id"))
	})

	add("GET /api/knowledge", identity.ActionKnowledgeRead, func(w http.ResponseWriter, r *http.Request, org string) { s.knowledge(w, r, org) })
	add("GET /api/knowledge/search", identity.ActionKnowledgeRead, func(w http.ResponseWriter, r *http.Request, org string) { s.searchKnowledge(w, r, org) })
	add("GET /api/knowledge/unanswered", identity.ActionKnowledgeRead, func(w http.ResponseWriter, r *http.Request, org string) { s.unansweredKnowledge(w, r, org) })
	add("POST /api/knowledge/unanswered/{id}/dismiss", identity.ActionKnowledgeManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.dismissUnanswered(w, r, org, r.PathValue("id"))
	})
	add("POST /api/knowledge/unanswered/{id}/resolve", identity.ActionKnowledgeManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.resolveUnanswered(w, r, org, r.PathValue("id"))
	})
	add("POST /api/knowledge", identity.ActionKnowledgeManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createKnowledge(w, r, org) })
	add("POST /api/knowledge/{id}/publish", identity.ActionKnowledgeManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.publishKnowledge(w, r, org, r.PathValue("id"))
	})
	add("POST /api/knowledge/{id}/archive", identity.ActionKnowledgeManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.archiveKnowledge(w, r, org, r.PathValue("id"))
	})
	add("PATCH /api/knowledge/{id}", identity.ActionKnowledgeManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateKnowledge(w, r, org, r.PathValue("id"))
	})
	add("POST /api/drafts/{id}/reject", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) {
		s.rejectAssistantDraft(w, r, org, r.PathValue("id"))
	})
	add("GET /api/templates", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.templates(w, r, org) })
	add("POST /api/templates", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createTemplate(w, r, org) })
	add("PUT /api/templates/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateTemplate(w, r, org, r.PathValue("id"))
	})
	add("DELETE /api/templates/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.deleteTemplate(w, r, org, r.PathValue("id"))
	})
	add("GET /api/email-reply-templates", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.emailReplyTemplates(w, r, org) })
	add("POST /api/email-reply-templates", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createEmailReplyTemplate(w, r, org) })
	add("PUT /api/email-reply-templates/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateEmailReplyTemplate(w, r, org, r.PathValue("id"))
	})
	add("DELETE /api/email-reply-templates/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.deleteEmailReplyTemplate(w, r, org, r.PathValue("id"))
	})
	add("GET /api/members", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.members(w, r, org) })
	add("GET /api/escalation-rules", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.escalationRules(w, r, org) })
	add("POST /api/escalation-rules", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createEscalationRule(w, r, org) })
	add("DELETE /api/escalation-rules/{id}", identity.ActionChannelManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.deleteEscalationRule(w, r, org, r.PathValue("id"))
	})

	add("POST /api/messages/{id}/reconcile", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) {
		s.reconcileDelivery(w, r, org, r.PathValue("id"))
	})
	add("GET /api/attachments/{id}", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) {
		s.downloadAttachment(w, r, org, r.PathValue("id"))
	})
	add("GET /api/leads", identity.ActionPipelineRead, func(w http.ResponseWriter, r *http.Request, org string) { s.leads(w, r, org) })
	add("POST /api/leads", identity.ActionPipelineWrite, func(w http.ResponseWriter, r *http.Request, org string) { s.createLead(w, r, org) })
	add("PATCH /api/leads/{id}", identity.ActionPipelineWrite, func(w http.ResponseWriter, r *http.Request, org string) { s.updateLead(w, r, org, r.PathValue("id")) })
	add("GET /api/conversations", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.conversations(w, r, org) })
	add("GET /api/escalations", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.escalationQueue(w, r, org) })
	add("GET /api/conversations/{id}/notes", identity.ActionInboxRead, s.conversationNotes)
	add("GET /api/conversations/{id}/website-email", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) {
		s.websiteEmailReceipt(w, r, org, r.PathValue("id"))
	})
	add("POST /api/conversations/{id}/notes", identity.ActionInboxReply, s.addConversationNote)
	add("GET /api/conversations/{id}", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.conversation(w, r, org, r.PathValue("id")) })
	add("PATCH /api/conversations/{id}", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateConversation(w, r, org, r.PathValue("id"))
	})
	add("POST /api/conversations/{id}/reply", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) { s.reply(w, r, org, r.PathValue("id")) })
	add("POST /api/conversations/{id}/attachments", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) {
		s.uploadAttachment(w, r, org, r.PathValue("id"))
	})
	add("POST /api/conversations/{id}/escalate", identity.ActionInboxReply, func(w http.ResponseWriter, r *http.Request, org string) {
		s.escalateConversation(w, r, org, r.PathValue("id"))
	})
	return m
}

func (s *Server) tenantAPI(action identity.Action, h apiHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		org := requestOrg(p, r)
		if !p.IsMemberOf(org) {
			writeError(w, http.StatusForbidden, "organization access denied")
			return
		}
		// A missing route permission is a server configuration error. Treating it
		// as permissionless would silently bypass the authorization layer.
		if action == "" {
			writeError(w, http.StatusInternalServerError, "route permission is not configured")
			return
		}
		if !s.requireAction(w, r, org, action) {
			return
		}
		h(w, r, org)
	})
}

func (s *Server) requireAction(w http.ResponseWriter, r *http.Request, org string, action identity.Action) bool {
	if err := s.accounts.Authorize(r.Context(), principal(r), org, action); err != nil {
		writeError(w, http.StatusForbidden, "permission denied")
		return false
	}
	return true
}
