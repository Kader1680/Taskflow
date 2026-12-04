package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"taskflow/api/internal/auth"
)

var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authResponse struct {
	Token string `json:"token"`
	User  struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !emailRegex.MatchString(req.Email) {
		writeError(w, http.StatusBadRequest, "invalid email address")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		h.Logger.Error("hash_password_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	var userID string
	err = h.DB.QueryRow(r.Context(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		req.Email, hash,
	).Scan(&userID)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "an account with that email already exists")
			return
		}
		h.Logger.Error("insert_user_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	token, err := auth.GenerateToken(userID, h.Cfg.JWTSecret, h.Cfg.JWTExpiry)
	if err != nil {
		h.Logger.Error("generate_token_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	resp := authResponse{Token: token}
	resp.User.ID = userID
	resp.User.Email = req.Email
	writeJSON(w, http.StatusCreated, resp)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	var userID, passwordHash string
	err := h.DB.QueryRow(r.Context(),
		`SELECT id, password_hash FROM users WHERE email = $1`, req.Email,
	).Scan(&userID, &passwordHash)

	if errors.Is(err, pgx.ErrNoRows) {
		// Deliberately identical error to "wrong password" below, so the
		// API never leaks whether an email address has an account.
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	} else if err != nil {
		h.Logger.Error("query_user_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}

	ok, err := auth.VerifyPassword(req.Password, passwordHash)
	if err != nil || !ok {
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	token, err := auth.GenerateToken(userID, h.Cfg.JWTSecret, h.Cfg.JWTExpiry)
	if err != nil {
		h.Logger.Error("generate_token_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	resp := authResponse{Token: token}
	resp.User.ID = userID
	resp.User.Email = req.Email
	writeJSON(w, http.StatusOK, resp)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
