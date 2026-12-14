package researchworkspaces

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"app/internal/ai"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const settingsPath = "/api/v1/research/settings"

func (h Handler) registerSettings(r *routing.Router) {
	r.Get(settingsPath, h.protect(h.showSettings))
	r.Limits(web.Limits{Body: 16 << 10}).Put(settingsPath, h.protect(h.updateSettings))
	r.Get(settingsPath+"/ai/providers", h.protect(h.showAIProviders))
	r.Limits(web.Limits{Body: 32 << 10}).Put(settingsPath+"/ai/connections", h.protect(h.upsertAIConnection))
	r.Limits(web.Limits{Body: 16 << 10}).Delete(settingsPath+"/ai/connections/{connection}", h.protect(h.deleteAIConnection))
	r.Limits(web.Limits{Body: 16 << 10}).Post(settingsPath+"/ai/connections/{connection}/activation", h.protect(h.activateAIConnection))
	r.Limits(web.Limits{Body: 16 << 10}).Post(settingsPath+"/ai/models", h.protect(h.discoverAIModels))
	r.Limits(web.Limits{Body: 16 << 10}).Post(settingsPath+"/provider-tests", h.protect(h.testProvider))
}

// aiSettingsStatus is the AI section of the settings view: the masked
// connection list plus the gateway-derived availability. Provider and model
// appear only when a connection can serve requests, and no provider request is
// made to build it.
type aiSettingsStatus struct {
	Connections []workspace.AIConnectionView `json:"connections"`
	ActiveID    string                       `json:"active_id"`
	Available   bool                         `json:"available"`
	Reason      string                       `json:"reason"`
	Provider    string                       `json:"provider"`
	Model       string                       `json:"model"`
}

// settingsView is the masked store view plus the gateway-derived AI status.
type settingsView struct {
	ContactEmail string                      `json:"contact_email"`
	Discovery    workspace.DiscoverySettings `json:"discovery"`
	General      workspace.GeneralSettings   `json:"general"`
	AI           aiSettingsStatus            `json:"ai"`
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

// modelDiscoveryInput selects a saved connection by id or describes a draft.
// A blank api_key reuses the saved key for the id (or the environment for the
// kind), and is never echoed.
type modelDiscoveryInput struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
}

type modelDiscoveryResult struct {
	Models []string           `json:"models"`
	Error  *providerTestError `json:"error"`
}

func (h Handler) aiStatus(ctx context.Context, settings workspace.AISettingsView) aiSettingsStatus {
	status := aiSettingsStatus{Connections: settings.Connections, ActiveID: settings.ActiveID}
	if status.Connections == nil {
		status.Connections = []workspace.AIConnectionView{}
	}
	if h.AI == nil {
		status.Reason = "the AI gateway is not configured"
		return status
	}
	available, reason := h.AI.Available(ctx)
	if !available {
		status.Reason = reason
		return status
	}
	provider, err := h.AI.Resolve(ctx)
	if err != nil || provider == nil {
		status.Reason = "the model provider is not available"
		return status
	}
	status.Available = true
	status.Provider = provider.Name()
	status.Model = provider.Model()
	return status
}

