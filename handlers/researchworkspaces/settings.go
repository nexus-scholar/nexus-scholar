package researchworkspaces

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"app/internal/ai"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerSettings(r *routing.Router) {
	r.Get("/api/v1/research/settings", h.protect(h.showSettings))
	r.Limits(web.Limits{Body: 16 << 10}).Put("/api/v1/research/settings", h.protect(h.updateSettings))
	r.Limits(web.Limits{Body: 16 << 10}).Post("/api/v1/research/settings/provider-tests", h.protect(h.testProvider))
}

// aiSettingsStatus summarizes the active stored profile. It is derived from
// the settings alone: provider and model appear only when a profile is
// complete, and no provider request is made to build it.
type aiSettingsStatus struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
}

// settingsView is the masked store view plus the gateway-derived AI status.
type settingsView struct {
	workspace.SettingsView
	AI aiSettingsStatus `json:"ai"`
}

// providerTestError is the redacted taxonomy entry for one failed probe.
type providerTestError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// providerTestResult is one bounded connection test. A failed connection is a
// normal result (200, available=false), not a request error.
type providerTestResult struct {
	Available bool               `json:"available"`
	Provider  string             `json:"provider"`
	Model     string             `json:"model"`
	LatencyMS int64              `json:"latency_ms"`
	Error     *providerTestError `json:"error"`
}

func (h Handler) aiStatus(ctx context.Context) aiSettingsStatus {
	if h.AI == nil {
		return aiSettingsStatus{Reason: "the AI gateway is not configured"}
	}
	available, reason := h.AI.Available(ctx)
	if !available {
		return aiSettingsStatus{Reason: reason}
	}
	provider, err := h.AI.Resolve(ctx)
	if err != nil || provider == nil {
		return aiSettingsStatus{Reason: "the model provider is not available"}
	}
	return aiSettingsStatus{Available: true, Provider: provider.Name(), Model: provider.Model()}
}

func (h Handler) settingsResponse(ctx context.Context, view workspace.SettingsView) *web.Response {
	return response(settingsView{SettingsView: view, AI: h.aiStatus(ctx)})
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
	return h.settingsResponse(r, settings)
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
	return h.settingsResponse(r, settings)
}

// testProvider runs one explicit connection test against the saved profile.
// It never echoes a key or a provider body: the result carries only the typed
// error code and its fixed message.
func (h Handler) testProvider(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	if h.AI == nil {
		return response(providerTestResult{Error: &providerTestError{Code: string(ai.CodeNotConfigured), Message: "the AI gateway is not configured"}})
	}
	ctx, cancel := context.WithTimeout(r, ai.ProbeTimeout)
	defer cancel()
	result := h.AI.Probe(ctx)
	out := providerTestResult{
		Available: result.Available,
		Provider:  result.Provider,
		Model:     result.Model,
		LatencyMS: result.Latency.Milliseconds(),
	}
	if result.Error != nil {
		message := result.Error.Message
		if message == "" {
			message = string(result.Error.Code)
		}
		out.Error = &providerTestError{Code: string(result.Error.Code), Message: message}
	}
	return response(out)
}
