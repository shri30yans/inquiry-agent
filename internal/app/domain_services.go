package app

import (
	"github.com/zyphrlabs/inquiry-agent/internal/health"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"github.com/zyphrlabs/inquiry-agent/internal/templates"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
)

func NewTemplates(q db.Querier) (*templates.Service, error) {
	repository, err := templates.NewPostgresRepository(q)
	if err != nil {
		return nil, err
	}
	return templates.NewService(repository)
}

func NewHealth(q db.Querier) (*health.Service, error) {
	repository, err := health.NewPostgresRepository(q)
	if err != nil {
		return nil, err
	}
	return health.NewService(repository)
}

func NewWorkflowGenerator(q db.Querier, model runtime.Model) (*workflowbuilder.Generator, error) {
	builder, err := workflowbuilder.New(model)
	if err != nil {
		return nil, err
	}
	repository, err := workflowbuilder.NewPostgresRepository(q)
	if err != nil {
		return nil, err
	}
	return workflowbuilder.NewGenerator(builder, repository)
}
