package httpapi

import (
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
)

type conversationSummary = conversations.Summary

type knowledgeListResponse struct {
	Items     []knowledge.Item `json:"items"`
	CanManage bool             `json:"can_manage"`
}

type attachmentCreatedResponse struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type conversationAssignmentResponse struct {
	Status         string  `json:"status"`
	AssigneeUserID *string `json:"assignee_user_id"`
}

type deliveryResponse struct {
	State   string  `json:"state"`
	Warning *string `json:"warning,omitempty"`
}

type sessionUser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

type healthResponse struct {
	OK bool `json:"ok"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type idResponse struct {
	ID string `json:"id"`
}

type operationResponse struct {
	OK bool `json:"ok"`
}

type idStatusResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type statusResponse struct {
	Status string `json:"status"`
}

type channelVerificationResponse struct {
	Status string `json:"status"`
	Part   string `json:"part"`
}

type channelCreatedResponse struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Provider string `json:"provider,omitempty"`
}

// sessionResponse separates the authenticated person from the current account.
// Workspaces is retained for older clients; new clients use Account exclusively.
type sessionResponse struct {
	Account    *workspaceSummary  `json:"account,omitempty"`
	User       sessionUser        `json:"user"`
	Workspaces []workspaceSummary `json:"workspaces"`
}

type workspaceSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type conversationMessage = conversations.Message
type conversationAttachment = conversations.MessageAttachment
type assistantDraft = conversations.Draft
type conversationContact = conversations.ContactSummary
type conversationDetail = conversations.Detail
type conversationActivity = conversations.Activity
