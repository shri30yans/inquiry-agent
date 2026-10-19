package runtime

import (
	"context"
	"encoding/json"
	"errors"
)

const RuntimeActor = "assistant-runtime"

func DefaultToolNames() []string {
	return []string{"knowledge_search", "contact_lookup", "update_contact_field", "request_contact_fields", "create_or_update_lead", "handoff_to_human"}
}

type RuntimeAuthorizer interface {
	AuthorizeRuntimeTool(context.Context, ToolInvocation) error
}

// ContactTools and LeadTools keep CRM behavior behind runtime-owned ports.
type ContactTools interface {
	Lookup(context.Context, string, string) (json.RawMessage, error)
	UpdateField(context.Context, string, string, string, string) error
}
type ContactToolsFuncs struct {
	LookupFunc      func(context.Context, string, string) (json.RawMessage, error)
	UpdateFieldFunc func(context.Context, string, string, string, string) error
}

func (f ContactToolsFuncs) Lookup(ctx context.Context, org, conversation string) (json.RawMessage, error) {
	return f.LookupFunc(ctx, org, conversation)
}
func (f ContactToolsFuncs) UpdateField(ctx context.Context, org, conversation, field, value string) error {
	return f.UpdateFieldFunc(ctx, org, conversation, field, value)
}

type LeadInput struct{ Title, ContactName, ContactEmail, Company, NextStep string }
type LeadTools interface {
	CreateOrUpdate(context.Context, string, string, LeadInput) (string, error)
}
type LeadToolsFunc func(context.Context, string, string, LeadInput) (string, error)

func (f LeadToolsFunc) CreateOrUpdate(ctx context.Context, org, conversation string, input LeadInput) (string, error) {
	return f(ctx, org, conversation, input)
}

type KnowledgeSearch interface {
	Search(context.Context, string, string) ([]KnowledgeFact, error)
}
type KnowledgeSearchFunc func(context.Context, string, string) ([]KnowledgeFact, error)

func (f KnowledgeSearchFunc) Search(ctx context.Context, org, query string) ([]KnowledgeFact, error) {
	return f(ctx, org, query)
}

type RuntimeServices struct {
	Contacts        ContactTools
	Leads           LeadTools
	Knowledge       KnowledgeSearch
	ContactRequests ContactRequest
}

type ContactRequest interface {
	Request(context.Context, string, string, []QualificationField) error
}
type ContactRequestFunc func(context.Context, string, string, []QualificationField) error

func (f ContactRequestFunc) Request(ctx context.Context, org, conversation string, fields []QualificationField) error {
	return f(ctx, org, conversation, fields)
}

func NewRuntimeTools(authorizer RuntimeAuthorizer, services RuntimeServices) ([]Tool, error) {
	if authorizer == nil || services.Contacts == nil || services.Leads == nil || services.Knowledge == nil {
		return nil, errors.New("runtime: tool dependencies are required")
	}
	return []Tool{
		&knowledgeSearchTool{authorizer: authorizer, search: services.Knowledge},
		&contactLookupTool{authorizer: authorizer, contacts: services.Contacts},
		&contactUpdateTool{authorizer: authorizer, contacts: services.Contacts},
		&requestContactFieldsTool{authorizer: authorizer, requests: services.ContactRequests},
		&leadTool{authorizer: authorizer, leads: services.Leads},
		handoffTool{authorizer: authorizer},
	}, nil
}

type requestContactFieldsTool struct {
	authorizer RuntimeAuthorizer
	requests   ContactRequest
}

func (*requestContactFieldsTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "request_contact_fields", Description: "Ask the visitor for missing qualification fields defined by this published Agent.", InputSchema: schema(`{"type":"object","required":["fields"],"properties":{"fields":{"type":"array","items":{"type":"string"},"minItems":1}},"additionalProperties":false}`)}
}
func (t *requestContactFieldsTool) Authorize(ctx context.Context, in ToolInvocation) error {
	return t.authorizer.AuthorizeRuntimeTool(ctx, in)
}
func (t *requestContactFieldsTool) Run(ctx context.Context, in ToolInvocation) (ToolResult, error) {
	var args struct {
		Fields []string `json:"fields"`
	}
	if err := decodeToolCall(in.Call, &args); err != nil {
		return ToolResult{}, err
	}
	if len(args.Fields) == 0 || t.requests == nil {
		return ToolResult{}, errors.New("runtime: contact request is unavailable")
	}
	byKey := make(map[string]QualificationField, len(in.QualificationFields))
	for _, field := range in.QualificationFields {
		byKey[field.Key] = field
	}
	fields := make([]QualificationField, 0, len(args.Fields))
	seen := make(map[string]bool, len(args.Fields))
	for _, key := range args.Fields {
		field, ok := byKey[key]
		if !ok || seen[key] {
			return ToolResult{}, errors.New("runtime: requested field is not in the published Agent")
		}
		seen[key] = true
		fields = append(fields, field)
	}
	if in.Simulated {
		return ToolResult{Content: "Contact request simulated; no visitor was asked.", Confirmed: true}, nil
	}
	if err := t.requests.Request(ctx, in.OrgID, in.ConversationID, fields); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{Content: "The visitor was asked for the requested qualification fields.", Confirmed: true}, nil
}

type knowledgeSearchTool struct {
	authorizer RuntimeAuthorizer
	search     KnowledgeSearch
}

