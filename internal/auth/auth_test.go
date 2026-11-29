package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"business-mgmt-backend/internal/auth"
	"business-mgmt-backend/internal/models"
	"business-mgmt-backend/pkg/utils"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// MockUserRepository implements auth.UserRepository for testing
type MockUserRepository struct {
	usersByID    map[uuid.UUID]*models.User
	usersByEmail map[string]*models.User
}

func NewMockUserRepository() *MockUserRepository {
	return &MockUserRepository{
		usersByID:    make(map[uuid.UUID]*models.User),
		usersByEmail: make(map[string]*models.User),
	}
}

func (m *MockUserRepository) AddUser(u *models.User) {
	m.usersByID[u.ID] = u
	m.usersByEmail[u.Email] = u
}

func (m *MockUserRepository) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	u, ok := m.usersByEmail[email]
	if !ok {
		return nil, auth.ErrInvalidCredentials
	}
	return u, nil
}

func (m *MockUserRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	u, ok := m.usersByID[id]
	if !ok {
		return nil, auth.ErrUserNotFound
	}
	return u, nil
}

func (m *MockUserRepository) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	if u, ok := m.usersByID[id]; ok {
		u.LastLoginAt = &now
	}
	return nil
}

func (m *MockUserRepository) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	if u, ok := m.usersByID[id]; ok {
		u.PasswordHash = passwordHash
		return nil
	}
	return auth.ErrUserNotFound
}

// MockSessionRepository implements auth.SessionRepository for testing
type MockSessionRepository struct {
	sessions map[string]*models.UserSession
}

func NewMockSessionRepository() *MockSessionRepository {
	return &MockSessionRepository{
		sessions: make(map[string]*models.UserSession),
	}
}

func (m *MockSessionRepository) CreateSession(ctx context.Context, s *models.UserSession) error {
	m.sessions[s.RefreshTokenHash] = s
	return nil
}

func (m *MockSessionRepository) GetSessionByTokenHash(ctx context.Context, hash string) (*models.UserSession, error) {
	s, ok := m.sessions[hash]
	if !ok {
		return nil, auth.ErrInvalidRefreshToken
	}
	return s, nil
}

func (m *MockSessionRepository) RevokeSession(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	for _, s := range m.sessions {
		if s.ID == id {
			s.RevokedAt = &now
		}
	}
	return nil
}

