// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package lpsrv_test

// Import packages
import (
	"strings" // Import the strings package to verify field labels and error sanitization.
	"testing" // Import the testing package for table-driven unit tests.

	"github.com/thorsphere/lpsrv" // Import the lpsrv package under test.
	"github.com/thorsphere/tserr" // Import the tserr package for structured test assertions.
)

// TestValidateEndpointURL verifies endpoint URL validation rules and error sanitization.
func TestValidateEndpointURL(t *testing.T) {
	// Define valid endpoint URLs and invalid inputs covering schemes, ports, syntax, and secrets.
	tests := []struct {
		name      string // The subtest name.
		field     string // The field label passed to ValidateEndpointURL.
		rawURL    string // The candidate endpoint URL.
		wantErr   bool   // Whether validation should fail.
		wantField string // The field label expected in any returned error.
		secret    string // A substring from rawURL that must never appear in the returned error.
	}{
		{name: "https root", field: "issuer URL", rawURL: "https://issuer.example.com"},
		{name: "https with path and port", field: "redirect URL", rawURL: "https://app.example.com:8443/oauth/callback"},
		{name: "uppercase scheme and host", field: "issuer URL", rawURL: "HTTPS://Issuer.Example.COM/tenant"},
		{name: "http localhost", field: "issuer URL", rawURL: "http://localhost:8080/callback"},
		{name: "http uppercase localhost", field: "issuer URL", rawURL: "http://LOCALHOST/callback"},
		{name: "http ipv4 loopback", field: "issuer URL", rawURL: "http://127.0.0.1:8080/callback"},
		{name: "http ipv6 loopback with port", field: "issuer URL", rawURL: "http://[::1]:8080/callback"},
		{name: "http ipv6 loopback without port", field: "issuer URL", rawURL: "http://[::1]/callback"},
		{name: "https max valid port", field: "issuer URL", rawURL: "https://example.com:65535/path"},
		{name: "https min valid port", field: "issuer URL", rawURL: "https://example.com:1/path"},
		{name: "empty URL uses default field", field: "  ", rawURL: "", wantErr: true, wantField: "URL"},
		{name: "non-loopback http rejected", field: "issuer URL", rawURL: "http://secret-host.example.com/callback", wantErr: true, wantField: "issuer URL", secret: "secret-host.example.com"},
		{name: "unsupported scheme rejected", field: "issuer URL", rawURL: "ftp://secret-ftp.example.com/path", wantErr: true, wantField: "issuer URL", secret: "secret-ftp.example.com"},
		{name: "relative URL rejected", field: "redirect URL", rawURL: "/secret/callback", wantErr: true, wantField: "redirect URL", secret: "/secret/callback"},
		{name: "opaque URL rejected", field: "issuer URL", rawURL: "https:secret-opaque.example.com", wantErr: true, wantField: "issuer URL", secret: "secret-opaque.example.com"},
		{name: "missing hostname rejected", field: "issuer URL", rawURL: "https://:8443/secret-path", wantErr: true, wantField: "issuer URL", secret: "secret-path"},
		{name: "userinfo rejected", field: "issuer URL", rawURL: "https://user:topsecret@example.com/path", wantErr: true, wantField: "issuer URL", secret: "topsecret"},
		{name: "query string rejected", field: "redirect URL", rawURL: "https://example.com/cb?token=secret123", wantErr: true, wantField: "redirect URL", secret: "secret123"},
		{name: "bare question mark rejected", field: "redirect URL", rawURL: "https://secret-query.example.com/cb?", wantErr: true, wantField: "redirect URL", secret: "secret-query.example.com"},
		{name: "fragment rejected", field: "redirect URL", rawURL: "https://example.com/cb#secretfrag", wantErr: true, wantField: "redirect URL", secret: "secretfrag"},
		{name: "bare hash rejected", field: "redirect URL", rawURL: "https://secret-hash.example.com/cb#", wantErr: true, wantField: "redirect URL", secret: "secret-hash.example.com"},
		{name: "leading space rejected without trimming", field: "issuer URL", rawURL: " https://secret-lead.example.com", wantErr: true, wantField: "issuer URL", secret: "secret-lead.example.com"},
		{name: "trailing space rejected without trimming", field: "issuer URL", rawURL: "https://secret-trail.example.com ", wantErr: true, wantField: "issuer URL", secret: "secret-trail.example.com"},
		{name: "embedded space rejected", field: "issuer URL", rawURL: "https://example.com/my secret", wantErr: true, wantField: "issuer URL", secret: "my secret"},
		{name: "port zero rejected", field: "issuer URL", rawURL: "https://secret-p0.example.com:0/path", wantErr: true, wantField: "issuer URL", secret: "secret-p0.example.com"},
		{name: "port 65536 rejected", field: "issuer URL", rawURL: "https://secret-p65536.example.com:65536/path", wantErr: true, wantField: "issuer URL", secret: "secret-p65536.example.com"},
		{name: "non-numeric port rejected", field: "issuer URL", rawURL: "https://secret-abc.example.com:abc/path", wantErr: true, wantField: "issuer URL", secret: "secret-abc.example.com"},
		{name: "trailing colon rejected", field: "issuer URL", rawURL: "https://secret-colon.example.com:/path", wantErr: true, wantField: "issuer URL", secret: "secret-colon.example.com"},
		{name: "parse error sanitized", field: "issuer URL", rawURL: "https://secret-ctrl.example.com/\x7f", wantErr: true, wantField: "issuer URL", secret: "secret-ctrl.example.com"},
	}
	// Run each endpoint URL validation case.
	for _, tt := range tests {
		// Verify acceptance, rejection, field label, and error sanitization.
		t.Run(tt.name, func(t *testing.T) {
			// Validate the candidate URL.
			err := lpsrv.ValidateEndpointURL(tt.field, tt.rawURL)
			// Check that valid URLs return nil.
			if !tt.wantErr {
				// Report any unexpected validation error.
				if err != nil {
					// Fail with the unexpected error.
					t.Fatal(tserr.NilExpected(&tserr.NilExpectedArgs{Op: "ValidateEndpointURL", Err: err}))
				}
				// Stop checking error details for valid inputs.
				return
			}
			// Require a non-nil error for invalid inputs.
			if err == nil {
				// Report the missing validation error.
				t.Fatal(tserr.NilFailed("ValidateEndpointURL"))
			}
			// Check that the sanitized error names the expected field label.
			if !strings.Contains(err.Error(), tt.wantField) {
				// Report the missing field label in the error message.
				t.Errorf("error %q does not contain field %q", err.Error(), tt.wantField)
			}
			// Verify that raw input secrets never leak into the returned error.
			if tt.secret != "" && strings.Contains(err.Error(), tt.secret) {
				// Fail without echoing the secret value.
				t.Fatal("validation error exposes raw URL input")
			}
		})
	}
}

