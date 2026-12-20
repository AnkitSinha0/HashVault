//go:build integration

package services

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	"github.com/stretchr/testify/require"
)

type nopPublisher struct{}

func (nopPublisher) Publish(context.Context, string, any) {}

func newAccounts() AuthService {
	return NewAuthService(repositories.NewUserRepository(env.DB), env.Redis, testJWT(), nopPublisher{})
}

func register(svc AuthService, email, password string) error {
	_, err := svc.Register(context.Background(), &dto.RegisterRequest{Name: "Test", Email: email, Password: password})
	return err
}

func login(svc AuthService, email, password string) error {
	_, err := svc.Login(context.Background(), &dto.LoginRequest{Email: email, Password: password})
	return err
}

// A20: two signups racing for one address used to give 500s instead of 409.
func TestRegister_ConcurrentSameEmail(t *testing.T) {
	env.Reset(t)
	svc := newAccounts()
	const n = 10
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { <-start; errs[i] = register(svc, "race@example.com", "correct-horse-9") })
	}
	close(start)
	wg.Wait()

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		require.ErrorIs(t, err, ErrEmailTaken)
	}
	require.Equal(t, 1, ok)
}

// A20: Alice@Example.com and alice@example.com are one mailbox, so one account.
func TestRegister_EmailIsCaseInsensitive(t *testing.T) {
	env.Reset(t)
	svc := newAccounts()
	require.NoError(t, register(svc, "Alice@Example.com", "correct-horse-9"))
	require.ErrorIs(t, register(svc, "alice@example.com", "correct-horse-9"), ErrEmailTaken)
	require.NoError(t, login(svc, "ALICE@EXAMPLE.COM", "correct-horse-9"))
	require.NoError(t, login(svc, " alice@example.com ", "correct-horse-9"))
}

// A20: bcrypt only reads 72 bytes. A longer password must be refused clearly,
// not fail as a 500. Counted in bytes: 25 × "é" is 25 characters but 50 bytes.
func TestRegister_PasswordLimitIsInBytes(t *testing.T) {
	env.Reset(t)
	svc := newAccounts()
	require.ErrorIs(t, register(svc, "long@example.com", strings.Repeat("a", 73)), ErrPasswordTooLong)
	require.ErrorIs(t, register(svc, "long@example.com", strings.Repeat("é", 37)), ErrPasswordTooLong)
	require.NoError(t, register(svc, "long@example.com", strings.Repeat("é", 36)))
	require.ErrorIs(t, login(svc, "long@example.com", strings.Repeat("é", 37)), ErrInvalidCredentials)
}

func medianLogin(svc AuthService, email string) time.Duration {
	var d []time.Duration
	for range 7 {
		start := time.Now()
		_ = login(svc, email, "wrong-password-1")
		d = append(d, time.Since(start))
	}
	slices.Sort(d)
	return d[len(d)/2]
}

// A20: an unknown address used to answer in ~4 ms and a known one in ~110 ms
// (bcrypt), so response time revealed who has an account.
func TestLogin_TimingDoesNotRevealAccounts(t *testing.T) {
	env.Reset(t)
	svc := newAccounts()
	require.NoError(t, register(svc, "known@example.com", "correct-horse-9"))
	newUser(t, "google-only@example.com", "") // signed up with Google, no password

	known := medianLogin(svc, "known@example.com")
	for _, email := range []string{"nobody@example.com", "google-only@example.com"} {
		other := medianLogin(svc, email)
		require.Greater(t, other, known/2, "%s answered in %v, a known account in %v", email, other, known)
	}
}
