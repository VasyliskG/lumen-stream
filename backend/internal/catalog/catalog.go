// Package catalog serves public video metadata.
package catalog

import (
	"context"
	"fmt"

	"github.com/VasyliskG/lumen-stream/backend/internal/catalog/catalogdb"
)

// Category groups videos by topic.
type Category struct {
	ID   int16
	Slug string
	Name string
}

// Service reads the catalog.
type Service struct {
	q *catalogdb.Queries
}

// NewService returns a catalog that reads from db.
func NewService(db catalogdb.DBTX) *Service {
	return &Service{q: catalogdb.New(db)}
}

// Categories returns all categories in display order.
func (s *Service) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.q.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	categories := make([]Category, 0, len(rows))
	for _, r := range rows {
		categories = append(categories, Category(r))
	}
	return categories, nil
}