// TestParseOrigin verifies origin parsing, canonicalization, and error sanitization.
func TestParseOrigin(t *testing.T) {
	// Define valid origins and invalid inputs covering normalization, components, ports, and secrets.
	tests := []struct {
		name      string // The subtest name.
		field     string // The field label passed to ParseOrigin.
		rawOrigin string // The candidate origin string.
		want      string // The expected canonical lowercase origin on success.
		wantErr   bool   // Whether parsing should fail.
		wantField string // The field label expected in any returned error.
		secret    string // A substring from rawOrigin that must never appear in the returned error.
	}{
		{name: "https origin", field: "origin", rawOrigin: "https://example.com", want: "https://example.com"},
		{name: "uppercase scheme and host trimmed", field: "origin", rawOrigin: "  HTTPS://Example.COM:8443 \t", want: "https://example.com:8443"},
		{name: "http non-loopback allowed in ParseOrigin", field: "origin", rawOrigin: "http://example.com:8080", want: "http://example.com:8080"},
		{name: "http localhost", field: "origin", rawOrigin: "HTTP://LOCALHOST:3000", want: "http://localhost:3000"},
		{name: "http ipv4 loopback", field: "origin", rawOrigin: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "http ipv6 loopback", field: "origin", rawOrigin: "http://[::1]:8080", want: "http://[::1]:8080"},
		{name: "https ipv6 uppercase normalized", field: "origin", rawOrigin: "HTTPS://[2001:DB8::1]:8443", want: "https://[2001:db8::1]:8443"},
		{name: "empty origin uses default field", field: "", rawOrigin: "   ", wantErr: true, wantField: "origin"},
		{name: "trailing slash rejected", field: "origin", rawOrigin: "https://secret-slash.example.com/", wantErr: true, wantField: "origin", secret: "secret-slash.example.com"},
		{name: "path rejected", field: "origin", rawOrigin: "https://example.com/secret-path", wantErr: true, wantField: "origin", secret: "secret-path"},
		{name: "query rejected", field: "origin", rawOrigin: "https://example.com?token=secret123", wantErr: true, wantField: "origin", secret: "secret123"},
		{name: "bare question mark rejected", field: "origin", rawOrigin: "https://secret-q.example.com?", wantErr: true, wantField: "origin", secret: "secret-q.example.com"},
		{name: "fragment rejected", field: "origin", rawOrigin: "https://example.com#secretfrag", wantErr: true, wantField: "origin", secret: "secretfrag"},
		{name: "bare hash rejected", field: "origin", rawOrigin: "https://secret-h.example.com#", wantErr: true, wantField: "origin", secret: "secret-h.example.com"},
		{name: "embedded space rejected", field: "origin", rawOrigin: "https://sec ret.example.com", wantErr: true, wantField: "origin", secret: "sec ret"},
		{name: "userinfo rejected", field: "origin", rawOrigin: "https://user:topsecret@example.com", wantErr: true, wantField: "origin", secret: "topsecret"},
		{name: "bare port without host rejected", field: "origin", rawOrigin: ":8080", wantErr: true, wantField: "origin", secret: ":8080"},
		{name: "scheme with bare port rejected", field: "origin", rawOrigin: "https://:8080", wantErr: true, wantField: "origin", secret: ":8080"},
		{name: "opaque URL rejected", field: "origin", rawOrigin: "https:secret-opaque.example.com", wantErr: true, wantField: "origin", secret: "secret-opaque.example.com"},
		{name: "unsupported scheme rejected", field: "custom origin", rawOrigin: "ftp://secret-ftp.example.com", wantErr: true, wantField: "custom origin", secret: "secret-ftp.example.com"},
		{name: "port zero rejected", field: "origin", rawOrigin: "https://secret-p0.example.com:0", wantErr: true, wantField: "origin", secret: "secret-p0.example.com"},
		{name: "port 65536 rejected", field: "origin", rawOrigin: "https://secret-p65536.example.com:65536", wantErr: true, wantField: "origin", secret: "secret-p65536.example.com"},
		{name: "non-numeric port rejected", field: "origin", rawOrigin: "https://secret-abc.example.com:abc", wantErr: true, wantField: "origin", secret: "secret-abc.example.com"},
		{name: "trailing colon rejected", field: "origin", rawOrigin: "https://secret-colon.example.com:", wantErr: true, wantField: "origin", secret: "secret-colon.example.com"},
	}
	// Run each origin parsing case.
	for _, tt := range tests {
		// Verify canonical output, error reporting, and sanitization.
		t.Run(tt.name, func(t *testing.T) {
			// Parse the candidate origin.
			got, err := lpsrv.ParseOrigin(tt.field, tt.rawOrigin)
			// Check canonical output when parsing should succeed.
			if !tt.wantErr {
				// Report any unexpected parse error.
				if err != nil {
					// Fail with the unexpected error.
					t.Fatal(tserr.NilExpected(&tserr.NilExpectedArgs{Op: "ParseOrigin", Err: err}))
				}
				// Verify the canonicalized origin string.
				checkHandlerString(t, "canonical origin", got, tt.want)
				// Stop checking error details for valid inputs.
				return
			}
			// Require a non-nil error for invalid inputs.
			if err == nil {
				// Report the missing validation error.
				t.Fatal(tserr.NilFailed("ParseOrigin"))
			}
			// Require an empty return string alongside the error.
			checkHandlerString(t, "origin on error", got, "")
			// Check that the sanitized error names the expected field label.
			if !strings.Contains(err.Error(), tt.wantField) {
				// Report the missing field label in the error message.
				t.Errorf("error %q does not contain field %q", err.Error(), tt.wantField)
			}
			// Verify that raw input secrets never leak into the returned error.
			if tt.secret != "" && strings.Contains(err.Error(), tt.secret) {
				// Fail without echoing the secret value.
				t.Fatal("validation error exposes raw origin input")
			}
		})
	}
}

