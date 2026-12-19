package handler

import (
	"errors"
	"net/http"
	"strings"

	"docsign/internal/auth"
	"docsign/internal/db"
	"docsign/internal/templates"

	"github.com/jackc/pgx/v5/pgconn"
)

func (a *App) ShowLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserFromContext(r.Context()); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, r, http.StatusOK, templates.LoginPage("", ""))
}

func (a *App) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.render(w, r, http.StatusBadRequest, templates.LoginPage("", "Invalid form submission."))
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	password := r.FormValue("password")

	user, err := a.Q.GetUserByEmail(r.Context(), email)
	if err != nil || !auth.VerifyPassword(user.PasswordHash, password) {
		a.render(w, r, http.StatusUnauthorized, templates.LoginPage(email, "Invalid email or password."))
		return
	}

	raw, expires, err := auth.CreateSession(r.Context(), a.Q, user.ID)
	if err != nil {
		http.Error(w, "could not create session", http.StatusInternalServerError)
		return
	}
	auth.SetSessionCookie(w, raw, expires, a.Cfg.SecureCookie)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) ShowRegister(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.UserFromContext(r.Context()); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	a.render(w, r, http.StatusOK, templates.RegisterPage("", "", ""))
}

func (a *App) Register(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.render(w, r, http.StatusBadRequest, templates.RegisterPage("", "", "Invalid form submission."))
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	password := r.FormValue("password")

	if name == "" || email == "" || len(password) < 8 {
		a.render(w, r, http.StatusUnprocessableEntity, templates.RegisterPage(name, email, "Name, email, and a password of at least 8 characters are required."))
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	user, err := a.Q.CreateUser(r.Context(), db.CreateUserParams{
		Email:        email,
		Name:         name,
		PasswordHash: hash,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			a.render(w, r, http.StatusConflict, templates.RegisterPage(name, email, "An account with that email already exists."))
			return
		}
		http.Error(w, "could not create account", http.StatusInternalServerError)
		return
	}

	raw, expires, err := auth.CreateSession(r.Context(), a.Q, user.ID)
	if err != nil {
		http.Error(w, "could not create session", http.StatusInternalServerError)
		return
	}
	auth.SetSessionCookie(w, raw, expires, a.Cfg.SecureCookie)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil && c.Value != "" {
		_ = a.Q.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	auth.ClearSessionCookie(w, a.Cfg.SecureCookie)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
