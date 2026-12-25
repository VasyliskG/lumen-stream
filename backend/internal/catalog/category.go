package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit"
	"github.com/VasyliskG/lumen-stream/backend/internal/catalog/catalogdb"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
)

const maxCategoryName = 60

// Errors that callers are expected to handle.
var (
	ErrCategoryNotFound = errors.New("category not found")
	ErrSlugTaken        = errors.New("a category with this slug already exists")
)

var slugPattern = regexp.MustCompile(`^[a-z0-9-]{2,40}$`)

// categoryState is what the audit log keeps about a category.
type categoryState struct {
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	NameEn *string `json:"nameEn"`
}

// checkNames trims the names in both languages and checks them.
func checkNames(check *validation.Checker, name, nameEn string) (string, string) {
	name, nameEn = strings.TrimSpace(name), strings.TrimSpace(nameEn)
	check.Line("name", name, 1, maxCategoryName)
	check.Line("nameEn", nameEn, 1, maxCategoryName)
	return name, nameEn
}

// CreateCategory adds a category.
func (s *Service) CreateCategory(ctx context.Context, actorID uuid.UUID, slug, name, nameEn string) (Category, error) {
	var check validation.Checker
	if !slugPattern.MatchString(slug) {
		check.Fail("slug", "must have 2 to 40 lowercase Latin letters, digits or hyphens")
	}
	name, nameEn = checkNames(&check, name, nameEn)
	if err := check.Err(); err != nil {
		return Category{}, err
	}
	var created Category
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).CreateCategory(ctx, catalogdb.CreateCategoryParams{Slug: slug, Name: name, NameEn: &nameEn})
		if database.UniqueViolation(err) != "" {
			return ErrSlugTaken
		}
		if err != nil {
			return fmt.Errorf("create category: %w", err)
		}
		created = Category(row)
		return audit.Add(ctx, tx, categoryChange(actorID, "create", created.ID, nil, &categoryState{slug, name, &nameEn}))
	})
	if err != nil {
		return Category{}, err
	}
	return created, nil
}

// RenameCategory changes the names. The slug stays, because links may contain it.
func (s *Service) RenameCategory(ctx context.Context, actorID uuid.UUID, id int16, name, nameEn string) (Category, error) {
	var check validation.Checker
	name, nameEn = checkNames(&check, name, nameEn)
	if err := check.Err(); err != nil {
		return Category{}, err
	}
	var renamed Category
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		before, err := q.LockCategory(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCategoryNotFound
		}
		if err != nil {
			return fmt.Errorf("lock category: %w", err)
		}
		renamed = Category{ID: id, Slug: before.Slug, Name: name, NameEn: &nameEn}
		if before.Name == name && before.NameEn != nil && *before.NameEn == nameEn {
			return nil
		}
		if err := q.RenameCategory(ctx, catalogdb.RenameCategoryParams{ID: id, Name: name, NameEn: &nameEn}); err != nil {
			return fmt.Errorf("rename category: %w", err)
		}
		return audit.Add(ctx, tx, categoryChange(
			actorID, "update", id,
			&categoryState{before.Slug, before.Name, before.NameEn}, &categoryState{before.Slug, name, &nameEn}))
	})
	if err != nil {
		return Category{}, err
	}
	return renamed, nil
}

func categoryChange(actorID uuid.UUID, verb string, id int16, before, after *categoryState) audit.Change {
	return audit.Change{
		ActorID: actorID, Action: "category." + verb, TargetType: "category", TargetID: strconv.Itoa(int(id)),
		Before: before, After: after,
	}
}
