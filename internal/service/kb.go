package service

import (
	"context"
	"strings"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

const kbSearchLimit = 20

// KBService manages knowledge-base articles. Staff read, admins write
// (checked by the routes).
type KBService struct {
	store *repository.Store
}

func NewKBService(store *repository.Store) *KBService {
	return &KBService{store: store}
}

type KBInput struct {
	Title string
	Body  string
}

// List returns every article, or only matching ones when search is set.
func (s *KBService) List(ctx context.Context, search string) ([]model.KBArticle, error) {
	if search = strings.TrimSpace(search); search != "" {
		return s.store.KB.Search(ctx, search, kbSearchLimit)
	}
	return s.store.KB.List(ctx)
}

func (s *KBService) Get(ctx context.Context, id uint) (*model.KBArticle, error) {
	return s.store.KB.GetByID(ctx, id)
}

func (s *KBService) Create(ctx context.Context, in KBInput) (*model.KBArticle, error) {
	article := &model.KBArticle{}
	if err := applyKBInput(article, in); err != nil {
		return nil, err
	}
	if err := s.store.KB.Create(ctx, article); err != nil {
		return nil, err
	}
	return article, nil
}

func (s *KBService) Update(ctx context.Context, id uint, in KBInput) (*model.KBArticle, error) {
	article, err := s.store.KB.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := applyKBInput(article, in); err != nil {
		return nil, err
	}
	if err := s.store.KB.Update(ctx, article); err != nil {
		return nil, err
	}
	return article, nil
}

func (s *KBService) Delete(ctx context.Context, id uint) error {
	return s.store.KB.Delete(ctx, id)
}

func applyKBInput(article *model.KBArticle, in KBInput) error {
	article.Title, article.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if article.Title == "" {
		return &ValidationError{Field: "title", Message: "is required"}
	}
	if article.Body == "" {
		return &ValidationError{Field: "body", Message: "is required"}
	}
	return nil
}
