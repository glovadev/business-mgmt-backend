package rbac_test

import (
	"context"
	"testing"
	"time"

	"business-mgmt-backend/internal/models"
	"business-mgmt-backend/internal/rbac"

	"github.com/google/uuid"
)

type MockRBACRepo struct {
	roles       map[uuid.UUID]*models.Role
	permissions map[uuid.UUID]*models.Permission
}

func NewMockRBACRepo() *MockRBACRepo {
	return &MockRBACRepo{
		roles:       make(map[uuid.UUID]*models.Role),
		permissions: make(map[uuid.UUID]*models.Permission),
	}
}

func (m *MockRBACRepo) ListRoles(ctx context.Context) ([]models.Role, error) {
	var list []models.Role
	for _, r := range m.roles {
		list = append(list, *r)
	}
	return list, nil
}

func (m *MockRBACRepo) GetRoleByID(ctx context.Context, roleID uuid.UUID) (*models.Role, error) {
	r, ok := m.roles[roleID]
	if !ok {
		return nil, rbac.ErrRoleNotFound
	}
	return r, nil
}

func (m *MockRBACRepo) ListPermissions(ctx context.Context) ([]models.Permission, error) {
	var list []models.Permission
	for _, p := range m.permissions {
		list = append(list, *p)
	}
	return list, nil
}

func (m *MockRBACRepo) UpdateRolePermissions(ctx context.Context, roleID uuid.UUID, permissionCodes []string) error {
	r, ok := m.roles[roleID]
	if !ok {
		return rbac.ErrRoleNotFound
	}
	r.Permissions = nil
	for _, code := range permissionCodes {
		r.Permissions = append(r.Permissions, models.Permission{
			ID:   uuid.New(),
			Code: code,
		})
	}
	return nil
}

func TestRBACService(t *testing.T) {
	repo := NewMockRBACRepo()
	svc := rbac.NewService(repo)

	superAdminID := uuid.New()
	repo.roles[superAdminID] = &models.Role{
		ID:        superAdminID,
		Code:      "SUPER_ADMIN",
		Name:      "Super Administrator",
		CreatedAt: time.Now(),
	}

	storeAdminID := uuid.New()
	repo.roles[storeAdminID] = &models.Role{
		ID:        storeAdminID,
		Code:      "STORE_ADMIN",
		Name:      "Store Administrator",
		CreatedAt: time.Now(),
	}

	roles, err := svc.ListRoles(context.Background())
	if err != nil {
		t.Fatalf("failed to list roles: %v", err)
	}
	if len(roles) != 2 {
		t.Errorf("expected 2 roles, got: %d", len(roles))
	}

	role, err := svc.GetRole(context.Background(), storeAdminID)
	if err != nil {
		t.Fatalf("failed to get role: %v", err)
	}
	if role.Code != "STORE_ADMIN" {
		t.Errorf("expected role code STORE_ADMIN, got: %s", role.Code)
	}

	// Update permissions
	err = svc.UpdateRolePermissions(context.Background(), storeAdminID, models.UpdateRolePermissionsRequest{
		PermissionCodes: []string{"STORE_VIEW", "SALE_CREATE"},
	})
	if err != nil {
		t.Fatalf("failed to update role permissions: %v", err)
	}

	updated, _ := svc.GetRole(context.Background(), storeAdminID)
	if len(updated.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got: %d", len(updated.Permissions))
	}
}

