package handler

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"docsign/internal/db"
	"docsign/internal/templates"
)

func (a *App) ShowSigning(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	signer, err := a.Q.GetSignerByToken(r.Context(), token)
	if err != nil {
		a.render(w, r, http.StatusNotFound, templates.SigningNotFoundPage())
		return
	}

	doc, err := a.Q.GetDocumentByID(r.Context(), signer.DocumentID)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if signer.Status == "pending" {
		a.audit(r.Context(), doc.ID, "signer", signer.Email, "link_opened", "", r)
	}
	events, _ := a.Q.ListAuditEventsByDocument(r.Context(), doc.ID)
	a.render(w, r, http.StatusOK, templates.SigningPage(doc, signer, events, token, ""))
}

func (a *App) DownloadForSigner(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	signer, err := a.Q.GetSignerByToken(r.Context(), token)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	doc, err := a.Q.GetDocumentByID(r.Context(), signer.DocumentID)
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

	a.audit(r.Context(), doc.ID, "signer", signer.Email, "downloaded", "sha256="+doc.Sha256Hex, r)
	w.Header().Set("Content-Type", doc.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", doc.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, f)
}

func (a *App) SubmitSignature(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	signer, err := a.Q.GetSignerByToken(r.Context(), token)
	if err != nil {
		a.render(w, r, http.StatusNotFound, templates.SigningNotFoundPage())
		return
	}
	doc, err := a.Q.GetDocumentByID(r.Context(), signer.DocumentID)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	typedName := strings.TrimSpace(r.FormValue("typed_name"))
	decision := r.FormValue("decision")

	if typedName == "" {
		events, _ := a.Q.ListAuditEventsByDocument(r.Context(), doc.ID)
		a.render(w, r, http.StatusUnprocessableEntity, templates.SigningPage(doc, signer, events, token, "Please type your full name."))
		return
	}

	newStatus := ""
	switch decision {
	case "sign":
		newStatus = "signed"
	case "decline":
		newStatus = "declined"
	default:
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}

	// Verify file on disk matches recorded SHA-256 before accepting a signature.
	f, err := a.Store.Open(doc.StorageKey, doc.Sha256Hex)
	if err != nil {
		http.Error(w, "document integrity verification failed", http.StatusInternalServerError)
		return
	}
	_ = f.Close()

	tx, err := a.Pool.Begin(r.Context())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	qtx := a.Q.WithTx(tx)

	if _, err := qtx.MarkSignerStatus(r.Context(), db.MarkSignerStatusParams{
		ID:     signer.ID,
		Status: newStatus,
	}); err != nil {
		http.Redirect(w, r, "/sign/"+token, http.StatusSeeOther)
		return
	}

	if _, err := qtx.CreateAuditEvent(r.Context(), db.CreateAuditEventParams{
		DocumentID: doc.ID,
		ActorType:  "signer",
		ActorLabel: signer.Email,
		Action:     newStatus,
		Details:    fmt.Sprintf("typed_name=%q sha256=%s", typedName, doc.Sha256Hex),
		IpAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
	}); err != nil {
		http.Error(w, "failed to record audit event", http.StatusInternalServerError)
		return
	}

	if newStatus == "signed" {
		remaining, err := qtx.CountPendingSigners(r.Context(), doc.ID)
		if err == nil && remaining == 0 {
			if err := qtx.UpdateDocumentStatus(r.Context(), db.UpdateDocumentStatusParams{
				ID:     doc.ID,
				Status: "completed",
			}); err != nil {
				http.Error(w, "failed to complete document", http.StatusInternalServerError)
				return
			}
			_, _ = qtx.CreateAuditEvent(r.Context(), db.CreateAuditEventParams{
				DocumentID: doc.ID,
				ActorType:  "system",
				ActorLabel: "docsign",
				Action:     "completed",
				Details:    "all signers signed",
				IpAddress:  clientIP(r),
				UserAgent:  r.UserAgent(),
			})
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, "failed to commit signature", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/sign/"+token, http.StatusSeeOther)
}
