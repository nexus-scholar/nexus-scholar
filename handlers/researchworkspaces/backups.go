package researchworkspaces

import (
	"bytes"
	"errors"
	"net/http"

	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerBackups(r *routing.Router) {
	r.Post("/api/v1/research/workspaces/{workspace}/backups", h.protect(h.createBackup))
}

func (h Handler) createBackup(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	bundle, err := h.Store.Backup(r, actor, r.PathValue("workspace"))
	if errors.Is(err, workspace.ErrUnavailable) {
		return problem(http.StatusConflict, "WORKSPACE_UNVERIFIED", "", "The workspace must verify before it can be backed up.")
	}
	if err != nil {
		return storageError(err)
	}
	return web.Attachment(bundle.Name, bytes.NewReader(bundle.Data)).
		WithHeader("Cache-Control", "no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}
