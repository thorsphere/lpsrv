// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package lpsrv

// Import packages
import (
	"net/http" // Import the net/http package for HTTP headers, requests, and middleware.
	"slices"   // Import the slices package for matching normalized allowed origins.
	"strings"  // Import the strings package for trimming and case-insensitive header comparisons.

	"github.com/thorsphere/tserr" // Import the tserr package for structured validation errors.
)

// DefaultHSTS is the default Strict-Transport-Security header value applied by
// SetSecurityHeaders, enforcing HTTPS for two years including subdomains.
const DefaultHSTS = "max-age=63072000; includeSubDomains"

// The following constants define HTTP header names, header values, and error field labels for browser security controls.
const (
	cacheControlHeader         = "Cache-Control"                // The HTTP response header disabling response caching.
	cacheControlNoStore        = "no-store"                     // The Cache-Control directive preventing storage of sensitive responses.
	xContentTypeOptionsHeader  = "X-Content-Type-Options"       // The HTTP response header disabling MIME sniffing.
	xContentTypeOptionsNoSniff = "nosniff"                      // The X-Content-Type-Options directive requiring declared content types.
	xFrameOptionsHeader        = "X-Frame-Options"              // The HTTP response header preventing clickjacking via framing.
	xFrameOptionsDeny          = "DENY"                         // The X-Frame-Options directive disallowing all framing.
	referrerPolicyHeader       = "Referrer-Policy"              // The HTTP response header controlling Referer leakage.
	referrerPolicyNoReferrer   = "no-referrer"                  // The Referrer-Policy directive omitting the Referer header.
	corpHeader                 = "Cross-Origin-Resource-Policy" // The HTTP response header restricting cross-origin resource embedding.
	corpSameOrigin             = "same-origin"                  // The Cross-Origin-Resource-Policy directive restricting reads to the same origin.
	hstsHeader                 = "Strict-Transport-Security"    // The HTTP response header enforcing HTTPS transport security.
	secFetchSiteHeader         = "Sec-Fetch-Site"               // The Fetch Metadata request header identifying the relationship between origin and target.
	secFetchSiteSameOrigin     = "same-origin"                  // The Sec-Fetch-Site value indicating a same-origin browser request.
	originHeader               = "Origin"                       // The HTTP request header identifying the initiating origin.
	nullOriginValue            = "null"                         // The opaque Origin header value sent by browsers under strict referrer policies.
	allowedOriginField         = "allowed origin"               // The field label reported when an AllowedOrigins entry is invalid.
)

// SameOriginConfig configures same-origin CSRF checks for IsSameOriginRequest
// and RequireSameOrigin. The zero value matches the request Origin host against
// r.Host and enforces HTTPS only when r.TLS is non-nil.
type SameOriginConfig struct {
	AllowedOrigins []string // Explicit trusted origins (scheme://host[:port]); falls back to r.Host when empty.
	RequireHTTPS   bool     // Whether to reject http origins even on non-TLS connections.
}

// SetSecurityHeaders applies baseline HTTP security response headers to w. It
// is a no-op when w is nil.
func SetSecurityHeaders(w http.ResponseWriter) {
	// Guard against a nil ResponseWriter.
	if w == nil {
		// Return without modifying headers when no writer was provided.
		return
	}
	// Access the response header map once to set all baseline security headers.
	headers := w.Header()
	// Prevent browsers and intermediaries from caching sensitive responses.
	headers.Set(cacheControlHeader, cacheControlNoStore)
	// Prevent MIME-type sniffing of response bodies.
	headers.Set(xContentTypeOptionsHeader, xContentTypeOptionsNoSniff)
	// Disallow embedding the response in frames to mitigate clickjacking.
	headers.Set(xFrameOptionsHeader, xFrameOptionsDeny)
	// Omit the Referer header on outgoing navigations and subresource requests.
	headers.Set(referrerPolicyHeader, referrerPolicyNoReferrer)
	// Restrict cross-origin reads of the response resource.
	headers.Set(corpHeader, corpSameOrigin)
	// Enforce HTTPS transport security for future browser requests.
	headers.Set(hstsHeader, DefaultHSTS)
}

// normalizeAllowedOrigins validates every entry in origins with ParseOrigin and
// returns a new slice of canonical lowercase origins, or a sanitized error if
// any entry is invalid.
func normalizeAllowedOrigins(origins []string) ([]string, error) {
	// Return nil without allocating when no explicit allowed origins were configured.
	if len(origins) == 0 {
		// Report an empty allowlist with no error.
		return nil, nil
	}
	// Allocate a defensive copy to hold canonicalized origins.
	normalized := make([]string, 0, len(origins))
	// Validate and canonicalize every configured origin.
	for _, raw := range origins {
		// Parse the configured origin using the strict origin validator.
		canonical, err := ParseOrigin(allowedOriginField, raw)
		// Fail closed if any configured origin is malformed.
		if err != nil {
			// Return nil and the sanitized validation error.
			return nil, err
		}
		// Append the canonical lowercase origin to the normalized allowlist.
		normalized = append(normalized, canonical)
	}
	// Return the validated allowlist and nil error.
	return normalized, nil
}

