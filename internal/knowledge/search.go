package knowledge

import (
	"context"
	"errors"
)

type searchRepository interface {
	Search(context.Context, string, string, int) ([]Chunk, error)
	RecordUnanswered(context.Context, string, string, string) error
}

// SearchService owns the bounded retrieval and unanswered-question use cases.
type SearchService struct{ repository searchRepository }

func NewSearchService(repository searchRepository) (*SearchService, error) {
	if repository == nil {
		return nil, errors.New("knowledge: search repository is required")
	}
	return &SearchService{repository: repository}, nil
}

func (s *SearchService) Search(ctx context.Context, org, query string) ([]Chunk, error) {
	return s.repository.Search(ctx, org, query, 3)
}

func (s *SearchService) RecordUnanswered(ctx context.Context, org, conversation, question string) error {
	return s.repository.RecordUnanswered(ctx, org, conversation, question)
}
