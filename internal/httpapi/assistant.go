package httpapi

import (
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const (
	defaultAssistantHandoffMessage = "I’m checking with our team and will get back to you."
	maxAssistantInstructions       = 4000
	maxAssistantHandoffMessage     = 500
)

func validAssistantReplyMode(mode string) bool {
	return mode == "off" || mode == "draft_only" || mode == "safe_auto"
}

func (s *Server) getAssistantSettings(w http.ResponseWriter, r *http.Request, org string) {
	role, ok := principal(r).RoleIn(org)
	settings := assistantSettingsResponse{
		EmailReplyMode: "off", WhatsAppReplyMode: "off", WebsiteReplyMode: "off",
		WebsiteHandoffMessage:  defaultAssistantHandoffMessage,
		EmailHandoffMessage:    defaultAssistantHandoffMessage,
		WhatsAppHandoffMessage: defaultAssistantHandoffMessage,
		Configured:             s.cfg.LLM.APIKey != "",
	}
	rows, err := s.q.Query(r.Context(), `SELECT channel,instructions,reply_mode,handoff_message FROM assistant_channel_policies WHERE org_id=$1::uuid`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for rows.Next() {
		var channel, instructions, replyMode, handoffMessage string
		if err := rows.Scan(&channel, &instructions, &replyMode, &handoffMessage); err != nil {
			rows.Close()
			s.serverError(w, r, err)
			return
		}
		switch channel {
		case "email":
			settings.EmailInstructions, settings.EmailReplyMode, settings.EmailHandoffMessage = instructions, replyMode, handoffMessage
		case "whatsapp":
			settings.WhatsAppInstructions, settings.WhatsAppReplyMode, settings.WhatsAppHandoffMessage = instructions, replyMode, handoffMessage
		case "website":
			settings.WebsiteInstructions, settings.WebsiteReplyMode, settings.WebsiteHandoffMessage = instructions, replyMode, handoffMessage
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.serverError(w, r, err)
		return
	}
	rows.Close()
	canManage := ok && role.IsAdmin()
	settings.CanManage = &canManage
	writeJSON(w, 200, settings)
}

func (s *Server) saveAssistantSettings(w http.ResponseWriter, r *http.Request, org string) {
	p := principal(r)
	if err := s.id.Authorize(r.Context(), p, org, identity.ActionAssistantManage); err != nil {
		writeError(w, 403, "assistant settings require an administrator")
		return
	}
	var in struct {
		WebsiteInstructions    *string `json:"website_instructions"`
		WebsiteReplyMode       *string `json:"website_reply_mode"`
		WebsiteHandoffMessage  *string `json:"website_handoff_message"`
		EmailInstructions      string  `json:"email_instructions"`
		WhatsAppInstructions   string  `json:"whatsapp_instructions"`
		EmailReplyMode         string  `json:"email_reply_mode"`
		WhatsAppReplyMode      string  `json:"whatsapp_reply_mode"`
		EmailHandoffMessage    string  `json:"email_handoff_message"`
		WhatsAppHandoffMessage string  `json:"whatsapp_handoff_message"`
	}
	if !decodeRequest(w, r, &in, "invalid assistant settings") {
		return
	}
	// Older clients omit website fields. Preserve the stored website policy
	// rather than silently disabling it when an email-only form is saved.
	websiteInstructions, websiteMode, websiteHandoff := "", "off", defaultAssistantHandoffMessage
	if err := s.q.QueryRow(r.Context(), `SELECT COALESCE((SELECT instructions FROM assistant_channel_policies WHERE org_id=$1::uuid AND channel='website'),''),
	 COALESCE((SELECT reply_mode FROM assistant_channel_policies WHERE org_id=$1::uuid AND channel='website'),'off'),
	 COALESCE((SELECT handoff_message FROM assistant_channel_policies WHERE org_id=$1::uuid AND channel='website'),$2)`, org, defaultAssistantHandoffMessage).Scan(&websiteInstructions, &websiteMode, &websiteHandoff); err != nil {
		s.serverError(w, r, err)
		return
	}
	if in.WebsiteInstructions != nil {
		websiteInstructions = strings.TrimSpace(*in.WebsiteInstructions)
	}
	if in.WebsiteReplyMode != nil {
		websiteMode = *in.WebsiteReplyMode
	}
	if in.WebsiteHandoffMessage != nil {
		websiteHandoff = strings.TrimSpace(*in.WebsiteHandoffMessage)
	}
	if !validAssistantReplyMode(in.EmailReplyMode) || !validAssistantReplyMode(in.WhatsAppReplyMode) || !validAssistantReplyMode(websiteMode) {
		writeError(w, http.StatusBadRequest, "reply mode must be off, draft_only, or safe_auto")
		return
	}
	in.EmailInstructions = strings.TrimSpace(in.EmailInstructions)
	in.WhatsAppInstructions = strings.TrimSpace(in.WhatsAppInstructions)
	in.EmailHandoffMessage = strings.TrimSpace(in.EmailHandoffMessage)
	in.WhatsAppHandoffMessage = strings.TrimSpace(in.WhatsAppHandoffMessage)
	if len(in.EmailInstructions) > maxAssistantInstructions || len(in.WhatsAppInstructions) > maxAssistantInstructions || len(websiteInstructions) > maxAssistantInstructions {
		writeError(w, http.StatusBadRequest, "channel guidance must be at most 4000 characters each")
		return
	}
	if in.EmailHandoffMessage == "" || len(in.EmailHandoffMessage) > maxAssistantHandoffMessage || in.WhatsAppHandoffMessage == "" || len(in.WhatsAppHandoffMessage) > maxAssistantHandoffMessage || websiteHandoff == "" || len(websiteHandoff) > maxAssistantHandoffMessage {
		writeError(w, http.StatusBadRequest, "handoff messages must be between 1 and 500 characters each")
		return
	}
	if (in.EmailReplyMode != "off" || in.WhatsAppReplyMode != "off" || websiteMode != "off") && s.cfg.LLM.APIKey == "" {
		writeError(w, http.StatusServiceUnavailable, "configure OPENAI_API_KEY before enabling assistant replies")
		return
	}
	_, err := s.q.Exec(r.Context(), `INSERT INTO assistant_channel_policies(org_id,channel,instructions,reply_mode,handoff_message,updated_by)
		VALUES($1::uuid,'email',$2,$3,$4,$7::uuid),($1::uuid,'whatsapp',$5,$6,$8,$7::uuid),($1::uuid,'website',$9,$10,$11,$7::uuid)
		ON CONFLICT(org_id,channel) DO UPDATE SET
          instructions=CASE WHEN excluded.channel <> 'website' OR $12 THEN excluded.instructions ELSE assistant_channel_policies.instructions END,
          reply_mode=CASE WHEN excluded.channel <> 'website' OR $13 THEN excluded.reply_mode ELSE assistant_channel_policies.reply_mode END,
          handoff_message=CASE WHEN excluded.channel <> 'website' OR $14 THEN excluded.handoff_message ELSE assistant_channel_policies.handoff_message END,
          updated_by=excluded.updated_by`,
		org, in.EmailInstructions, in.EmailReplyMode, in.EmailHandoffMessage,
		in.WhatsAppInstructions, in.WhatsAppReplyMode, p.UserID, in.WhatsAppHandoffMessage, websiteInstructions, websiteMode, websiteHandoff,
		in.WebsiteInstructions != nil, in.WebsiteReplyMode != nil, in.WebsiteHandoffMessage != nil)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.getAssistantSettings(w, r, org)
}

func (s *Server) rejectAssistantDraft(w http.ResponseWriter, r *http.Request, org, draftID string) {
	if ids.Validate(draftID) != nil {
		writeError(w, http.StatusBadRequest, "invalid draft id")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeRequest(w, r, &in, "invalid draft rejection") {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len(in.Reason) > 1000 {
		writeError(w, http.StatusBadRequest, "provide a rejection reason of 1 to 1000 characters")
		return
	}
	changed, err := s.replies.RejectDraft(r.Context(), org, draftID, principal(r).UserID, in.Reason)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !changed {
		writeError(w, http.StatusConflict, "draft is no longer awaiting review")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
