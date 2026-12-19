package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"docsign/internal/auth"
	"docsign/internal/config"
	"docsign/internal/db"
	"docsign/internal/handler"
	"docsign/internal/storage"
	"docsign/migrations"
	"docsign/static"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool, migrations.Files); err != nil {
		log.Fatalf("migrate db: %v", err)
	}

	store, err := storage.New(cfg.StorageDir)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}

	queries := db.New(pool)
	app := &handler.App{Pool: pool, Q: queries, Store: store, Cfg: cfg}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.Files)))
	mux.HandleFunc("GET /health", app.Health)

	mux.HandleFunc("GET /login", app.ShowLogin)
	mux.HandleFunc("POST /login", app.Login)
	mux.HandleFunc("GET /register", app.ShowRegister)
	mux.HandleFunc("POST /register", app.Register)
	mux.HandleFunc("POST /logout", app.Logout)

	mux.HandleFunc("GET /sign/{token}", app.ShowSigning)
	mux.HandleFunc("GET /sign/{token}/download", app.DownloadForSigner)
	mux.HandleFunc("POST /sign/{token}", app.SubmitSignature)

	mux.Handle("GET /{$}", auth.RequireUser(http.HandlerFunc(app.Dashboard)))
	mux.Handle("GET /documents", auth.RequireUser(http.HandlerFunc(app.Dashboard)))
	mux.Handle("POST /documents", auth.RequireUser(http.HandlerFunc(app.UploadDocument)))
	mux.Handle("GET /documents/{id}", auth.RequireUser(http.HandlerFunc(app.DocumentDetail)))
	mux.Handle("GET /documents/{id}/download", auth.RequireUser(http.HandlerFunc(app.DownloadDocument)))
	mux.Handle("POST /documents/{id}/folder", auth.RequireUser(http.HandlerFunc(app.MoveDocumentFolder)))
	mux.Handle("POST /documents/{id}/signers", auth.RequireUser(http.HandlerFunc(app.InviteSigner)))
	mux.Handle("DELETE /documents/{id}/signers/{signerId}", auth.RequireUser(http.HandlerFunc(app.RemoveSigner)))
	mux.Handle("GET /documents/{id}/audit", auth.RequireUser(http.HandlerFunc(app.AuditPartial)))

	mux.Handle("GET /folders", auth.RequireUser(http.HandlerFunc(app.ListFolders)))
	mux.Handle("POST /folders", auth.RequireUser(http.HandlerFunc(app.CreateFolder)))
	mux.Handle("GET /folders/{id}", auth.RequireUser(http.HandlerFunc(app.FolderDetail)))
	mux.Handle("POST /folders/{id}/members", auth.RequireUser(http.HandlerFunc(app.AddFolderMember)))
	mux.Handle("DELETE /folders/{id}/members/{userId}", auth.RequireUser(http.HandlerFunc(app.RemoveFolderMember)))

	root := auth.CSRF(cfg.SecureCookie)(auth.Authenticate(queries)(mux))
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
