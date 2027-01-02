// Required Notice: Copyright (c) 2026 thorsphere (https://thorsphere.com)
//
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Use is governed by the PolyForm Noncommercial License 1.0.0 that can be
// found in the LICENSE.md file. Any use not permitted by the license requires a separate license.

package lpsrv

// Import packages
import (
	"bytes"         // Import the bytes package for zero-copy whitespace checks on raw request bodies.
	"encoding/json" // Import the encoding/json package for JSON validation, decoding, and buffered encoding.
	"errors"        // Import the errors package for error matching and construction.
	"fmt"           // Import the fmt package for status validation diagnostics.
	"io"            // Import the io package for reading bounded bodies and EOF checks on trailing JSON tokens.
	"mime"          // Import the mime package for parsing Content-Type media types.
	"net/http"      // Import the net/http package for body size limits and HTTP status codes.

	"github.com/thorsphere/tserr" // Import the tserr package for structured error construction.
	"github.com/thorsphere/tslog" // Import the tslog package for structured logging.
)

// jsonContentType is the HTTP Content-Type header value written on JSON responses.
const jsonContentType = "application/json"

// ReadJSONBody returns the raw JSON request body of r after verifying that r
// carries a single Content-Type header with media type application/json,
// enforcing a positive maxBytes limit via w, rejecting empty or
// whitespace-only bodies, and validating JSON syntax. On success it returns the
// raw bytes, a zero status code, and a nil error. On failure it returns nil, an
// HTTP status code (415 for missing, duplicate, or unsupported Content-Type,
// 413 when maxBytes is exceeded, 400 for nil, empty, unreadable, or malformed
// JSON bodies, or 500 when maxBytes is zero or negative), and a structured
// error.
func ReadJSONBody(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, int, error) {
	// Validate the caller-supplied limit before inspecting or reading the request.
	if maxBytes <= 0 {
		// Report the nonpositive limit as a server configuration error.
		return nil, http.StatusInternalServerError, tserr.Higher(&tserr.HigherArgs{
			Var:        "maxBytes",
			Actual:     maxBytes,
			LowerBound: 1,
		})
	}
	// Reject nil requests or requests carrying a nil body stream.
	if r == nil || r.Body == nil {
		// Return 400 Bad Request when no request body is available.
		return nil, http.StatusBadRequest, tserr.Empty("request body")
	}
	// Read all Content-Type header values to detect missing or duplicate headers.
	contentTypes := r.Header.Values(contentTypeHeader)
	// Require exactly one Content-Type header to fail closed on ambiguous requests.
	if len(contentTypes) != 1 {
		// Reject missing or duplicate Content-Type headers with 415 Unsupported Media Type.
		return nil, http.StatusUnsupportedMediaType, tserr.InvalidFormat(&tserr.InvalidFormatArgs{
			F:      contentTypeHeader,
			Detail: "must be application/json",
		})
	}
	// Parse the single Content-Type header to extract its media type without parameters.
	mediaType, _, err := mime.ParseMediaType(contentTypes[0])
	// Reject malformed headers and media types other than application/json.
	if err != nil || mediaType != jsonContentType {
		// Report the unsupported media type with 415 Unsupported Media Type.
		return nil, http.StatusUnsupportedMediaType, tserr.InvalidFormat(&tserr.InvalidFormatArgs{
			F:      contentTypeHeader,
			Detail: "must be application/json",
		})
	}
	// Bound the request body size so oversized payloads are rejected without unbounded buffering.
	body := http.MaxBytesReader(w, r.Body, maxBytes)
	// Read the bounded request body into memory.
	data, err := io.ReadAll(body)
	// Handle size-limit violations and underlying I/O errors.
	if err != nil {
		// Prepare to match an oversized-body error from MaxBytesReader.
		var maxErr *http.MaxBytesError
		// Report size-limit violations with 413 Request Entity Too Large.
		if errors.As(err, &maxErr) {
			// Report the minimum size known to have exceeded the limit.
			return nil, http.StatusRequestEntityTooLarge, tserr.TooLarge(&tserr.TooLargeArgs{
				F:        "request body",
				Actual:   maxErr.Limit + 1,
				MaxBytes: maxErr.Limit,
			})
		}
		// Report other read failures as a client request error.
		return nil, http.StatusBadRequest, tserr.Op(&tserr.OpArgs{
			Op:  "read request body",
			Fn:  "ReadJSONBody",
			Err: err,
		})
	}
	// Reject empty or whitespace-only request bodies without copying the byte slice.
	if len(bytes.TrimSpace(data)) == 0 {
		// Return 400 Bad Request when no payload content was supplied.
		return nil, http.StatusBadRequest, tserr.Empty("request body")
	}
	// Validate that the buffered bytes form a single syntactically valid JSON value.
	if !json.Valid(data) {
		// Reject malformed JSON or trailing tokens with 400 Bad Request.
		return nil, http.StatusBadRequest, tserr.InvalidJson(errors.New("invalid JSON syntax"))
	}
	// Return the validated raw JSON bytes, zero status, and nil error to indicate success.
	return data, 0, nil
}

