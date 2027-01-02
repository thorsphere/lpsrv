// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

// Package lpsrv provides composable [net/http] handlers and middleware,
// size-bounded JSON decoding, and server lifecycle helpers for Google Cloud Run
// and other HTTP services.
//
// # Key capabilities
//
//   - Bearer authentication: [ValidateBearerToken] checks RFC 6750 token
//     syntax. [RequireBearerAuth] takes a caller-supplied token, compares
//     fixed-length SHA-256 digests in constant time, and sends a Bearer
//     challenge on unauthorized requests.
//   - Probes, method guards, and deadlines: [HealthHandler] supports GET and
//     HEAD, [RequireMethod] sets Allow on 405 responses, and [IsMissingHandler]
//     detects nil interfaces and nil [http.HandlerFunc] values.
//     [TimeoutMiddleware] sets a per-request context deadline without extending
//     an earlier parent deadline. It neither interrupts handlers nor writes a
//     timeout response; handlers must honor context cancellation.
//   - Security headers and same-origin CSRF protection: [SetSecurityHeaders]
//     applies baseline browser security headers including [DefaultHSTS].
//     [IsSameOriginRequest] validates Fetch Metadata and Origin headers under
//     [SameOriginConfig], failing closed on missing, duplicate, or invalid
//     headers. [RequireSameOrigin] applies security headers and enforces
//     same-origin checks, responding with 403 Forbidden on failure.
//   - Sanitized URL and origin validation: [ValidateEndpointURL] validates
//     absolute HTTPS (or explicit loopback HTTP) endpoint URLs without mutating
//     input. [ParseOrigin] and [ParseServiceOrigin] validate and canonicalize
//     origins without including raw inputs or parser errors in returned errors.
//   - Strict JSON codecs and error responses: [ReadJSONBody] requires a single
//     application/json Content-Type header, bounds request body sizes, rejects
//     empty or whitespace-only bodies, and validates JSON syntax while returning
//     raw bytes for pass-through handlers. [DecodeJSON] bounds request body
//     sizes and rejects unknown struct fields and trailing data. [WriteJSON]
//     marshals before committing the response status so a marshaling failure
//     can produce a generic 500. [WriteError] passes through recognized 4xx
//     statuses and sends a generic 500 for all other statuses.
//   - Server configuration and lifecycle: [NewHTTPServer] configures a server
//     at an explicit address without starting it. [Option] values customize
//     settings, including the buffer that keeps the socket write timeout above
//     the request timeout. [Run] and [RunContext] listen on all interfaces using
//     PORT, defaulting to 8080 when unset, blank, or a bare colon. [Run] handles
//     SIGINT and SIGTERM. [RunContext] drains active requests on context
//     cancellation or unexpected listener exit and force-closes active
//     connections if the drain deadline expires. It returns listener failures
//     even if draining succeeds and preserves already-reported listener
//     failures alongside shutdown errors.
//
// [RequireEnv] lets callers explicitly read a required environment variable.
// It rejects unset or whitespace-only values and returns nonblank values
// unchanged.
package lpsrv
