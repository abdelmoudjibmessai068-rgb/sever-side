package handler

import (
	"net/http"
	"strings"

	"docsign/internal/auth"
	"docsign/internal/db"
	"docsign/internal/templates"
)

func (a *App) ListFolders(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	folders, err := a.Q.ListFoldersForUser(r.Context(), user.ID)
	if err != nil {
		http.Error(w, "failed to load folders", http.StatusInternalServerError)
		return
	}
	a.render(w, r, http.StatusOK, templates.FoldersPage(folders, ""))
}

func (a *App) CreateFolder(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		folders, _ := a.Q.ListFoldersForUser(r.Context(), user.ID)
		a.render(w, r, http.StatusUnprocessableEntity, templates.FoldersPage(folders, "Folder name is required."))
		return
	}

	folder, err := a.Q.CreateFolder(r.Context(), db.CreateFolderParams{
		OwnerID: user.ID,
		Name:    name,
	})
	if err != nil {
		http.Error(w, "failed to create folder", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/folders/"+templates.UUIDString(folder.ID), http.StatusSeeOther)
}

func (a *App) FolderDetail(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	folderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	folder, err := a.Q.GetFolderForUser(r.Context(), db.GetFolderForUserParams{
		ID:      folderID,
		OwnerID: user.ID,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	members, _ := a.Q.ListFolderMembers(r.Context(), folder.ID)
	docs, _ := a.Q.ListDocumentsInFolder(r.Context(), folder.ID)
	a.render(w, r, http.StatusOK, templates.FolderDetailPage(folder, members, docs, folder.OwnerID == user.ID))
}

func (a *App) AddFolderMember(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	folderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	folder, err := a.Q.GetFolderForUser(r.Context(), db.GetFolderForUserParams{
		ID:      folderID,
		OwnerID: user.ID,
	})
	if err != nil || folder.OwnerID != user.ID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	errMsg := ""

	target, err := a.Q.GetUserByEmail(r.Context(), email)
	if err != nil {
		errMsg = "No registered account found with that email."
	} else if target.ID == user.ID {
		errMsg = "You already own this folder."
	} else if err := a.Q.AddFolderMember(r.Context(), db.AddFolderMemberParams{
		FolderID: folder.ID,
		UserID:   target.ID,
	}); err != nil {
		errMsg = "Could not share folder."
	}

	members, _ := a.Q.ListFolderMembers(r.Context(), folder.ID)
	a.render(w, r, http.StatusOK, templates.FolderMembersPartial(templates.UUIDString(folder.ID), members, true, errMsg))
}

func (a *App) RemoveFolderMember(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	folderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	memberID, err := parseUUID(r.PathValue("userId"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	folder, err := a.Q.GetFolderForUser(r.Context(), db.GetFolderForUserParams{
		ID:      folderID,
		OwnerID: user.ID,
	})
	if err != nil || folder.OwnerID != user.ID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	_, _ = a.Q.RemoveFolderMember(r.Context(), db.RemoveFolderMemberParams{
		FolderID: folder.ID,
		UserID:   memberID,
	})

	members, _ := a.Q.ListFolderMembers(r.Context(), folder.ID)
	a.render(w, r, http.StatusOK, templates.FolderMembersPartial(templates.UUIDString(folder.ID), members, true, ""))
}
