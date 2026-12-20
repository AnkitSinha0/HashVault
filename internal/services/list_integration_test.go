//go:build integration

package services

import (
	"context"
	"fmt"
	"sort"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func listAll(t *testing.T, d *drive, user uuid.UUID, folder *uuid.UUID, limit int) (names []string, pages int) {
	t.Helper()
	cursor := ""
	for {
		page, err := d.files.List(context.Background(), user, folder, cursor, limit)
		require.NoError(t, err)
		pages++
		for _, f := range page.Files {
			names = append(names, f.FileName)
		}
		if page.NextCursor == "" {
			return names, pages
		}
		require.Len(t, page.Files, limit, "only the last page may be short")
		cursor = page.NextCursor
	}
}

func uploadNamed(t *testing.T, d *drive, user uuid.UUID, folder *uuid.UUID, name string) uuid.UUID {
	t.Helper()
	id := d.mustUpload(user, folder, name+" bytes")
	require.NoError(t, env.DB.Model(&models.File{}).Where("id = ?", id).Update("file_name", name).Error)
	return id
}

// A23: there was no way to list files at all.
func TestList_PagesThroughAFolderInNameOrder(t *testing.T) {
	d := newDrive(t)
	alice := users(t, 1)[0]
	dir := d.mkdir(alice, nil)
	var want []string
	for i := range 7 {
		name := fmt.Sprintf("file-%d", (i*5)%7) // inserted out of order
		uploadNamed(t, d, alice, &dir, name)
		want = append(want, name)
	}
	// A second "file-2" makes the 3rd and 4th entries share a name, so with
	// pages of 3 they straddle a page boundary: only the ID keeps them apart.
	uploadNamed(t, d, alice, &dir, "file-2")
	want = append(want, "file-2")
	sort.Strings(want)
	uploadNamed(t, d, alice, nil, "at-the-root")

	got, pages := listAll(t, d, alice, &dir, 3)
	require.Equal(t, want, got)
	require.Equal(t, 3, pages)

	root, _ := listAll(t, d, alice, nil, 100)
	require.Equal(t, []string{"at-the-root"}, root)
}

func TestList_PageSizes(t *testing.T) {
	d := newDrive(t)
	alice := users(t, 1)[0]
	for i := range 3 {
		uploadNamed(t, d, alice, nil, fmt.Sprintf("f%d", i))
	}
	page, err := d.files.List(context.Background(), alice, nil, "", 0)
	require.NoError(t, err)
	require.Len(t, page.Files, 3, "0 means the default size")
	require.Empty(t, page.NextCursor)
	page, err = d.files.List(context.Background(), alice, nil, "", 3)
	require.NoError(t, err)
	require.Empty(t, page.NextCursor, "exactly one full page has no next page")
	require.EqualValues(t, len("f0 bytes"), page.Files[0].Size)
}

func TestList_DeletedFilesAreNotListed(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := users(t, 1)[0]
	gone := uploadNamed(t, d, alice, nil, "gone")
	uploadNamed(t, d, alice, nil, "kept")
	require.NoError(t, d.files.Delete(ctx, alice, gone))
	names, _ := listAll(t, d, alice, nil, 10)
	require.Equal(t, []string{"kept"}, names)
}

func TestList_IsScopedToTheOwner(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	ids := users(t, 2)
	alice, mallory := ids[0], ids[1]
	dir := d.mkdir(alice, nil)
	uploadNamed(t, d, alice, &dir, "private")
	uploadNamed(t, d, alice, nil, "also-private")

	_, err := d.files.List(ctx, mallory, &dir, "", 10)
	require.ErrorIs(t, err, repositories.ErrNotFound)
	page, err := d.files.List(ctx, mallory, nil, "", 10)
	require.NoError(t, err)
	require.Empty(t, page.Files, "mallory's own root is empty")

	// A cursor made from alice's file only says where to continue.
	first, err := d.files.List(ctx, alice, nil, "", 1)
	require.NoError(t, err)
	page, err = d.files.List(ctx, mallory, nil, encodeCursor(repositories.PageCursor{Name: "", ID: first.Files[0].ID}), 10)
	require.NoError(t, err)
	require.Empty(t, page.Files)
}

func TestList_RejectsBadCursors(t *testing.T) {
	d, ctx := newDrive(t), context.Background()
	alice := users(t, 1)[0]
	for _, bad := range []string{"%%%", "bm90LWEtdXVpZDp4", "bm8tY29sb24"} {
		_, err := d.files.List(ctx, alice, nil, bad, 10)
		require.ErrorIs(t, err, ErrInvalidCursor, bad)
	}
	_ = dto.FileListResponse{}
}
