package localauth

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"go.laravel.com/web"
)

// LaunchPage removes the launch fragment before exchanging it.
func (b *Boundary) LaunchPage(r *web.Request) *web.Response {
	if r.Method != http.MethodGet || !b.validRequest(r, false) {
		return web.Abort(http.StatusForbidden)
	}
	return web.HTML(`<!doctype html><meta charset="utf-8"><title>Opening Nexus</title><p id="status">Opening Nexus…</p><script>
const token = location.hash.slice(1);
history.replaceState(null, "", location.pathname);
const csrf = document.cookie.split("; ").find(x => x.startsWith("XSRF-TOKEN="));
if (!token || !csrf) { document.getElementById("status").textContent = "Launch expired. Start Nexus again."; }
else fetch("/research/launch/exchange", {method:"POST", headers:{"X-Nexus-Launch":token, "X-XSRF-TOKEN":decodeURIComponent(csrf.slice(11))}, credentials:"same-origin"}).then(r => {
 if (!r.ok) throw new Error(); location.replace("/research");
}).catch(() => { document.getElementById("status").textContent = "Launch failed. Start Nexus again."; });
</script>`).WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
}

// Serve opens the research app in the default browser on a random loopback
// port. ready, when non-nil, runs once the listener is bound and before the
// browser opens, so the caller can record the instance's address.
func Serve(ctx context.Context, actor string, handler func(*Boundary) (http.Handler, error), ready func(*Boundary)) error {
	return serve(ctx, "127.0.0.1:0", actor, handler, true, ready)
}

// ServeLocal runs the research app on a fixed loopback address and prints the
// one-time launch URL instead of opening a browser.
func ServeLocal(ctx context.Context, address, actor string, handler func(*Boundary) (http.Handler, error)) error {
	return serve(ctx, address, actor, handler, false, nil)
}

// serve binds before issuing a launch secret, preventing another process from
// taking the selected port between discovery and startup.
func serve(ctx context.Context, address, actor string, handler func(*Boundary) (http.Handler, error), open bool, ready func(*Boundary)) error {
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	boundary, err := New(listener.Addr().String(), actor)
	if err != nil {
		return err
	}
	app, err := handler(boundary)
	if err != nil {
		return err
	}
	if ready != nil {
		ready(boundary)
	}
	token, err := boundary.IssueLaunch()
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           app,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	launchURL := boundary.URL() + "/research/launch#" + token
	if open {
		if err := OpenBrowser(launchURL); err != nil {
			return fmt.Errorf("open browser: %w", err)
		}
	} else {
		fmt.Println("Nexus research UI:", launchURL)
		fmt.Println("Open the URL in a browser. It is single use and expires in one minute.")
	}
	err = server.Serve(listener)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// OpenBrowser opens url in the platform's default browser.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
