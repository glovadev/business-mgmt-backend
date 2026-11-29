package user

import (
	"context"
	"errors"
	"strings"
	"time"

	"business-mgmt-backend/internal/models"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrInvalidInput = errors.New("invalid input data")
)

type Service interface {
	CreateUser(ctx context.Context, req models.CreateUserRequest) (*models.User, error)
	ListUsers(ctx context.Context, page, pageSize int, filters map[string]string) (*models.ListUsersResponse, error)
	GetUser(ctx context.Context, id uuid.UUID) (*models.User, error)
	UpdateUser(ctx context.Context, id uuid.UUID, req models.UpdateUserRequest) (*models.User, error)
	ActivateUser(ctx context.Context, id uuid.UUID) error
	DeactivateUser(ctx context.Context, id uuid.UUID) error
	AssignRoles(ctx context.Context, id uuid.UUID, req models.AssignRolesRequest) error
	AssignStores(ctx context.Context, id uuid.UUID, req models.AssignStoresRequest) error
}

type serviceImpl struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &serviceImpl{repo: repo}
}

func (s *serviceImpl) CreateUser(
	ctx context.Context,
	req models.CreateUserRequest,
) (*models.User, error) {
	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if req.Email == "" || req.FullName == "" {
		return nil, ErrInvalidInput
	}

	if req.Password == "" {
		return nil, errors.New("password is required")
	}

	if len(req.Password) < 8 {
		return nil, errors.New("password must contain at least 8 characters")
	}

	if len(req.Password) > 72 {
		return nil, errors.New("password must not exceed 72 bytes")
	}

	if len(req.RoleCodes) == 0 {
		return nil, errors.New("at least one role is required")
	}

	hasStoreAdmin := false
	for _, role := range req.RoleCodes {
		if strings.EqualFold(strings.TrimSpace(role), "STORE_ADMIN") {
			hasStoreAdmin = true
		}
	}

	if hasStoreAdmin && len(req.StoreIDs) == 0 {
		return nil, errors.New("a Store Admin must be assigned at least one store")
	}

	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(req.Password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return nil, err
	}

	now := time.Now()

	user := &models.User{
		ID:           uuid.New(),
		Email:        req.Email,
		PasswordHash: string(passwordHash),
		FullName:     req.FullName,
		Status:       "ACTIVE",
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if req.Phone != "" {
		phone := strings.TrimSpace(req.Phone)
		user.Phone = &phone
	}

	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, err
	}

	if err := s.repo.AssignRoles(ctx, user.ID, req.RoleCodes); err != nil {
		return nil, err
	}

	if len(req.StoreIDs) > 0 {
		if err := s.repo.AssignStores(ctx, user.ID, req.StoreIDs); err != nil {
			return nil, err
		}
	}

	created, err := s.repo.GetUserByID(ctx, user.ID)
	if err != nil {
		user.PasswordHash = ""
		return user, nil
	}
	created.PasswordHash = ""
	return created, nil
}
func (s *serviceImpl) ListUsers(ctx context.Context, page, pageSize int, filters map[string]string) (*models.ListUsersResponse, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	users, total, err := s.repo.ListUsers(ctx, page, pageSize, filters)
	if err != nil {
		return nil, err
	}

	return &models.ListUsersResponse{
		Users:      users,
		TotalCount: total,
		Page:       page,
		PageSize:   pageSize,
	}, nil
}

func (s *serviceImpl) GetUser(ctx context.Context, id uuid.UUID) (*models.User, error) {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (s *serviceImpl) UpdateUser(ctx context.Context, id uuid.UUID, req models.UpdateUserRequest) (*models.User, error) {
	if err := s.repo.UpdateUser(ctx, id, req.FullName, req.Phone); err != nil {
		return nil, err
	}
	if req.Status != nil {
		if err := s.repo.UpdateUserStatus(ctx, id, *req.Status); err != nil {
			return nil, err
		}
	}
	if len(req.RoleCodes) > 0 {
		if err := s.repo.AssignRoles(ctx, id, req.RoleCodes); err != nil {
			return nil, err
		}
	}
	if len(req.StoreIDs) > 0 {
		if err := s.repo.AssignStores(ctx, id, req.StoreIDs); err != nil {
			return nil, err
		}
	}
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	user.PasswordHash = ""
	return user, nil
}

func (s *serviceImpl) ActivateUser(ctx context.Context, id uuid.UUID) error {
	return s.repo.UpdateUserStatus(ctx, id, "ACTIVE")
}

func (s *serviceImpl) DeactivateUser(ctx context.Context, id uuid.UUID) error {
	return s.repo.UpdateUserStatus(ctx, id, "INACTIVE")
}

func (s *serviceImpl) AssignRoles(ctx context.Context, id uuid.UUID, req models.AssignRolesRequest) error {
	return s.repo.AssignRoles(ctx, id, req.RoleCodes)
}

func (s *serviceImpl) AssignStores(ctx context.Context, id uuid.UUID, req models.AssignStoresRequest) error {
	return s.repo.AssignStores(ctx, id, req.StoreIDs)
}