// TestParseServiceOrigin verifies service origin parsing, single trailing slash handling, HTTPS enforcement, and error sanitization.
func TestParseServiceOrigin(t *testing.T) {
	// Define valid service origins and invalid inputs covering trailing slashes, loopback HTTP, and secrets.
	tests := []struct {
		name      string // The subtest name.
		field     string // The field label passed to ParseServiceOrigin.
		rawOrigin string // The candidate service origin string.
		want      string // The expected canonical lowercase service origin on success.
		wantErr   bool   // Whether parsing should fail.
		wantField string // The field label expected in any returned error.
		secret    string // A substring from rawOrigin that must never appear in the returned error.
	}{
		{name: "https without slash", field: "upstream origin", rawOrigin: "https://api.example.com", want: "https://api.example.com"},
		{name: "https with single trailing slash", field: "upstream origin", rawOrigin: "  HTTPS://API.Example.COM:8443/  ", want: "https://api.example.com:8443"},
		{name: "http localhost with trailing slash", field: "upstream origin", rawOrigin: "http://localhost:8080/", want: "http://localhost:8080"},
		{name: "http ipv4 loopback", field: "upstream origin", rawOrigin: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "http ipv6 loopback with trailing slash", field: "upstream origin", rawOrigin: "http://[::1]:8080/", want: "http://[::1]:8080"},
		{name: "double trailing slash rejected", field: "upstream origin", rawOrigin: "https://secret-dbl.example.com//", wantErr: true, wantField: "upstream origin", secret: "secret-dbl.example.com"},
		{name: "non-root path rejected", field: "upstream origin", rawOrigin: "https://example.com/secret-v1", wantErr: true, wantField: "upstream origin", secret: "secret-v1"},
		{name: "non-root path with trailing slash rejected", field: "upstream origin", rawOrigin: "https://example.com/secret-v1/", wantErr: true, wantField: "upstream origin", secret: "secret-v1"},
		{name: "non-loopback http rejected", field: "upstream origin", rawOrigin: "http://secret-api.example.com/", wantErr: true, wantField: "upstream origin", secret: "secret-api.example.com"},
		{name: "blank field uses default label", field: "", rawOrigin: "http://secret-default.example.com", wantErr: true, wantField: "origin", secret: "secret-default.example.com"},
		{name: "userinfo rejected", field: "upstream origin", rawOrigin: "https://user:topsecret@api.example.com/", wantErr: true, wantField: "upstream origin", secret: "topsecret"},
		{name: "invalid port rejected", field: "upstream origin", rawOrigin: "https://secret-port.example.com:65536/", wantErr: true, wantField: "upstream origin", secret: "secret-port.example.com"},
	}
	// Run each service origin parsing case.
	for _, tt := range tests {
		// Verify canonical output, error reporting, and sanitization.
		t.Run(tt.name, func(t *testing.T) {
			// Parse the candidate service origin.
			got, err := lpsrv.ParseServiceOrigin(tt.field, tt.rawOrigin)
			// Check canonical output when parsing should succeed.
			if !tt.wantErr {
				// Report any unexpected parse error.
				if err != nil {
					// Fail with the unexpected error.
					t.Fatal(tserr.NilExpected(&tserr.NilExpectedArgs{Op: "ParseServiceOrigin", Err: err}))
				}
				// Verify the canonicalized service origin string.
				checkHandlerString(t, "canonical service origin", got, tt.want)
				// Stop checking error details for valid inputs.
				return
			}
			// Require a non-nil error for invalid inputs.
			if err == nil {
				// Report the missing validation error.
				t.Fatal(tserr.NilFailed("ParseServiceOrigin"))
			}
			// Require an empty return string alongside the error.
			checkHandlerString(t, "service origin on error", got, "")
			// Check that the sanitized error names the expected field label.
			if !strings.Contains(err.Error(), tt.wantField) {
				// Report the missing field label in the error message.
				t.Errorf("error %q does not contain field %q", err.Error(), tt.wantField)
			}
			// Verify that raw input secrets never leak into the returned error.
			if tt.secret != "" && strings.Contains(err.Error(), tt.secret) {
				// Fail without echoing the secret value.
				t.Fatal("validation error exposes raw service origin input")
			}
		})
	}
}
