package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/egortujmukov/luna/internal/models"
	"github.com/egortujmukov/luna/internal/service"
)

// AuthHandler handles authentication endpoints.
type AuthHandler struct {
	authSvc service.AuthService
}

// NewAuthHandler wires the handler with its service dependency.
func NewAuthHandler(authSvc service.AuthService) *AuthHandler {
	return &AuthHandler{authSvc: authSvc}
}

// Register godoc
//
//	POST /api/v1/register
//	Body: CreateUserRequest
//	201 → UserResponse | 400 bad request | 409 duplicate email | 500 internal
func (h *AuthHandler) Register(c *gin.Context) {
	var req models.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.authSvc.Register(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrEmailTaken):
			Error(c, http.StatusConflict, "email already registered")
		default:
			slog.Error("register", "err", err)
			Error(c, http.StatusInternalServerError, "registration failed")
		}
		return
	}

	Success(c, http.StatusCreated, user)
}

// Login godoc
//
//	POST /api/v1/login
//	Body: LoginRequest
//	200 → LoginResponse | 400 bad request | 401 invalid credentials | 500 internal
func (h *AuthHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.authSvc.Login(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			Error(c, http.StatusUnauthorized, "invalid email or password")
		default:
			slog.Error("login", "err", err)
			Error(c, http.StatusInternalServerError, "login failed")
		}
		return
	}

	Success(c, http.StatusOK, resp)
}
