package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
)

type authHandler struct {
	service *auth.Service
}

func (h authHandler) register(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		writeError(w, http.StatusServiceUnavailable, codeUnavailable, "database not configured")
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &request, 4*1024, "email", "password") {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	user, err := h.service.Register(ctx, request.Email, request.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, codeInvalidInput, err.Error())
	case errors.Is(err, auth.ErrEmailTaken):
		writeError(w, http.StatusConflict, codeEmailTaken, "email already registered")
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		writeError(w, http.StatusServiceUnavailable, codeUnavailable, "registration temporarily unavailable")
	case err != nil:
		// Avoid logging request bodies, passwords, hashes or SQL error details.
		requestLogger(ctx).Error("account registration failed")
		writeError(w, http.StatusInternalServerError, codeInternal, "could not register account")
	default:
		writeJSON(w, http.StatusCreated, user)
	}
}

func (h authHandler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.service == nil {
		writeError(w, http.StatusServiceUnavailable, codeUnavailable, "database not configured")
		return
	}
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &request, 4*1024, "email", "password") {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	token, err := h.service.Login(ctx, request.Email, request.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, codeInvalidCredentials, "invalid email or password")
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		writeError(w, http.StatusServiceUnavailable, codeUnavailable, "login temporarily unavailable")
	case err != nil:
		requestLogger(ctx).Error("account login failed")
		writeError(w, http.StatusInternalServerError, codeInternal, "could not log in")
	default:
		writeJSON(w, http.StatusOK, token)
	}
}
