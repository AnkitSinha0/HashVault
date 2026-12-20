//go:build integration

package repositories

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var env *testutil.Env

func TestMain(m *testing.M) {
	e, stop, err := testutil.Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration environment:", err)
		os.Exit(1)
	}
	env = e
	code := m.Run()
	stop()
	os.Exit(code)
}

// fileOf stores one file for a new user and returns both IDs.
func fileOf(t *testing.T, email string) (userID, fileID uuid.UUID) {
	t.Helper()
	u := &models.User{Name: "U", Email: email, PasswordHash: "h"}
	require.NoError(t, env.DB.Create(u).Error)
	obj := &models.StorageObject{Checksum: fmt.Sprintf("%064x", time.Now().UnixNano()), S3Key: "k", Size: 1, RefCount: 1}
	require.NoError(t, env.DB.Create(obj).Error)
	f := &models.File{UserID: u.ID, StorageObjectID: obj.ID, FileName: "f", MimeType: "a/b"}
	require.NoError(t, env.DB.Create(f).Error)
	return u.ID, f.ID
}

// A31: nobody can create, list or delete links on someone else's file.
func TestShareLinks_AreScopedToTheFileOwner(t *testing.T) {
	env.Reset(t)
	ctx := context.Background()
	repo := NewShareLinkRepository(env.DB)
	alice, alicesFile := fileOf(t, "a@example.com")
	mallory, _ := fileOf(t, "m@example.com")

	require.ErrorIs(t, repo.Create(ctx, mallory, &models.ShareLink{FileID: alicesFile, Token: "stolen"}), ErrNotFound)
	_, err := repo.FindByToken(ctx, "stolen")
	require.ErrorIs(t, err, ErrNotFound, "no link was made")

	link := &models.ShareLink{FileID: alicesFile, Token: "alices-token"}
	require.NoError(t, repo.Create(ctx, alice, link))

	links, err := repo.ListByFileID(ctx, mallory, alicesFile)
	require.NoError(t, err)
	require.Empty(t, links)
	require.ErrorIs(t, repo.Delete(ctx, mallory, link.ID), ErrNotFound)

	links, err = repo.ListByFileID(ctx, alice, alicesFile)
	require.NoError(t, err)
	require.Len(t, links, 1)
	require.NoError(t, repo.Delete(ctx, alice, link.ID))
}

func TestShareLinks_TokenStopsWorking(t *testing.T) {
	env.Reset(t)
	ctx := context.Background()
	repo := NewShareLinkRepository(env.DB)
	alice, file := fileOf(t, "a@example.com")

	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	require.NoError(t, repo.Create(ctx, alice, &models.ShareLink{FileID: file, Token: "expired", ExpiresAt: &past}))
	require.NoError(t, repo.Create(ctx, alice, &models.ShareLink{FileID: file, Token: "valid", ExpiresAt: &future}))
	require.NoError(t, repo.Create(ctx, alice, &models.ShareLink{FileID: file, Token: "forever"}))

	_, err := repo.FindByToken(ctx, "expired")
	require.ErrorIs(t, err, ErrNotFound)
	for _, token := range []string{"valid", "forever"} {
		_, err := repo.FindByToken(ctx, token)
		require.NoError(t, err, token)
	}
	require.ErrorIs(t, repo.Create(ctx, alice, &models.ShareLink{FileID: file, Token: "valid"}), ErrDuplicate)

	require.NoError(t, NewFileRepository(env.DB).Delete(ctx, file, alice))
	_, err = repo.FindByToken(ctx, "forever")
	require.ErrorIs(t, err, ErrNotFound, "a deleted file's links stop working")
	require.ErrorIs(t, repo.Create(ctx, alice, &models.ShareLink{FileID: file, Token: "late"}), ErrNotFound)
}
