package store_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"business-mgmt-backend/internal/auth"
	"business-mgmt-backend/internal/models"
	"business-mgmt-backend/internal/store"
	"business-mgmt-backend/pkg/utils"

	"github.com/google/uuid"
)

type MockStoreRepo struct {
	stores      map[uuid.UUID]*models.StoreModel
	storeAdmins map[uuid.UUID][]uuid.UUID
}

func NewMockStoreRepo() *MockStoreRepo {
	return &MockStoreRepo{
		stores:      make(map[uuid.UUID]*models.StoreModel),
		storeAdmins: make(map[uuid.UUID][]uuid.UUID),
	}
}

func (m *MockStoreRepo) CreateStore(ctx context.Context, s *models.StoreModel) error {
	m.stores[s.ID] = s
	m.storeAdmins[s.ID] = s.AdminIDs
	return nil
}

func (m *MockStoreRepo) GetStoreByID(ctx context.Context, id uuid.UUID) (*models.StoreModel, error) {
	s, ok := m.stores[id]
	if !ok {
		return nil, store.ErrStoreNotFound
	}
	cp := *s
	cp.AdminIDs = m.storeAdmins[id]
	return &cp, nil
}

func (m *MockStoreRepo) ListStores(ctx context.Context, page, pageSize int, filters map[string]string) ([]models.StoreModel, int, error) {
	var list []models.StoreModel
	userIDFilter := filters["user_id"]

	for id, s := range m.stores {
		if userIDFilter != "" {
			uid, _ := uuid.Parse(userIDFilter)
			assigned := false
			for _, adminID := range m.storeAdmins[id] {
				if adminID == uid {
					assigned = true
					break
				}
			}
			if !assigned {
				continue
			}
		}
		cp := *s
		cp.AdminIDs = m.storeAdmins[id]
		list = append(list, cp)
	}
	return list, len(list), nil
}

func (m *MockStoreRepo) UpdateStore(ctx context.Context, id uuid.UUID, s *models.StoreModel) error {
	m.stores[id] = s
	return nil
}

func (m *MockStoreRepo) UpdateStoreStatus(ctx context.Context, id uuid.UUID, status string) error {
	if s, ok := m.stores[id]; ok {
		s.Status = status
		return nil
	}
	return store.ErrStoreNotFound
}

func (m *MockStoreRepo) AssignStoreAdmins(ctx context.Context, storeID uuid.UUID, userIDs []uuid.UUID) error {
	m.storeAdmins[storeID] = userIDs
	return nil
}

func (m *MockStoreRepo) HasStoreAccess(ctx context.Context, userID, storeID uuid.UUID) (bool, error) {
	for _, adminID := range m.storeAdmins[storeID] {
		if adminID == userID {
			return true, nil
		}
	}
	return false, nil
}

func TestStoreCreationAndAdminAssignment(t *testing.T) {
	repo := NewMockStoreRepo()
	svc := store.NewService(repo)

	adminID := uuid.New()
	creatorID := uuid.New()

	st, err := svc.CreateStore(context.Background(), models.CreateStoreRequest{
		Code:  "STR-TEST-01",
		Name:  "Test Store 01",
		Phone: stringPtr("+919876543210"),
		Address: models.Address{
			Line1:      "456 Market St",
			City:       "Guwahati",
			State:      "Assam",
			PostalCode: "781001",
		},
		StoreAdminIDs: []uuid.UUID{adminID},
	}, &creatorID)

	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	if st.Code != "STR-TEST-01" {
		t.Errorf("expected code STR-TEST-01, got: %s", st.Code)
	}

	fetched, err := svc.GetStore(context.Background(), st.ID)
	if err != nil {
		t.Fatalf("failed to get store: %v", err)
	}
	if len(fetched.AdminIDs) != 1 || fetched.AdminIDs[0] != adminID {
		t.Errorf("expected assigned admin %v, got %v", adminID, fetched.AdminIDs)
	}
}

func TestStoreAccessControl(t *testing.T) {
	repo := NewMockStoreRepo()
	svc := store.NewService(repo)
	handler := store.NewHandler(svc)

	storeAdmin1 := uuid.New()
	storeAdmin2 := uuid.New()

	// Store 1 assigned to StoreAdmin 1
	store1ID := uuid.New()
	repo.stores[store1ID] = &models.StoreModel{
		ID:        store1ID,
		Code:      "STR-01",
		Name:      "Store One",
		Status:    "ACTIVE",
		CreatedAt: time.Now(),
	}
	repo.storeAdmins[store1ID] = []uuid.UUID{storeAdmin1}

	// Store 2 assigned to StoreAdmin 2
	store2ID := uuid.New()
	repo.stores[store2ID] = &models.StoreModel{
		ID:        store2ID,
		Code:      "STR-02",
		Name:      "Store Two",
		Status:    "ACTIVE",
		CreatedAt: time.Now(),
	}
	repo.storeAdmins[store2ID] = []uuid.UUID{storeAdmin2}

	// Case 1: StoreAdmin 1 lists stores -> should ONLY see Store 1
	token1, _ := utils.GenerateAccessToken(storeAdmin1, []string{"STORE_ADMIN"}, 15*time.Minute)
	req1 := httptest.NewRequest("GET", "/api/v1/stores", nil)
	req1.Header.Set("Authorization", "Bearer "+token1)
	w1 := httptest.NewRecorder()

	auth.AuthMiddleware(http.HandlerFunc(handler.ListStores)).ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got: %d", w1.Code)
	}

	// Case 2: StoreAdmin 1 tries to GET Store 2 -> 403 Forbidden
	reqForbidden := httptest.NewRequest("GET", "/api/v1/stores/"+store2ID.String(), nil)
	reqForbidden.SetPathValue("store_id", store2ID.String())
	reqForbidden.Header.Set("Authorization", "Bearer "+token1)
	wForbidden := httptest.NewRecorder()

	auth.AuthMiddleware(http.HandlerFunc(handler.GetStore)).ServeHTTP(wForbidden, reqForbidden)

	if wForbidden.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden when Store Admin accesses unassigned store, got: %d", wForbidden.Code)
	}

	// Case 3: Super Admin tries to GET Store 2 -> 200 OK
	superAdminID := uuid.New()
	superToken, _ := utils.GenerateAccessToken(superAdminID, []string{"SUPER_ADMIN"}, 15*time.Minute)
	reqSuper := httptest.NewRequest("GET", "/api/v1/stores/"+store2ID.String(), nil)
	reqSuper.SetPathValue("store_id", store2ID.String())
	reqSuper.Header.Set("Authorization", "Bearer "+superToken)
	wSuper := httptest.NewRecorder()

	auth.AuthMiddleware(http.HandlerFunc(handler.GetStore)).ServeHTTP(wSuper, reqSuper)

	if wSuper.Code != http.StatusOK {
		t.Errorf("expected Super Admin to view any store with 200 OK, got: %d", wSuper.Code)
	}
}

func stringPtr(s string) *string {
	return &s
}

