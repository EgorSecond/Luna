package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/egortujmukov/luna/internal/handler"
	testmocks "github.com/egortujmukov/luna/internal/mocks"
	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/service"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func setupAuthRouter(authSvc *testmocks.MockAuthService) *gin.Engine {
	r := gin.New()
	h := handler.NewAuthHandler(authSvc)
	r.POST("/register", h.Register)
	r.POST("/login", h.Login)
	return r
}

// ── Register ──────────────────────────────────────────────────────────────────

func TestRegisterHandler_Success(t *testing.T) {
	authSvc := new(testmocks.MockAuthService)
	r := setupAuthRouter(authSvc)

	now := time.Now()
	authSvc.On("Register", mock.Anything, models.CreateUserRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "password123",
	}).Return(&models.UserResponse{
		ID:        1,
		Username:  "alice",
		Email:     "alice@example.com",
		CreatedAt: now,
	}, nil)

	body, _ := json.Marshal(map[string]string{
		"username": "alice",
		"email":    "alice@example.com",
		"password": "password123",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Nil(t, resp["error"])
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "alice", data["username"])

	authSvc.AssertExpectations(t)
}

func TestRegisterHandler_InvalidBody(t *testing.T) {
	authSvc := new(testmocks.MockAuthService)
	r := setupAuthRouter(authSvc)

	// Missing required fields
	body, _ := json.Marshal(map[string]string{"username": "x"})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotNil(t, resp["error"])

	authSvc.AssertNotCalled(t, "Register")
}

// ── Login ─────────────────────────────────────────────────────────────────────

func TestLoginHandler_Success(t *testing.T) {
	authSvc := new(testmocks.MockAuthService)
	r := setupAuthRouter(authSvc)

	now := time.Now().Add(time.Hour)
	authSvc.On("Login", mock.Anything, models.LoginRequest{
		Email:    "alice@example.com",
		Password: "password123",
	}).Return(&models.LoginResponse{
		Token:     "jwt.token.here",
		ExpiresAt: now,
		User:      models.UserResponse{ID: 1, Username: "alice", Email: "alice@example.com"},
	}, nil)

	body, _ := json.Marshal(map[string]string{
		"email":    "alice@example.com",
		"password": "password123",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/login", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Nil(t, resp["error"])
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "jwt.token.here", data["token"])

	authSvc.AssertExpectations(t)
}

func TestLoginHandler_WrongCredentials(t *testing.T) {
	authSvc := new(testmocks.MockAuthService)
	r := setupAuthRouter(authSvc)

	authSvc.On("Login", mock.Anything, models.LoginRequest{
		Email:    "alice@example.com",
		Password: "bad",
	}).Return(nil, service.ErrInvalidCredentials)

	body, _ := json.Marshal(map[string]string{
		"email":    "alice@example.com",
		"password": "bad",
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/login", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotNil(t, resp["error"])

	authSvc.AssertExpectations(t)
}
