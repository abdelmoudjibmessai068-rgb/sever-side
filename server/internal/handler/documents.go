package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"docsign/internal/auth"
	"docsign/internal/db"
	"docsign/internal/storage"
	"docsign/internal/templates"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func (a *App) Dashboard(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	docs, err := a.Q.ListDocumentsForUser(r.Context(), db.ListDocumentsForUserParams{
		OwnerID: user.ID,
		Column2: query,
	})
	if err != nil {
		http.Error(w, "failed to load documents", http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.URL.Path == "/documents" {
		a.render(w, r, http.StatusOK, templates.DocumentRows(docs))
		return
	}

	folders, err := a.Q.ListFoldersForUser(r.Context(), user.ID)
	if err != nil {
		http.Error(w, "failed to load folders", http.StatusInternalServerError)
		return
	}
	a.render(w, r, http.StatusOK, templates.DashboardPage(docs, folders, query, ""))
}

func (a *App) UploadDocument(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, storage.MaxUploadBytes+(1<<20))

	if err := r.ParseMultipartForm(storage.MaxUploadBytes); err != nil {
		a.renderUploadError(w, r, user, "Upload too large (max 10 MB) or invalid multipart form.")
		return
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		a.renderUploadError(w, r, user, "Title is required.")
		return
	}

	var folderID pgtype.UUID
	if rawFolder := strings.TrimSpace(r.FormValue("folder_id")); rawFolder != "" {
		fid, err := parseUUID(rawFolder)
		if err != nil {
			a.renderUploadError(w, r, user, "Invalid folder selected.")
			return
		}
		if _, err := a.Q.GetFolderForUser(r.Context(), db.GetFolderForUserParams{
			ID:      fid,
			OwnerID: user.ID,
		}); err != nil {
			a.renderUploadError(w, r, user, "You do not have access to that folder.")
			return
		}
		folderID = fid
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		a.renderUploadError(w, r, user, "Please select a file to upload.")
		return
	}
	defer file.Close()

	saved, err := a.Store.Save(header.Filename, file)
	if err != nil {
		a.renderUploadError(w, r, user, err.Error())
		return
	}

	doc, err := a.Q.CreateDocument(r.Context(), db.CreateDocumentParams{
		OwnerID:     user.ID,
		FolderID:    folderID,
		Title:       title,
		Filename:    saved.OriginalName,
		StorageKey:  saved.StorageKey,
		ContentType: saved.ContentType,
		SizeBytes:   saved.SizeBytes,
		Sha256Hex:   saved.SHA256Hex,
	})
	if err != nil {
		http.Error(w, "failed to save document metadata", http.StatusInternalServerError)
		return
	}

	a.audit(r.Context(), doc.ID, "owner", user.Email, "uploaded", fmt.Sprintf("filename=%s sha256=%s", doc.Filename, doc.Sha256Hex), r)
	http.Redirect(w, r, "/documents/"+templates.UUIDString(doc.ID), http.StatusSeeOther)
}

func (a *App) renderUploadError(w http.ResponseWriter, r *http.Request, user auth.User, msg string) {
	docs, _ := a.Q.ListDocumentsForUser(r.Context(), db.ListDocumentsForUserParams{OwnerID: user.ID})
	folders, _ := a.Q.ListFoldersForUser(r.Context(), user.ID)
	a.render(w, r, http.StatusUnprocessableEntity, templates.DashboardPage(docs, folders, "", msg))
}

func (a *App) DocumentDetail(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	docID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	doc, err := a.Q.GetDocumentForUser(r.Context(), db.GetDocumentForUserParams{
		ID:      docID,
		OwnerID: user.ID,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	signers, err := a.Q.ListSignersByDocument(r.Context(), doc.ID)
	if err != nil {
		http.Error(w, "failed to load signers", http.StatusInternalServerError)
		return
	}
	events, err := a.Q.ListAuditEventsByDocument(r.Context(), doc.ID)
	if err != nil {
		http.Error(w, "failed to load audit trail", http.StatusInternalServerError)
		return
	}
	folders, _ := a.Q.ListFoldersForUser(r.Context(), user.ID)

	a.render(w, r, http.StatusOK, templates.DocumentDetailPage(doc, signers, events, folders, a.Cfg.BaseURL, doc.OwnerID == user.ID))
}

func (a *App) DownloadDocument(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	docID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	doc, err := a.Q.GetDocumentForUser(r.Context(), db.GetDocumentForUserParams{
		ID:      docID,
		OwnerID: user.ID,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	f, err := a.Store.Open(doc.StorageKey, doc.Sha256Hex)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", doc.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", doc.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, f)
}

func (a *App) MoveDocumentFolder(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	docID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	var folderID pgtype.UUID
	folderLabel := "personal"
	if raw := strings.TrimSpace(r.FormValue("folder_id")); raw != "" {
		fid, err := parseUUID(raw)
		if err != nil {
			http.Error(w, "invalid folder", http.StatusBadRequest)
			return
		}
		f, err := a.Q.GetFolderForUser(r.Context(), db.GetFolderForUserParams{ID: fid, OwnerID: user.ID})
		if err != nil {
			http.Error(w, "folder not accessible", http.StatusForbidden)
			return
		}
		folderID = fid
		folderLabel = f.Name
	}

	if err := a.Q.SetDocumentFolder(r.Context(), db.SetDocumentFolderParams{
		ID:       docID,
		FolderID: folderID,
		OwnerID:  user.ID,
	}); err != nil {
		http.Error(w, "failed to update folder", http.StatusInternalServerError)
		return
	}

	a.audit(r.Context(), docID, "owner", user.Email, "folder_changed", "folder="+folderLabel, r)
	http.Redirect(w, r, "/documents/"+templates.UUIDString(docID), http.StatusSeeOther)
}

func (a *App) InviteSigner(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	docID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	doc, err := a.Q.GetDocumentForUser(r.Context(), db.GetDocumentForUserParams{ID: docID, OwnerID: user.ID})
	if err != nil || doc.OwnerID != user.ID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))

	errMsg := ""
	if name == "" || email == "" {
		errMsg = "Signer name and email are required."
	} else {
		token, err := auth.RandomToken()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		_, err = a.Q.AddSigner(r.Context(), db.AddSignerParams{
			DocumentID: doc.ID,
			Name:       name,
			Email:      email,
			Token:      token,
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				errMsg = "That email is already invited to this document."
			} else {
				errMsg = "Could not add signer."
			}
		} else {
			a.audit(r.Context(), doc.ID, "owner", user.Email, "signer_invited", email, r)
			if doc.Status == "completed" {
				_ = a.Q.UpdateDocumentStatus(r.Context(), db.UpdateDocumentStatusParams{ID: doc.ID, Status: "pending"})
			}
		}
	}

	signers, _ := a.Q.ListSignersByDocument(r.Context(), doc.ID)
	a.render(w, r, http.StatusOK, templates.SignerSection(templates.UUIDString(doc.ID), signers, a.Cfg.BaseURL, true, errMsg))
}

func (a *App) RemoveSigner(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	docID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	signerID, err := parseUUID(r.PathValue("signerId"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	doc, err := a.Q.GetDocumentForUser(r.Context(), db.GetDocumentForUserParams{ID: docID, OwnerID: user.ID})
	if err != nil || doc.OwnerID != user.ID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	n, err := a.Q.DeletePendingSigner(r.Context(), db.DeletePendingSignerParams{
		ID:         signerID,
		DocumentID: doc.ID,
	})
	if err == nil && n > 0 {
		a.audit(r.Context(), doc.ID, "owner", user.Email, "signer_removed", "signer_id="+templates.UUIDString(signerID), r)
	}

	signers, _ := a.Q.ListSignersByDocument(r.Context(), doc.ID)
	a.render(w, r, http.StatusOK, templates.SignerSection(templates.UUIDString(doc.ID), signers, a.Cfg.BaseURL, true, ""))
}

func (a *App) AuditPartial(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	docID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	doc, err := a.Q.GetDocumentForUser(r.Context(), db.GetDocumentForUserParams{ID: docID, OwnerID: user.ID})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	events, err := a.Q.ListAuditEventsByDocument(r.Context(), doc.ID)
	if err != nil {
		http.Error(w, "failed to load audit trail", http.StatusInternalServerError)
		return
	}
	a.render(w, r, http.StatusOK, templates.AuditSection(templates.UUIDString(doc.ID), events))
}
