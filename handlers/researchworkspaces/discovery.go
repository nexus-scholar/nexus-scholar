package researchworkspaces

import (
	"errors"
	"net/http"
	"strconv"

	"app/internal/discovery"
	"app/internal/localauth"
	"app/internal/workspace"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func (h Handler) registerDiscovery(r *routing.Router) {
	const base = "/api/v1/research/workspaces/{workspace}/discovery"
	r.Get(base+"/providers", h.protect(h.indexDiscoveryProviders))
	r.Limits(web.Limits{Body: 32 << 10}).Post(base+"/plans", h.protect(h.storeDiscoveryPlan))
	r.Limits(web.Limits{Body: 32 << 10}).Post(base+"/runs", h.protect(h.storeDiscoveryRun))
	r.Get(base+"/runs", h.protect(h.indexDiscoveryRuns))
	r.Get(base+"/runs/{run}", h.protect(h.showDiscoveryRun))
	r.Get(base+"/runs/{run}/records", h.protect(h.indexDiscoveryRunRecords))
	r.Limits(web.Limits{Body: 8 << 10}).Post(base+"/runs/{run}/cancellations", h.protect(h.cancelDiscoveryRun))
	r.Limits(web.Limits{Body: 8 << 10}).Post(base+"/lookups", h.protect(h.storeDiscoveryLookup))
}

func (h Handler) indexDiscoveryProviders(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	providers, err := h.Store.ListDiscoveryProviders(r, actor, r.PathValue("workspace"))
	if err != nil {
		return discoveryError(err)
	}
	if providers == nil {
		providers = []discovery.Descriptor{}
	}
	live := false
	for _, provider := range providers {
		if provider.Available {
			live = true
			break
		}
	}
	return response(map[string]any{"items": providers, "live": live})
}

func (h Handler) storeDiscoveryPlan(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	options, failure := discoveryOptions(r)
	if failure != nil {
		return failure
	}
	plan, err := h.Store.PlanDiscovery(r, actor, r.PathValue("workspace"), options)
	if err != nil {
		return discoveryError(err)
	}
	return response(plan)
}

func (h Handler) storeDiscoveryRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	key, failure := assistanceKey(r)
	if failure != nil {
		return failure
	}
	options, failure := discoveryOptions(r)
	if failure != nil {
		return failure
	}
	run, err := h.Store.StartDiscoveryAsync(r, actor, r.PathValue("workspace"), key, options)
	if err != nil {
		return discoveryError(err)
	}
	status := http.StatusAccepted
	if run.Replayed && run.Status != discovery.RunRunning {
		status = http.StatusOK
	}
	resp := response(run).WithStatus(status)
	if run.Replayed {
		resp = resp.WithHeader("X-Idempotency-Replayed", "true")
	}
	return resp
}

func (h Handler) cancelDiscoveryRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	run, err := h.Store.CancelDiscovery(r, actor, r.PathValue("workspace"), r.PathValue("run"))
	if err != nil {
		return discoveryError(err)
	}
	return response(run)
}

// pagingQuery parses the shared offset/limit query used by paged resources.
func pagingQuery(r *web.Request) (offset, limit int, failure *web.Response) {
	offset, limit = 0, 100
	if raw := r.URL.Query().Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return 0, 0, problem(http.StatusUnprocessableEntity, "INVALID_PAGING", "offset", "Provide an offset of zero or more.")
		}
		offset = parsed
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 500 {
			return 0, 0, problem(http.StatusUnprocessableEntity, "INVALID_PAGING", "limit", "Provide a limit between 1 and 500.")
		}
		limit = parsed
	}
	return offset, limit, nil
}

func (h Handler) indexDiscoveryRunRecords(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	offset, limit, failure := pagingQuery(r)
	if failure != nil {
		return failure
	}
	records, total, err := h.Store.ListDiscoveryRunRecords(r, actor, r.PathValue("workspace"), r.PathValue("run"), offset, limit)
	if err != nil {
		return discoveryError(err)
	}
	if records == nil {
		records = []discovery.Record{}
	}
	return response(map[string]any{"items": records, "total": total, "offset": offset, "limit": limit})
}

