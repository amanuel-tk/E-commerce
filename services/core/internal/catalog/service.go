package catalog

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"
)

type CategoryStore interface {
	CreateCategory(ctx context.Context, c *Category) error
}

type Service struct {
	categories CategoryStore
}

func NewService(categories CategoryStore) *Service {
	return &Service{
		categories: categories,
	}
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (s *Service) CreateCategory(ctx context.Context, name string, slug string) (Category, error) {
	name = strings.TrimSpace(name)

	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return Category{}, invalid("name", "must be 1-100 characters")
	}

	slug = strings.ToLower(strings.TrimSpace(slug))

	if len(slug) > 100 || !slugRe.MatchString(slug) {
		return Category{}, invalid("slug", "must be 1-100 characters using letters, digits and single separating dashes")
	}

	c := Category{Name: name, Slug: slug}

	if err := s.categories.CreateCategory(ctx, &c); err != nil {
		return Category{}, err
	}

	return c, nil
}
