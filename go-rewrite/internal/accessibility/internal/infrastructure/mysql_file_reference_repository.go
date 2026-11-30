package infrastructure

import (
	"context"
	"database/sql"

	"rewritetest/internal/accessibility/internal/domain"
)

type MySQLFileReferenceRepository struct{ db *sql.DB }

func NewMySQLFileReferenceRepository(db *sql.DB) *MySQLFileReferenceRepository {
	return &MySQLFileReferenceRepository{db: db}
}

func (r *MySQLFileReferenceRepository) ReplaceForContentItems(ctx context.Context, contentItemIDs []int64, references []*domain.FileReference) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(contentItemIDs) > 0 {
		placeholders := make([]byte, 0, len(contentItemIDs)*2)
		args := make([]any, len(contentItemIDs))
		for i, id := range contentItemIDs {
			if i > 0 {
				placeholders = append(placeholders, ',')
			}
			placeholders = append(placeholders, '?')
			args[i] = uint64(id)
		}
		query := "DELETE FROM accessibility_file_reference WHERE content_item_id IN (" + string(placeholders) + ")"
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	for _, reference := range references {
		if reference == nil || reference.ContentItemID <= 0 || reference.FileID <= 0 {
			continue
		}
		_, err := tx.ExecContext(
			ctx, `
			INSERT INTO accessibility_file_reference (content_item_id, file_id, xpath)
			VALUES (?, ?, ?)
			ON DUPLICATE KEY UPDATE xpath = VALUES(xpath)`,
			uint64(reference.ContentItemID), uint64(reference.FileID), reference.XPath,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *MySQLFileReferenceRepository) GetByFileID(ctx context.Context, fileID int64) ([]*domain.FileReference, error) {
	return r.get(ctx, `SELECT content_item_id, file_id, xpath
		FROM accessibility_file_reference WHERE file_id = ?
		ORDER BY content_item_id, xpath`, uint64(fileID))
}

func (r *MySQLFileReferenceRepository) GetByContentItemID(ctx context.Context, contentItemID int64) ([]*domain.FileReference, error) {
	return r.get(ctx, `SELECT content_item_id, file_id, xpath
		FROM accessibility_file_reference WHERE content_item_id = ?
		ORDER BY file_id, xpath`, uint64(contentItemID))
}

func (r *MySQLFileReferenceRepository) get(ctx context.Context, query string, id uint64) ([]*domain.FileReference, error) {
	rows, err := r.db.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*domain.FileReference
	for rows.Next() {
		var reference domain.FileReference
		if err := rows.Scan(&reference.ContentItemID, &reference.FileID, &reference.XPath); err != nil {
			return nil, err
		}
		result = append(result, &reference)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

var _ domain.FileReferenceRepository = (*MySQLFileReferenceRepository)(nil)
