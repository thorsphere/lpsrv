// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package lpsrv

// Import packages
import (
	"net/url" // Import the net/url package for parsing and inspecting URL components.
	"strconv" // Import the strconv package for base-10 TCP port validation.
	"strings" // Import the strings package for case-insensitive host and syntax checks.

	"github.com/thorsphere/tserr" // Import the tserr package for sanitized validation errors.
)

// The following constants define URL schemes, loopback hostnames, and default field labels.
const (
	httpScheme          = "http"      // The cleartext HTTP URL scheme permitted only on loopback or non-HTTPS origins.
	httpsScheme         = "https"     // The HTTPS URL scheme required for non-loopback endpoints and service origins.
	localhostHost       = "localhost" // The loopback hostname permitted for cleartext HTTP endpoints.
	ipv4LoopbackHost    = "127.0.0.1" // The IPv4 loopback address permitted for cleartext HTTP endpoints.
	ipv6LoopbackHost    = "::1"       // The IPv6 loopback address permitted for cleartext HTTP endpoints.
	defaultURLField     = "URL"       // The fallback field label used in ValidateEndpointURL errors when field is blank.
	defaultOriginField  = "origin"    // The fallback field label used in origin validation errors when field is blank.
	disallowedURLChars  = "# "        // The raw URL characters rejected before or alongside url.Parse checks.
	trailingSlashSuffix = "/"         // The single trailing slash trimmed by ParseServiceOrigin.
)

// normalizeField returns field trimmed of surrounding whitespace, or fallback
// when field is empty or whitespace-only.
func normalizeField(field, fallback string) string {
	// Trim surrounding whitespace from the caller-supplied field label.
	trimmed := strings.TrimSpace(field)
	// Substitute the fallback label when no nonblank field name was provided.
	if trimmed == "" {
		// Return the default field label for error reporting.
		return fallback
	}
	// Return the trimmed field label.
	return trimmed
}

// isLoopbackHost reports whether host is an explicit loopback host
// (localhost, 127.0.0.1, or ::1), matching localhost case-insensitively.
func isLoopbackHost(host string) bool {
	// Match only explicit loopback identifiers without DNS resolution.
	return strings.EqualFold(host, localhostHost) || host == ipv4LoopbackHost || host == ipv6LoopbackHost
}

// validateTCPPort returns nil if u has no explicit port or has a valid base-10
// TCP port in the range 1..65535, and returns a sanitized invalid-format error
// naming field otherwise.
func validateTCPPort(field string, u *url.URL) error {
	// Extract the explicit port component, if any.
	port := u.Port()
	// Check explicit ports as well as bare trailing colons that leave Port empty.
	if port != "" || strings.HasSuffix(u.Host, ":") {
		// Parse the port strictly as an unsigned 16-bit base-10 integer.
		n, err := strconv.ParseUint(port, 10, 16)
		// Reject unparseable ports and port 0.
		if err != nil || n < 1 {
			// Return a sanitized format error without echoing the port or URL.
			return tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: field, Detail: "must specify a valid TCP port between 1 and 65535"})
		}
	}
	// Return nil when no port is specified or the port is valid.
	return nil
}

// ValidateEndpointURL returns nil if rawURL is a valid absolute endpoint URL
// using https (or http on explicit loopback hosts localhost, 127.0.0.1, or
// ::1) without userinfo, query parameters, fragments, or ASCII spaces, and
// returns a sanitized error naming field (defaulting to "URL") otherwise. It
// does not trim or mutate rawURL, and never includes rawURL or parser error
// text in the returned error.
func ValidateEndpointURL(field, rawURL string) error {
	// Resolve the field label for sanitized error messages.
	name := normalizeField(field, defaultURLField)
	// Reject empty input, bare fragments, and ASCII spaces before parsing.
	if rawURL == "" || strings.ContainsAny(rawURL, disallowedURLChars) {
		// Return a sanitized format error without echoing rawURL.
		return tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must be an absolute https URL (or http on localhost, 127.0.0.1, or ::1) without spaces, query, or fragment"})
	}
	// Parse rawURL verbatim without trimming or mutating it.
	u, err := url.Parse(rawURL)
	// Reject malformed URLs, relative references, opaque URLs, missing hosts, and userinfo.
	if err != nil || !u.IsAbs() || u.Opaque != "" || u.Hostname() == "" || u.User != nil {
		// Return a sanitized format error without including url.Parse error text.
		return tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must be an absolute URL with a host and without userinfo"})
	}
	// Reject any query string (including a bare ?) or fragment component.
	if u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		// Return a sanitized format error without echoing rawURL.
		return tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must not include a query or fragment"})
	}
	// Validate any explicit TCP port or bare trailing colon.
	if err := validateTCPPort(name, u); err != nil {
		// Propagate the sanitized port validation error.
		return err
	}
	// Normalize the scheme to lowercase for comparison.
	scheme := strings.ToLower(u.Scheme)
	// Allow HTTPS unconditionally and cleartext HTTP only on explicit loopback hosts.
	if scheme == httpsScheme || (scheme == httpScheme && isLoopbackHost(u.Hostname())) {
		// Return nil to indicate a valid endpoint URL.
		return nil
	}
	// Reject unsupported schemes and non-loopback cleartext HTTP endpoints.
	return tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must use https (or http on localhost, 127.0.0.1, or ::1)"})
}

