package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ShareLinkRepository is scoped like every other repository (A31): the owner
// of a link is the owner of its file, so every method that names a link or a
// file also takes the caller's userID, and the check is inside the SQL.
// FindByToken is the one exception: the token itself is the credential a
// share link hands to someone without an account.
type ShareLinkRepository interface {
	// Create adds a link to a live file owned by userID, or returns
	// ErrNotFound. It sets link.ID and link.CreatedAt.
	Create(ctx context.Context, userID uuid.UUID, link *models.ShareLink) error
	// FindByToken returns the link only while it is usable: not expired, and
	// its file not deleted.
	FindByToken(ctx context.Context, token string) (*models.ShareLink, error)
	ListByFileID(ctx context.Context, userID, fileID uuid.UUID) ([]models.ShareLink, error)
	Delete(ctx context.Context, userID, id uuid.UUID) error
}

type shareLinkRepo struct {
	db *gorm.DB
}

func NewShareLinkRepository(db *gorm.DB) ShareLinkRepository {
	return &shareLinkRepo{db: db}
}

// The ownership check and the insert are one statement, so a file deleted or
// owned by someone else can't get a link between a check and the insert.
func (r *shareLinkRepo) Create(ctx context.Context, userID uuid.UUID, link *models.ShareLink) error {
	if link.ID == uuid.Nil {
		link.ID = uuid.New()
	}
	link.CreatedAt = time.Now()
	result := dbFromContext(ctx, r.db).WithContext(ctx).Exec(`
		INSERT INTO share_links (id, file_id, token, expires_at, created_at)
		SELECT ?, ?, ?, ?, ?
		WHERE EXISTS (SELECT 1 FROM files WHERE id = ? AND user_id = ? AND deleted_at IS NULL)`,
		link.ID, link.FileID, link.Token, link.ExpiresAt, link.CreatedAt,
		link.FileID, userID,
	)
	if err := translate(result.Error); err != nil {
		return err
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *shareLinkRepo) FindByToken(ctx context.Context, token string) (*models.ShareLink, error) {
	var link models.ShareLink
	err := dbFromContext(ctx, r.db).WithContext(ctx).
		Joins("JOIN files ON files.id = share_links.file_id AND files.deleted_at IS NULL").
		Where("share_links.token = ?", token).
		Where("share_links.expires_at IS NULL OR share_links.expires_at > NOW()").
		First(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &link, err
}

func (r *shareLinkRepo) ListByFileID(ctx context.Context, userID, fileID uuid.UUID) ([]models.ShareLink, error) {
	var links []models.ShareLink
	return links, dbFromContext(ctx, r.db).WithContext(ctx).
		Joins("JOIN files ON files.id = share_links.file_id AND files.user_id = ? AND files.deleted_at IS NULL", userID).
		Where("share_links.file_id = ?", fileID).
		Order("share_links.created_at DESC").
		Find(&links).Error
}

func (r *shareLinkRepo) Delete(ctx context.Context, userID, id uuid.UUID) error {
	result := dbFromContext(ctx, r.db).WithContext(ctx).Exec(`
		DELETE FROM share_links
		WHERE id = ? AND file_id IN (SELECT id FROM files WHERE user_id = ?)`, id, userID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
