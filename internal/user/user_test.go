package user_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"business-mgmt-backend/internal/models"
	"business-mgmt-backend/internal/user"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type MockUserRepo struct {
	users      map[uuid.UUID]*models.User
	userRoles  map[uuid.UUID][]string
	userStores map[uuid.UUID][]uuid.UUID
}

func NewMockUserRepo() *MockUserRepo {
	return &MockUserRepo{
		users:      make(map[uuid.UUID]*models.User),
		userRoles:  make(map[uuid.UUID][]string),
		userStores: make(map[uuid.UUID][]uuid.UUID),
	}
}

func (m *MockUserRepo) CreateUser(ctx context.Context, u *models.User) error {
	m.users[u.ID] = u
	return nil
}

func (m *MockUserRepo) GetUserByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, user.ErrUserNotFound
	}
	cp := *u
	cp.Roles = m.userRoles[id]
	cp.Stores = make([]models.Store, len(m.userStores[id]))
	for i, sid := range m.userStores[id] {
		cp.Stores[i] = models.Store{ID: sid, Name: "Store"}
	}
	return &cp, nil
}

func (m *MockUserRepo) ListUsers(ctx context.Context, page, pageSize int, filters map[string]string) ([]models.User, int, error) {
	var list []models.User
	for id, u := range m.users {
		cp := *u
		cp.Roles = m.userRoles[id]
		list = append(list, cp)
	}
	return list, len(list), nil
}

func (m *MockUserRepo) UpdateUser(ctx context.Context, id uuid.UUID, fullName, phone *string) error {
	u, ok := m.users[id]
	if !ok {
		return user.ErrUserNotFound
	}
	if fullName != nil {
		u.FullName = *fullName
	}
	if phone != nil {
		u.Phone = phone
	}
	return nil
}

func (m *MockUserRepo) UpdateUserStatus(ctx context.Context, id uuid.UUID, status string) error {
	u, ok := m.users[id]
	if !ok {
		return user.ErrUserNotFound
	}
	u.Status = status
	return nil
}

func (m *MockUserRepo) AssignRoles(ctx context.Context, id uuid.UUID, roleCodes []string) error {
	m.userRoles[id] = roleCodes
	return nil
}

func (m *MockUserRepo) AssignStores(ctx context.Context, id uuid.UUID, storeIDs []uuid.UUID) error {
	m.userStores[id] = storeIDs
	return nil
}

func TestCreateUserValidation(t *testing.T) {
	repo := NewMockUserRepo()
	svc := user.NewService(repo)

	// Test 1: Short password
	_, err := svc.CreateUser(context.Background(), models.CreateUserRequest{
		FullName:  "Test Store Admin",
		Email:     "admin@store.com",
		Password:  "123",
		RoleCodes: []string{"STORE_ADMIN"},
		StoreIDs:  []uuid.UUID{uuid.New()},
	})
	if err == nil || !strings.Contains(err.Error(), "8 characters") {
		t.Errorf("expected error about 8 characters password, got: %v", err)
	}

	// Test 2: Store Admin without store assignment
	_, err = svc.CreateUser(context.Background(), models.CreateUserRequest{
		FullName:  "Store Admin No Store",
		Email:     "nostore@store.com",
		Password:  "SecurePassword123!",
		RoleCodes: []string{"STORE_ADMIN"},
		StoreIDs:  nil,
	})
	if err == nil || !strings.Contains(err.Error(), "Store Admin must be assigned at least one store") {
		t.Errorf("expected store assignment requirement error, got: %v", err)
	}

	// Test 3: Valid Store Admin creation
	storeID := uuid.New()
	created, err := svc.CreateUser(context.Background(), models.CreateUserRequest{
		FullName:  "Valid Store Admin",
		Email:     "valid@store.com",
		Password:  "SecurePassword123!",
		Phone:     "+919876543210",
		RoleCodes: []string{"STORE_ADMIN"},
		StoreIDs:  []uuid.UUID{storeID},
	})
	if err != nil {
		t.Fatalf("expected user creation to succeed, got: %v", err)
	}

	if created.Email != "valid@store.com" {
		t.Errorf("expected email valid@store.com, got: %s", created.Email)
	}
	if len(created.Roles) != 1 || created.Roles[0] != "STORE_ADMIN" {
		t.Errorf("expected role STORE_ADMIN, got: %v", created.Roles)
	}
	if len(created.Stores) != 1 || created.Stores[0].ID != storeID {
		t.Errorf("expected store ID %v, got: %v", storeID, created.Stores)
	}

	// Verify password was bcrypt hashed in storage
	savedUser := repo.users[created.ID]
	if err := bcrypt.CompareHashAndPassword([]byte(savedUser.PasswordHash), []byte("SecurePassword123!")); err != nil {
		t.Errorf("stored password hash does not match plaintext password: %v", err)
	}
}

func TestUpdateUserAndStatus(t *testing.T) {
	repo := NewMockUserRepo()
	svc := user.NewService(repo)

	uid := uuid.New()
	repo.users[uid] = &models.User{
		ID:        uid,
		Email:     "user@example.com",
		FullName:  "Original Name",
		Status:    "ACTIVE",
		CreatedAt: time.Now(),
	}

	newName := "Updated Name"
	updated, err := svc.UpdateUser(context.Background(), uid, models.UpdateUserRequest{
		FullName: &newName,
	})
	if err != nil {
		t.Fatalf("failed to update user: %v", err)
	}
	if updated.FullName != newName {
		t.Errorf("expected updated name %q, got %q", newName, updated.FullName)
	}

	// Test deactivate user
	if err := svc.DeactivateUser(context.Background(), uid); err != nil {
		t.Fatalf("failed to deactivate user: %v", err)
	}
	u, _ := svc.GetUser(context.Background(), uid)
	if u.Status != "INACTIVE" {
		t.Errorf("expected status INACTIVE, got: %s", u.Status)
	}

	// Test activate user
	if err := svc.ActivateUser(context.Background(), uid); err != nil {
		t.Fatalf("failed to activate user: %v", err)
	}
	u, _ = svc.GetUser(context.Background(), uid)
	if u.Status != "ACTIVE" {
		t.Errorf("expected status ACTIVE, got: %s", u.Status)
	}
}

