// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package lpsrv_test

// Import packages
import (
	"crypto/tls"        // Import the crypto/tls package to simulate TLS-terminated requests.
	"net/http"          // Import the net/http package for HTTP headers, handlers, and status codes.
	"net/http/httptest" // Import the net/http/httptest package for socket-free requests and recorders.
	"testing"           // Import the testing package for table-driven unit tests.

	"github.com/thorsphere/lpsrv" // Import the lpsrv package under test.
	"github.com/thorsphere/tserr" // Import the tserr package for structured test assertions.
)

// TestSetSecurityHeaders verifies that SetSecurityHeaders tolerates a nil writer and sets all six baseline headers.
func TestSetSecurityHeaders(t *testing.T) {
	// Verify that a nil ResponseWriter is a safe no-op.
	lpsrv.SetSecurityHeaders(nil)
	// Record headers written to a non-nil ResponseWriter.
	w := httptest.NewRecorder()
	// Apply the baseline security headers.
	lpsrv.SetSecurityHeaders(w)
	// Define the six required security headers and their expected values.
	wantHeaders := map[string]string{
		"Cache-Control":                "no-store",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Strict-Transport-Security":    lpsrv.DefaultHSTS,
	}
	// Verify every expected header value.
	for name, want := range wantHeaders {
		// Compare the recorded header value with the required directive.
		checkHandlerString(t, name, w.Header().Get(name), want)
	}
	// Verify that no unexpected extra headers were added.
	if len(w.Header()) != len(wantHeaders) {
		// Report the unexpected header map count.
		t.Errorf("header count = %d, want %d (headers: %v)", len(w.Header()), len(wantHeaders), w.Header())
	}
}

