package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gateRequest(t *testing.T, remote, proto string) int {
	t.Helper()
	wt := &webTLS{mode: tlsSelf}
	h := wt.gate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest("GET", "http://example.com/api/targets", nil)
	req.RemoteAddr = remote
	if proto != "" {
		req.Header.Set("X-Forwarded-Proto", proto)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// A forged X-Forwarded-Proto must not pass the HTTPS gate; the same header
// from a --trusted-proxy must.
func TestGateForwardedProto(t *testing.T) {
	if code := gateRequest(t, "203.0.113.9:1234", "https"); code != http.StatusUpgradeRequired {
		t.Fatalf("forged header: got %d, want 426", code)
	}
	if code := gateRequest(t, "203.0.113.9:1234", ""); code != http.StatusUpgradeRequired {
		t.Fatalf("plain http api: got %d, want 426", code)
	}
	ps, err := parseTrustedProxies("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	trustedProxies.Store(&ps)
	defer trustedProxies.Store(nil)
	if code := gateRequest(t, "127.0.0.1:1234", "https"); code != http.StatusOK {
		t.Fatalf("trusted proxy: got %d, want 200", code)
	}
	if code := gateRequest(t, "203.0.113.9:1234", "https"); code != http.StatusUpgradeRequired {
		t.Fatalf("untrusted beside trusted list: got %d, want 426", code)
	}
}

func TestPlainHTTPAllowed(t *testing.T) {
	for _, p := range []string{"/api/version", "/api/stats", "/api/cluster/join", "/api/cluster/config", "/api/cluster/report"} {
		req := httptest.NewRequest("GET", "http://example.com"+p, nil)
		if !plainHTTPAllowed(req) {
			t.Errorf("%s should stay reachable over plain HTTP", p)
		}
	}
	req := httptest.NewRequest("GET", "http://example.com/api/targets", nil)
	if plainHTTPAllowed(req) {
		t.Error("/api/targets must not be plain-HTTP allowed")
	}
}

// HTTPS is off by default: a fresh directory and an old installation alike.
func TestPlanTLSDefaultOff(t *testing.T) {
	empty := func(string) string { return "" }
	dir := t.TempDir()
	p, err := planTLS(dir, tlsFlags{}, "", empty)
	if err != nil || p.mode != tlsOff {
		t.Fatalf("fresh: mode %q err %v, want off", p.mode, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "curveping.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err = planTLS(dir, tlsFlags{}, "", empty)
	if err != nil || p.mode != tlsOff {
		t.Fatalf("existing: mode %q err %v, want off", p.mode, err)
	}
	p, err = planTLS(dir, tlsFlags{tls: true}, "", empty)
	if err != nil || p.mode != tlsSelf {
		t.Fatalf("--tls: mode %q err %v, want self", p.mode, err)
	}
}

func TestParseCertValidity(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, tc := range []struct {
		name string
		at   time.Time
		ok   bool
	}{
		{"valid", now, true},
		{"expired", now.Add(-400 * 24 * time.Hour), false},
		{"not yet valid", now.Add(2 * time.Hour), false},
	} {
		pem, err := makeSelfSigned(key, nil, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parseCert(pem, pem)
		if tc.ok && err != nil {
			t.Errorf("%s: rejected: %v", tc.name, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%s: accepted, want rejection", tc.name)
		}
	}
}

// An ended certificate given by --tls-cert must not keep curveping from
// starting: the probes matter more than the browser's warning.
func TestEndedCertFilesStillStart(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pem, err := makeSelfSigned(key, nil, time.Now().Add(-400*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "cert.pem")
	if err := os.WriteFile(file, pem, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := planTLS(dir, tlsFlags{cert: file, key: file}, "", func(string) string { return "" })
	if err != nil {
		t.Fatalf("refused to start: %v", err)
	}
	w, err := openWebTLS(dir, p)
	if err != nil {
		t.Fatalf("refused to start: %v", err)
	}
	if s := w.status(); s.Mode != tlsOwn || !strings.Contains(s.Problem, "expired on") {
		t.Errorf("mode %s, problem %q", s.Mode, s.Problem)
	}
}

// Behind an HTTPS proxy the session cookie is Secure, named by --trusted-proxy
// or not.
func TestCookieSecureBehindAnyProxy(t *testing.T) {
	req := httptest.NewRequest("POST", "http://example.com/api/login", nil)
	if claimsTLS(req) {
		t.Error("plain HTTP taken for HTTPS")
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	if !claimsTLS(req) {
		t.Error("the cookie would not be Secure")
	}
	if viaTLS(req) {
		t.Error("an unnamed proxy must not pass the gate or the private-key check")
	}
}