func TestSuperAdminLogin(t *testing.T) {
	userRepo := NewMockUserRepository()
	sessionRepo := NewMockSessionRepository()
	service := auth.NewService(userRepo, sessionRepo)

	hash, err := bcrypt.GenerateFromPassword([]byte("Password123!"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	adminID := uuid.New()
	userRepo.AddUser(&models.User{
		ID:           adminID,
		Email:        "admin@example.com",
		PasswordHash: string(hash),
		FullName:     "System Administrator",
		Status:       "ACTIVE",
		Roles:        []string{"SUPER_ADMIN"},
		Permissions:  []string{"IAM_USER_MANAGE", "STORE_MANAGE"},
		Stores: []models.Store{
			{ID: uuid.New(), Name: "Main Branch", Code: "STR-001"},
		},
	})

	resp, err := service.Login(context.Background(), models.LoginRequest{
		Email:    "admin@example.com",
		Password: "Password123!",
	}, "127.0.0.1", "test-agent")

	if err != nil {
		t.Fatalf("expected login to succeed, got error: %v", err)
	}

	if resp.AccessToken == "" {
		t.Error("expected access token in response, got empty")
	}
	if resp.RefreshToken == "" {
		t.Error("expected refresh token in response, got empty")
	}
	if len(resp.User.Roles) != 1 || resp.User.Roles[0] != "SUPER_ADMIN" {
		t.Errorf("expected role SUPER_ADMIN, got: %v", resp.User.Roles)
	}
}

func TestStoreAdminLogin(t *testing.T) {
	userRepo := NewMockUserRepository()
	sessionRepo := NewMockSessionRepository()
	service := auth.NewService(userRepo, sessionRepo)

	hash, err := bcrypt.GenerateFromPassword([]byte("StorePass123!"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	storeID := uuid.New()
	storeAdminID := uuid.New()
	userRepo.AddUser(&models.User{
		ID:           storeAdminID,
		Email:        "storeadmin@example.com",
		PasswordHash: string(hash),
		FullName:     "Store Administrator",
		Status:       "ACTIVE",
		Roles:        []string{"STORE_ADMIN"},
		Permissions:  []string{"STORE_VIEW", "SALE_CREATE"},
		Stores: []models.Store{
			{ID: storeID, Name: "Downtown Branch", Code: "STR-002"},
		},
	})

	resp, err := service.Login(context.Background(), models.LoginRequest{
		Email:    "storeadmin@example.com",
		Password: "StorePass123!",
	}, "127.0.0.1", "test-agent")

	if err != nil {
		t.Fatalf("expected store admin login to succeed, got: %v", err)
	}

	if len(resp.User.Roles) != 1 || resp.User.Roles[0] != "STORE_ADMIN" {
		t.Errorf("expected role STORE_ADMIN, got: %v", resp.User.Roles)
	}

	if len(resp.User.Stores) != 1 || resp.User.Stores[0].ID != storeID {
		t.Errorf("expected assigned store %v, got: %v", storeID, resp.User.Stores)
	}
}

func TestLoginInvalidPassword(t *testing.T) {
	userRepo := NewMockUserRepository()
	sessionRepo := NewMockSessionRepository()
	service := auth.NewService(userRepo, sessionRepo)

	hash, _ := bcrypt.GenerateFromPassword([]byte("ValidPassword123!"), bcrypt.DefaultCost)
	userRepo.AddUser(&models.User{
		ID:           uuid.New(),
		Email:        "admin@example.com",
		PasswordHash: string(hash),
		Status:       "ACTIVE",
		Roles:        []string{"SUPER_ADMIN"},
	})

	_, err := service.Login(context.Background(), models.LoginRequest{
		Email:    "admin@example.com",
		Password: "WrongPassword!",
	}, "127.0.0.1", "test-agent")

	if err != auth.ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials, got: %v", err)
	}
}

func TestLoginInactiveUser(t *testing.T) {
	userRepo := NewMockUserRepository()
	sessionRepo := NewMockSessionRepository()
	service := auth.NewService(userRepo, sessionRepo)

	hash, _ := bcrypt.GenerateFromPassword([]byte("Password123!"), bcrypt.DefaultCost)
	userRepo.AddUser(&models.User{
		ID:           uuid.New(),
		Email:        "inactive@example.com",
		PasswordHash: string(hash),
		Status:       "INACTIVE",
		Roles:        []string{"STORE_ADMIN"},
	})

	_, err := service.Login(context.Background(), models.LoginRequest{
		Email:    "inactive@example.com",
		Password: "Password123!",
	}, "127.0.0.1", "test-agent")

	if err != auth.ErrUserInactive {
		t.Errorf("expected ErrUserInactive, got: %v", err)
	}
}

func TestAuthMiddlewareAndRoleChecks(t *testing.T) {
	userID := uuid.New()
	token, err := utils.GenerateAccessToken(userID, []string{"STORE_ADMIN"}, 15*time.Minute)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	reachedInner := false
	handler := auth.AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reachedInner = true
		uid, ok := auth.GetUserIDFromContext(r.Context())
		if !ok || uid != userID {
			t.Errorf("expected user ID %v in context, got %v", userID, uid)
		}
		if !auth.HasRole(r.Context(), "STORE_ADMIN") {
			t.Errorf("expected user to have STORE_ADMIN role")
		}
		if auth.HasRole(r.Context(), "SUPER_ADMIN") {
			t.Errorf("expected user NOT to have SUPER_ADMIN role")
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK || !reachedInner {
		t.Errorf("expected handler to succeed with 200, got code: %d", w.Code)
	}

	// Test RequireRole: STORE_ADMIN trying to access SUPER_ADMIN endpoint
	superAdminProtected := auth.AuthMiddleware(auth.RequireRole("SUPER_ADMIN")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	reqForbidden := httptest.NewRequest("GET", "/api/v1/users", nil)
	reqForbidden.Header.Set("Authorization", "Bearer "+token)
	wForbidden := httptest.NewRecorder()

	superAdminProtected.ServeHTTP(wForbidden, reqForbidden)

	if wForbidden.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for STORE_ADMIN on superAdminOnly route, got: %d", wForbidden.Code)
	}
}