func (t *knowledgeSearchTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "knowledge_search", Description: "Search published, approved knowledge for the current customer question.", InputSchema: schema(`{"type":"object","required":["query"],"properties":{"query":{"type":"string"}},"additionalProperties":false}`)}
}
func (t *knowledgeSearchTool) Authorize(ctx context.Context, in ToolInvocation) error {
	return t.authorizer.AuthorizeRuntimeTool(ctx, in)
}
func (t *knowledgeSearchTool) Run(ctx context.Context, in ToolInvocation) (ToolResult, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := decodeToolCall(in.Call, &args); err != nil {
		return ToolResult{}, err
	}
	facts, err := t.search.Search(ctx, in.OrgID, args.Query)
	if err != nil {
		return ToolResult{}, err
	}
	body, err := json.Marshal(facts)
	return ToolResult{Content: string(body), Confirmed: true, Knowledge: facts}, err
}

type contactLookupTool struct {
	authorizer RuntimeAuthorizer
	contacts   ContactTools
}

func (t *contactLookupTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "contact_lookup", Description: "Read the contact linked to the current conversation only.", InputSchema: schema(`{"type":"object","properties":{},"additionalProperties":false}`)}
}
func (t *contactLookupTool) Authorize(ctx context.Context, in ToolInvocation) error {
	return t.authorizer.AuthorizeRuntimeTool(ctx, in)
}
func (t *contactLookupTool) Run(ctx context.Context, in ToolInvocation) (ToolResult, error) {
	if in.Simulated {
		return ToolResult{Content: `{"simulated":true,"contact":null}`, Confirmed: true}, nil
	}
	body, err := t.contacts.Lookup(ctx, in.OrgID, in.ConversationID)
	return ToolResult{Content: string(body), Confirmed: err == nil}, err
}

type contactUpdateTool struct {
	authorizer RuntimeAuthorizer
	contacts   ContactTools
}

func (t *contactUpdateTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "update_contact_field", Description: "Update a field on the contact linked to the current conversation. Supported fields: display_name, company, notes, and custom.<field_name>.", InputSchema: schema(`{"type":"object","required":["field","value"],"properties":{"field":{"type":"string"},"value":{"type":"string"}},"additionalProperties":false}`)}
}
func (t *contactUpdateTool) Authorize(ctx context.Context, in ToolInvocation) error {
	return t.authorizer.AuthorizeRuntimeTool(ctx, in)
}
func (t *contactUpdateTool) Run(ctx context.Context, in ToolInvocation) (ToolResult, error) {
	var args struct {
		Field string `json:"field"`
		Value string `json:"value"`
	}
	if err := decodeToolCall(in.Call, &args); err != nil {
		return ToolResult{}, err
	}
	if in.Simulated {
		return ToolResult{Content: "Contact field update simulated; no customer data was written.", Confirmed: true}, nil
	}
	if err := t.contacts.UpdateField(ctx, in.OrgID, in.ConversationID, args.Field, args.Value); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{Content: "Contact field updated.", Confirmed: true}, nil
}

type leadTool struct {
	authorizer RuntimeAuthorizer
	leads      LeadTools
}

func (t *leadTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "create_or_update_lead", Description: "Create or update the sales lead linked to this conversation when a customer expresses sales intent.", InputSchema: schema(`{"type":"object","required":["title"],"properties":{"title":{"type":"string"},"contact_name":{"type":"string"},"contact_email":{"type":"string"},"company":{"type":"string"},"next_step":{"type":"string"}},"additionalProperties":false}`)}
}
func (t *leadTool) Authorize(ctx context.Context, in ToolInvocation) error {
	return t.authorizer.AuthorizeRuntimeTool(ctx, in)
}
func (t *leadTool) Run(ctx context.Context, in ToolInvocation) (ToolResult, error) {
	var args LeadInputJSON
	if err := decodeToolCall(in.Call, &args); err != nil {
		return ToolResult{}, err
	}
	if in.Simulated {
		return ToolResult{Content: "Lead create or update simulated; no pipeline data was written.", Confirmed: true}, nil
	}
	result, err := t.leads.CreateOrUpdate(ctx, in.OrgID, in.ConversationID, LeadInput{args.Title, args.ContactName, args.ContactEmail, args.Company, args.NextStep})
	return ToolResult{Content: result, Confirmed: err == nil}, err
}

type LeadInputJSON struct {
	Title        string `json:"title"`
	ContactName  string `json:"contact_name"`
	ContactEmail string `json:"contact_email"`
	Company      string `json:"company"`
	NextStep     string `json:"next_step"`
}

type handoffTool struct{ authorizer RuntimeAuthorizer }

func (t handoffTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "handoff_to_human", Description: "Route the current reply to a teammate when human judgment is needed.", InputSchema: schema(`{"type":"object","properties":{"reason":{"type":"string"}},"additionalProperties":false}`)}
}
func (t handoffTool) Authorize(ctx context.Context, in ToolInvocation) error {
	return t.authorizer.AuthorizeRuntimeTool(ctx, in)
}
func (handoffTool) Run(_ context.Context, in ToolInvocation) (ToolResult, error) {
	var args struct {
		Reason string `json:"reason"`
	}
	if err := decodeToolCall(in.Call, &args); err != nil {
		return ToolResult{}, err
	}
	return ToolResult{Content: "Handoff requested; the existing draft reservation and escalation path will route this reply.", Handoff: true}, nil
}

func schema(raw string) json.RawMessage { return json.RawMessage(raw) }
func decodeToolCall(call ToolCall, dst any) error {
	if !json.Valid(call.Arguments) {
		return errors.New("runtime: invalid tool JSON")
	}
	return json.Unmarshal(call.Arguments, dst)
}
