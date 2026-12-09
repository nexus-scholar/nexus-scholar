package nexus

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"io"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

//go:embed view.html
var markup string
var view = template.Must(template.New("audit").Parse(markup))

type Page struct {
	Token, Message string
	User           User
	Workspace      Workspace
	Workspaces     []Workspace
	Runs           []Run
	Selected       Run
	Checks         []Check
	Artifact       Artifact
}

func local(next func(*web.Request) *web.Response) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		if r.Host != origin() {
			return web.Abort(http.StatusForbidden)
		}
		return next(r)
	}
}

func RegisterRoutes(r *routing.Router) {
	registerAuthRoutes(r)
	registerInceptionRoutes(r)
	r.Get("/", local(requireWorkspace(show)))
	r.Post("/imports", local(requireWorkspace(importFiles)))
	r.Get("/fixtures/{name}", local(requireWorkspace(fixture)))
	r.Get("/projects/imports", local(requireWorkspace(projectImports)))
	r.Limits(web.Limits{Body: nativeBundleLimit + (1 << 20), Uploads: nativeBundleLimit + (1 << 20)}).Post("/projects/imports", local(requireWorkspace(importProjectBundle)))
	r.Get("/projects/imports/{id}", local(requireWorkspace(showProjectImport)))
}

func render(r *web.Request, status int, message, id string) *web.Response {
	ws, err := currentWorkspace(r)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	user, err := currentUser(r)
	if err != nil {
		return web.Abort(http.StatusUnauthorized)
	}
	allWorkspaces, err := workspaces(r)
	if err != nil {
		return web.Fail(err)
	}
	runs, err := db.Select[Run](r, "SELECT id, source_sha, imported_at FROM audit_runs WHERE workspace_id=? ORDER BY rowid DESC LIMIT 30", ws.ID)
	if err != nil {
		return web.Fail(err)
	}
	page := Page{Token: r.Session().Token(), Runs: runs, Message: message, User: user, Workspace: ws, Workspaces: allWorkspaces}
	if id == "" && len(runs) > 0 {
		id = runs[0].ID
	}
	if id != "" {
		page.Selected, err = loadRun(r, ws.ID, id)
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		if err != nil {
			return web.Fail(err)
		}
		page.Artifact, page.Checks = verify(page.Selected)
	}
	var out bytes.Buffer
	if err := view.Execute(&out, page); err != nil {
		return web.Fail(err)
	}
	return web.HTML(out.String()).WithStatus(status).WithHeader("Cache-Control", "no-store")
}

func show(r *web.Request) *web.Response {
	message := ""
	if r.URL.Query().Get("saved") == "1" {
		message = "Import verified. Exact file replays use the original run."
	}
	return render(r, 200, message, r.URL.Query().Get("run"))
}

func upload(file *web.Upload) ([]byte, error) {
	if file == nil || file.Size > inputLimit {
		return nil, invalid("Choose both files, each up to 32 KiB.")
	}
	handle, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	return io.ReadAll(io.LimitReader(handle, inputLimit+1))
}

func importFiles(r *web.Request) *web.Response {
	form, err := r.Bind[struct {
		RIS      *web.Upload `json:"ris"`
		Protocol *web.Upload `json:"protocol"`
	}]()
	if err != nil {
		return render(r, 422, "Choose one RIS file and one protocol JSON file.", "")
	}
	source, err := upload(form.RIS)
	if err != nil {
		return importError(r, err)
	}
	protocol, err := upload(form.Protocol)
	if err != nil {
		return importError(r, err)
	}
	ws, err := currentWorkspace(r)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	id, err := save(r, ws.ID, source, protocol)
	if err != nil {
		return importError(r, err)
	}
	return web.Redirect("/?run=" + id + "&saved=1").WithStatus(http.StatusSeeOther)
}

func importError(r *web.Request, err error) *web.Response {
	var refusal invalid
	if errors.As(err, &refusal) {
		return render(r, 422, refusal.Error(), "")
	}
	return web.Fail(err)
}

func fixture(r *web.Request) *web.Response {
	name := r.PathValue("name")
	var body []byte
	switch name {
	case "protocol.json":
		body = exampleProtocol
	case "example.ris":
		body = exampleRIS
	case "new-example.ris":
		body = anotherRIS
	default:
		return web.Abort(http.StatusNotFound)
	}
	return web.Text(string(body)).WithHeader("Content-Disposition", "attachment; filename="+strconv.Quote(name))
}

//go:embed new-example.ris
var anotherRIS []byte