func (h Handler) indexDiscoveryRuns(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	runs, err := h.Store.ListDiscoveryRuns(r, actor, r.PathValue("workspace"), "")
	if err != nil {
		return discoveryError(err)
	}
	if runs == nil {
		runs = []workspace.DiscoveryRun{}
	}
	return response(map[string]any{"items": runs})
}

func (h Handler) showDiscoveryRun(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	withRecords := r.URL.Query().Get("records") != "0" && r.URL.Query().Get("records") != "false"
	var run workspace.DiscoveryRun
	var err error
	if withRecords {
		run, err = h.Store.GetDiscoveryRun(r, actor, r.PathValue("workspace"), r.PathValue("run"))
	} else {
		run, err = h.Store.GetDiscoveryRunSummary(r, actor, r.PathValue("workspace"), r.PathValue("run"))
	}
	if err != nil {
		return discoveryError(err)
	}
	return response(run)
}

func (h Handler) storeDiscoveryLookup(r *web.Request) *web.Response {
	actor := localauth.Actor(r)
	if actor == "" {
		return problem(http.StatusUnauthorized, "SESSION_REQUIRED", "", "A local session is required.")
	}
	body, failure := commandBody(r)
	if failure != nil {
		return failure
	}
	var lookup workspace.DiscoveryLookup
	if decodeCommand(body, map[string]any{"provider": &lookup.Provider, "doi": &lookup.DOI}) != nil {
		return problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid identifier lookup.")
	}
	doi := discovery.NormalizeDOI(lookup.DOI)
	if lookup.Provider == "" || doi == "" {
		return problem(http.StatusUnprocessableEntity, "INVALID_LOOKUP", "doi", "Provide a provider and a DOI.")
	}
	record, err := h.Store.ResolveDiscoveryIdentifier(r, actor, r.PathValue("workspace"), lookup.Provider, discovery.Identifier{DOI: doi})
	if err != nil {
		return discoveryError(err)
	}
	return response(record)
}

func discoveryOptions(r *web.Request) (workspace.DiscoveryOptions, *web.Response) {
	body, failure := commandBody(r)
	if failure != nil {
		return workspace.DiscoveryOptions{}, failure
	}
	var options workspace.DiscoveryOptions
	if decodeCommand(body, map[string]any{
		"scope": &options.Scope, "purpose": &options.Purpose, "providers": &options.Providers,
		"query": &options.Query, "limit": &options.Limit, "page_size": &options.PageSize,
	}) != nil {
		return workspace.DiscoveryOptions{}, problem(http.StatusBadRequest, "INVALID_REQUEST", "", "Send a valid discovery request.")
	}
	return options, nil
}

func discoveryError(err error) *web.Response {
	var invalid *workspace.DiscoveryInvalid
	var engineInvalid *discovery.Invalid
	var failure *discovery.ProviderError
	switch {
	case errors.As(err, &invalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_DISCOVERY", invalid.Field, invalid.Message)
	case errors.As(err, &engineInvalid):
		return problem(http.StatusUnprocessableEntity, "INVALID_DISCOVERY", engineInvalid.Field, engineInvalid.Message)
	case errors.As(err, &failure):
		switch failure.Code {
		case discovery.CodeBadRequest:
			return problem(http.StatusUnprocessableEntity, "INVALID_LOOKUP", "", failure.Message)
		case discovery.CodeNotFound:
			return problem(http.StatusNotFound, "RECORD_NOT_FOUND", "", failure.Message)
		default:
			return problem(http.StatusBadGateway, "PROVIDER_UNAVAILABLE", "", failure.Message)
		}
	case errors.Is(err, workspace.ErrDiscoveryRunActive):
		return problem(http.StatusConflict, "DISCOVERY_RUN_ACTIVE", "", "A discovery run with this key is still active.")
	case errors.Is(err, workspace.ErrDiscoveryRunNotRunning):
		return problem(http.StatusConflict, "RUN_NOT_RUNNING", "", "This discovery run is no longer running.")
	case errors.Is(err, workspace.ErrConflict):
		return problem(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "", "The operation conflicts with an existing request.")
	case errors.Is(err, workspace.ErrNotFound):
		return problem(http.StatusNotFound, "RESOURCE_NOT_FOUND", "", "Workspace, scope or discovery run not found.")
	default:
		return storageError(err)
	}
}
