package localauth

import (
	"net/http/httptest"
	"testing"

	"go.laravel.com/web"
)

func TestBoundaryValidatesLoopbackHostAndOrigin(t *testing.T) {
	b, err := New("127.0.0.1:4321", "actor-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, host, peer, origin string
		requireOrigin, valid     bool
	}{
		{"read", "127.0.0.1:4321", "127.0.0.1:1234", "", false, true},
		{"write", "127.0.0.1:4321", "127.0.0.1:1234", "http://127.0.0.1:4321", true, true},
		{"missing origin", "127.0.0.1:4321", "127.0.0.1:1234", "", true, false},
		{"wrong origin", "127.0.0.1:4321", "127.0.0.1:1234", "http://evil.test", false, false},
		{"dns rebinding", "evil.test:4321", "127.0.0.1:1234", "", false, false},
		{"remote peer", "127.0.0.1:4321", "192.0.2.1:1234", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://127.0.0.1:4321/", nil)
			req.Host, req.RemoteAddr = tc.host, tc.peer
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if got := b.validRequest(&web.Request{Request: req}, tc.requireOrigin); got != tc.valid {
				t.Fatalf("validRequest = %v, want %v", got, tc.valid)
			}
		})
	}
}

func TestRejectsUntrustedConfiguration(t *testing.T) {
	for _, host := range []string{"localhost:1234", "0.0.0.0:1234", "127.0.0.1:0", "127.0.0.1:0123"} {
		if _, err := New(host, "actor"); err == nil {
			t.Errorf("accepted host %q", host)
		}
	}
	if _, err := New("127.0.0.1:1234", ""); err == nil {
		t.Fatal("accepted empty actor")
	}
}
