package handler

import (
	"context"
	"net"
	"net/http"
	"strings"

	"docsign/internal/config"
	"docsign/internal/db"
	"docsign/internal/storage"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	Pool  *pgxpool.Pool
	Q     *db.Queries
	Store *storage.Store
	Cfg   config.Config
}

func (a *App) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

func (a *App) Health(w http.ResponseWriter, r *http.Request) {
	if err := a.Pool.Ping(r.Context()); err != nil {
		http.Error(w, "db unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (a *App) audit(ctx context.Context, docID pgtype.UUID, actorType, actorLabel, action, details string, r *http.Request) {
	_, _ = a.Q.CreateAuditEvent(ctx, db.CreateAuditEventParams{
		DocumentID: docID,
		ActorType:  actorType,
		ActorLabel: actorLabel,
		Action:     action,
		Details:    details,
		IpAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
	})
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	err := u.Scan(strings.TrimSpace(s))
	return u, err
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if ip, _, _ := strings.Cut(xff, ","); strings.TrimSpace(ip) != "" {
			return strings.TrimSpace(ip)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
