package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/egortujmukov/luna/internal/config"
	testmocks "github.com/egortujmukov/luna/internal/mocks"
	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/repository"
	"github.com/egortujmukov/luna/internal/service"
)

var testJWTCfg = config.JWTConfig{
	Secret:     "test-secret-32-bytes-long-enough!",
	Expiration: time.Hour,
}

func newAuthSvc(userRepo *testmocks.MockUserRepository) service.AuthService {
	return service.NewAuthService(userRepo, testJWTCfg)
}

// ── Register ──────────────────────────────────────────────────────────────────

func TestRegister_Success(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	svc := newAuthSvc(userRepo)

	req := models.CreateUserRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "password123",
	}

	userRepo.On("Create", mock.Anything, mock.MatchedBy(func(u *models.User) bool {
		return u.Username == "alice" && u.Email == "alice@example.com"
	})).Return(nil).Run(func(args mock.Arguments) {
		u := args.Get(1).(*models.User)
		u.ID = 1
		u.CreatedAt = time.Now()
		u.UpdatedAt = time.Now()
	})

	resp, err := svc.Register(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), resp.ID)
	assert.Equal(t, "alice", resp.Username)
	assert.Equal(t, "alice@example.com", resp.Email)

	userRepo.AssertExpectations(t)
}

func TestRegister_DuplicateEmail(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	svc := newAuthSvc(userRepo)

	req := models.CreateUserRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "password123",
	}

	userRepo.On("Create", mock.Anything, mock.AnythingOfType("*models.User")).
		Return(repository.ErrDuplicate)

	_, err := svc.Register(context.Background(), req)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrEmailTaken))

	userRepo.AssertExpectations(t)
}

// ── Login ─────────────────────────────────────────────────────────────────────

func TestLogin_Success(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	svc := newAuthSvc(userRepo)

	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), 4)
	stored := &models.User{
		ID:           42,
		Username:     "alice",
		Email:        "alice@example.com",
		PasswordHash: string(hash),
	}

	userRepo.On("GetByEmail", mock.Anything, "alice@example.com").Return(stored, nil)

	resp, err := svc.Login(context.Background(), models.LoginRequest{
		Email:    "alice@example.com",
		Password: "password123",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Token)
	assert.Equal(t, uint64(42), resp.User.ID)

	userRepo.AssertExpectations(t)
}

func TestLogin_WrongPassword(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	svc := newAuthSvc(userRepo)

	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), 4)
	stored := &models.User{
		ID:           1,
		Email:        "alice@example.com",
		PasswordHash: string(hash),
	}

	userRepo.On("GetByEmail", mock.Anything, "alice@example.com").Return(stored, nil)

	_, err := svc.Login(context.Background(), models.LoginRequest{
		Email:    "alice@example.com",
		Password: "wrong",
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrInvalidCredentials))

	userRepo.AssertExpectations(t)
}

func TestLogin_UserNotFound(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	svc := newAuthSvc(userRepo)

	userRepo.On("GetByEmail", mock.Anything, "nobody@example.com").
		Return(nil, repository.ErrNotFound)

	_, err := svc.Login(context.Background(), models.LoginRequest{
		Email:    "nobody@example.com",
		Password: "anything",
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrInvalidCredentials))

	userRepo.AssertExpectations(t)
}

// ── ValidateToken ─────────────────────────────────────────────────────────────

func TestValidateToken_Valid(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	svc := newAuthSvc(userRepo)

	hash, _ := bcrypt.GenerateFromPassword([]byte("pass"), 4)
	stored := &models.User{ID: 7, Email: "bob@example.com", PasswordHash: string(hash)}
	userRepo.On("GetByEmail", mock.Anything, "bob@example.com").Return(stored, nil)

	loginResp, err := svc.Login(context.Background(), models.LoginRequest{
		Email:    "bob@example.com",
		Password: "pass",
	})
	require.NoError(t, err)

	claims, err := svc.ValidateToken(loginResp.Token)
	require.NoError(t, err)
	assert.Equal(t, uint64(7), claims.UserID)
	assert.Equal(t, "bob@example.com", claims.Email)
}

func TestValidateToken_Expired(t *testing.T) {
	userRepo := new(testmocks.MockUserRepository)
	expiredCfg := config.JWTConfig{
		Secret:     testJWTCfg.Secret,
		Expiration: -time.Second, // already expired
	}
	svc := service.NewAuthService(userRepo, expiredCfg)

	hash, _ := bcrypt.GenerateFromPassword([]byte("pass"), 4)
	stored := &models.User{ID: 1, Email: "x@example.com", PasswordHash: string(hash)}
	userRepo.On("GetByEmail", mock.Anything, "x@example.com").Return(stored, nil)

	loginResp, err := svc.Login(context.Background(), models.LoginRequest{
		Email:    "x@example.com",
		Password: "pass",
	})
	require.NoError(t, err)

	_, err = svc.ValidateToken(loginResp.Token)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrInvalidToken))
}
