package service

import (
	"context"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/repository"
)

type UserService struct {
	store *repository.Store
}

func NewUserService(store *repository.Store) *UserService {
	return &UserService{store: store}
}

func (s *UserService) Get(ctx context.Context, id uint) (*model.User, error) {
	return s.store.Users.GetByID(ctx, id)
}

func (s *UserService) List(ctx context.Context) ([]model.User, error) {
	return s.store.Users.List(ctx)
}

// ChangeRole is admin-only (checked by the route). An admin cannot change
// their own role, so the system can never be left without an admin.
func (s *UserService) ChangeRole(ctx context.Context, actor model.Actor, userID uint, role model.Role) (*model.User, error) {
	if userID == actor.UserID {
		return nil, &ValidationError{Field: "role", Message: "you cannot change your own role"}
	}
	if err := s.store.Users.UpdateRole(ctx, userID, role); err != nil {
		return nil, err
	}
	return s.store.Users.GetByID(ctx, userID)
}
