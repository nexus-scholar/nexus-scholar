package localauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/web"
)

const sessionKey = "research_local_session"

type actorKey struct{}

// Boundary binds research requests to one local installation and server process.
type Boundary struct {
	host, actor, instance, reopen string
	mu                            sync.Mutex
	launchHash                    [32]byte
	launchExpires                 time.Time
}

// New requires the exact loopback address the launcher uses and an actor ID
// loaded from the device catalog, never from a request.
func New(host, actor string) (*Boundary, error) {
	ip, port, err := net.SplitHostPort(host)
	if err != nil || ip != "127.0.0.1" || actor == "" {
		return nil, errors.New("local auth requires an actor and 127.0.0.1 host")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return nil, errors.New("invalid loopback port")
	}
	instance, err := secret()
	if err != nil {
		return nil, err
	}
	reopen, err := secret()
	if err != nil {
		return nil, err
	}
	return &Boundary{host: host, actor: actor, instance: instance, reopen: reopen}, nil
}

// URL is the loopback origin bound to this server process.
func (b *Boundary) URL() string {
	return "http://" + b.host
}

// IssueLaunch returns a short-lived single-use secret to the trusted launcher.
// Deliver it in a POST header, never a URL or log.
func (b *Boundary) IssueLaunch() (string, error) {
	token, err := secret()
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.launchHash = sha256.Sum256([]byte(token))
	b.launchExpires = time.Now().Add(time.Minute)
	return token, nil
}

// Exchange must be registered as a POST web route with the framework's CSRF
// middleware enabled. The launcher first obtains a CSRF token in its browser.
func (b *Boundary) Exchange(r *web.Request) *web.Response {
	if r.Method != http.MethodPost || !b.validRequest(r, true) {
		return web.Abort(http.StatusForbidden)
	}
	token := r.Header.Get("X-Nexus-Launch")
	hash := sha256.Sum256([]byte(token))
	b.mu.Lock()
	valid := token != "" && time.Now().Before(b.launchExpires) && subtle.ConstantTimeCompare(hash[:], b.launchHash[:]) == 1
	if valid {
		b.launchHash = [32]byte{}
		b.launchExpires = time.Time{}
	}
	b.mu.Unlock()
	if !valid {
		return web.Abort(http.StatusForbidden)
	}
	r.Session().Regenerate()
	r.Session().Put(sessionKey, b.instance)
	r.Session().Put(sessionKey+"_expires", strconv.FormatInt(time.Now().Add(2*time.Hour).Unix(), 10))
	return web.NoContent().WithHeader("Cache-Control", "no-store")
}

// Handle protects research web routes. Keep Laravel's session and CSRF
// middleware enabled and configure its cookie HttpOnly and SameSite.
func (b *Boundary) Handle(r *web.Request, next web.Next) *web.Response {
	if !b.validRequest(r, r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions) {
		return web.Abort(http.StatusForbidden)
	}
	session, _ := r.Session().Value[string](sessionKey)
	expires, _ := r.Session().Value[string](sessionKey + "_expires")
	expiry, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || time.Now().Unix() >= expiry || subtle.ConstantTimeCompare([]byte(session), []byte(b.instance)) != 1 {
		return web.Abort(http.StatusUnauthorized)
	}
	return next(r.WithContext(context.WithValue(r, actorKey{}, b.actor))).WithHeader("Cache-Control", "no-store")
}

// Actor returns the server-derived actor after Handle has authorized a request.
func Actor(ctx context.Context) string {
	actor, _ := ctx.Value(actorKey{}).(string)
	return actor
}

func (b *Boundary) validRequest(r *web.Request, requireOrigin bool) bool {
	if r.Host != b.host {
		return false
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || net.ParseIP(peer) == nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return !requireOrigin
	}
	return origin == "http://"+b.host && !strings.ContainsAny(origin, "\r\n")
}

func secret() (string, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes[:]), nil
}
