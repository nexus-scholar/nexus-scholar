package localauth

import (
	"crypto/subtle"
	"net/http"

	"go.laravel.com/web"
)

// ReopenURL is the address a second launch opens to reach this instance. The
// secret travels in the fragment, so it never reaches the server or its logs.
func (b *Boundary) ReopenURL() string {
	return b.URL() + "/research/reopen#" + b.reopen
}

// ReopenPage hands the fragment secret to the exchange script.
func (b *Boundary) ReopenPage(r *web.Request) *web.Response {
	if r.Method != http.MethodGet || !b.validRequest(r, false) {
		return web.Abort(http.StatusForbidden)
	}
	return web.HTML(`<!doctype html><meta charset="utf-8"><title>Opening Nexus</title><p id="status">Opening Nexus…</p><script>
const secret = location.hash.slice(1);
history.replaceState(null, "", location.pathname);
const csrf = document.cookie.split("; ").find(x => x.startsWith("XSRF-TOKEN="));
if (!secret || !csrf) { document.getElementById("status").textContent = "Reopen failed. Start Nexus again."; }
else fetch("/research/reopen/exchange", {method:"POST", headers:{"X-Nexus-Reopen":secret, "X-XSRF-TOKEN":decodeURIComponent(csrf.slice(11))}, credentials:"same-origin"}).then(r => {
  if (!r.ok) throw new Error();
  return r.json();
}).then(({url}) => location.replace(url)).catch(() => { document.getElementById("status").textContent = "Reopen failed. Start Nexus again."; });
</script>`).WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
}

// ReopenExchange trades the instance's reopen secret for a fresh one-time
// launch URL. It must be registered as a POST web route with CSRF enabled.
func (b *Boundary) ReopenExchange(r *web.Request) *web.Response {
	if r.Method != http.MethodPost || !b.validRequest(r, true) {
		return web.Abort(http.StatusForbidden)
	}
	token := r.Header.Get("X-Nexus-Reopen")
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(b.reopen)) != 1 {
		return web.Abort(http.StatusForbidden)
	}
	launch, err := b.IssueLaunch()
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}

	return web.JSON(map[string]string{"url": b.URL() + "/research/launch#" + launch}).
		WithHeader("Cache-Control", "no-store")
}