// DecodeJSON returns the single JSON value of type T decoded from the body of
// r, enforcing a positive maxBytes limit via w and rejecting unknown struct
// fields and trailing data. On success it returns a zero status code and nil error.
// On failure it returns the zero value of T and a structured error, with status
// 400 for invalid request bodies, 413 when decoding detects an exceeded limit,
// or 500 if maxBytes is zero or negative. It does not read the rest of an invalid
// body to determine its full size.
func DecodeJSON[T any](w http.ResponseWriter, r *http.Request, maxBytes int64) (T, int, error) {
	// Prepare the zero value of T for error returns.
	var zero T
	// Validate the caller-supplied limit before accessing the request body.
	if maxBytes <= 0 {
		// Report the nonpositive limit as a server configuration error.
		return zero, http.StatusInternalServerError, tserr.Higher(&tserr.HigherArgs{
			Var:        "maxBytes",
			Actual:     maxBytes,
			LowerBound: 1,
		})
	}
	// Reject nil requests or requests carrying a nil body stream.
	if r == nil || r.Body == nil {
		// Return 400 Bad Request when no request body is available.
		return zero, http.StatusBadRequest, tserr.Empty("request body")
	}
	// Bound the request body size so oversized payloads are rejected without buffering.
	body := http.MaxBytesReader(w, r.Body, maxBytes)
	// Build a streaming JSON decoder over the size-bounded body.
	dec := json.NewDecoder(body)
	// Reject unknown JSON object fields so misspelled keys fail fast.
	dec.DisallowUnknownFields()
	// Prepare the destination variable for the decoded JSON payload.
	var payload T
	// Decode the primary JSON value from the bounded request body.
	if err := dec.Decode(&payload); err != nil {
		// Map the primary decode failure to a client status and structured error.
		status, decodeErr := jsonDecodeError(err, err)
		// Return no partially decoded value.
		return zero, status, decodeErr
	}
	// Check that no trailing data follows the single JSON value.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		// Map the trailing decode failure without exposing its parser details.
		status, decodeErr := jsonDecodeError(err, errors.New("unexpected trailing data"))
		// Return no value when the body contains more than one JSON value.
		return zero, status, decodeErr
	}
	// Return the validated payload, zero status, and nil error to indicate success.
	return payload, 0, nil
}

// jsonDecodeError returns the HTTP status and structured error for a failed
// decode. If err is not a size error, invalid describes the invalid JSON.
func jsonDecodeError(err, invalid error) (int, error) {
	// Prepare to match an oversized-body error from MaxBytesReader.
	var maxErr *http.MaxBytesError
	// Check whether the decoder received a size error.
	if errors.As(err, &maxErr) {
		// Report the minimum size known to have exceeded the limit.
		return http.StatusRequestEntityTooLarge, tserr.TooLarge(&tserr.TooLargeArgs{
			F:        "request body",
			Actual:   maxErr.Limit + 1,
			MaxBytes: maxErr.Limit,
		})
	}
	// Reject invalid JSON or trailing data with a client error.
	return http.StatusBadRequest, tserr.InvalidJson(invalid)
}

