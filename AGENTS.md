# Engineering & AI Collaboration Guidelines

## Architecture and scope

`lpsrv` is a small, domain-agnostic `net/http` toolkit for Cloud Run and other
HTTP services, not an application or a framework. See the [package comment](doc.go)
and [README examples](README.md#getting-started).

| File | Responsibility |
| --- | --- |
| [`doc.go`](doc.go) | Package overview and public contracts. |
| [`server.go`](server.go) | Environment and address resolution, server construction, and lifecycle. |
| [`options.go`](options.go) | Server defaults, functional options, and validation. |
| [`handler.go`](handler.go) | Health probes, method guards, handler checks, error responses, and request deadlines. |
| [`auth.go`](auth.go) | Bearer token validation and authentication middleware. |
| [`security.go`](security.go) | Baseline browser security headers and same-origin CSRF protection. |
| [`url.go`](url.go) | Sanitized endpoint URL and origin validation. |
| [`json.go`](json.go) | Bounded JSON decoding and buffered responses. |
| [`export_test.go`](export_test.go) | Test-only bridges and lifecycle seams. |

- Compose standard `http.Handler` and `http.HandlerFunc` values. Prefer the Go
  standard library and existing thorsphere packages (`tserr`, `tslog`); do not
  add third-party routers or frameworks.
- Keep domain logic, provider SDKs, storage drivers, and domain-specific
  environment variables in downstream services. Do not add local persistence
  or mutable cross-request global state. Add binaries under `cmd/` only when
  explicitly requested.
- Pass configuration explicitly to middleware, handlers, codecs, and
  `NewHTTPServer`. Only the lifecycle reads `PORT` automatically. `RequireEnv`
  is an explicit caller opt-in: it rejects missing or blank values and returns
  nonblank values unchanged. The library does not read `API_TOKEN` automatically.

## Cloud Run lifecycle and deadlines

- `NewHTTPServer` configures a server at an explicit address without opening a
  listener. The caller owns startup and shutdown.
- `Run` handles `os.Interrupt` and `syscall.SIGTERM` and delegates to `RunContext`.
  Preserve `PORT` trimming, support for an optional leading colon, and the
  `tslog.Warn` fallback to `8080` when the port is absent, blank, or a bare `:`.
- On cancellation or unexpected listener exit, stop accepting connections and
  drain requests within the configured shutdown timeout (default `8s`, inside Cloud Run's `10s`
  termination window). If draining reaches its deadline, force-close active
  connections and preserve the shutdown error even if closing fails. A
  successful drain must not hide a listener failure. If a listener failure
  initiates draining, retain both the listener and shutdown errors if draining fails.
- Always configure `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, and
  `IdleTimeout`. Derive `WriteTimeout` from the request timeout plus a positive
  buffer and reject overflow. This gives handlers time to write an error after
  their request deadline. Request deadlines are cooperative: preserve earlier
  parent deadlines and do not interrupt handlers or write timeout responses.

## HTTP and security invariants

- **Preserve safeguards:** Treat existing safety and security measures as
  intentional. Do not remove, weaken, bypass, or change them as a cleanup,
  refactor, optimization, or incidental bug fix. If a safeguard appears
  incorrect or conflicts with tests or documentation, report the discrepancy
  and its security impact; leave the safeguard in place unless the maintainer
  explicitly approves changing it. Preserve regression tests that enforce
  these protections.
- **Bearer auth:** Validate configured tokens against RFC 6750 and fail closed.
  Reject missing or duplicate `Authorization` values; preserve the
  case-insensitive scheme and ASCII space separator. Precompute the configured
  SHA-256 digest and compare it with the supplied token's digest using
  `subtle.ConstantTimeCompare`. Do not compare raw tokens: differing slice
  lengths return immediately. Send `WWW-Authenticate: Bearer` on auth `401`s.
- **JSON reading and decoding:** Use `http.MaxBytesReader` with a positive
  limit and map a detected `*http.MaxBytesError` to `413` via `tserr.TooLarge`.
  `DecodeJSON` rejects unknown struct fields with `DisallowUnknownFields`,
  requires `io.EOF` after one value, and does not drain invalid bodies merely to
  determine their full size. `ReadJSONBody` fails closed on missing, duplicate,
  malformed, or non-`application/json` `Content-Type` headers (`415`), rejects
  empty or whitespace-only bodies (`400`), and validates JSON syntax with
  `json.Valid` (`400`) while returning the verbatim raw bytes.
- **JSON responses:** Marshal into memory before committing the intended HTTP
  status so encoding failures can still return a sanitized `500`. Preserve the
  body and framing rules for `HEAD`, `204`, `205`, `304`, and successful
  `CONNECT`; for `HEAD`, still check marshalability when the status permits a
  body.
- **HTTP errors and probes:** Serve health probes on `GET` and on `HEAD` without
  a body. Set `Allow` before writing a `405` via `tserr.MethodNotAllowed`.
  `WriteError` does not infer `Allow` or `WWW-Authenticate`; callers must set
  the appropriate header before using it for `405` or `401`. Log server errors
  with `tslog.Error`. `WriteError` sends a generic `500 Internal Server Error`
  for every supplied `5xx` status; do not expose the original status or error.
- **Security headers and same-origin CSRF:** `SetSecurityHeaders` applies all
  six baseline headers (`Cache-Control: no-store`,
  `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`, `Cross-Origin-Resource-Policy: same-origin`,
  and `Strict-Transport-Security: DefaultHSTS`) and is a no-op on a nil writer.
  `IsSameOriginRequest` fails closed on nil requests, invalid `AllowedOrigins`,
  missing both `Sec-Fetch-Site` and `Origin`, duplicate `Sec-Fetch-Site` or
  `Origin` headers, non-`same-origin` `Sec-Fetch-Site`, `Origin: null` without
  `Sec-Fetch-Site: same-origin`, and `http` origins when `RequireHTTPS` or
  `r.TLS != nil`. `RequireSameOrigin` rejects missing handlers via
  `IsMissingHandler`, pre-validates `AllowedOrigins`, applies security headers,
  and rejects failed checks with `403 Forbidden`.
- **URL and origin validation:** `ValidateEndpointURL` does not trim or mutate
  its input. Reject non-absolute or opaque URLs, empty hostnames, userinfo,
  queries (including bare `?`), fragments (including bare `#`), ASCII spaces,
  invalid TCP ports outside `1..65535` (including trailing `:`), and non-HTTPS
  schemes except cleartext `http` on explicit loopback hosts (`localhost`,
  `127.0.0.1`, `::1`, case-insensitive). `ParseOrigin` and `ParseServiceOrigin`
  return canonical lowercase `scheme://host[:port]` strings; `ParseServiceOrigin`
  trims at most one trailing `/` and enforces HTTPS-or-loopback. Never include
  raw input URLs, origins, or `url.Parse` error text in returned errors.

## Quality and coding style

- **Errors:** Check every returned error and do not panic. Use the appropriate
  `tserr` constructor and wrap errors with context where appropriate.
- **Formatting and logging:** Format Go code with `gofmt`. Use `tslog` for
  structured JSON logging to stdout compatible with Google Cloud Logging.
- **File header:** Start every `.go` file with the thorsphere copyright notice
  and `SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0`. Follow the
  header in [`doc.go`](doc.go), including its reference to [`LICENSE.md`](LICENSE.md).
- **Imports:** Precede the import block with `// Import packages` and annotate
  every import inline, e.g. `"strings" // Import the strings package for string manipulation.`
- **Comments:** Doc comment on every declaration, functions (exported
  and unexported), types, and package-level vars/consts. Narrate defensive
  steps inline: `// If the token is blank, return an error.`,
  `// Return no error to indicate success.`
- **Atomic lines:** Comment every code line that carries behavior of its
  own (a call, assignment, branch, or return). Scaffolding lines (braces,
  bare closures) may go without; const-block members each carry their own
  trailing comment.
- **Structs:** Doc comment above every struct declaration, and a purpose
  comment appended to every field line, e.g.
  `ReadTimeout time.Duration // The maximum duration for reading the entire request body.`
- **Consts, vars, and types:** Doc comments open with a complete sentence
  naming the symbol. A type's doc comment states what each instance
  represents or provides; document the zero value's meaning when it is
  not obvious. Grouped consts or vars carry one doc comment for the
  group plus a short end-of-line comment per member; ungrouped
  declarations carry a full doc comment. Typed constants may lean on the
  type's doc comment instead of a group comment. Vars follow the const
  conventions.
- **Function doc comments:** Begin with the function name and state the
  contract, not the implementation: what the function returns, or — for
  functions called for side effects — what it does. Refer to named
  parameters and results directly by name, without backquotes. Name
  results in the signature only when the comment must distinguish
  multiple results; otherwise omit them. Use idiomatic openers:
  "returns" for value-plus-error functions, "reports whether" for
  booleans. A comment that merely restates the function name or narrates
  implementation steps does not satisfy this rule — narration belongs on
  the atomic lines inside the body.
- **Tests:** Add table-driven unit tests for every new feature or package
  function in the external test package `lpsrv_test`. Use `tserr.NilFailed`,
  `tserr.NilExpected`, and `tserr.Empty` as appropriate for error assertions;
  use `tserr.EqualStr` for string mismatches and `t.Errorf` for composite values.
  Bridge unexported functions and seams via `export_test.go`. Unit tests must
  not open real network sockets, depend on external binaries, or call remote
  services.
  Use the package-level lifecycle seams (`notifyContext`, `listenAndServe`,
  `shutdownServer`, `closeServer`) through the `Set<Name>` helpers and register
  their restore functions with `t.Cleanup`. Tests that mutate a global seam
  or call `t.Setenv` must not use `t.Parallel()`.

## Validation

Use a Go toolchain that meets the minimum in [`go.mod`](go.mod). For Go changes,
run the relevant checks:

- Build: `go build ./...`
- Test and measure coverage against the >85% target: `go test -cover ./...`
- Vet: `go vet ./...`
- Format: `gofmt -l .` (must produce no output)

## Changes, commits, and review

- Preserve exported signatures and observable behavior by default. In reviews,
  recommend a breaking change only when the benefit justifies the migration
  cost. Label it clearly, explain why, and give consumers migration steps.
- Update affected definitions, tests, fixtures, Go documentation, and
  [README examples](README.md) together.
- Commits in this repository follow strict Conventional Commits:
  `<type>(<scope>)[!]: <imperative description>` with a header ≤72 characters,
  a mandatory parenthesized scope, a description of at least 3 characters,
  a body wrapped at 72 characters explaining what changed and why, and a
  `BREAKING CHANGE:` footer when consumers must adapt.
- When a format or contract is defined in multiple places, update all of them
  in the same commit.
- AI-generated code requires human review, hardening, and an optimization pass
  before submission. This is the internal review process; external feedback
  and contributions are governed by [`CONTRIBUTING.md`](CONTRIBUTING.md).
