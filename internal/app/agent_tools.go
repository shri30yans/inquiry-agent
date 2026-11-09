package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/leads"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

// NewAgentToolDependencies builds the runtime ports shared by API and worker.
func NewAgentToolDependencies(database *db.DB, repository *agents.PostgresRepository, websiteService *website.WebsiteService, events leads.OutboundEvents) ([]runtime.Tool, *knowledge.SearchService, error) {
	if websiteService == nil {
		return nil, nil, errors.New("app: website service is required for contact requests")
	}
	contactRepo, err := contacts.NewPostgresRepository(database.Querier(), database)
	if err != nil {
		return nil, nil, err
	}
	contactService, err := contacts.NewService(contactRepo)
	if err != nil {
		return nil, nil, err
	}
	leadRepo, err := leads.NewPostgresRepository(database.Querier(), database, events)
	if err != nil {
		return nil, nil, err
	}
	leadService, err := leads.NewService(leadRepo)
	if err != nil {
		return nil, nil, err
	}
	knowledgeRepo, err := knowledge.NewPostgresRepository(database.Querier(), database)
	if err != nil {
		return nil, nil, err
	}
	knowledgeSearch, err := knowledge.NewSearchService(knowledgeRepo)
	if err != nil {
		return nil, nil, err
	}
	tools, err := runtime.NewRuntimeTools(repository, runtime.RuntimeServices{
		Contacts: runtime.ContactToolsFuncs{LookupFunc: func(ctx context.Context, org, conversation string) (json.RawMessage, error) {
			id, err := repository.ContactForConversation(ctx, org, conversation)
			if err != nil {
				return nil, err
			}
			if id == "" {
				return json.RawMessage(`{"contact":null}`), nil
			}
			item, err := contactService.Get(ctx, org, id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(struct {
				ID           string                     `json:"id"`
				DisplayName  string                     `json:"display_name"`
				Company      string                     `json:"company"`
				Notes        string                     `json:"notes"`
				Tags         []string                   `json:"tags"`
				CustomFields map[string]json.RawMessage `json:"custom_fields"`
				Identities   []contacts.Identity        `json:"identities"`
			}{item.ID, item.DisplayName, item.Company, item.Notes, item.Tags, item.CustomFields, item.Identities})
		}, UpdateFieldFunc: func(ctx context.Context, org, conversation, field, value string) error {
			id, err := repository.ContactForConversation(ctx, org, conversation)
			if err != nil {
				return err
			}
			if id == "" {
				return errors.New("runtime: current conversation has no linked contact")
			}
			item, err := contactService.Get(ctx, org, id)
			if err != nil {
				return err
			}
			in := contacts.Input{DisplayName: item.DisplayName, Company: item.Company, Notes: item.Notes, Tags: item.Tags, CustomFields: item.CustomFields}
			switch field {
			case "display_name":
				in.DisplayName = value
			case "company":
				in.Company = value
			case "notes":
				in.Notes = value
			default:
				if !strings.HasPrefix(field, "custom.") || len(field) == 7 {
					return errors.New("runtime: unsupported contact field")
				}
				if in.CustomFields == nil {
					in.CustomFields = map[string]json.RawMessage{}
				}
				raw, _ := json.Marshal(value)
				in.CustomFields[strings.TrimPrefix(field, "custom.")] = raw
			}
			return contactService.Update(ctx, org, id, in)
		}},
		Leads: runtime.LeadToolsFunc(func(ctx context.Context, org, conversation string, in runtime.LeadInput) (string, error) {
			id, err := repository.LeadForConversation(ctx, org, conversation)
			if err != nil {
				return "", err
			}
			if id == "" {
				_, err = leadService.Create(ctx, org, "", leads.CreateInput{Title: in.Title, ContactName: in.ContactName, ContactEmail: in.ContactEmail, Company: in.Company, ConversationID: conversation, NextStep: in.NextStep})
				return "Lead created.", err
			}
			old, err := leadService.Get(ctx, org, id)
			if err != nil {
				return "", err
			}
			if old.Title == in.Title && old.ContactName == in.ContactName && old.ContactEmail == in.ContactEmail && old.Company == in.Company && old.NextStep == in.NextStep {
				return "Lead is already up to date.", nil
			}
			title, name, email, company, next := in.Title, in.ContactName, in.ContactEmail, in.Company, in.NextStep
			err = leadService.Update(ctx, org, id, "", leads.UpdateInput{Title: &title, ContactName: &name, ContactEmail: &email, Company: &company, NextStep: &next, ExpectedUpdatedAt: &old.UpdatedAt})
			return "Lead updated.", err
		}),
		Knowledge: runtime.KnowledgeSearchFunc(func(ctx context.Context, org, query string) ([]runtime.KnowledgeFact, error) {
			chunks, err := knowledgeSearch.Search(ctx, org, query)
			if err != nil {
				return nil, err
			}
			facts := make([]runtime.KnowledgeFact, 0, len(chunks))
			for _, chunk := range chunks {
				facts = append(facts, runtime.KnowledgeFact{ID: chunk.CitationID, Version: chunk.Version, Title: chunk.Title, Body: chunk.Snippet})
			}
			return facts, nil
		}),
		ContactRequests: runtime.ContactRequestFunc(func(ctx context.Context, org, conversation string, fields []runtime.QualificationField) error {
			requested := make([]website.QualificationField, 0, len(fields))
			for _, field := range fields {
				requested = append(requested, website.QualificationField{Key: field.Key, Label: field.Label, Type: field.Type, Required: field.Required})
			}
			return websiteService.RequestContactFields(ctx, org, conversation, requested)
		}),
	})
	if err != nil {
		return nil, nil, err
	}
	return tools, knowledgeSearch, nil
}

// AgentLoopConfig derives the Agent run bounds from the process configuration,
// so the limits an operator sets in the environment are the ones enforced.
func AgentLoopConfig(llm config.LLM) runtime.LoopConfig {
	return runtime.LoopConfig{MaxSteps: llm.MaxSteps, CallTimeout: llm.Timeout, TotalTimeout: llm.RunTimeout}
}
