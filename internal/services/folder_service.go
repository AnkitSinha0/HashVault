package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/google/uuid"
)

type FolderService interface {
	Create(ctx context.Context, userID uuid.UUID, req dto.CreateFolderRequest) (*dto.FolderResponse, error)
	Get(ctx context.Context, userID, folderID uuid.UUID) (*dto.FolderResponse, error)
	ListRoot(ctx context.Context, userID uuid.UUID) ([]dto.FolderResponse, error)
	ListChildren(ctx context.Context, userID, folderID uuid.UUID) ([]dto.FolderResponse, error)
	Rename(ctx context.Context, userID, folderID uuid.UUID, req dto.UpdateFolderRequest) (*dto.FolderResponse, error)
	Delete(ctx context.Context, userID, folderID uuid.UUID) error
}

// FileDeleter deletes one file completely: row, quota, reference count and, at
// the last reference, the stored bytes. FileService satisfies it.
type FileDeleter interface {
	Delete(ctx context.Context, userID, fileID uuid.UUID) error
}

type folderService struct {
	folders repositories.FolderRepository
	files   repositories.FileRepository
	deleter FileDeleter
	tx      repositories.TxManager
}

func NewFolderService(
	folders repositories.FolderRepository,
	files repositories.FileRepository,
	deleter FileDeleter,
	tx repositories.TxManager,
) FolderService {
	return &folderService{folders: folders, files: files, deleter: deleter, tx: tx}
}

func (s *folderService) Create(ctx context.Context, userID uuid.UUID, req dto.CreateFolderRequest) (*dto.FolderResponse, error) {
	folder := &models.Folder{
		UserID:         userID,
		ParentFolderID: req.ParentFolderID,
		Name:           req.Name,
	}
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		// Proves the parent is the caller's, and keeps it from being deleted
		// before the child is committed.
		if req.ParentFolderID != nil {
			if err := s.folders.LockForInsert(ctx, *req.ParentFolderID, userID); err != nil {
				return err
			}
		}
		return s.folders.Create(ctx, folder)
	})
	if err != nil {
		return nil, err
	}
	return toFolderResponse(folder), nil
}

func (s *folderService) Get(ctx context.Context, userID, folderID uuid.UUID) (*dto.FolderResponse, error) {
	folder, err := s.folders.FindByID(ctx, folderID, userID)
	if err != nil {
		return nil, err
	}
	return toFolderResponse(folder), nil
}

func (s *folderService) ListRoot(ctx context.Context, userID uuid.UUID) ([]dto.FolderResponse, error) {
	folders, err := s.folders.ListByParent(ctx, userID, nil)
	if err != nil {
		return nil, err
	}
	return toFolderResponses(folders), nil
}

func (s *folderService) ListChildren(ctx context.Context, userID, folderID uuid.UUID) ([]dto.FolderResponse, error) {
	// Confirm the parent folder belongs to this user before listing its children.
	if _, err := s.folders.FindByID(ctx, folderID, userID); err != nil {
		return nil, err
	}
	folders, err := s.folders.ListByParent(ctx, userID, &folderID)
	if err != nil {
		return nil, err
	}
	return toFolderResponses(folders), nil
}

func (s *folderService) Rename(ctx context.Context, userID, folderID uuid.UUID, req dto.UpdateFolderRequest) (*dto.FolderResponse, error) {
	folder, err := s.folders.FindByID(ctx, folderID, userID)
	if err != nil {
		return nil, err
	}
	if err := s.folders.Rename(ctx, folder, req.Name); err != nil {
		return nil, err
	}
	return toFolderResponse(folder), nil
}

// maxDeletePasses bounds how often Delete starts over because something was
// added to the folder while it was being emptied.
const maxDeletePasses = 5

// Delete removes the folder, its subfolders and every file inside them.
//
// It is deliberately not one transaction. Stored bytes can't be rolled back:
// if the third of five byte deletes failed, a rollback would bring back two
// file rows whose bytes are gone. So each file is deleted in its own
// transaction, and the folders go last, once they are empty. If a step fails,
// what's left is a normal, smaller folder and the client can simply retry.
func (s *folderService) Delete(ctx context.Context, userID, folderID uuid.UUID) error {
	for range maxDeletePasses {
		folderIDs, err := s.folders.Subtree(ctx, folderID, userID)
		if err != nil {
			return err
		}
		fileIDs, err := s.files.ListIDsInFolders(ctx, userID, folderIDs)
		if err != nil {
			return err
		}
		for _, id := range fileIDs {
			// ErrNotFound: another request deleted this file first.
			if err := s.deleter.Delete(ctx, userID, id); err != nil && !errors.Is(err, repositories.ErrNotFound) {
				return err
			}
		}
		done, err := s.deleteIfEmpty(ctx, userID, folderID)
		if done || err != nil {
			return err
		}
	}
	return fmt.Errorf("%w: folder keeps changing", ErrUnavailable)
}

// deleteIfEmpty deletes the subtree's folders if no file is left in them. It
// reports false if something was added since the files were listed.
func (s *folderService) deleteIfEmpty(ctx context.Context, userID, folderID uuid.UUID) (done bool, err error) {
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		locked, err := s.folders.LockSubtree(ctx, folderID, userID)
		if err != nil {
			return err
		}
		// Nothing can be added to the locked folders from here on. A subfolder
		// committed while we waited for the locks shows up in a second look.
		now, err := s.folders.Subtree(ctx, folderID, userID)
		if err != nil || len(now) != len(locked) {
			return err
		}
		left, err := s.files.ListIDsInFolders(ctx, userID, locked)
		if err != nil || len(left) > 0 {
			return err
		}
		done = true
		return s.folders.DeleteAll(ctx, userID, locked)
	})
	return done && err == nil, err
}

func toFolderResponse(f *models.Folder) *dto.FolderResponse {
	return &dto.FolderResponse{
		ID:             f.ID,
		UserID:         f.UserID,
		ParentFolderID: f.ParentFolderID,
		Name:           f.Name,
		CreatedAt:      f.CreatedAt,
		UpdatedAt:      f.UpdatedAt,
	}
}

func toFolderResponses(folders []models.Folder) []dto.FolderResponse {
	out := make([]dto.FolderResponse, len(folders))
	for i := range folders {
		out[i] = *toFolderResponse(&folders[i])
	}
	return out
}

var _ FolderService = (*folderService)(nil)
