package nexus

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"golang.org/x/crypto/pbkdf2"
	"net/http"
	"regexp"
	"strings"
)

const (
	userSessionKey      = "nexus_user_id"
	workspaceSessionKey = "nexus_workspace_id"
	passwordRounds      = 180000
)

type User struct {
	ID    string
	Email string
	Name  string
}
type Workspace struct {
	ID   string
	Name string
	Role string
}
type NativeImport struct {
	ID          string
	ManifestSHA string `db:"manifest_sha"`
	BundleSHA   string `db:"bundle_sha"`
	ImportedAt  string `db:"imported_at"`
	ArtifactID  string
}

func passwordHash(password string, salt []byte) []byte {
	return pbkdf2.Key([]byte(password), salt, passwordRounds, 32, sha256.New)
}
func newCredentials(password string) (string, string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", err
	}
	return base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(passwordHash(password, salt)), nil
}

func seedDemo(ctx context.Context) error {
	for _, u := range []struct{ id, email, name, password, workspace, workspaceName string }{
		{"USR-owner", "owner@nexus.local", "Demo Owner", "nexus-owner-demo", "WSP-owner", "Owner workspace"},
		{"USR-member", "member@nexus.local", "Demo Member", "nexus-member-demo", "WSP-member", "Member workspace"},
	} {
		_, err := db.SelectOne[string](ctx, "SELECT id FROM users WHERE id=?", u.id)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if db.IsNotFound(err) {
			salt, hash, e := newCredentials(u.password)
			if e != nil {
				return e
			}
			if _, e = db.Exec(ctx, "INSERT INTO users(id,email,name,password_salt,password_hash) VALUES(?,?,?,?,?)", u.id, u.email, u.name, salt, hash); e != nil {
				return e
			}
		}
		if _, err = db.Exec(ctx, "INSERT INTO workspaces(id,name,created_by) VALUES(?,?,?) ON CONFLICT(id) DO NOTHING", u.workspace, u.workspaceName, u.id); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, "INSERT INTO memberships(workspace_id,user_id,role) VALUES(?,?,?) ON CONFLICT(workspace_id,user_id) DO NOTHING", u.workspace, u.id, "owner"); err != nil {
			return err
		}
	}
	_, err := save(ctx, "WSP-owner", exampleRIS, exampleProtocol)
	return err
}

func userID(r *web.Request) string { id, _ := r.Session().Value[string](userSessionKey); return id }
func currentUser(r *web.Request) (User, error) {
	return db.SelectOne[User](r, "SELECT id,email,name FROM users WHERE id=?", userID(r))
}
func requireLogin(next web.Handler) web.Handler {
	return func(r *web.Request) *web.Response {
		if userID(r) == "" {
			return web.Redirect("/login").WithStatus(http.StatusSeeOther)
		}
		return next(r)
	}
}
func requireWorkspace(next web.Handler) web.Handler {
	return requireLogin(func(r *web.Request) *web.Response {
		if _, err := currentWorkspace(r); err != nil {
			return web.Abort(http.StatusForbidden)
		}
		return next(r)
	})
}

func currentWorkspace(r *web.Request) (Workspace, error) {
	uid := userID(r)
	id, _ := r.Session().Value[string](workspaceSessionKey)
	var ws Workspace
	if id != "" {
		got, err := db.SelectOne[Workspace](r, "SELECT w.id,w.name,m.role FROM workspaces w JOIN memberships m ON m.workspace_id=w.id WHERE w.id=? AND m.user_id=?", id, uid)
		if err == nil {
			return got, nil
		}
		if !db.IsNotFound(err) {
			return ws, err
		}
	}
	got, err := db.SelectOne[Workspace](r, "SELECT w.id,w.name,m.role FROM workspaces w JOIN memberships m ON m.workspace_id=w.id WHERE m.user_id=? ORDER BY w.id LIMIT 1", uid)
	if err == nil {
		r.Session().Put(workspaceSessionKey, got.ID)
	}
	return got, err
}
func workspaces(r *web.Request) ([]Workspace, error) {
	return db.Select[Workspace](r, "SELECT w.id,w.name,m.role FROM workspaces w JOIN memberships m ON m.workspace_id=w.id WHERE m.user_id=? ORDER BY w.name", userID(r))
}

