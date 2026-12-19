# DocSign

Server-rendered Go + Templ + HTMX + PostgreSQL document signing application.

## Features
- Accounts with bcrypt password hashing, Postgres-backed sessions, and double-submit CSRF protection.
- Safe document upload (10 MB limit, magic-byte MIME validation, SHA-256 hashing, UUID storage keys, integrity check on download/sign).
- Token-based signing links (`/sign/{token}`) requiring no account.
- Append-only `audit_events` table protected by a PostgreSQL `BEFORE UPDATE OR DELETE` trigger.
- HTMX interactions: live document search, add/remove signers, audit trail refresh, and shared folder member management.
- Custom feature (**Shared Folders**): create folders, share with other accounts by email, and collaborate on documents (`migrations/000002_shared_folders.sql`, `queries/folders.sql`, `internal/handler/folders.go`, `internal/templates/folders.templ`).

## Local Development
1. Start PostgreSQL and create database `docsign`.
2. Copy `.env.example` to `.env` (or export `DATABASE_URL`).
3. Generate code (if editing `.sql` or `.templ` files):
   ```sh
   sqlc generate
   templ generate
   ```
4. Run the server (migrations apply automatically on startup):
   ```sh
   go run ./cmd/server
   ```

## Container Deployment
```sh
docker compose up --build
```
Health check: `GET /health`



cd c:\Users\dhiaa\OneDrive\Desktop\server



$env:DATABASE_URL = "postgres://postgres:YOUR_PASSWORD@localhost:5432/docsign?sslmode=disable"
$env:PORT = "8080"
$env:STORAGE_DIR = "./data/uploads"
$env:BASE_URL = "http://localhost:8080"
$env:SECURE_COOKIE = "false"






& "$env:USERPROFILE\go\bin\sqlc.exe" generate
& "$env:USERPROFILE\go\bin\templ.exe" generate