func (h Handler) settingsResponse(ctx context.Context, view workspace.SettingsView) *web.Response {
	return response(settingsView{
		ContactEmail: view.ContactEmail,
		Discovery:    view.Discovery,
		General:      view.General,
		AI:           h.aiStatus(ctx, view.AI),
	})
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

func decodeStrictJSON(body []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("trailing JSON value")
	}
	return nil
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
	if decodeStrictJSON(body, &patch) != nil {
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

func connectionError(err error) *web.Response {
	var validation *workspace.SettingsValidationError
	switch {
	case errors.As(err, &validation):
		return problem(http.StatusUnprocessableEntity, "INVALID_SETTING", validation.Field, validation.Message)
	case errors.Is(err, workspace.ErrAIConnectionNotFound):
		return problem(http.StatusNotFound, "CONNECTION_NOT_FOUND", "", "AI connection not found.")
	default:
		return storageError(err)
	}
}

// showAIProviders returns the server-owned preset catalog: metadata only, no
// credentials and no installation state.
func (h Handler) showAIProviders(r *web.Request) *web.Response {
	if localauth.Actor(r) == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	return response(map[string]any{"items": ai.Presets()})
}

func (h Handler) upsertAIConnection(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input workspace.AIConnectionInput
	if decodeStrictJSON(body, &input) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid AI connection.")
	}
	settings, err := h.Store.UpsertAIConnection(r, actor, input)
	if err != nil {
		return connectionError(err)
	}
	return h.settingsResponse(r, settings)
}

func (h Handler) deleteAIConnection(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	settings, err := h.Store.DeleteAIConnection(r, actor, r.PathValue("connection"))
	if err != nil {
		return connectionError(err)
	}
	return h.settingsResponse(r, settings)
}

func (h Handler) activateAIConnection(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	settings, err := h.Store.ActivateAIConnection(r, actor, r.PathValue("connection"))
	if err != nil {
		return connectionError(err)
	}
	return h.settingsResponse(r, settings)
}

// discoverAIModels asks a saved connection or a draft endpoint for its model
// list. The result is always 200 with a typed error entry on failure so the
// wizard can keep the form usable; secrets and provider bodies never appear.
func (h Handler) discoverAIModels(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var input modelDiscoveryInput
	if decodeStrictJSON(body, &input) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid model discovery request.")
	}
	kind := ai.Kind(strings.TrimSpace(input.Kind))
	baseURL := strings.TrimSpace(input.BaseURL)
	apiKey := strings.TrimSpace(input.APIKey)
	if id := strings.TrimSpace(input.ID); id != "" {
		saved, key, err := h.Store.ResolveAIConnection(r, id)
		if err != nil {
			return connectionError(err)
		}
		if kind == "" {
			kind = saved.Kind
		}
		if baseURL == "" {
			baseURL = saved.BaseURL
		}
		if apiKey == "" {
			apiKey = key
		}
	}
	if kind == "" {
		kind = ai.KindOpenAICompatible
	}
	if !ai.KnownKind(kind) {
		return problem(http.StatusUnprocessableEntity, "INVALID_SETTING", "ai.connections.kind", "Use a known provider kind.")
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv(ai.EnvironmentKey(kind)))
	}
	ctx, cancel := context.WithTimeout(r, ai.ProbeTimeout)
	defer cancel()
	models, err := ai.ListModels(ctx, nil, ai.ModelSource{Kind: kind, BaseURL: baseURL, APIKey: apiKey})
	result := modelDiscoveryResult{Models: models}
	if result.Models == nil {
		result.Models = []string{}
	}
	if err != nil {
		failure := ai.AsError(err)
		if failure == nil {
			failure = &ai.Error{Code: ai.CodeInvalidResponse, Message: "the model list could not be read"}
		}
		message := failure.Message
		if message == "" {
			message = string(failure.Code)
		}
		result.Error = &providerTestError{Code: string(failure.Code), Message: message}
	}
	return response(result)
}

// testProvider runs one explicit connection test. With an id it tests that
// saved connection; without one it tests the resolved active connection. It
// never echoes a key or a provider body: the result carries only the typed
// error code and its fixed message.
func (h Handler) testProvider(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	var input struct {
		ID string `json:"id"`
	}
	if r.Body != nil {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid connection test request.")
		}
		if len(bytes.TrimSpace(raw)) > 0 && decodeStrictJSON(raw, &input) != nil {
			return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid connection test request.")
		}
	}
	if h.AI == nil {
		return response(providerTestResult{Error: &providerTestError{Code: string(ai.CodeNotConfigured), Message: "the AI gateway is not configured"}})
	}
	ctx, cancel := context.WithTimeout(r, ai.ProbeTimeout)
	defer cancel()
	result := h.AI.ProbeConnection(ctx, input.ID)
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
