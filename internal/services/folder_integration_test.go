//go:build integration

package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/AnkitSinha0/HashVault/internal/storage"
	"github.com/AnkitSinha0/HashVault/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type drive struct {
	t       *testing.T
	store   *testutil.FakeStore
	files   *fileService
	folders FolderService
}

func newDrive(t *testing.T) *drive {
	t.Helper()
	env.Reset(t)
	fileRepo := repositories.NewFileRepository(env.DB)
	folderRepo := repositories.NewFolderRepository(env.DB)
	tx := repositories.NewTxManager(env.DB)
	store := testutil.NewFakeStore()
	files := NewFileService(fileRepo, repositories.NewStorageObjectRepository(env.DB), folderRepo,
		repositories.NewUserRepository(env.DB), store, tx, []byte("test-key")).(*fileService)
	return &drive{t: t, store: store, files: files, folders: NewFolderService(folderRepo, fileRepo, files, tx)}
}

func (d *drive) mkdir(user uuid.UUID, parent *uuid.UUID) uuid.UUID {
	d.t.Helper()
	f, err := d.folders.Create(context.Background(), user, dto.CreateFolderRequest{Name: "dir", ParentFolderID: parent})
	require.NoError(d.t, err)
	return f.ID
}

// upload stages content as the client would, then confirms it.
func (d *drive) upload(user uuid.UUID, folder *uuid.UUID, content string) (uuid.UUID, error) {
	sum := sha256.Sum256([]byte(content))
	checksum := hex.EncodeToString(sum[:])
	size := int64(len(content))
	d.store.Put(stagingKey(user, checksum), storage.ObjectInfo{Size: size, SHA256: checksumBase64(checksum), ETag: "e"})
	f, err := d.files.ConfirmUpload(context.Background(), user, dto.ConfirmUploadRequest{
		FileName: "f", MimeType: "text/plain", Size: size, Checksum: checksum, FolderID: folder,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return f.ID, nil
}

func (d *drive) mustUpload(user uuid.UUID, folder *uuid.UUID, content string) uuid.UUID {
	d.t.Helper()
	id, err := d.upload(user, folder, content)
	require.NoError(d.t, err)
	return id
}

func (d *drive) hasBytes(content string) bool {
	sum := sha256.Sum256([]byte(content))
	return d.store.Has(d.files.contentKey(hex.EncodeToString(sum[:])))
}

func (d *drive) used(user uuid.UUID) int64 {
	d.t.Helper()
	var u models.User
	require.NoError(d.t, env.DB.First(&u, "id = ?", user).Error)
	return u.UsedStorage
}

// A18: nothing inside a deleted folder stays reachable or keeps using quota.
func TestDeleteFolder_RemovesTheWholeSubtree(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := newUser(t, "a@example.com", "h").ID
	bob := newUser(t, "b@example.com", "h").ID

	top := d.mkdir(alice, nil)
	mid := d.mkdir(alice, &top)
	low := d.mkdir(alice, &mid)
	sibling := d.mkdir(alice, nil)

	gone := []uuid.UUID{
		d.mustUpload(alice, &top, "one"),
		d.mustUpload(alice, &mid, "two"),
		d.mustUpload(alice, &low, "three"),
		d.mustUpload(alice, &low, "shared with bob"),
		d.mustUpload(alice, &top, "kept"),
	}
	kept := d.mustUpload(alice, &sibling, "kept")
	bobs := d.mustUpload(bob, nil, "shared with bob")

	require.NoError(t, d.folders.Delete(ctx, alice, top))

	for _, id := range gone {
		_, err := d.files.Download(ctx, alice, id)
		require.ErrorIs(t, err, repositories.ErrNotFound)
	}
	for _, id := range []uuid.UUID{top, mid, low} {
		_, err := d.folders.Get(ctx, alice, id)
		require.ErrorIs(t, err, repositories.ErrNotFound)
	}
	_, err := d.files.Download(ctx, alice, kept)
	require.NoError(t, err)
	_, err = d.files.Download(ctx, bob, bobs)
	require.NoError(t, err)
	_, err = d.folders.Get(ctx, alice, sibling)
	require.NoError(t, err)

	require.EqualValues(t, len("kept"), d.used(alice), "quota is refunded")
	require.False(t, d.hasBytes("one"))
	require.False(t, d.hasBytes("three"))
	require.True(t, d.hasBytes("kept"), "still referenced from another folder")
	require.True(t, d.hasBytes("shared with bob"), "still referenced by another user")
	require.ErrorIs(t, d.folders.Delete(ctx, alice, top), repositories.ErrNotFound)
}

func TestDeleteFolder_OtherUsersCannot(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := newUser(t, "a@example.com", "h").ID
	mallory := newUser(t, "m@example.com", "h").ID
	dir := d.mkdir(alice, nil)
	file := d.mustUpload(alice, &dir, "x")

	require.ErrorIs(t, d.folders.Delete(ctx, mallory, dir), repositories.ErrNotFound)
	_, err := d.files.Download(ctx, alice, file)
	require.NoError(t, err)
}

// The store fails halfway. Every file still listed must still have its bytes,
// and a retry must finish the job.
func TestDeleteFolder_StoreFailureLeavesNoBrokenFiles(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := newUser(t, "a@example.com", "h").ID
	dir := d.mkdir(alice, nil)
	contents := []string{"1", "22", "333", "4444", "55555"}
	for _, c := range contents {
		d.mustUpload(alice, &dir, c)
	}

	d.store.FailDeletesAfter(2)
	require.ErrorIs(t, d.folders.Delete(ctx, alice, dir), testutil.ErrStoreDown)

	var left []models.File
	require.NoError(t, env.DB.Preload("StorageObject").Find(&left).Error)
	require.Len(t, left, 3)
	var bytesLeft int64
	for _, f := range left {
		require.True(t, d.store.Has(f.StorageObject.S3Key), "a live file lost its bytes")
		bytesLeft += f.StorageObject.Size
	}
	require.Equal(t, bytesLeft, d.used(alice))
	_, err := d.folders.Get(ctx, alice, dir)
	require.NoError(t, err)

	d.store.FailDeletesAfter(-1)
	require.NoError(t, d.folders.Delete(ctx, alice, dir))
	require.Zero(t, d.used(alice))
}

// Uploads and subfolders racing a delete either land before it and are removed,
// or are refused. Nothing may stay live under a deleted folder.
func TestDeleteFolder_RacingInsertsLeaveNoOrphans(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := newUser(t, "a@example.com", "h").ID
	deleted := 0
	for round := range 40 {
		dir := d.mkdir(alice, nil)
		start := make(chan struct{})
		errs := make(chan error, 16)
		var wg sync.WaitGroup
		for i := range 4 {
			wg.Go(func() {
				<-start
				_, err := d.upload(alice, &dir, fmt.Sprintf("r%d-%d", round, i))
				errs <- err
			})
			wg.Go(func() {
				<-start
				sub, err := d.folders.Create(ctx, alice, dto.CreateFolderRequest{Name: "s", ParentFolderID: &dir})
				errs <- err
				if err == nil {
					_, err = d.upload(alice, &sub.ID, fmt.Sprintf("s%d-%d", round, i))
					errs <- err
				}
			})
		}
		var delErr error
		wg.Go(func() { <-start; delErr = d.folders.Delete(ctx, alice, dir) })
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				require.ErrorIs(t, err, repositories.ErrNotFound)
			}
		}
		if delErr == nil {
			deleted++
		} else {
			require.ErrorIs(t, delErr, ErrUnavailable)
			require.NoError(t, d.folders.Delete(ctx, alice, dir))
		}

		var orphans int64
		require.NoError(t, env.DB.Raw(`
			SELECT (SELECT COUNT(*) FROM files f JOIN folders p ON p.id = f.folder_id
			        WHERE f.deleted_at IS NULL AND p.deleted_at IS NOT NULL)
			     + (SELECT COUNT(*) FROM folders f JOIN folders p ON p.id = f.parent_folder_id
			        WHERE f.deleted_at IS NULL AND p.deleted_at IS NOT NULL)`).Scan(&orphans).Error)
		require.Zero(t, orphans, "round %d", round)
		require.Zero(t, d.used(alice), "round %d: quota", round)
	}
	require.Positive(t, deleted)
}

func TestRenameFolder_DoesNotBringBackADeletedFolder(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := newUser(t, "a@example.com", "h").ID
	dir := d.mkdir(alice, nil)
	repo := repositories.NewFolderRepository(env.DB)
	stale, err := repo.FindByID(ctx, dir, alice) // read, then deleted elsewhere
	require.NoError(t, err)
	require.NoError(t, d.folders.Delete(ctx, alice, dir))

	require.ErrorIs(t, repo.Rename(ctx, stale, "new"), repositories.ErrNotFound)
	_, err = d.folders.Get(ctx, alice, dir)
	require.True(t, errors.Is(err, repositories.ErrNotFound))
}
