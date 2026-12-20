//go:build integration

package services

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/config"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/AnkitSinha0/HashVault/internal/testutil"
	appjwt "github.com/AnkitSinha0/HashVault/pkg/jwt"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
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

func testJWT() *appjwt.Manager {
	return appjwt.NewManager(strings.Repeat("k", 32), time.Minute, time.Hour)
}

func newUser(t *testing.T, email, passwordHash string) *models.User {
	t.Helper()
	u := &models.User{Name: "Test", Email: email, PasswordHash: passwordHash}
	require.NoError(t, repositories.NewUserRepository(env.DB).Create(context.Background(), u))
	return u
}

func newAuth(rdb *redis.Client) *authService {
	return &authService{users: repositories.NewUserRepository(env.DB), redis: rdb, jwt: testJWT()}
}

// brokenRedis points at a port nothing listens on: Redis is down.
func brokenRedis(t *testing.T) *redis.Client {
	t.Helper()
	c := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: 200 * time.Millisecond})
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// A9: one refresh token buys exactly one new pair, however many requests race.
func TestRefresh_ConcurrentUseSucceedsOnce(t *testing.T) {
	env.Reset(t)
	ctx := context.Background()
	svc := newAuth(env.Redis)
	user := newUser(t, "race@example.com", "hash")
	// Open the pooled connections first, so the requests really overlap.
	const n = 10
	var warm sync.WaitGroup
	for range n {
		warm.Go(func() { env.Redis.Ping(ctx) })
	}
	warm.Wait()

	for round := range 50 {
		pair, err := svc.issueTokenPair(ctx, user)
		require.NoError(t, err)

		var ok atomic.Int32
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range n {
			wg.Go(func() {
				<-start
				if _, err := svc.Refresh(ctx, pair.RefreshToken); err == nil {
					ok.Add(1)
				}
			})
		}
		close(start)
		wg.Wait()
		require.EqualValues(t, 1, ok.Load(), "round %d: times the token was accepted", round)
	}
}

func TestRefresh_ReplayIsRejected(t *testing.T) {
	env.Reset(t)
	ctx := context.Background()
	svc := newAuth(env.Redis)
	pair, err := svc.issueTokenPair(ctx, newUser(t, "replay@example.com", "hash"))
	require.NoError(t, err)

	next, err := svc.Refresh(ctx, pair.RefreshToken)
	require.NoError(t, err)
	_, err = svc.Refresh(ctx, pair.RefreshToken)
	require.ErrorIs(t, err, ErrInvalidToken)
	_, err = svc.Refresh(ctx, next.RefreshToken)
	require.NoError(t, err, "the rotated token must still work")
}

func TestRefresh_FailsClosedWhenRedisIsDown(t *testing.T) {
	_, err := newAuth(brokenRedis(t)).Refresh(context.Background(), "any")
	require.ErrorIs(t, err, ErrInvalidToken)
}

// A19: logout must not claim success while the token still works.
func TestLogout_ReportsRedisOutage(t *testing.T) {
	require.Error(t, newAuth(brokenRedis(t)).Logout(context.Background(), "any"))
}

func TestLogout_RevokesAndIsIdempotent(t *testing.T) {
	env.Reset(t)
	ctx := context.Background()
	svc := newAuth(env.Redis)
	pair, err := svc.issueTokenPair(ctx, newUser(t, "out@example.com", "hash"))
	require.NoError(t, err)

	require.NoError(t, svc.Logout(ctx, pair.RefreshToken))
	require.NoError(t, svc.Logout(ctx, pair.RefreshToken), "logging out twice is fine")
	_, err = svc.Refresh(ctx, pair.RefreshToken)
	require.ErrorIs(t, err, ErrInvalidToken)
}

// fakeGoogle answers both the token exchange and the userinfo request.
type fakeGoogle struct {
	status  int
	profile string
}

func (g fakeGoogle) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := g.status, g.profile
	if strings.Contains(r.URL.Path, "token") {
		status, body = http.StatusOK, `{"access_token":"t","token_type":"Bearer","expires_in":3600}`
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}, nil
}

func googleLogin(t *testing.T, g fakeGoogle) error {
	t.Helper()
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: g})
	svc := NewOAuthService(&config.Config{}, repositories.NewUserRepository(env.DB), env.Redis, testJWT())
	_, state, err := svc.GoogleAuthURL(ctx)
	require.NoError(t, err)
	_, err = svc.GoogleCallback(ctx, "code", state)
	return err
}

func countUsers(t *testing.T) (n int64) {
	t.Helper()
	require.NoError(t, env.DB.Model(&models.User{}).Count(&n).Error)
	return n
}

// A12: Google must vouch for the address before it identifies anyone.
func TestGoogleCallback_RejectsUnverifiedEmail(t *testing.T) {
	for name, profile := range map[string]string{
		"false":   `{"email":"victim@example.com","name":"V","verified_email":false}`,
		"missing": `{"email":"victim@example.com","name":"V"}`,
	} {
		t.Run(name, func(t *testing.T) {
			env.Reset(t)
			newUser(t, "victim@example.com", "")
			require.Error(t, googleLogin(t, fakeGoogle{200, profile}))
		})
	}
}

// A12: registration doesn't verify addresses, so an attacker can register the
// victim's email with a password first. Google login must not join them there.
func TestGoogleCallback_DoesNotLinkToPasswordAccount(t *testing.T) {
	env.Reset(t)
	newUser(t, "victim@example.com", "attacker-hash")
	require.Error(t, googleLogin(t, fakeGoogle{200, `{"email":"victim@example.com","name":"V","verified_email":true}`}))
	require.EqualValues(t, 1, countUsers(t))
}

func TestGoogleCallback_CreatesThenReusesGoogleAccount(t *testing.T) {
	env.Reset(t)
	g := fakeGoogle{200, `{"email":"new@example.com","name":"N","verified_email":true}`}
	require.NoError(t, googleLogin(t, g))
	require.NoError(t, googleLogin(t, g))
	require.EqualValues(t, 1, countUsers(t))
}

// A22: an error page or a profile without an address must not create a user.
func TestGoogleCallback_RejectsBadProfile(t *testing.T) {
	for name, g := range map[string]fakeGoogle{
		"error status": {401, `{"error":{"code":401},"email":"x@example.com","verified_email":true}`},
		"empty email":  {200, `{"name":"N","verified_email":true}`},
	} {
		t.Run(name, func(t *testing.T) {
			env.Reset(t)
			require.Error(t, googleLogin(t, g))
			require.Zero(t, countUsers(t))
		})
	}
}
