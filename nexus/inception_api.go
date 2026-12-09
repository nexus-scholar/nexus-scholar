package nexus

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"app/internal/inception"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const inceptionPreviewLimit = 256 << 10

func registerInceptionRoutes(r *routing.Router) {
	r.Get("/api/v1/inception/templates", local(inceptionMember(inceptionTemplates)))
	r.Limits(web.Limits{Body: inceptionPreviewLimit + 1}).Post("/api/v1/inception/preview", local(inceptionMember(inceptionPreview)))
}

func inceptionError(status int, code, field, message string) *web.Response {
	return web.JSON(map[string]any{"detail": map[string]string{"code": code, "field": field, "message": message}}).
		WithStatus(status).WithHeader("Cache-Control", "no-store")
}
func inceptionMember(next web.Handler) web.Handler {
	return func(r *web.Request) *web.Response {
		if userID(r) == "" {
			return inceptionError(http.StatusUnauthorized, "LOGIN_REQUIRED", "", "Sign in to Nexus Scholar.")
		}
		if _, e := currentWorkspace(r); e != nil {
			return inceptionError(http.StatusForbidden, "WORKSPACE_REQUIRED", "", "Open a workspace you belong to.")
		}
		return next(r)
	}
}
func inceptionTemplates(_ *web.Request) *web.Response {
	return web.JSON(map[string]any{"items": inception.Templates()}).WithHeader("Cache-Control", "no-store")
}
func inceptionPreview(r *web.Request) *web.Response {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return inceptionError(415, "JSON_REQUIRED", "intent", "Send a JSON intent.")
	}
	body, e := io.ReadAll(io.LimitReader(r.Body, inceptionPreviewLimit+1))
	if e != nil {
		return inceptionError(400, "BODY_UNREADABLE", "intent", "Could not read the intent.")
	}
	if len(body) > inceptionPreviewLimit {
		return inceptionError(413, "INTENT_TOO_LARGE", "intent", "The intent exceeds 256 KiB.")
	}
	in, e := inception.Decode(body)
	if e != nil {
		return reportCompileError(e)
	}
	out, e := inception.Compile(in)
	if e != nil {
		return reportCompileError(e)
	}
	return web.JSON(map[string]any{
		"protocol": out.Protocol, "canonical_protocol": string(out.Protocol),
		"protocol_fingerprint": out.Fingerprint, "template_version": out.TemplateVersion, "written": []string{},
	}).WithHeader("Cache-Control", "no-store")
}
func reportCompileError(e error) *web.Response {
	var invalid *inception.Invalid
	if errors.As(e, &invalid) {
		return inceptionError(422, "INTENT_INVALID", invalid.Field, invalid.Message)
	}
	return inceptionError(500, "COMPILE_FAILED", "", "The protocol could not be compiled.")
}
