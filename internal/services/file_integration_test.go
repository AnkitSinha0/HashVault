//go:build integration

package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/AnkitSinha0/HashVault/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// The Phase 4e suite (CLAUDE.md, tests #1–#5): the four riskiest behaviours of
// uploads and deletes, against real Postgres. Fixes for all of them landed on
// 2026-10-21 (A1–A7, A14–A16) and were verified then with a probe script;
// these tests keep them fixed.

func sum(content string) string {
	s := sha256.Sum256([]byte(content))
	return hex.EncodeToString(s[:])
}

func users(t *testing.T, n int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = newUser(t, fmt.Sprintf("u%d@example.com", i), "h").ID
	}
	return ids
}

func objectRows(t *testing.T, content string) (rows []models.StorageObject) {
	t.Helper()
	require.NoError(t, env.DB.Where("checksum = ?", sum(content)).Find(&rows).Error)
	return rows
}

// #1 (A14): 50 users confirming the same new content at once make one object
// with 50 references, not 49 errors or 50 copies.
func TestConfirmUpload_ConcurrentDedup(t *testing.T) {
	d := newDrive(t)
	ids := users(t, 50)
	var wg sync.WaitGroup
	errs := make([]error, len(ids))
	start := make(chan struct{})
	for i, u := range ids {
		wg.Go(func() { <-start; _, errs[i] = d.upload(u, nil, "the same bytes") })
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	rows := objectRows(t, "the same bytes")
	require.Len(t, rows, 1)
	require.EqualValues(t, 50, rows[0].RefCount)
	require.True(t, d.hasBytes("the same bytes"))
}

// #2 (A3, A15): the stored bytes are deleted exactly once, by the delete of the
// last reference, however the deletes interleave.
func TestDelete_PurgesExactlyOnceAtZero(t *testing.T) {
	ctx := context.Background()
	for round := range 10 {
		d := newDrive(t)
		ids := users(t, 8)
		files := make([]uuid.UUID, len(ids))
		for i, u := range ids {
			files[i] = d.mustUpload(u, nil, "shared")
		}
		key := d.files.contentKey(sum("shared"))

		// Delete all but one at once: the bytes must survive.
		var wg sync.WaitGroup
		for i := 1; i < len(ids); i++ {
			wg.Go(func() { require.NoError(t, d.files.Delete(ctx, ids[i], files[i])) })
		}
		wg.Wait()
		require.Zero(t, d.store.Deletes(key), "round %d: bytes deleted while a reference remained", round)
		_, err := d.files.Download(ctx, ids[0], files[0])
		require.NoError(t, err)

		require.NoError(t, d.files.Delete(ctx, ids[0], files[0]))
		require.Equal(t, 1, d.store.Deletes(key), "round %d", round)
		require.Empty(t, objectRows(t, "shared"))
	}
}

// A3: delete is one transaction with the bytes deleted last. If the store
// refuses, nothing changed: the file is still there, still charged, and a
// retry finishes the job.
func TestDelete_StoreFailureRollsBack(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := users(t, 1)[0]
	file := d.mustUpload(alice, nil, "keep me")

	d.store.FailDeletesAfter(0)
	require.ErrorIs(t, d.files.Delete(ctx, alice, file), testutil.ErrStoreDown)

	_, err := d.files.Download(ctx, alice, file)
	require.NoError(t, err, "the file must survive a failed delete")
	require.EqualValues(t, len("keep me"), d.used(alice))
	rows := objectRows(t, "keep me")
	require.Len(t, rows, 1)
	require.EqualValues(t, 1, rows[0].RefCount)

	d.store.FailDeletesAfter(-1)
	require.NoError(t, d.files.Delete(ctx, alice, file))
	require.Zero(t, d.used(alice))
	require.Empty(t, objectRows(t, "keep me"))
}

// Concurrent deletes of the last two references: exactly one of them purges.
func TestDelete_LastTwoRacing(t *testing.T) {
	ctx := context.Background()
	for round := range 20 {
		d := newDrive(t)
		ids := users(t, 2)
		a, b := d.mustUpload(ids[0], nil, "pair"), d.mustUpload(ids[1], nil, "pair")
		var wg sync.WaitGroup
		wg.Go(func() { require.NoError(t, d.files.Delete(ctx, ids[0], a)) })
		wg.Go(func() { require.NoError(t, d.files.Delete(ctx, ids[1], b)) })
		wg.Wait()
		require.Equal(t, 1, d.store.Deletes(d.files.contentKey(sum("pair"))), "round %d", round)
	}
}

// #3 (A2, A4, A16): knowing a hash gives nothing. B never uploads A's bytes, so
// B can't confirm them, isn't told they exist, and can't download them.
func TestConfirmUpload_CrossTenantHashClaim(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	ids := users(t, 2)
	alice, bob := ids[0], ids[1]
	d.mustUpload(alice, nil, "alice's secret")

	init, err := d.files.InitUpload(ctx, bob, dto.InitUploadRequest{
		FileName: "x", MimeType: "a/b", Size: int64(len("alice's secret")), Checksum: sum("alice's secret"),
	})
	require.NoError(t, err)
	require.False(t, init.Deduplicated, "init-upload must not reveal that someone stores this")

	_, err = d.files.ConfirmUpload(ctx, bob, dto.ConfirmUploadRequest{
		FileName: "x", MimeType: "a/b", Size: int64(len("alice's secret")), Checksum: sum("alice's secret"),
	})
	require.ErrorIs(t, err, ErrUploadNotVerified)

	var bobs int64
	require.NoError(t, env.DB.Model(&models.File{}).Where("user_id = ?", bob).Count(&bobs).Error)
	require.Zero(t, bobs)
	require.EqualValues(t, 1, objectRows(t, "alice's secret")[0].RefCount)
}

// The owner of a copy may skip the upload: that's possession, not a claim.
func TestInitUpload_OwnerMaySkipTheUpload(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := users(t, 1)[0]
	d.mustUpload(alice, nil, "mine")
	init, err := d.files.InitUpload(ctx, alice, dto.InitUploadRequest{
		FileName: "copy", MimeType: "a/b", Size: 4, Checksum: sum("mine"),
	})
	require.NoError(t, err)
	require.True(t, init.Deduplicated)
	_, err = d.files.ConfirmUpload(ctx, alice, dto.ConfirmUploadRequest{
		FileName: "copy", MimeType: "a/b", Size: 4, Checksum: sum("mine"),
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, objectRows(t, "mine")[0].RefCount)
}

// #4 (A7): racing confirms can't push used_storage past the limit.
func TestQuota_ConcurrentUploadsCannotExceedLimit(t *testing.T) {
	d := newDrive(t)
	alice := users(t, 1)[0]
	require.NoError(t, env.DB.Model(&models.User{}).Where("id = ?", alice).Update("storage_limit", 100).Error)

	var ok atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 12 {
		wg.Go(func() {
			<-start
			_, err := d.upload(alice, nil, fmt.Sprintf("%030d", i)) // 30 bytes each
			if err == nil {
				ok.Add(1)
				return
			}
			require.ErrorIs(t, err, ErrStorageExceeded)
		})
	}
	close(start)
	wg.Wait()
	require.EqualValues(t, 3, ok.Load(), "3 × 30 bytes fit in 100")
	require.EqualValues(t, 90, d.used(alice))
}

// #5: every file and folder operation is scoped to its owner.
func TestOwnership_AnotherUsersIDsGetNotFound(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	ids := users(t, 2)
	alice, mallory := ids[0], ids[1]
	dir := d.mkdir(alice, nil)
	file := d.mustUpload(alice, &dir, "private")

	_, err := d.files.Download(ctx, mallory, file)
	require.ErrorIs(t, err, repositories.ErrNotFound)
	require.ErrorIs(t, d.files.Delete(ctx, mallory, file), repositories.ErrNotFound)

	_, err = d.folders.Get(ctx, mallory, dir)
	require.ErrorIs(t, err, repositories.ErrNotFound)
	_, err = d.folders.ListChildren(ctx, mallory, dir)
	require.ErrorIs(t, err, repositories.ErrNotFound)
	_, err = d.folders.Rename(ctx, mallory, dir, dto.UpdateFolderRequest{Name: "pwned"})
	require.ErrorIs(t, err, repositories.ErrNotFound)
	_, err = d.folders.Create(ctx, mallory, dto.CreateFolderRequest{Name: "in", ParentFolderID: &dir})
	require.ErrorIs(t, err, repositories.ErrNotFound)
	_, err = d.files.InitUpload(ctx, mallory, dto.InitUploadRequest{
		FileName: "in", MimeType: "a/b", Size: 1, Checksum: sum("x"), FolderID: &dir,
	})
	require.ErrorIs(t, err, repositories.ErrNotFound)
	_, err = d.upload(mallory, &dir, "planted")
	require.ErrorIs(t, err, repositories.ErrNotFound)

	_, err = d.files.Download(ctx, alice, file)
	require.NoError(t, err, "alice's file is untouched")
	f, err := d.folders.Get(ctx, alice, dir)
	require.NoError(t, err)
	require.Equal(t, "dir", f.Name)
}
