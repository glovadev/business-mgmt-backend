package rbac

import (
	"net/http"

	"business-mgmt-backend/internal/auth"
)

func RegisterRoutes(mux *http.ServeMux, handler *Handler, authMiddleware func(http.Handler) http.Handler) {
	superAdminOnly := func(next http.Handler) http.Handler {
		return authMiddleware(auth.RequireRole("SUPER_ADMIN")(next))
	}

	mux.Handle("GET /api/v1/roles", authMiddleware(http.HandlerFunc(handler.ListRoles)))
	mux.Handle("GET /api/v1/roles/{role_id}", authMiddleware(http.HandlerFunc(handler.GetRole)))

	mux.Handle("GET /api/v1/permissions", authMiddleware(http.HandlerFunc(handler.ListPermissions)))

	mux.Handle("PUT /api/v1/roles/{role_id}/permissions", superAdminOnly(http.HandlerFunc(handler.UpdateRolePermissions)))
}
