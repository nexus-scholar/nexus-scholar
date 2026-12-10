package researchworkspaces

import (
	"errors"
	"net/http"

	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerRestores(r *routing.Router) {
	const restores = "/api/v1/research/workspace-restores"
	r.Limits(web.Limits{Uploads: workspace.MaxRestorePackageBytes + (1 << 20), Files: 1, Fields: 8}).
		Post(restores, h.protect(h.storeRestore))
	r.Get(restores+"/{restore}", h.protect(h.showRestore))
	r.Limits(web.Limits{Body: 16 << 10}).Post(restores+"/{restore}/confirmations", h.protect(h.confirmRestore))
}

func (h Handler) storeRestore(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	var form struct {
		Package *web.Upload `json:"package"`
	}
	if err := r.BindInto(&form); err != nil {
		return problem(http.StatusBadRequest, "INVALID_UPLOAD", "", "Send a workspace backup as multipart form data.")
	}
	if form.Package == nil {
		return problem(http.StatusUnprocessableEntity, "PACKAGE_REQUIRED", "package", "Choose a workspace backup file.")
	}
	if form.Package.Size <= 0 || form.Package.Size > workspace.MaxRestorePackageBytes {
		return problem(http.StatusRequestEntityTooLarge, "PACKAGE_TOO_LARGE", "package", "The workspace backup exceeds the accepted size.")
	}
	file, err := form.Package.Open()
	if err != nil {
		return problem(http.StatusBadRequest, "INVALID_UPLOAD", "", "The uploaded backup could not be read.")
	}
	defer file.Close()
	inspection, err := h.Store.StageRestore(r, actor, file, form.Package.Size)
	if err != nil {
		return restoreStageError(err)
	}
	return response(inspection).WithStatus(http.StatusCreated)
}

func (h Handler) showRestore(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	status, err := h.Store.RestoreStatus(r, actor, r.PathValue("restore"))
	if err != nil {
		return restoreError(err)
	}
	return response(status)
}

func (h Handler) confirmRestore(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input struct {
		ManifestDigest string `json:"manifest_digest"`
		Acknowledgment string `json:"acknowledgment"`
	}
	if decodeCommand(body, map[string]any{"manifest_digest": &input.ManifestDigest, "acknowledgment": &input.Acknowledgment}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid restore confirmation.")
	}
	if input.Acknowledgment != workspace.RestoreConfirmation {
		return problem(http.StatusUnprocessableEntity, "RESTORE_ACKNOWLEDGMENT_REQUIRED", "acknowledgment", "Confirm restore and local ownership explicitly.")
	}
	status, err := h.Store.ConfirmRestore(r, actor, r.PathValue("restore"), input.ManifestDigest)
	if err != nil {
		return restoreError(err)
	}
	return response(status).WithStatus(http.StatusCreated)
}

func restoreStageError(err error) *web.Response {
	switch {
	case errors.Is(err, workspace.ErrInvalidPackage):
		return problem(http.StatusUnprocessableEntity, "INVALID_PACKAGE", "", "The file is not a complete, verified workspace backup.")
	case errors.Is(err, workspace.ErrUnsupportedPackage):
		return problem(http.StatusUnprocessableEntity, "UNSUPPORTED_PACKAGE", "", "This workspace backup format is not supported.")
	case errors.Is(err, workspace.ErrActiveWorkspace):
		return problem(http.StatusConflict, "WORKSPACE_ALREADY_ACTIVE", "", "A working copy with this workspace ID already exists on this device.")
	case errors.Is(err, workspace.ErrRestoreInProgress):
		return problem(http.StatusConflict, "RESTORE_IN_PROGRESS", "", "A restore for this workspace is already in progress.")
	default:
		return restoreError(err)
	}
}

func restoreError(err error) *web.Response {
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESTORE_NOT_FOUND", "", "Restore inspection not found.")
	case errors.Is(err, workspace.ErrRestoreMismatch):
		return problem(http.StatusConflict, "RESTORE_MISMATCH", "", "Confirm the exact package that was inspected.")
	case errors.Is(err, workspace.ErrRestoreNotConfirmed):
		return problem(http.StatusConflict, "RESTORE_NOT_CONFIRMED", "", "This restore cannot be confirmed.")
	case errors.Is(err, workspace.ErrActiveWorkspace):
		return problem(http.StatusConflict, "WORKSPACE_ALREADY_ACTIVE", "", "A working copy with this workspace ID already exists on this device.")
	case errors.Is(err, workspace.ErrRestoreInProgress):
		return problem(http.StatusConflict, "RESTORE_IN_PROGRESS", "", "A restore for this workspace is already in progress.")
	default:
		return storageError(err)
	}
}
