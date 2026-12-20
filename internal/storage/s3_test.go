package storage

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/stretchr/testify/require"
)

func presignedHosts(t *testing.T, endpoint, public string) (put, get string) {
	t.Helper()
	cfg := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("id", "secret", "")}
	c := &S3Client{presign: newPresigner(cfg, endpoint, public), bucket: "hashvault"}
	ctx := context.Background()

	p, err := c.PresignPutURL(ctx, "staging/u/abc", 5, "47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=", time.Minute)
	require.NoError(t, err)
	g, err := c.PresignGetURL(ctx, "objects/abc", "a.txt", time.Minute)
	require.NoError(t, err)
	pu, err := url.Parse(p)
	require.NoError(t, err)
	gu, err := url.Parse(g)
	require.NoError(t, err)
	return pu.Scheme + "://" + pu.Host, gu.Scheme + "://" + gu.Host
}

// A24: URLs are signed for the address clients can reach.
func TestPresign_UsesThePublicEndpoint(t *testing.T) {
	put, get := presignedHosts(t, "http://minio:9000", "https://files.example.com")
	require.Equal(t, "https://files.example.com", put)
	require.Equal(t, "https://files.example.com", get)
}

func TestPresign_DefaultsToTheAPIsEndpoint(t *testing.T) {
	put, get := presignedHosts(t, "http://localhost:9000", "")
	require.Equal(t, "http://localhost:9000", put)
	require.Equal(t, "http://localhost:9000", get)
}
