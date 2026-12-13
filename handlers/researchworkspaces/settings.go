package researchworkspaces

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerSettings(r *routing.Router) {
	r.Get("/api/v1/research/settings", h.protect(h.showSettings))
	r.Limits(web.Limits{Body: 16 << 10}).Put("/api/v1/research/settings", h.protect(h.updateSettings))
}

func (h Handler) showSettings(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	settings, err := h.Store.GetSettings(r, actor)
	if err != nil {
		return storageError(err)
	}
	return response(settings)
}

func (h Handler) updateSettings(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var patch workspace.SettingsPatch
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&patch); err != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON settings update.")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid JSON settings update.")
	}
	settings, err := h.Store.UpdateSettings(r, actor, patch)
	if err != nil {
		var validation *workspace.SettingsValidationError
		if errors.As(err, &validation) {
			return problem(http.StatusUnprocessableEntity, "INVALID_SETTING", validation.Field, validation.Message)
		}
		return storageError(err)
	}
	return response(settings)
}
