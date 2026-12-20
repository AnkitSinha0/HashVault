package services

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNormalizeChecksum(t *testing.T) {
	valid := strings.Repeat("ab", 32)
	for in, want := range map[string]string{
		valid:                  valid,
		strings.ToUpper(valid): valid, // A17: one object per content, whatever the case
	} {
		got, err := normalizeChecksum(in)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	for _, bad := range []string{
		"", valid[:63], valid + "a", "0x" + valid[2:], strings.Repeat("zz", 32), " " + valid[1:],
	} {
		_, err := normalizeChecksum(bad)
		require.ErrorIs(t, err, ErrInvalidChecksum, "%q", bad)
	}
}

// A33: the object key can't be computed from the hash alone, so a client
// can't name another user's object, e.g. as an x-amz-copy-source.
func TestContentKey_NeedsTheServerSecret(t *testing.T) {
	checksum := strings.Repeat("cd", 32)
	a := &fileService{keySecret: []byte("secret-one")}
	b := &fileService{keySecret: []byte("secret-two")}

	key := a.contentKey(checksum)
	require.True(t, strings.HasPrefix(key, "objects/"))
	require.NotContains(t, key, checksum)
	require.Equal(t, key, a.contentKey(checksum), "same content, same key: dedup still works")
	require.NotEqual(t, key, b.contentKey(checksum))
	require.NotEqual(t, key, a.contentKey(strings.Repeat("ce", 32)))
}

// A1: an upload lands in the uploader's own staging area, never in another's.
func TestStagingKey_IsPerUser(t *testing.T) {
	checksum := strings.Repeat("ef", 32)
	alice, bob := uuid.New(), uuid.New()
	require.NotEqual(t, stagingKey(alice, checksum), stagingKey(bob, checksum))
	require.True(t, strings.HasPrefix(stagingKey(alice, checksum), "staging/"+alice.String()+"/"))
}

func TestChecksumBase64(t *testing.T) {
	// SHA-256 of the empty string, in both forms.
	require.Equal(t, "47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=",
		checksumBase64("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"))
}
