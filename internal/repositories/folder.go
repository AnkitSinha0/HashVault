package repositories

import (
	"context"
	"database/sql"
	"errors"

	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type FolderRepository interface {
	Create(ctx context.Context, folder *models.Folder) error
	FindByID(ctx context.Context, id, userID uuid.UUID) (*models.Folder, error)
	// ListByParent returns all folders under parentID for the given user.
	// Pass nil parentID to list root-level folders.
	ListByParent(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID) ([]models.Folder, error)
	// Rename changes the name only, and returns ErrNotFound if the folder was
	// deleted in the meantime.
	Rename(ctx context.Context, folder *models.Folder, name string) error
	// LockForInsert holds off a concurrent delete of the folder until the
	// transaction ends. Call it before adding a file or folder inside it.
	LockForInsert(ctx context.Context, id, userID uuid.UUID) error
	// Subtree returns the IDs of the folder and everything below it.
	Subtree(ctx context.Context, id, userID uuid.UUID) ([]uuid.UUID, error)
	// LockSubtree is Subtree, with every returned row locked against
	// LockForInsert and other deletes until the transaction ends.
	LockSubtree(ctx context.Context, id, userID uuid.UUID) ([]uuid.UUID, error)
	DeleteAll(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) error
}

type folderRepo struct {
	db *gorm.DB
}

func NewFolderRepository(db *gorm.DB) FolderRepository {
	return &folderRepo{db: db}
}

func (r *folderRepo) Create(ctx context.Context, folder *models.Folder) error {
	return dbFromContext(ctx, r.db).WithContext(ctx).Create(folder).Error
}

func (r *folderRepo) FindByID(ctx context.Context, id, userID uuid.UUID) (*models.Folder, error) {
	var folder models.Folder
	err := dbFromContext(ctx, r.db).WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		First(&folder).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &folder, err
}

func (r *folderRepo) ListByParent(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID) ([]models.Folder, error) {
	var folders []models.Folder
	q := dbFromContext(ctx, r.db).WithContext(ctx).Where("user_id = ?", userID)
	if parentID == nil {
		q = q.Where("parent_folder_id IS NULL")
	} else {
		q = q.Where("parent_folder_id = ?", *parentID)
	}
	return folders, q.Order("name ASC").Find(&folders).Error
}

// One-column UPDATE, not Save: when Save's UPDATE matches no row it falls back
// to INSERT ... ON CONFLICT DO UPDATE, which brings a just-deleted folder back.
func (r *folderRepo) Rename(ctx context.Context, folder *models.Folder, name string) error {
	result := dbFromContext(ctx, r.db).WithContext(ctx).
		Model(folder).
		Where("user_id = ?", folder.UserID).
		Update("name", name)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// FOR SHARE lets many inserts into one folder run side by side, but conflicts
// with LockSubtree's FOR UPDATE. If a delete got there first, this waits, then
// re-checks deleted_at and finds nothing.
func (r *folderRepo) LockForInsert(ctx context.Context, id, userID uuid.UUID) error {
	var found []uuid.UUID
	err := dbFromContext(ctx, r.db).WithContext(ctx).Raw(
		`SELECT id FROM folders WHERE id = ? AND user_id = ? AND deleted_at IS NULL FOR SHARE`, id, userID,
	).Scan(&found).Error
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return ErrNotFound
	}
	return nil
}

// The recursive part joins each round's new folders to their children until a
// round finds none. UNION (not UNION ALL) also stops it if a cycle ever exists.
const subtreeCTE = `
	WITH RECURSIVE tree(id) AS (
		SELECT id FROM folders WHERE id = @id AND user_id = @user AND deleted_at IS NULL
		UNION
		SELECT f.id FROM folders f JOIN tree ON f.parent_folder_id = tree.id
		WHERE f.user_id = @user AND f.deleted_at IS NULL
	) `

func (r *folderRepo) Subtree(ctx context.Context, id, userID uuid.UUID) ([]uuid.UUID, error) {
	return r.subtree(ctx, `SELECT id FROM tree`, id, userID)
}

// Rows are locked in ID order, so two overlapping deletes can't deadlock.
func (r *folderRepo) LockSubtree(ctx context.Context, id, userID uuid.UUID) ([]uuid.UUID, error) {
	return r.subtree(ctx,
		`SELECT id FROM folders WHERE id IN (SELECT id FROM tree) AND deleted_at IS NULL ORDER BY id FOR UPDATE`,
		id, userID)
}

func (r *folderRepo) subtree(ctx context.Context, query string, id, userID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := dbFromContext(ctx, r.db).WithContext(ctx).
		Raw(subtreeCTE+query, sql.Named("id", id), sql.Named("user", userID)).
		Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, ErrNotFound
	}
	return ids, nil
}

func (r *folderRepo) DeleteAll(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) error {
	return dbFromContext(ctx, r.db).WithContext(ctx).
		Where("user_id = ? AND id IN ?", userID, ids).
		Delete(&models.Folder{}).Error
}