// IsSameOriginRequest reports whether r satisfies same-origin browser CSRF
// checks under cfg. It fails closed when r is nil, when both Sec-Fetch-Site and
// Origin are absent, when either header is duplicated, when Sec-Fetch-Site is
// present with a value other than same-origin, or when any configured entry in
// cfg.AllowedOrigins is invalid. An opaque Origin value of "null" is accepted
// only when Sec-Fetch-Site is same-origin.
func IsSameOriginRequest(r *http.Request, cfg SameOriginConfig) bool {
	// Fail closed when no request was provided.
	if r == nil {
		// Reject a nil request.
		return false
	}
	// Validate and canonicalize any configured AllowedOrigins so invalid config fails closed.
	allowed, err := normalizeAllowedOrigins(cfg.AllowedOrigins)
	// Reject the request when the configured allowlist contains an invalid origin.
	if err != nil {
		// Fail closed on invalid allowlist configuration.
		return false
	}
	// Read all Sec-Fetch-Site and Origin header values to detect duplicates.
	fetchSiteValues := r.Header.Values(secFetchSiteHeader)
	// Read all Origin header values to detect duplicates.
	originValues := r.Header.Values(originHeader)
	// Reject requests carrying duplicate Sec-Fetch-Site or Origin headers.
	if len(fetchSiteValues) > 1 || len(originValues) > 1 {
		// Fail closed on ambiguous duplicate browser headers.
		return false
	}
	// Track whether a valid Sec-Fetch-Site: same-origin header was supplied.
	hasSameOriginFetchSite := false
	// Require Sec-Fetch-Site to equal same-origin whenever the header is present.
	if len(fetchSiteValues) == 1 {
		// Trim surrounding whitespace before comparing the Fetch Metadata value.
		fetchSite := strings.TrimSpace(fetchSiteValues[0])
		// Reject any Sec-Fetch-Site value other than same-origin.
		if !strings.EqualFold(fetchSite, secFetchSiteSameOrigin) {
			// Fail closed on cross-site, same-site, none, or blank values.
			return false
		}
		// Record that Fetch Metadata confirmed a same-origin request.
		hasSameOriginFetchSite = true
	}
	// Handle requests that omit the Origin header.
	if len(originValues) == 0 {
		// Accept only when Sec-Fetch-Site: same-origin was present; fail closed if both are absent.
		return hasSameOriginFetchSite
	}
	// Trim surrounding whitespace from the single Origin header value.
	rawOrigin := strings.TrimSpace(originValues[0])
	// Allow Origin: null only when Fetch Metadata confirms same-origin (e.g., Firefox with Referrer-Policy: no-referrer).
	if strings.EqualFold(rawOrigin, nullOriginValue) {
		// Accept opaque null origins only alongside Sec-Fetch-Site: same-origin.
		return hasSameOriginFetchSite
	}
	// Validate and canonicalize the request Origin header.
	originURL, canonicalOrigin, err := parseOriginURL(defaultOriginField, rawOrigin)
	// Reject malformed Origin headers.
	if err != nil {
		// Fail closed when Origin is not a valid http or https origin.
		return false
	}
	// Reject cleartext http origins when HTTPS is required by configuration or TLS state.
	if (cfg.RequireHTTPS || r.TLS != nil) && strings.ToLower(originURL.Scheme) != httpsScheme {
		// Fail closed on scheme downgrade attempts.
		return false
	}
	// Match against the explicit AllowedOrigins list when configured.
	if len(allowed) > 0 {
		// Accept only origins present in the canonicalized allowlist.
		return slices.Contains(allowed, canonicalOrigin)
	}
	// Trim surrounding whitespace from the incoming Host header.
	requestHost := strings.TrimSpace(r.Host)
	// Reject requests with a blank Host when falling back to host matching.
	if requestHost == "" {
		// Fail closed when no target host is available for comparison.
		return false
	}
	// Match the parsed Origin host[:port] case-insensitively against r.Host.
	return strings.EqualFold(originURL.Host, requestHost)
}

// RequireSameOrigin returns an http.Handler that applies SetSecurityHeaders and
// enforces IsSameOriginRequest with cfg before invoking next, responding with
// 403 Forbidden when the check fails. It returns an error if next is a nil
// interface or a nil http.HandlerFunc, or if any entry in cfg.AllowedOrigins is
// invalid.
func RequireSameOrigin(next http.Handler, cfg SameOriginConfig) (http.Handler, error) {
	// Reject a missing downstream handler at construction time.
	if IsMissingHandler(next) {
		// Return an empty-handler error when next is nil.
		return nil, tserr.Empty("handler")
	}
	// Pre-validate and copy cfg.AllowedOrigins at construction time.
	allowed, err := normalizeAllowedOrigins(cfg.AllowedOrigins)
	// Propagate any sanitized allowlist validation error.
	if err != nil {
		// Return nil handler and the validation error.
		return nil, err
	}
	// Freeze the validated configuration so caller mutations do not affect the middleware.
	resolvedCfg := SameOriginConfig{
		AllowedOrigins: allowed,
		RequireHTTPS:   cfg.RequireHTTPS,
	}
	// Return middleware that sets security headers and enforces same-origin requests.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Apply baseline security headers on both accepted and rejected responses.
		SetSecurityHeaders(w)
		// Reject requests that fail same-origin CSRF validation.
		if !IsSameOriginRequest(r, resolvedCfg) {
			// Write a generic 403 Forbidden response.
			WriteError(w, http.StatusForbidden, nil)
			// Stop processing the rejected request.
			return
		}
		// Forward the validated same-origin request to next.
		next.ServeHTTP(w, r)
	}), nil
}
