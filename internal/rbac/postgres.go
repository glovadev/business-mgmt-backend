package rbac

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"business-mgmt-backend/internal/models"

	"github.com/google/uuid"
)

type PostgresRepository struct {
	DB *sql.DB
}

func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{DB: db}
}

func (r *PostgresRepository) ListRoles(ctx context.Context) ([]models.Role, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id, code, name, COALESCE(description, ''), created_at
		FROM roles
		ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roles := make([]models.Role, 0)
	for rows.Next() {
		var ro models.Role
		if err := rows.Scan(&ro.ID, &ro.Code, &ro.Name, &ro.Description, &ro.CreatedAt); err != nil {
			return nil, err
		}
		roles = append(roles, ro)
	}
	return roles, rows.Err()
}

func (r *PostgresRepository) GetRoleByID(ctx context.Context, roleID uuid.UUID) (*models.Role, error) {
	var ro models.Role
	err := r.DB.QueryRowContext(ctx, `
		SELECT id, code, name, COALESCE(description, ''), created_at
		FROM roles
		WHERE id = $1
	`, roleID).Scan(&ro.ID, &ro.Code, &ro.Name, &ro.Description, &ro.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}

	ro.Permissions = []models.Permission{}
	rows, err := r.DB.QueryContext(ctx, `
		SELECT p.id, p.code, COALESCE(p.description, ''), p.created_at
		FROM permissions p
		JOIN role_permissions rp ON rp.permission_id = p.id
		WHERE rp.role_id = $1
		ORDER BY p.code
	`, roleID)
	if err == nil {
		for rows.Next() {
			var p models.Permission
			if err := rows.Scan(&p.ID, &p.Code, &p.Description, &p.CreatedAt); err == nil {
				ro.Permissions = append(ro.Permissions, p)
			}
		}
		rows.Close()
	}

	return &ro, nil
}

func (r *PostgresRepository) ListPermissions(ctx context.Context) ([]models.Permission, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id, code, COALESCE(description, ''), created_at
		FROM permissions
		ORDER BY code
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	perms := make([]models.Permission, 0)
	for rows.Next() {
		var p models.Permission
		if err := rows.Scan(&p.ID, &p.Code, &p.Description, &p.CreatedAt); err != nil {
			return nil, err
		}
		perms = append(perms, p)
	}
	return perms, rows.Err()
}

func (r *PostgresRepository) UpdateRolePermissions(ctx context.Context, roleID uuid.UUID, permissionCodes []string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return err
	}

	for _, code := range permissionCodes {
		code = strings.TrimSpace(code)
		var permID uuid.UUID
		err := tx.QueryRowContext(ctx, `SELECT id FROM permissions WHERE code = $1`, code).Scan(&permID)
		if err != nil {
			return fmt.Errorf("unknown permission %q: %w", code, err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO role_permissions (role_id, permission_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, roleID, permID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