// parseOriginURL parses and validates rawOrigin as an HTTP or HTTPS origin,
// returning the parsed URL, the canonical lowercase scheme://host[:port]
// string, and nil on success, or a sanitized error naming field otherwise.
func parseOriginURL(field, rawOrigin string) (*url.URL, string, error) {
	// Resolve the field label for sanitized error messages.
	name := normalizeField(field, defaultOriginField)
	// Trim surrounding whitespace before validating origin syntax.
	trimmed := strings.TrimSpace(rawOrigin)
	// Reject empty input, bare fragments, and embedded ASCII spaces.
	if trimmed == "" || strings.ContainsAny(trimmed, disallowedURLChars) {
		// Return a sanitized format error without echoing rawOrigin.
		return nil, "", tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must be an http or https origin (scheme://host[:port])"})
	}
	// Parse the trimmed origin string.
	u, err := url.Parse(trimmed)
	// Reject malformed URLs, relative references, opaque URLs, missing hosts, and userinfo.
	if err != nil || !u.IsAbs() || u.Opaque != "" || u.Hostname() == "" || u.User != nil {
		// Return a sanitized format error without including url.Parse error text.
		return nil, "", tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must be an http or https origin (scheme://host[:port])"})
	}
	// Normalize the scheme to lowercase for validation and canonical formatting.
	scheme := strings.ToLower(u.Scheme)
	// Require an http or https scheme.
	if scheme != httpScheme && scheme != httpsScheme {
		// Return a sanitized format error for unsupported schemes.
		return nil, "", tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must use the http or https scheme"})
	}
	// Reject paths, queries (including bare ?), and fragments.
	if u.Path != "" || u.RawPath != "" || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		// Return a sanitized format error without echoing rawOrigin.
		return nil, "", tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must not include a path, query, or fragment"})
	}
	// Validate any explicit TCP port or bare trailing colon.
	if err := validateTCPPort(name, u); err != nil {
		// Propagate the sanitized port validation error.
		return nil, "", err
	}
	// Build the canonical lowercase origin string.
	canonical := scheme + "://" + strings.ToLower(u.Host)
	// Return the parsed URL, canonical origin, and nil error.
	return u, canonical, nil
}

// ParseOrigin validates rawOrigin as an HTTP or HTTPS origin (scheme://host[:port])
// after trimming surrounding whitespace, and returns the canonical lowercase
// origin string or a sanitized error naming field (defaulting to "origin"). It
// rejects paths, queries, fragments, userinfo, embedded spaces, empty hosts,
// and invalid ports, and never includes rawOrigin in the returned error.
func ParseOrigin(field, rawOrigin string) (string, error) {
	// Parse and validate the origin using the shared helper.
	_, canonical, err := parseOriginURL(field, rawOrigin)
	// Propagate any sanitized validation error.
	if err != nil {
		// Return an empty origin alongside the validation error.
		return "", err
	}
	// Return the canonical lowercase origin string.
	return canonical, nil
}

// ParseServiceOrigin validates rawOrigin as a service base origin after
// trimming surrounding whitespace and at most one trailing slash, and returns
// the canonical lowercase scheme://host[:port] string or a sanitized error
// naming field (defaulting to "origin"). It enforces HTTPS except for explicit
// loopback hosts (localhost, 127.0.0.1, and ::1) and never includes rawOrigin
// in the returned error.
func ParseServiceOrigin(field, rawOrigin string) (string, error) {
	// Resolve the field label for sanitized error messages.
	name := normalizeField(field, defaultOriginField)
	// Trim surrounding whitespace and at most one trailing slash.
	candidate := strings.TrimSuffix(strings.TrimSpace(rawOrigin), trailingSlashSuffix)
	// Validate the candidate as a strict HTTP or HTTPS origin.
	u, canonical, err := parseOriginURL(name, candidate)
	// Propagate any sanitized origin validation error.
	if err != nil {
		// Return an empty origin alongside the validation error.
		return "", err
	}
	// Enforce HTTPS except for explicit loopback hosts.
	if strings.ToLower(u.Scheme) != httpsScheme && !isLoopbackHost(u.Hostname()) {
		// Return a sanitized format error for non-loopback cleartext HTTP origins.
		return "", tserr.InvalidFormat(&tserr.InvalidFormatArgs{F: name, Detail: "must use https (or http on localhost, 127.0.0.1, or ::1)"})
	}
	// Return the canonical lowercase service origin string.
	return canonical, nil
}
