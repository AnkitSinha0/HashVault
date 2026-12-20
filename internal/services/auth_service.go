package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/dto"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/queue"
	"github.com/AnkitSinha0/HashVault/internal/repositories"
	appjwt "github.com/AnkitSinha0/HashVault/pkg/jwt"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

type AuthService interface {
	Register(ctx context.Context, req *dto.RegisterRequest) (*dto.AuthResponse, error)
	Login(ctx context.Context, req *dto.LoginRequest) (*dto.AuthResponse, error)
	Refresh(ctx context.Context, rawRefreshToken string) (*dto.AuthResponse, error)
	Logout(ctx context.Context, rawRefreshToken string) error
}

// EventPublisher sends fire-and-forget events. *queue.Publisher satisfies it;
// tests pass a no-op instead of a RabbitMQ connection.
type EventPublisher interface {
	Publish(ctx context.Context, routingKey string, payload any)
}

type authService struct {
	users     repositories.UserRepository
	redis     *redis.Client
	jwt       *appjwt.Manager
	publisher EventPublisher
}

func NewAuthService(
	users repositories.UserRepository,
	redis *redis.Client,
	jwt *appjwt.Manager,
	publisher EventPublisher,
) AuthService {
	dummyHash() // pay for it at startup, not in the first login

	return &authService{
		users:     users,
		redis:     redis,
		jwt:       jwt,
		publisher: publisher,
	}
}

func (s *authService) Register(ctx context.Context, req *dto.RegisterRequest) (*dto.AuthResponse, error) {
	// Bytes, not characters: "é" is one character and two bytes. bcrypt would
	// refuse anything longer, and older versions silently ignored the rest.
	if len(req.Password) > maxPasswordBytes {
		return nil, ErrPasswordTooLong
	}
	email := normalizeEmail(req.Email)

	// Check email uniqueness before hashing — avoids bcrypt cost on duplicates.
	if _, err := s.users.FindByEmail(ctx, email); !errors.Is(err, repositories.ErrNotFound) {
		if err == nil {
			return nil, ErrEmailTaken
		}
		return nil, fmt.Errorf("checking email: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hashing password: %w", err)
	}

	user := &models.User{
		Name:         req.Name,
		Email:        email,
		PasswordHash: string(hash),
	}
	// The check above is only the cheap path. Two signups for one address can
	// both pass it; the unique index decides, and the loser gets 409, not 500.
	if err := s.users.Create(ctx, user); err != nil {
		if errors.Is(err, repositories.ErrDuplicate) {
			return nil, ErrEmailTaken
		}
		return nil, fmt.Errorf("creating user: %w", err)
	}

	resp, err := s.issueTokenPair(ctx, user)
	if err != nil {
		return nil, err
	}

	// Fire-and-forget — registration succeeds even if the queue is down.
	s.publisher.Publish(ctx, queue.EventWelcomeEmail, queue.WelcomeEmailPayload{
		UserID: user.ID.String(),
		Name:   user.Name,
		Email:  user.Email,
	})

	return resp, nil
}

func (s *authService) Login(ctx context.Context, req *dto.LoginRequest) (*dto.AuthResponse, error) {
	user, err := s.users.FindByEmail(ctx, normalizeEmail(req.Email))
	if err != nil && !errors.Is(err, repositories.ErrNotFound) {
		return nil, fmt.Errorf("finding user: %w", err)
	}

	// Every refusal costs one bcrypt comparison, so the response time doesn't
	// tell an unknown address, a Google-only account and a wrong password apart.
	hash := dummyHash()
	if err == nil && user.PasswordHash != "" {
		hash = []byte(user.PasswordHash)
	}
	match := bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) == nil
	if err != nil || user.PasswordHash == "" || len(req.Password) > maxPasswordBytes || !match {
		return nil, ErrInvalidCredentials
	}

	return s.issueTokenPair(ctx, user)
}

func (s *authService) Refresh(ctx context.Context, rawToken string) (*dto.AuthResponse, error) {
	key := refreshKey(rawToken)

	// GETDEL reads and removes the token as one command, so of any number of
	// concurrent requests with the same token, exactly one gets the user ID.
	// With GET then DEL, every request that read before the first DEL won.
	userIDStr, err := s.redis.GetDel(ctx, key).Result()
	if err != nil {
		// redis.Nil means token not found (expired or already rotated). Any
		// other Redis error is also a refusal: refresh fails closed.
		return nil, ErrInvalidToken
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, ErrInvalidToken
	}

	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("finding user: %w", err)
	}

	return s.issueTokenPair(ctx, user)
}

// Logout revokes the refresh token. If Redis can't confirm the delete, the
// token may still work, so the caller must be told rather than shown success.
// Deleting a token that is already gone is not an error.
func (s *authService) Logout(ctx context.Context, rawToken string) error {
	if err := s.redis.Del(ctx, refreshKey(rawToken)).Err(); err != nil {
		return fmt.Errorf("%w: revoking refresh token: %w", ErrUnavailable, err)
	}
	return nil
}

// issueTokenPair generates a JWT access token and a random refresh token,
// stores the refresh token hash in Redis, and returns the auth response.
func (s *authService) issueTokenPair(ctx context.Context, user *models.User) (*dto.AuthResponse, error) {
	accessToken, err := s.jwt.GenerateAccessToken(user.ID, user.Email)
	if err != nil {
		return nil, fmt.Errorf("generating access token: %w", err)
	}

	rawRefresh, err := s.jwt.GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("generating refresh token: %w", err)
	}

	if err := s.redis.Set(ctx, refreshKey(rawRefresh), user.ID.String(), s.jwt.RefreshTTL()).Err(); err != nil {
		return nil, fmt.Errorf("storing refresh token: %w", err)
	}

	return &dto.AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		User: dto.UserDTO{
			ID:           user.ID,
			Name:         user.Name,
			Email:        user.Email,
			StorageLimit: user.StorageLimit,
			UsedStorage:  user.UsedStorage,
		},
	}, nil
}

// maxPasswordBytes is the most bcrypt reads.
const maxPasswordBytes = 72

// dummyHash is compared against when there is no real hash to check, so a
// refusal takes as long as a wrong password. Made once, at the same cost.
var dummyHash = sync.OnceValue(func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("no account has this password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return h
})

// normalizeEmail makes Alice@Example.com and alice@example.com one account.
// Strictly the part before @ may be case-sensitive, but no real provider
// treats it so, and two accounts for one mailbox are worse.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// refreshKey hashes the raw token so the plaintext is never stored in Redis.
// Key format: refresh_token:{sha256hex}
func refreshKey(rawToken string) string {
	h := sha256.Sum256([]byte(rawToken))
	return "refresh_token:" + hex.EncodeToString(h[:])
}

// Ensure the compiler catches drift between interface and struct.
var _ AuthService = (*authService)(nil)

// Keep time import used via jwt TTL internals.
var _ = time.Second
