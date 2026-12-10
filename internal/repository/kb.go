package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

// kbDocument is the text full-text search runs on. It must match the
// expression in the GIN index (migration 0003) exactly.
const kbDocument = "to_tsvector('english', title || ' ' || body)"

type KBRepository interface {
	Create(ctx context.Context, article *model.KBArticle) error
	GetByID(ctx context.Context, id uint) (*model.KBArticle, error)
	List(ctx context.Context) ([]model.KBArticle, error)
	Update(ctx context.Context, article *model.KBArticle) error
	Delete(ctx context.Context, id uint) error
	// Search finds articles matching the words in query, best match first.
	Search(ctx context.Context, query string, limit int) ([]model.KBArticle, error)
}

type kbRepository struct {
	db *gorm.DB
}

func (r *kbRepository) Create(ctx context.Context, article *model.KBArticle) error {
	return r.db.WithContext(ctx).Create(article).Error
}

func (r *kbRepository) GetByID(ctx context.Context, id uint) (*model.KBArticle, error) {
	var article model.KBArticle
	if err := r.db.WithContext(ctx).First(&article, id).Error; err != nil {
		return nil, notFound(err)
	}
	return &article, nil
}

func (r *kbRepository) List(ctx context.Context) ([]model.KBArticle, error) {
	articles := []model.KBArticle{}
	err := r.db.WithContext(ctx).Order("title").Find(&articles).Error
	return articles, err
}

func (r *kbRepository) Update(ctx context.Context, article *model.KBArticle) error {
	return r.db.WithContext(ctx).Save(article).Error
}

func (r *kbRepository) Delete(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Delete(&model.KBArticle{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *kbRepository) Search(ctx context.Context, query string, limit int) ([]model.KBArticle, error) {
	articles := []model.KBArticle{}
	// The ? placeholders send the user's words as data, never as SQL,
	// so text like "'; DROP TABLE kb_articles;--" is just searched for.
	err := r.db.WithContext(ctx).Raw(`
		SELECT *
		FROM kb_articles
		WHERE `+kbDocument+` @@ plainto_tsquery('english', ?)
		ORDER BY ts_rank(`+kbDocument+`, plainto_tsquery('english', ?)) DESC, id
		LIMIT ?`,
		query, query, limit,
	).Scan(&articles).Error
	return articles, err
}