// WriteJSON marshals payload in memory before writing a JSON response with
// status to w. It requires a non-nil r and a final HTTP status (200–599).
// For statuses 204, 205, and 304 and successful CONNECT responses, it commits
// the status without marshaling payload or writing a body. It removes any
// Content-Length for 204, 205, and successful CONNECT responses, and any
// Transfer-Encoding for 204 and successful CONNECT responses. It does not
// establish a CONNECT tunnel.
// Invalid arguments or marshaling failures are logged and produce a sanitized
// 500 Internal Server Error. Responses to HEAD requests omit the body.
func WriteJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	// Reject a missing request before inspecting the method or marshaling payload.
	if r == nil {
		// Log the caller error and send a sanitized response.
		writeInternalError(w, tserr.NilParam("request"))
		// Stop before attempting to encode the payload.
		return
	}
	// Determine whether the response must omit its body.
	head := r.Method == http.MethodHead
	// Reject statuses outside the final HTTP response range.
	if status < http.StatusOK || status > 599 {
		// Log the invalid status and send a sanitized response.
		writeJSONInternalError(w, head, tserr.Op(&tserr.OpArgs{
			Op:  "validate response status",
			Fn:  requestPath(r),
			Err: fmt.Errorf("expected a final HTTP status (200–599), got %d", status),
		}))
		// Stop before attempting to encode the payload.
		return
	}
	// Identify successful CONNECT responses, which cannot carry HTTP content.
	connect := r.Method == http.MethodConnect && status < http.StatusMultipleChoices
	// Clear incompatible framing before committing a response without content.
	if connect || status == http.StatusNoContent || status == http.StatusResetContent {
		// Remove any length that might describe the unused payload.
		w.Header().Del("Content-Length")
		// CONNECT and 204 responses also prohibit transfer encoding.
		if connect || status == http.StatusNoContent {
			// Remove transfer encoding before the headers are committed.
			w.Header().Del("Transfer-Encoding")
		}
		// Commit the status without adding JSON headers or marshaling payload.
		w.WriteHeader(status)
		// Stop before processing the payload.
		return
	}
	// A 304 response has no content but may carry representation metadata.
	if status == http.StatusNotModified {
		// Commit the status without changing caller-supplied headers.
		w.WriteHeader(status)
		// Stop before processing the payload.
		return
	}
	// Marshal payload in memory before sending headers so encoding failures can return 500.
	jsonBytes, err := json.Marshal(payload)
	// If JSON encoding fails, log the error and respond with a sanitized 500 status.
	if err != nil {
		// Write a sanitized 500 Internal Server Error before committing the supplied status.
		writeJSONInternalError(w, head, tserr.Op(&tserr.OpArgs{Op: "json.Marshal", Fn: requestPath(r), Err: err}))
		// Stop processing after writing the error response.
		return
	}
	// Set the JSON Content-Type header before writing the status line.
	w.Header().Set(contentTypeHeader, jsonContentType)
	// Write the HTTP status code header.
	w.WriteHeader(status)
	// Omit the response body on HEAD requests per RFC 9110 semantics.
	if head {
		// Return without writing body bytes on HEAD requests.
		return
	}
	// Write the buffered JSON response body and log any write failure.
	if _, err := w.Write(jsonBytes); err != nil {
		// Log the response write error for diagnostics after headers have been sent.
		tslog.Error(tserr.Op(&tserr.OpArgs{Op: "write response", Fn: requestPath(r), Err: err}))
	}
}

// writeJSONInternalError logs err and sends a sanitized 500 response, omitting
// the body when head is true.
func writeJSONInternalError(w http.ResponseWriter, head bool, err error) {
	// Use the standard internal error response when a body is allowed.
	if !head {
		// Log the error and write the generic client-facing message.
		writeInternalError(w, err)
		// Stop after writing the error response.
		return
	}
	// Log the underlying error without exposing it to the client.
	tslog.Error(err)
	// Obtain the response headers before committing the status.
	header := w.Header()
	// Discard any length set for the original response.
	header.Del("Content-Length")
	// Match the headers on the equivalent plain-text error response.
	header.Set(contentTypeHeader, plainTextContentType)
	// Prevent content-type sniffing, consistent with http.Error.
	header.Set("X-Content-Type-Options", "nosniff")
	// Commit the error status without writing a body.
	w.WriteHeader(http.StatusInternalServerError)
}