// TestIsSameOriginRequest verifies Fetch Metadata, Origin, TLS, AllowedOrigins, and duplicate-header handling.
func TestIsSameOriginRequest(t *testing.T) {
	// Define cases covering all browser same-origin acceptance and fail-closed rejection paths.
	tests := []struct {
		name           string                 // The subtest name.
		nilRequest     bool                   // Whether to pass a nil *http.Request.
		host           string                 // The incoming request Host header.
		tls            bool                   // Whether to populate r.TLS.
		secFetchSites  []string               // The Sec-Fetch-Site header values to attach.
		origins        []string               // The Origin header values to attach.
		cfg            lpsrv.SameOriginConfig // The same-origin validation configuration.
		wantSameOrigin bool                   // Whether IsSameOriginRequest should return true.
	}{
		{name: "nil request fails closed", nilRequest: true},
		{name: "missing both headers fails closed", host: "example.com"},
		{name: "duplicate Sec-Fetch-Site fails closed", host: "example.com", secFetchSites: []string{"same-origin", "same-origin"}},
		{name: "duplicate Origin fails closed", host: "example.com", origins: []string{"https://example.com", "https://example.com"}},
		{name: "Sec-Fetch-Site cross-site rejected", host: "example.com", secFetchSites: []string{"cross-site"}, origins: []string{"https://example.com"}},
		{name: "Sec-Fetch-Site same-site rejected", host: "example.com", secFetchSites: []string{"same-site"}, origins: []string{"https://example.com"}},
		{name: "Sec-Fetch-Site blank rejected", host: "example.com", secFetchSites: []string{"  "}, origins: []string{"https://example.com"}},
		{name: "Sec-Fetch-Site same-origin alone accepted", host: "example.com", secFetchSites: []string{" Same-Origin "}, wantSameOrigin: true},
		{name: "Origin null without Sec-Fetch-Site rejected", host: "example.com", origins: []string{"null"}},
		{name: "Origin null with Sec-Fetch-Site same-origin accepted", host: "example.com", secFetchSites: []string{"same-origin"}, origins: []string{"null"}, wantSameOrigin: true},
		{name: "Origin matches r.Host case-insensitively", host: "Example.COM:8443", origins: []string{"https://example.com:8443"}, wantSameOrigin: true},
		{name: "Origin mismatch against r.Host rejected", host: "example.com", origins: []string{"https://evil.example"}},
		{name: "Origin with Sec-Fetch-Site same-origin still validates host", host: "example.com", secFetchSites: []string{"same-origin"}, origins: []string{"https://evil.example"}},
		{name: "blank r.Host fails closed without AllowedOrigins", host: "   ", origins: []string{"https://example.com"}},
		{name: "invalid Origin syntax rejected", host: "example.com", origins: []string{"https://example.com/path"}},
		{name: "invalid Origin port rejected", host: "example.com", origins: []string{"https://example.com:65536"}},
		{name: "http Origin allowed when non-TLS and RequireHTTPS false", host: "localhost:8080", origins: []string{"http://localhost:8080"}, wantSameOrigin: true},
		{name: "http Origin rejected when RequireHTTPS true", host: "localhost:8080", origins: []string{"http://localhost:8080"}, cfg: lpsrv.SameOriginConfig{RequireHTTPS: true}},
		{name: "http Origin rejected when r.TLS non-nil", host: "example.com", tls: true, origins: []string{"http://example.com"}},
		{name: "https Origin accepted when r.TLS non-nil and RequireHTTPS true", host: "example.com", tls: true, origins: []string{"https://example.com"}, cfg: lpsrv.SameOriginConfig{RequireHTTPS: true}, wantSameOrigin: true},
		{name: "AllowedOrigins matches normalized origin", host: "internal:8080", origins: []string{"HTTPS://App.Example.COM"}, cfg: lpsrv.SameOriginConfig{AllowedOrigins: []string{" https://app.example.com "}}, wantSameOrigin: true},
		{name: "AllowedOrigins rejects unlisted origin even if r.Host matches", host: "example.com", origins: []string{"https://example.com"}, cfg: lpsrv.SameOriginConfig{AllowedOrigins: []string{"https://app.example.com"}}},
		{name: "invalid AllowedOrigins fails closed", host: "example.com", secFetchSites: []string{"same-origin"}, cfg: lpsrv.SameOriginConfig{AllowedOrigins: []string{"https://example.com/path"}}},
	}
	// Run each same-origin validation scenario.
	for _, tt := range tests {
		// Check the boolean result returned by IsSameOriginRequest.
		t.Run(tt.name, func(t *testing.T) {
			// Leave the request nil when testing nil-request handling.
			var r *http.Request
			// Build a synthetic socket-free request for non-nil cases.
			if !tt.nilRequest {
				// Create a POST request targeting an example endpoint.
				r = httptest.NewRequest(http.MethodPost, "/submit", nil)
				// Assign the case's Host header verbatim.
				r.Host = tt.host
				// Simulate a TLS connection when requested by the case.
				if tt.tls {
					// Populate r.TLS with a non-nil connection state.
					r.TLS = &tls.ConnectionState{}
				}
				// Attach Sec-Fetch-Site header values directly to preserve duplicates.
				if len(tt.secFetchSites) > 0 {
					// Assign the slice verbatim to the canonical header key.
					r.Header["Sec-Fetch-Site"] = tt.secFetchSites
				}
				// Attach Origin header values directly to preserve duplicates.
				if len(tt.origins) > 0 {
					// Assign the slice verbatim to the canonical header key.
					r.Header["Origin"] = tt.origins
				}
			}
			// Evaluate the same-origin check under the case's configuration.
			if got := lpsrv.IsSameOriginRequest(r, tt.cfg); got != tt.wantSameOrigin {
				// Report the unexpected same-origin decision.
				t.Errorf("IsSameOriginRequest = %t, want %t", got, tt.wantSameOrigin)
			}
		})
	}
}

// TestRequireSameOriginConstruction verifies handler and AllowedOrigins validation at middleware construction time.
func TestRequireSameOriginConstruction(t *testing.T) {
	// Reuse a valid downstream handler for config validation cases.
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Write a distinct status code for valid requests.
		w.WriteHeader(http.StatusNoContent)
	})
	// Define cases for missing handlers and invalid AllowedOrigins entries.
	tests := []struct {
		name string                 // The subtest name.
		next http.Handler           // The downstream handler supplied to RequireSameOrigin.
		cfg  lpsrv.SameOriginConfig // The configuration supplied to RequireSameOrigin.
	}{
		{name: "nil handler interface"},
		{name: "nil HandlerFunc", next: http.HandlerFunc(nil)},
		{name: "invalid AllowedOrigins entry", next: okHandler, cfg: lpsrv.SameOriginConfig{AllowedOrigins: []string{"https://example.com/bad"}}},
		{name: "blank AllowedOrigins entry", next: okHandler, cfg: lpsrv.SameOriginConfig{AllowedOrigins: []string{"  "}}},
	}
	// Run each construction-failure case.
	for _, tt := range tests {
		// Check that RequireSameOrigin returns a nil handler and an error.
		t.Run(tt.name, func(t *testing.T) {
			// Attempt to construct the middleware.
			handler, err := lpsrv.RequireSameOrigin(tt.next, tt.cfg)
			// Require a non-nil construction error.
			if err == nil {
				// Report the missing construction error.
				t.Fatal(tserr.NilFailed("RequireSameOrigin"))
			}
			// Require a nil handler alongside the error.
			if handler != nil {
				// Report an unexpected non-nil handler on error.
				t.Errorf("RequireSameOrigin returned non-nil handler on error")
			}
		})
	}
}

