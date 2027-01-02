# lpsrv

[![PkgGoDev](https://pkg.go.dev/badge/mod/github.com/thorsphere/lpsrv)](https://pkg.go.dev/mod/github.com/thorsphere/lpsrv)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/thorsphere/lpsrv)
![GitHub release (latest by date)](https://img.shields.io/github/v/release/thorsphere/lpsrv)
![GitHub Top Language](https://img.shields.io/github/languages/top/thorsphere/lpsrv)
[![CodeFactor](https://www.codefactor.io/repository/github/thorsphere/lpsrv/badge)](https://www.codefactor.io/repository/github/thorsphere/lpsrv)
![OSS Lifecycle](https://img.shields.io/osslifecycle/thorsphere/lpsrv)

---

Go HTTP server toolkit for Cloud Run and other services that need configurable request deadlines. Use it with standard `net/http` handlers and your own router; it is a library, not a server framework or standalone binary.

---

## Features

- **Server lifecycle:** Bind to Cloud Run's `PORT` and drain active requests within a configurable deadline on cancellation or unexpected listener exit.
- **Request deadlines and socket timeouts:** Keep the socket write timeout above the configured handler deadline so cooperative handlers have time to send an error response.
- **Bearer authentication:** Validate RFC 6750 token syntax and compare fixed-length SHA-256 digests in constant time. Rejected requests receive `401` with `WWW-Authenticate: Bearer`.
- **Health probes and method guards:** Serve `GET` and `HEAD` probes, advertise allowed methods on `405` responses, and detect nil or typed-nil `http.HandlerFunc` values.
- **Security headers and same-origin CSRF protection:** Apply baseline browser security headers (including HSTS) and validate `Sec-Fetch-Site` and `Origin` headers with fail-closed middleware.
- **Sanitized URL and origin validation:** Validate absolute endpoint URLs, HTTP/HTTPS origins, and service base origins without leaking raw inputs or parser details in error messages.
- **JSON and error responses:** Bound request bodies, reject unknown struct fields and trailing data, and buffer JSON before committing the HTTP status. `WriteError` logs server errors and sends a generic `500 Internal Server Error` for every supplied `5xx` status.

---

## Getting started

Use Go 1.27 or later (see [`go.mod`](go.mod)). For a standalone demo, create an empty directory and run `go mod init example.com/lpsrv-demo` there. From that module, or an existing one, add the dependencies:

```sh
go get github.com/thorsphere/lpsrv github.com/thorsphere/tslog
```

The `go get` command selects the latest tagged release by default. This README describes the current branch, which may include unreleased changes. See the [release notes](https://github.com/thorsphere/lpsrv/releases) for the version you install.

Save the following as `main.go`. It exposes an unauthenticated health probe and protects a JSON endpoint with a bearer token. The example reads `API_TOKEN` explicitly; `lpsrv` does not read it automatically.

```go
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/thorsphere/lpsrv"
	"github.com/thorsphere/tslog"
)

func main() {
	token, err := lpsrv.RequireEnv("API_TOKEN")
	if err != nil {
		log.Fatal(err)
	}
	if err := lpsrv.ValidateBearerToken(token); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/healthz", lpsrv.HealthHandler())
	mux.Handle("/echo", lpsrv.RequireBearerAuth(token, http.HandlerFunc(echo)))

	if err := lpsrv.Run(mux, lpsrv.WithRequestTimeout(2*time.Minute)); err != nil {
		log.Fatal(err)
	}
}

func echo(w http.ResponseWriter, r *http.Request) {
	if !lpsrv.RequireMethod(w, r, "echo", http.MethodPost) {
		return
	}

	type message struct {
		Text string `json:"text"`
	}
	const maxBodyBytes = 4 << 10 // 4 KiB
	payload, status, err := lpsrv.DecodeJSON[message](w, r, maxBodyBytes)
	if err != nil {
		// Log the original error internally; send only the standard status text.
		tslog.Error(err)
		lpsrv.WriteError(w, status, nil)
		return
	}
	lpsrv.WriteJSON(w, r, http.StatusOK, payload)
}
```

The example logs the original decode error server-side. Clients receive only
the standard status text, with `400` for invalid JSON or `413` when the decoder
detects that the body exceeds the limit.

Export `API_TOKEN` with a disposable token for local testing (for example, `local-demo-token`), then run `go run .` from the directory containing `main.go`. With `PORT` unset, the server listens on all interfaces on port `8080`. Run the demo only on a trusted network. From another shell with `API_TOKEN` set to the same value, try:

```sh
curl --fail http://localhost:8080/healthz
curl --fail http://localhost:8080/echo \
  -H "Authorization: Bearer ${API_TOKEN}" \
  -H 'Content-Type: application/json' \
  --data '{"text":"hello"}'
```

The probe returns `ok`, and the authenticated endpoint returns `{"text":"hello"}`. The local requests use plain HTTP; use HTTPS for bearer-authenticated traffic outside local development.

---

## API reference

| API | Purpose |
| --- | --- |
| [`Run`](https://pkg.go.dev/github.com/thorsphere/lpsrv#Run) | Serve on `PORT` and shut down on `SIGINT` or `SIGTERM`. |
| [`RunContext`](https://pkg.go.dev/github.com/thorsphere/lpsrv#RunContext) | Serve on `PORT` and drain active requests on context cancellation or unexpected listener exit. If the context is already done after validation, return without opening a listener. |
| [`NewHTTPServer`](https://pkg.go.dev/github.com/thorsphere/lpsrv#NewHTTPServer) | Configure an `http.Server` at an explicit address without starting it. The caller owns startup and shutdown. |
| [`Option`](https://pkg.go.dev/github.com/thorsphere/lpsrv#Option) | Configure server settings; see the defaults below. |
| [`RequireEnv`](https://pkg.go.dev/github.com/thorsphere/lpsrv#RequireEnv) | Read a required environment variable. Reject unset or whitespace-only values without trimming the returned value. |
| [`ValidateBearerToken`](https://pkg.go.dev/github.com/thorsphere/lpsrv#ValidateBearerToken), [`RequireBearerAuth`](https://pkg.go.dev/github.com/thorsphere/lpsrv#RequireBearerAuth) | Validate token syntax at startup and protect an `http.Handler`. |
| [`HealthHandler`](https://pkg.go.dev/github.com/thorsphere/lpsrv#HealthHandler), [`RequireMethod`](https://pkg.go.dev/github.com/thorsphere/lpsrv#RequireMethod), [`IsMissingHandler`](https://pkg.go.dev/github.com/thorsphere/lpsrv#IsMissingHandler) | Serve a `GET`/`HEAD` probe, reject unsupported methods with `405` and `Allow`, and detect nil interfaces or nil `http.HandlerFunc` values. |
| [`DefaultHSTS`](https://pkg.go.dev/github.com/thorsphere/lpsrv#DefaultHSTS), [`SetSecurityHeaders`](https://pkg.go.dev/github.com/thorsphere/lpsrv#SetSecurityHeaders) | Apply baseline browser security headers (`Cache-Control`, `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Cross-Origin-Resource-Policy`, and `Strict-Transport-Security`). |
| [`SameOriginConfig`](https://pkg.go.dev/github.com/thorsphere/lpsrv#SameOriginConfig), [`IsSameOriginRequest`](https://pkg.go.dev/github.com/thorsphere/lpsrv#IsSameOriginRequest), [`RequireSameOrigin`](https://pkg.go.dev/github.com/thorsphere/lpsrv#RequireSameOrigin) | Validate Fetch Metadata (`Sec-Fetch-Site`) and `Origin` headers with fail-closed CSRF middleware that sets security headers and responds with `403 Forbidden` on failure. |
| [`ValidateEndpointURL`](https://pkg.go.dev/github.com/thorsphere/lpsrv#ValidateEndpointURL), [`ParseOrigin`](https://pkg.go.dev/github.com/thorsphere/lpsrv#ParseOrigin), [`ParseServiceOrigin`](https://pkg.go.dev/github.com/thorsphere/lpsrv#ParseServiceOrigin) | Validate absolute HTTPS (or loopback HTTP) endpoint URLs and canonicalize HTTP/HTTPS and service origins without echoing raw inputs in returned errors. |
| [`TimeoutMiddleware`](https://pkg.go.dev/github.com/thorsphere/lpsrv#TimeoutMiddleware) | Set a cooperative request context deadline, using `30s` if the supplied timeout is nonpositive. An earlier parent deadline still applies. |
| [`ReadJSONBody`](https://pkg.go.dev/github.com/thorsphere/lpsrv#ReadJSONBody) | Read raw JSON request bytes for proxy or pass-through handlers. Require a single `application/json` `Content-Type` header (`415`), enforce a positive `maxBytes` limit (`500`/`413`), reject empty or malformed JSON (`400`), and return status `0` on success. |
| [`DecodeJSON`](https://pkg.go.dev/github.com/thorsphere/lpsrv#DecodeJSON) | Decode one JSON value. Return status `0` on success or a status and error for the caller to handle: `400` for an invalid body, `413` when decoding detects that the limit was exceeded, or `500` for a nonpositive limit. |
| [`WriteJSON`](https://pkg.go.dev/github.com/thorsphere/lpsrv#WriteJSON) | Write buffered JSON. Omit bodies for `HEAD`, statuses `204`, `205`, and `304`, and successful `CONNECT` responses. It does not establish a tunnel. |
| [`WriteError`](https://pkg.go.dev/github.com/thorsphere/lpsrv#WriteError) | Write a recognized `4xx` status with a client-safe error message, or standard status text if the error is nil. For every other status, log a non-nil error and send a generic `500`. Set `WWW-Authenticate` for `401` or `Allow` for `405` before calling it; `WriteError` does not set these headers. |

`NewHTTPServer` and `RunContext` reject a nil handler interface or a nil
`http.HandlerFunc` before starting a listener. Standalone `TimeoutMiddleware`
logs the same configuration error internally and responds with a generic `500`.

If graceful shutdown fails, `Run` and `RunContext` preserve both the shutdown
error and any already-reported listener failure. Use `errors.Is` or `errors.As`
to inspect the causes.

## Configuration and Cloud Run deployment

| Option | Default | Controls |
| --- | --- | --- |
| `WithName` | `Server` | Server name in startup logs. |
| `WithReadHeaderTimeout` | `5s` | Socket deadline for reading request headers. |
| `WithReadTimeout` | `15s` | Socket deadline for reading the entire request, including the body. |
| `WithRequestTimeout` | `30s` | Request context deadline; an earlier parent deadline still applies. |
| `WithWriteTimeoutBuffer` | `15s` | Added to the configured request timeout to derive `http.Server.WriteTimeout` (`45s` by default). |
| `WithIdleTimeout` | `60s` | Maximum idle time between requests on keep-alive connections. |
| `WithShutdownTimeout` | `8s` | Time for `Run` and `RunContext` to drain active requests before force-closing active connections. |

Duration options must be positive. `Run` and `RunContext` listen on all interfaces using `PORT`, falling back to `8080` with a warning if it is unset, blank, or a bare `:`. On Cloud Run, let the platform supply `PORT`, inject `API_TOKEN` from a secret if you use the example's authentication, and configure an HTTP probe at `/healthz` if needed.

For long-running requests, set `WithRequestTimeout` below the Cloud Run request timeout so your handler has time to respond before the platform times out. If clients also need more time to send the request body, adjust `WithReadTimeout` separately; increasing the request deadline does not change the socket read timeout. Keep the shutdown drain budget within Cloud Run's 10-second termination window; increasing the request deadline does not extend that window.

---

## Known limitations

- Request deadlines are cooperative. Pass `r.Context()` to downstream work and handle cancellation; the middleware does not interrupt a handler or write a timeout response for it.
- The health handler is a static probe. Add your own readiness handler if readiness depends on a database, upstream service, or other dependency.
- Bearer authentication checks a single shared token. It does not provide JWT or OAuth validation or token rotation. The lifecycle helpers serve plain HTTP; terminate TLS at Cloud Run or another trusted ingress in production.
- `DecodeJSON` does not enforce the request `Content-Type` or validate application-level fields (use `ReadJSONBody` when you need `Content-Type: application/json` enforcement and raw JSON bytes). `WriteJSON` buffers the whole payload in memory and is not a streaming encoder.

---

## Documentation & Resources

- [Go Package Documentation](https://pkg.go.dev/github.com/thorsphere/lpsrv): Complete API reference
- [Open Source Insights](https://deps.dev/go/github.com%2Fthorsphere%2Flpsrv): Dependency analysis
- [Cloud Run container runtime contract](https://cloud.google.com/run/docs/container-contract): Port binding and shutdown behavior

## Contributing and security

- Read the [contribution policy](CONTRIBUTING.md) and [code of conduct](CODE_OF_CONDUCT.md) before contributing.
- Follow the [security policy](SECURITY.md) to report vulnerabilities privately.

---

## ⚖️ License & Commercial Usage

Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)

This project is publicly available under the [PolyForm Noncommercial License 1.0.0](LICENSE.md) (`PolyForm-Noncommercial-1.0.0`). That license permits noncommercial purposes and certain uses by qualifying organizations. If your intended use is not permitted by the public license, contact thorsphere for a separate license.

### 💼 Commercial Licensing & Inquiries

To purchase a commercial license or discuss custom terms, please reach out directly:

- 📩 **Contact:** business at thorsphere dot com
- 💬 **Response Time:** Usually within a couple of business days.

*Please include your company name and a brief overview of your use case so I can provide the right licensing details.*
