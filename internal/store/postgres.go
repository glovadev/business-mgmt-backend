package store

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

func (r *PostgresRepository) CreateStore(ctx context.Context, s *models.StoreModel) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	countryCode := s.Address.CountryCode
	if countryCode == "" {
		countryCode = "IN"
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO stores (
			id, code, name, phone, gstin,
			address_line1, address_line2, city, state, postal_code, country_code,
			status, created_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10, $11,
			$12, $13, $14, $15
		)
	`, s.ID, s.Code, s.Name, s.Phone, s.GSTIN,
		s.Address.Line1, s.Address.Line2, s.Address.City, s.Address.State, s.Address.PostalCode, countryCode,
		s.Status, s.CreatedBy, s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return err
	}

	for _, adminID := range s.AdminIDs {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_stores (user_id, store_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, adminID, s.ID)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *PostgresRepository) GetStoreByID(ctx context.Context, id uuid.UUID) (*models.StoreModel, error) {
	var s models.StoreModel
	err := r.DB.QueryRowContext(ctx, `
		SELECT id, code, name, phone, gstin,
		       address_line1, address_line2, city, state, postal_code, country_code,
		       status, created_by, created_at, updated_at
		FROM stores
		WHERE id = $1
	`, id).Scan(
		&s.ID, &s.Code, &s.Name, &s.Phone, &s.GSTIN,
		&s.Address.Line1, &s.Address.Line2, &s.Address.City, &s.Address.State, &s.Address.PostalCode, &s.Address.CountryCode,
		&s.Status, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrStoreNotFound
		}
		return nil, err
	}

	s.AdminIDs = []uuid.UUID{}
	rows, err := r.DB.QueryContext(ctx, `
		SELECT user_id FROM user_stores WHERE store_id = $1
	`, id)
	if err == nil {
		for rows.Next() {
			var uid uuid.UUID
			if err := rows.Scan(&uid); err == nil {
				s.AdminIDs = append(s.AdminIDs, uid)
			}
		}
		rows.Close()
	}

	return &s, nil
}

func (r *PostgresRepository) ListStores(ctx context.Context, page, pageSize int, filters map[string]string) ([]models.StoreModel, int, error) {
	where := []string{"1=1"}
	args := []any{}

	add := func(condition string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(condition, len(args)))
	}

	if v := filters["status"]; v != "" {
		add("s.status = $%d", v)
	}
	if v := filters["user_id"]; v != "" {
		add(`EXISTS (
			SELECT 1 FROM user_stores us
			WHERE us.store_id = s.id AND us.user_id = $%d::uuid
		)`, v)
	}
	if v := filters["q"]; v != "" {
		args = append(args, "%"+v+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(s.name ILIKE $%d OR s.code ILIKE $%d OR s.city ILIKE $%d)", n, n, n))
	}

	clause := strings.Join(where, " AND ")

	var total int
	err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM stores s WHERE "+clause, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, pageSize, (page-1)*pageSize)

	query := fmt.Sprintf(`
		SELECT id, code, name, phone, gstin,
		       address_line1, address_line2, city, state, postal_code, country_code,
		       status, created_by, created_at, updated_at
		FROM stores s
		WHERE %s
		ORDER BY s.created_at DESC
		LIMIT $%d OFFSET $%d
	`, clause, len(args)+1, len(args)+2)

	rows, err := r.DB.QueryContext(ctx, query, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	stores := make([]models.StoreModel, 0)
	for rows.Next() {
		var s models.StoreModel
		if err := rows.Scan(
			&s.ID, &s.Code, &s.Name, &s.Phone, &s.GSTIN,
			&s.Address.Line1, &s.Address.Line2, &s.Address.City, &s.Address.State, &s.Address.PostalCode, &s.Address.CountryCode,
			&s.Status, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		stores = append(stores, s)
	}

	return stores, total, rows.Err()
}

func (r *PostgresRepository) UpdateStore(ctx context.Context, id uuid.UUID, s *models.StoreModel) error {
	countryCode := s.Address.CountryCode
	if countryCode == "" {
		countryCode = "IN"
	}

	_, err := r.DB.ExecContext(ctx, `
		UPDATE stores
		SET name = $2, phone = $3, gstin = $4,
		    address_line1 = $5, address_line2 = $6, city = $7,
		    state = $8, postal_code = $9, country_code = $10,
		    updated_at = NOW()
		WHERE id = $1
	`, id, s.Name, s.Phone, s.GSTIN,
		s.Address.Line1, s.Address.Line2, s.Address.City,
		s.Address.State, s.Address.PostalCode, countryCode)
	return err
}

func (r *PostgresRepository) UpdateStoreStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE stores
		SET status = $2, updated_at = NOW()
		WHERE id = $1
	`, id, status)
	return err
}

func (r *PostgresRepository) AssignStoreAdmins(ctx context.Context, storeID uuid.UUID, userIDs []uuid.UUID) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var storeExists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM stores WHERE id = $1)`, storeID).Scan(&storeExists); err != nil {
		return err
	}
	if !storeExists {
		return ErrStoreNotFound
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM user_stores WHERE store_id = $1`, storeID); err != nil {
		return err
	}

	for _, uid := range userIDs {
		var userActive bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1 AND status = 'ACTIVE')`, uid).Scan(&userActive); err != nil {
			return err
		}
		if !userActive {
			return fmt.Errorf("user %s does not exist or is inactive", uid)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_stores (user_id, store_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, uid, storeID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *PostgresRepository) HasStoreAccess(ctx context.Context, userID, storeID uuid.UUID) (bool, error) {
	var exists bool
	err := r.DB.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_stores
			WHERE user_id = $1 AND store_id = $2
		)
	`, userID, storeID).Scan(&exists)
	return exists, err
}