// TestRequireSameOriginDispatch verifies security header injection, 403 rejection, forwarding, and config isolation.
func TestRequireSameOriginDispatch(t *testing.T) {
	// Track whether the downstream handler was invoked.
	calls := 0
	// Prepare a mutable AllowedOrigins slice to verify defensive copying.
	allowed := []string{"https://app.example.com"}
	// Build the middleware with a valid downstream handler and allowlist.
	handler, err := lpsrv.RequireSameOrigin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Record the downstream call.
		calls++
		// Write a distinct status code for forwarded requests.
		w.WriteHeader(http.StatusNoContent)
	}), lpsrv.SameOriginConfig{AllowedOrigins: allowed, RequireHTTPS: true})
	// Fail immediately if valid middleware construction returned an error.
	if err != nil {
		// Report the unexpected construction error.
		t.Fatal(tserr.NilExpected(&tserr.NilExpectedArgs{Op: "RequireSameOrigin", Err: err}))
	}
	// Mutate the caller's slice after construction to verify the middleware copied it.
	allowed[0] = "https://evil.example"
	// Define accepted and rejected dispatch requests.
	tests := []struct {
		name       string // The subtest name.
		origin     string // The Origin header value sent with the request.
		wantStatus int    // The expected HTTP response status.
		wantCalls  int    // The expected downstream invocation count for this case.
	}{
		{name: "allowed origin forwarded", origin: "https://app.example.com", wantStatus: http.StatusNoContent, wantCalls: 1},
		{name: "mutated caller origin rejected", origin: "https://evil.example", wantStatus: http.StatusForbidden, wantCalls: 0},
		{name: "missing origin rejected", wantStatus: http.StatusForbidden, wantCalls: 0},
	}
	// Dispatch each request through the constructed middleware.
	for _, tt := range tests {
		// Check status, security headers, body, and downstream invocation count.
		t.Run(tt.name, func(t *testing.T) {
			// Reset the downstream call counter for this subtest.
			calls = 0
			// Build a socket-free POST request.
			r := httptest.NewRequest(http.MethodPost, "/action", nil)
			// Attach the Origin header when specified by the case.
			if tt.origin != "" {
				// Set the Origin request header.
				r.Header.Set("Origin", tt.origin)
			}
			// Record the middleware response.
			w := httptest.NewRecorder()
			// Dispatch the request through RequireSameOrigin.
			handler.ServeHTTP(w, r)
			// Verify the committed status code.
			resp := recordedHandlerResponse(t, w, tt.wantStatus)
			// Verify baseline security headers are present on both accepted and rejected responses.
			checkHandlerString(t, "Cache-Control", resp.Header.Get("Cache-Control"), "no-store")
			// Verify X-Content-Type-Options header.
			checkHandlerString(t, "X-Content-Type-Options", resp.Header.Get("X-Content-Type-Options"), "nosniff")
			// Verify X-Frame-Options header.
			checkHandlerString(t, "X-Frame-Options", resp.Header.Get("X-Frame-Options"), "DENY")
			// Verify Referrer-Policy header.
			checkHandlerString(t, "Referrer-Policy", resp.Header.Get("Referrer-Policy"), "no-referrer")
			// Verify Cross-Origin-Resource-Policy header.
			checkHandlerString(t, "Cross-Origin-Resource-Policy", resp.Header.Get("Cross-Origin-Resource-Policy"), "same-origin")
			// Verify Strict-Transport-Security header.
			checkHandlerString(t, "Strict-Transport-Security", resp.Header.Get("Strict-Transport-Security"), lpsrv.DefaultHSTS)
			// Check the downstream call count.
			if calls != tt.wantCalls {
				// Report unexpected forwarding or missed dispatch.
				t.Errorf("downstream calls = %d, want %d", calls, tt.wantCalls)
			}
			// Check the generic 403 body on rejected requests.
			if tt.wantStatus == http.StatusForbidden {
				// Verify that the rejection body is the standard status text.
				checkHandlerString(t, "response body", w.Body.String(), "Forbidden\n")
			}
		})
	}
}
