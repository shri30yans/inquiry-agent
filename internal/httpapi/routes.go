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
	add("GET /api/contacts", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.contacts(w, r, org) })
	add("POST /api/contacts", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) { s.createContact(w, r, org) })
	add("GET /api/contacts/{id}", identity.ActionContactsRead, func(w http.ResponseWriter, r *http.Request, org string) { s.contact(w, r, org, r.PathValue("id")) })
	add("PATCH /api/contacts/{id}", identity.ActionContactsManage, func(w http.ResponseWriter, r *http.Request, org string) {
		s.updateContact(w, r, org, r.PathValue("id"))
	})

	add("GET /api/workflows", identity.ActionAutomationRead, func(w http.ResponseWriter, r *http.Request, org string) { s.workflows(w, r, org) })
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
	add("POST /api/channels/{id}/sync", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.syncEmail(w, r, org, r.PathValue("id")) })
	add("GET /api/assistant", identity.ActionInboxRead, func(w http.ResponseWriter, r *http.Request, org string) { s.getAssistantSettings(w, r, org) })
	add("POST /api/assistant", identity.ActionAssistantManage, func(w http.ResponseWriter, r *http.Request, org string) { s.saveAssistantSettings(w, r, org) })

	add("GET /api/knowledge", identity.ActionKnowledgeRead, func(w http.ResponseWriter, r *http.Request, org string) { s.knowledge(w, r, org) })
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
	if err := s.id.Authorize(r.Context(), principal(r), org, action); err != nil {
		writeError(w, http.StatusForbidden, "permission denied")
		return false
	}
	return true
}