func loginPage(r *web.Request) *web.Response {
	if userID(r) != "" {
		return web.Redirect("/").WithStatus(http.StatusSeeOther)
	}
	return web.HTML(fmt.Sprintf(`<main><h1>Nexus Scholar sign in</h1><p>Local synthetic demo accounts: owner@nexus.local / nexus-owner-demo and member@nexus.local / nexus-member-demo</p><form method="post" action="/login"><input type="hidden" name="_token" value="%s"><label>Email <input name="email" type="email" required></label><label>Password <input name="password" type="password" required></label><button>Sign in</button></form></main>`, r.Session().Token())).WithHeader("Cache-Control", "no-store")
}
func login(r *web.Request) *web.Response {
	form, err := r.Bind[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}]()
	if err != nil {
		return web.Redirect("/login?error=1").WithStatus(http.StatusSeeOther)
	}
	row, err := db.SelectOne[struct {
		ID    string
		Email string
		Name  string
		Salt  string `db:"password_salt"`
		Hash  string `db:"password_hash"`
	}](r, "SELECT id,email,name,password_salt,password_hash FROM users WHERE lower(email)=lower(?)", strings.TrimSpace(form.Email))
	salt, _ := base64.RawStdEncoding.DecodeString(row.Salt)
	expected, _ := base64.RawStdEncoding.DecodeString(row.Hash)
	actual := passwordHash(form.Password, salt)
	if err != nil || len(expected) != 32 || subtle.ConstantTimeCompare(actual, expected) != 1 {
		return web.Redirect("/login?error=1").WithStatus(http.StatusSeeOther)
	}
	r.Session().Regenerate()
	r.Session().Put(userSessionKey, row.ID)
	r.Session().Forget(workspaceSessionKey)
	return web.Redirect("/").WithStatus(http.StatusSeeOther)
}
func logout(r *web.Request) *web.Response {
	r.Session().Invalidate()
	return web.Redirect("/login").WithStatus(http.StatusSeeOther)
}

func workspaceSwitch(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		ID string `json:"workspace_id"`
	}]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	id, err := db.SelectOne[string](r, "SELECT workspace_id FROM memberships WHERE workspace_id=? AND user_id=?", f.ID, userID(r))
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	r.Session().Put(workspaceSessionKey, id)
	return web.Redirect("/").WithStatus(http.StatusSeeOther)
}
func createWorkspace(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Name string `json:"name"`
	}]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	name := strings.TrimSpace(f.Name)
	if len(name) < 2 || len(name) > 80 {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	var b [16]byte
	if _, err = rand.Read(b[:]); err != nil {
		return web.Fail(err)
	}
	id := fmt.Sprintf("WSP-%x", b[:])
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, e := db.Exec(ctx, "INSERT INTO workspaces(id,name,created_by) VALUES(?,?,?)", id, name, userID(r)); e != nil {
			return e
		}
		_, e := db.Exec(ctx, "INSERT INTO memberships(workspace_id,user_id,role) VALUES(?,?,?)", id, userID(r), "owner")
		return e
	})
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Put(workspaceSessionKey, id)
	return web.Redirect("/").WithStatus(http.StatusSeeOther)
}

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func manageMember(r *web.Request) *web.Response {
	ws, err := currentWorkspace(r)
	if err != nil || ws.Role != "owner" {
		return web.Abort(http.StatusForbidden)
	}
	f, err := r.Bind[struct {
		Email  string `json:"email"`
		Action string `json:"action"`
	}]()
	if err != nil || !emailPattern.MatchString(strings.TrimSpace(f.Email)) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	id, err := db.SelectOne[string](r, "SELECT id FROM users WHERE lower(email)=lower(?)", strings.TrimSpace(f.Email))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	switch f.Action {
	case "add":
		_, err = db.Exec(r, "INSERT INTO memberships(workspace_id,user_id,role) VALUES(?,?,?) ON CONFLICT(workspace_id,user_id) DO NOTHING", ws.ID, id, "member")
	case "remove":
		if id == userID(r) {
			return web.Abort(http.StatusForbidden)
		}
		_, err = db.Exec(r, "DELETE FROM memberships WHERE workspace_id=? AND user_id=? AND role='member'", ws.ID, id)
	default:
		return web.Abort(http.StatusBadRequest)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/").WithStatus(http.StatusSeeOther)
}

func registerAuthRoutes(r *routing.Router) {
	r.Get("/login", local(loginPage))
	r.Post("/login", local(login))
	r.Post("/logout", local(logout))
	r.Post("/workspaces/switch", local(requireLogin(workspaceSwitch)))
	r.Post("/workspaces", local(requireLogin(createWorkspace)))
	r.Post("/workspaces/members", local(requireLogin(manageMember)))
}
