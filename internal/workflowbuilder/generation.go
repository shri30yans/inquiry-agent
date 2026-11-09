package workflowbuilder

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrDisconnectedChannel = errors.New("workflowbuilder: selected channel is not connected")
	ErrTooManyMembers      = errors.New("workflowbuilder: too many active workspace members")
)

type GenerationRepository interface {
	ConnectedChannels(context.Context, string) (map[string]bool, error)
	ActiveMembers(context.Context, string, int) ([]Member, error)
}

type Generator struct {
	builder    *Builder
	repository GenerationRepository
}

func NewGenerator(builder *Builder, repository GenerationRepository) (*Generator, error) {
	if builder == nil || repository == nil {
		return nil, errors.New("workflowbuilder: builder and generation repository are required")
	}
	return &Generator{builder: builder, repository: repository}, nil
}

func (g *Generator) Generate(ctx context.Context, org, goal string, channels []string) (Result, error) {
	connected, err := g.repository.ConnectedChannels(ctx, org)
	if err != nil {
		return Result{}, fmt.Errorf("workflowbuilder: load connected channels: %w", err)
	}
	for _, channel := range channels {
		if !connected[channel] {
			return Result{}, ErrDisconnectedChannel
		}
	}
	members, err := g.repository.ActiveMembers(ctx, org, 101)
	if err != nil {
		return Result{}, fmt.Errorf("workflowbuilder: load active workspace members: %w", err)
	}
	if len(members) > 100 {
		return Result{}, ErrTooManyMembers
	}
	return g.builder.Generate(ctx, Request{Goal: goal, Channels: channels, Members: members})
}
