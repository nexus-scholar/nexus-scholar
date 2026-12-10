package researchworkspaces

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Store must scope every operation to actor, including idempotency receipts.
type Store interface {
	List(context.Context, string) ([]workspace.Workspace, error)
	Create(context.Context, string, string, string) (workspace.Workspace, error)
	Get(context.Context, string, string) (workspace.Workspace, error)
	ListDraftViews(context.Context, string, string) ([]workspace.DraftView, error)
	GetDraftView(context.Context, string, string, string) (workspace.DraftView, error)
	CreateDraftWithExpected(context.Context, string, string, string, string, string, json.RawMessage, string) (workspace.Draft, error)
	SaveDraft(context.Context, string, string, string, string, int, string, string, json.RawMessage) (workspace.Draft, error)
	CreatePreview(context.Context, string, string, string, int) (workspace.Preview, error)
	ConfirmDraft(context.Context, string, string, string, string, string, string, []string) (workspace.Confirmation, error)
	GetProtocol(context.Context, string, string, string) (workspace.Protocol, error)
	AuditHistory(context.Context, string, string, int64, int) (workspace.AuditPage, error)
	VerifyAudit(context.Context, string, string) (workspace.AuditVerification, error)
	ExportAudit(context.Context, string, string) (workspace.AuditExport, error)
	Backup(context.Context, string, string) (workspace.BackupPackage, error)
	StageRestore(context.Context, string, io.Reader, int64) (workspace.RestoreInspection, error)
	ConfirmRestore(context.Context, string, string, string) (workspace.RestoreStatus, error)
	RestoreStatus(context.Context, string, string) (workspace.RestoreStatus, error)
}

var _ Store = (*workspace.Store)(nil)

// Security checks the local session, host and origin before invoking next.
// The enclosing web router must retain Laravel's CSRF middleware.
type Security interface {
	Handle(*web.Request, web.Next) *web.Response
}

var _ Security = (*localauth.Boundary)(nil)

type Handler struct {
	Store    Store
	Security Security
}

// Register attaches the research endpoints to a router with session middleware.
func (h Handler) Register(r *routing.Router) {
	r.Get("/api/v1/research/workspaces", h.protect(h.Index))
	r.Limits(web.Limits{Body: 16 << 10}).Post("/api/v1/research/workspaces", h.protect(h.StoreWorkspace))
	r.Get("/api/v1/research/workspaces/{workspace}", h.protect(h.Show))
	h.registerDrafts(r)
	h.registerProtocols(r)
	h.registerAudit(r)
	h.registerBackups(r)
	h.registerRestores(r)
}

func (h Handler) protect(next web.Handler) web.Handler {
	return func(r *web.Request) *web.Response {
		return h.Security.Handle(r, web.Next(next))
	}
}

func (h Handler) Index(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	items, err := h.Store.List(r, actor)
	if err != nil {
		return storageError(err)
	}
	if items == nil {
		items = []workspace.Workspace{}
	}
	return response(map[string]any{"items": items})
}

func (h Handler) StoreWorkspace(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return problem(http.StatusUnsupportedMediaType, "JSON_REQUIRED", "", "Send a JSON workspace.")
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return problem(http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key", "Provide an idempotency key of at most 200 bytes.")
	}
	input, err := r.Bind[struct {
		Name string `json:"name"`
	}]()
	if err != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON workspace.")
	}
	name := strings.TrimSpace(input.Name)
	if !utf8.ValidString(name) || len(name) == 0 || utf8.RuneCountInString(name) > 200 {
		return problem(http.StatusUnprocessableEntity, "INVALID_NAME", "name", "Provide a workspace name of at most 200 characters.")
	}
	workspace, err := h.Store.Create(r, actor, key, name)
	if err != nil {
		return storageError(err)
	}
	return response(workspace).WithStatus(http.StatusCreated)
}

func (h Handler) Show(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	workspace, err := h.Store.Get(r, actor, r.PathValue("workspace"))
	if err != nil {
		return storageError(err)
	}
	return response(workspace)
}

func storageError(err error) *web.Response {
	var integrity *workspace.AuditIntegrityError
	switch {
	case errors.As(err, &integrity):
		return problem(http.StatusConflict, "INTEGRITY_FAILURE", "", "Workspace integrity verification failed. Open history and recover from a verified backup before making changes.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "WORKSPACE_NOT_FOUND", "", "Workspace not found.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	default:
		return problem(http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "", "Workspace storage is unavailable.")
	}
}

func problem(status int, code, field, message string) *web.Response {
	return response(map[string]any{"detail": map[string]string{"code": code, "field": field, "message": message}}).WithStatus(status)
}

func response(value any) *web.Response {
	return web.JSON(value).WithHeader("Cache-Control", "no-store")
}
